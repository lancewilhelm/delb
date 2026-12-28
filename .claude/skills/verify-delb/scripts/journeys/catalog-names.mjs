// Journey: an Owner merges a misspelled author from its card, renames a series
// and a publisher, and the book file follows. A Reader sees no actions.
//
//   scripts/drive.sh <run-name> catalog-names.mjs [folder-with-covers]
//
// The optional folder holds 0.png to 5.png, for screenshots with covers.
// Registers its own owner through the API, so it needs a fresh run.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { base, journey, worktree } from '../cdp.mjs';

const covers = process.argv[2];

async function signUp() {
  const email = `verify-reader-${randomBytes(3).toString('hex')}@example.invalid`;
  const res = await fetch(`${base}/api/auth/sign-up/email`, {
    method: 'POST',
    headers: { Origin: base, 'Content-Type': 'application/json' },
    body: JSON.stringify({
      name: 'Verify Reader',
      email,
      password: randomBytes(12).toString('hex'),
    }),
  });
  assert.equal(res.status, 200, await res.clone().text());
  const pairs = res.headers.getSetCookie().map((c) => c.split(';')[0]);
  return {
    header: pairs.join('; '),
    cookies: pairs.map((pair) => {
      const i = pair.indexOf('=');
      return { name: pair.slice(0, i), value: pair.slice(i + 1), url: base };
    }),
  };
}

const owner = await signUp();
const reader = await signUp();

async function request(method, route, body) {
  const form = body instanceof FormData;
  const res = await fetch(base + route, {
    method,
    headers: {
      Origin: base,
      Cookie: owner.header,
      ...(form ? {} : { 'Content-Type': 'application/json' }),
    },
    body: form ? body : JSON.stringify(body),
  });
  const text = await res.text();
  assert.equal(res.status, 200, `${method} ${route}: ${text}`);
  return JSON.parse(text).data;
}

async function addBook(index, title, author, series, publisher, file) {
  let id;
  if (file) {
    const form = new FormData();
    const bytes = await readFile(path.join(worktree, 'review/demo', file));
    form.append('file', new Blob([bytes]), file);
    id = (await request('POST', '/api/books/upload', form)).results[0].book.id;
  } else {
    id = (await request('POST', '/api/books', { title, authors: [author] }))
      .book.id;
  }
  await request('PUT', `/api/books/${id}`, {
    title,
    authors: [author],
    seriesName: series,
    seriesIndex: series ? index + 1 : null,
    publisherName: publisher,
  });
  if (covers) {
    const form = new FormData();
    const bytes = await readFile(path.join(covers, `${index}.png`));
    form.append('file', new Blob([bytes], { type: 'image/png' }), 'cover.png');
    await request('POST', `/api/books/${id}/cover`, form);
  }
  return id;
}

const CYCLE = 'Saltglass Cycle';
await addBook(
  0,
  "The Tidewright's Daughter",
  'Maren Oldacre',
  CYCLE,
  'Tallow & Finch',
);
await addBook(
  1,
  'A Harbor of Knives',
  'Maren Oldacre',
  CYCLE,
  'Tallow & Finch',
);
const moved = await addBook(
  2,
  'The Drowned Assize',
  'Oldacre, Maren',
  CYCLE,
  'Tallow and Finch Ltd',
  'ordinary.epub',
);
await addBook(4, 'Orbital Kitchen', 'Teodor Vance', null, null);

const body = (text) =>
  `document.body.innerText.includes(${JSON.stringify(text)})`;
const CARDS = `[...document.querySelectorAll('.dash-tile-name')].map(n=>n.innerText.replace(/\\s+/g,' ').trim())`;
const DIALOG = `document.querySelector('dialog[open]')`;
const inDialog = (text) =>
  `[...${DIALOG}.querySelectorAll('button')].find(b=>b.innerText.trim()===${JSON.stringify(text)})`;
const setValue = (selector, value) =>
  `(()=>{const i=${DIALOG}.querySelector(${JSON.stringify(selector)});i.focus();i.value=${JSON.stringify(value)};i.dispatchEvent(new Event('input',{bubbles:true}))})()`;

