// Journey: the Highlights page lists every saved passage by book. A reader
// searches, filters by color, copies Markdown, and opens a passage in the
// reader. Another account sees none, and the tabs that do not fit are in More.
//
//   scripts/drive.sh <run-name> all-highlights.mjs [folder-with-covers]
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

async function addBook(index, title, author, pdf) {
  let id;
  if (pdf) {
    const { pdfFixture } = await import(
      path.join(worktree, 'review/pdf-fixture.mjs')
    );
    const form = new FormData();
    form.append(
      'file',
      new Blob([pdfFixture()], { type: 'application/pdf' }),
      'atlas.pdf',
    );
    id = (await request('POST', '/api/books/upload', form)).results[0].book.id;
    await request('PUT', `/api/books/${id}`, { title, authors: [author] });
  } else {
    id = (await request('POST', '/api/books', { title, authors: [author] }))
      .book.id;
  }
  if (covers) {
    const form = new FormData();
    const bytes = await readFile(path.join(covers, `${index}.png`));
    form.append('file', new Blob([bytes], { type: 'image/png' }), 'cover.png');
    await request('POST', `/api/books/${id}/cover`, form);
  }
  return id;
}
const save = (id, text, fields = {}) =>
  request('POST', `/api/books/${id}/quotes`, { text, ...fields });

const kitchen = await addBook(4, 'Orbital Kitchen', 'Teodor Vance');
await save(kitchen, 'Bread rises differently at one-tenth gravity.', {
  location: 'p. 41',
});
await delay(1100); // Saved times have a resolution of one second.
const tide = await addBook(
  0,
  "The Tidewright's Daughter",
  'Maren Oldacre',
  true,
);
await save(tide, 'You cannot bargain with water. You can only arrive early.', {
  anchor: 'pdf:3:0-10',
  color: 'yellow',
  progress: 90,
  location: 'Page 3',
});
await save(
  tide,
  'She had inherited the lighthouse the way other girls inherit a chin, and like the chin it could not be returned, sold, or mentioned at dinner without somebody going quiet.',
  {
    anchor: 'pdf:1:0-10',
    color: 'blue',
    progress: 5,
    location: 'Page 1',
    note: 'Best opening in the series.',
  },
);
await save(tide, 'The tide keeps its own ledger.', {
  anchor: 'pdf:2:0-10',
  color: 'pink',
  progress: 40,
  location: 'Page 2',
});

const body = (text) =>
  `document.body.innerText.includes(${JSON.stringify(text)})`;
const PASSAGES = `[...document.querySelectorAll('main blockquote')].map(q=>q.textContent.trim().split(' ').slice(0,3).join(' '))`;
const SEARCH = `document.querySelector('main input[type=search]')`;
const type = (text) =>
  `(()=>{const i=${SEARCH};i.value=${JSON.stringify(text)};i.dispatchEvent(new Event('input',{bubbles:true}))})()`;
const TABS = `[...document.querySelectorAll('nav[aria-label=Views] > a')].map(a=>a.innerText.trim())`;

await journey('all-highlights', { width: 1280, height: 860 }, async (ui) => {
  const { byLabel, byText } = ui;
  await ui.call('Network.setCookies', { cookies: owner.cookies });
  await ui.call('Browser.grantPermissions', {
    origin: base,
    permissions: ['clipboardReadWrite', 'clipboardSanitizedWrite'],
  });

  await ui.navigate('/highlights');
  await ui.until(body('4 from 2 books'), 'the summary');
  assert.deepEqual(await ui.evaluate(PASSAGES), [
    'She had inherited',
    'The tide keeps',
    'You cannot bargain',
    'Bread rises differently',
  ]);
  await delay(600);
  await ui.proof('01-all');
  ui.pass('the newest book comes first, with passages in reading order');

  await ui.evaluate(type('best OPENING'));
  await ui.until(body('1 from 1 book'), 'a match in a note');
  await ui.evaluate(type('vance'));
  await ui.until(
    `${body('1 from 1 book')}&&${body('Bread rises')}`,
    'a match on the author',
  );
  assert.equal((await ui.evaluate(PASSAGES)).length, 1);
  await ui.evaluate(type(''));
  await ui.click(byLabel('Yellow'));
  await ui.click(byLabel('Pink'));
  await ui.until(body('2 from 1 book'), 'two colors');
  await delay(300);
  await ui.proof('02-colors');
  ui.pass('search covers notes and authors, and colors combine');

  await ui.click(byText('button', 'Copy as Markdown'));
  await ui.until(byText('button', 'Copied'), 'copied');
  assert.equal(
    await ui.evaluate('navigator.clipboard.readText()'),
    "# The Tidewright's Daughter\n\n> The tide keeps its own ledger.\n\n— Page 2\n\n> You cannot bargain with water. You can only arrive early.\n\n— Page 3\n",
  );
  ui.pass('copying takes the passages that are shown');

  await ui.evaluate(type('nowhere'));
  await ui.until(body('No highlights match.'), 'no match');
  await ui.click(byText('button', 'Clear'));
  await ui.until(body('4 from 2 books'), 'cleared');

  await ui.click(`document.querySelector('main a.words')`);
  await ui.until(
    `location.pathname==='/books/${tide}/read'&&location.search.includes('format=pdf')`,
    'the reader opens',
    20000,
  );
  ui.pass('a highlighted passage opens in the reader');

  // The Books view has a toolbar beside the tabs.
  await ui.navigate('/books');
  await ui.until(byText('button', 'More'), 'More');
  await delay(400);
  const tabs = await ui.evaluate(TABS);
  assert.ok(tabs.length > 3 && tabs.length < 9, tabs.join());
  await ui.click(byText('button', 'More'));
  await ui.until(byText('a.ui-menu-item', 'Highlights'), 'Highlights in More');
  assert.equal(
    await ui.evaluate(`document.querySelectorAll('a.ui-menu-item').length`),
    9 - tabs.length,
  );
  await delay(300);
  await ui.proof('03-more');
  ui.pass('tabs fill the row, and More holds the rest', tabs.join(', '));

  const phone = {
    width: 390,
    height: 844,
    deviceScaleFactor: 2,
    mobile: true,
  };
  await ui.call('Emulation.setEmulatedMedia', {
    features: [{ name: 'prefers-color-scheme', value: 'dark' }],
  });
  await ui.navigate('/highlights');
  await ui.until(body('4 from 2 books'), 'the page in dark');
  await delay(600);
  await ui.proof('04-dark');
  await ui.call('Emulation.setEmulatedMedia', { features: [] });
  await ui.call('Emulation.setDeviceMetricsOverride', phone);
  await ui.navigate('/highlights');
  await ui.until(body('4 from 2 books'), 'the page on a phone');
  await delay(600);
  await ui.proof('05-phone');
  assert.ok(
    await ui.evaluate(
      'document.documentElement.scrollWidth<=document.documentElement.clientWidth',
    ),
    'no sideways scrolling',
  );

  await ui.call('Network.clearBrowserCookies');
  await ui.call('Network.setCookies', { cookies: reader.cookies });
  await ui.navigate('/highlights');
  await ui.until(body('Only you can see it.'), 'the empty page');
  await ui.proof('06-empty');
  ui.pass("another account sees none of the owner's highlights");
});