await journey('catalog-names', { width: 1280, height: 860 }, async (ui) => {
  const { byLabel, byText } = ui;
  await ui.call('Network.setCookies', { cookies: owner.cookies });

  await ui.navigate('/authors');
  await ui.until(byLabel('Actions for Oldacre, Maren'), 'the author cards');
  assert.deepEqual(await ui.evaluate(CARDS), [
    'Maren Oldacre 2',
    'Oldacre, Maren 1',
    'Teodor Vance 1',
  ]);
  await ui.click(byLabel('Actions for Oldacre, Maren'));
  await ui.until(byText('[role=menuitem]', 'Merge author'), 'the menu');
  assert.ok(
    !(await ui.evaluate(
      `Boolean(${byText('[role=menuitem]', 'Delete author')})`,
    )),
  );
  await delay(400);
  await ui.proof('01-menu');
  await ui.click(byText('[role=menuitem]', 'Merge author'));
  await ui.until(DIALOG, 'the merge dialog');
  await ui.evaluate(setValue('input', 'Maren'));
  await ui.until(byText('[role=option]', 'Maren Oldacre'), 'the destination');
  await ui.click(byText('[role=option]', 'Maren Oldacre'));
  await delay(200);
  await ui.proof('02-merge');
  await ui.click(inDialog('Merge author'));
  await ui.until(
    `JSON.stringify(${CARDS})==='["Maren Oldacre 3","Teodor Vance 1"]'`,
    'one author is left',
  );
  ui.pass('merging from a card moves the books');

  // The queued update writes the new author into the EPUB.
  let sync;
  for (let i = 0; i < 100; i++) {
    sync = (await ui.api(`/api/books/${moved}/metadata-sync`)).json.data;
    if (sync.overallStatus === 'in_sync') break;
    await delay(100);
  }
  assert.equal(sync.overallStatus, 'in_sync', JSON.stringify(sync));
  ui.pass('the book file gets the merged author');

  // Rename on the series page keeps the page open.
  const seriesId = (await request('GET', '/api/series')).series[0].id;
  await ui.navigate(`/series/${seriesId}`);
  await ui.click(byLabel(`Actions for ${CYCLE}`));
  await ui.until(byText('[role=menuitem]', 'Rename series'), 'the menu');
  await ui.click(byText('[role=menuitem]', 'Rename series'));
  await ui.until(DIALOG, 'the rename dialog');
  await ui.evaluate(setValue('input', 'The Saltglass Cycle'));
  await delay(200);
  await ui.proof('03-rename');
  // Only a key with text submits a form.
  await ui.call('Input.dispatchKeyEvent', {
    type: 'keyDown',
    key: 'Enter',
    code: 'Enter',
    text: '\r',
    windowsVirtualKeyCode: 13,
  });
  await ui.call('Input.dispatchKeyEvent', {
    type: 'keyUp',
    key: 'Enter',
    code: 'Enter',
  });
  await ui.until(
    `document.querySelector('h1')?.innerText==='The Saltglass Cycle'`,
    'the new name',
  );
  assert.equal(await ui.evaluate('location.pathname'), `/series/${seriesId}`);
  await delay(300);
  await ui.proof('04-renamed');
  ui.pass('a series is renamed in place with Enter');

  // A name that exists is refused with a way forward.
  await ui.navigate('/publishers');
  await ui.click(byLabel('Actions for Tallow and Finch Ltd'));
  await ui.until(byText('[role=menuitem]', 'Rename publisher'), 'the menu');
  await ui.click(byText('[role=menuitem]', 'Rename publisher'));
  await ui.until(DIALOG, 'the rename dialog');
  await ui.evaluate(setValue('input', 'tallow & finch'));
  await ui.click(inDialog('Rename publisher'));
  await ui.until(
    body(
      '“Tallow & Finch” already exists. Use Merge publisher to combine them.',
    ),
    'the clash',
  );
  await ui.proof('05-clash');
  await ui.click(inDialog('Cancel'));
  ui.pass('a name that exists asks for a merge');

  // The page of a merged publisher moves on to the destination.
  await ui.click(
    `document.querySelector('a[aria-label="View Tallow and Finch Ltd"]')`,
  );
  await ui.until(
    `location.pathname.startsWith('/publishers/')&&${body('No more results')}`,
    'the publisher page',
  );
  await ui.click(byLabel('Actions for Tallow and Finch Ltd'));
  await ui.until(byText('[role=menuitem]', 'Merge publisher'), 'the menu');
  await ui.click(byText('[role=menuitem]', 'Merge publisher'));
  await ui.until(DIALOG, 'the merge dialog');
  await ui.evaluate(setValue('input', 'Tallow'));
  await ui.until(byText('[role=option]', 'Tallow & Finch'), 'the destination');
  await ui.click(byText('[role=option]', 'Tallow & Finch'));
  await ui.click(inDialog('Merge publisher'));
  await ui.until(
    `${byLabel('Actions for Tallow & Finch')}&&${body('3 books')}`,
    'the destination page',
  );
  await delay(400);
  await ui.proof('06-destination');
  ui.pass('merging from its own page opens the destination');

  await ui.call('Emulation.setDeviceMetricsOverride', {
    width: 390,
    height: 844,
    deviceScaleFactor: 2,
    mobile: true,
  });
  await ui.navigate('/authors');
  await ui.until(byLabel('Actions for Maren Oldacre'), 'the cards on a phone');
  await delay(500);
  await ui.proof('07-phone');
  await ui.call('Network.clearBrowserCookies');
  await ui.call('Network.setCookies', { cookies: reader.cookies });
  await ui.navigate('/authors');
  await ui.until(body('Maren Oldacre'), 'the cards for a Reader');
  assert.equal(
    await ui.evaluate(
      `document.querySelectorAll('[aria-label^="Actions for"]').length`,
    ),
    0,
  );
  ui.pass('a Reader has no actions');
});
