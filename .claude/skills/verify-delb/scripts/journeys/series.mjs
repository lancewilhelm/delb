// Journey: a series page shows covers in order with the missing numbers, an
// editor adds a book into a gap, and a reader who finishes one book goes on to
// the next. A Reader account sees the gaps without Add book.
//
//   scripts/drive.sh <run-name> series.mjs [folder-with-covers]
//
// The optional folder holds 0.png to 3.png, for screenshots with covers.
// Registers its own owner through the API, so it needs a fresh run.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { base, journey, worktree } from '../cdp.mjs';

const covers = process.argv[2];
const SERIES = 'The Saltglass Cycle';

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

async function addBook(index, title, seriesIndex, file) {
  let id;
  if (file) {
    const form = new FormData();
    const bytes = await readFile(path.join(worktree, 'review/demo', file));
    form.append('file', new Blob([bytes]), file);
    id = (await request('POST', '/api/books/upload', form)).results[0].book.id;
  } else {
    id = (
      await request('POST', '/api/books', { title, authors: ['Maren Oldacre'] })
    ).book.id;
  }
  await request('PUT', `/api/books/${id}`, {
    title,
    authors: ['Maren Oldacre'],
    seriesName: SERIES,
    seriesIndex,
  });
  if (covers) {
    const form = new FormData();
    const bytes = await readFile(path.join(covers, `${index}.png`));
    form.append('file', new Blob([bytes], { type: 'image/png' }), 'cover.png');
    await request('POST', `/api/books/${id}/cover`, form);
  }
  return id;
}

const first = await addBook(0, "The Tidewright's Daughter", 1);
const second = await addBook(1, 'A Harbor of Knives', 2, 'long.epub');
const fourth = await addBook(2, 'The Drowned Assize', 4, 'ordinary.epub');
const sixth = await addBook(3, 'Saltglass', 6);
await request('POST', `/api/books/${first}/status`, { status: 'finished' });
await request('POST', `/api/books/${fourth}/status`, { status: 'reading' });
await request('POST', `/api/books/${fourth}/progress-logs`, {
  progressPercent: 38,
});
await request('POST', `/api/books/${sixth}/status`, { status: 'to_be_read' });
const seriesId = (await request('GET', '/api/series')).series[0].id;

/** The text of each place in the grid, on one line. */
const PLACES = `[...document.querySelectorAll('ol > li')].map(li=>li.innerText.replace(/\\s+/g,' ').trim())`;
const body = (text) =>
  `document.body.innerText.includes(${JSON.stringify(text)})`;

// The visible book frame and the first paragraph on the visible page.
const FRAME = `[...document.querySelectorAll('.reader-host iframe')].find(f=>f.style.visibility!=='hidden')`;
const SECTION_TEXT = `(${FRAME}?.contentDocument?.body?.innerText ?? '')`;

/** Turn pages until the chapter ends, then once more. */
async function turnPastTheEnd(ui) {
  for (let i = 0; i < 80; i++) {
    const last = await ui.evaluate(
      `document.querySelector('footer').innerText.includes('Last page in chapter')`,
    );
    await ui.press('ArrowRight');
    await delay(60);
    if (last) return;
  }
  assert.fail('chapter 6 never ended');
}

await journey('series', { width: 1280, height: 860 }, async (ui) => {
  const { byLabel, byText } = ui;
  await ui.call('Network.setCookies', { cookies: owner.cookies });

  await ui.navigate(`/series/${seriesId}`);
  await ui.until(body('4 books · 3 and 5 are missing'), 'the summary');
  await delay(600);
  await ui.proof('01-gaps');
  let places = await ui.evaluate(PLACES);
  assert.equal(places.length, 6, JSON.stringify(places));
  assert.match(places[0], /1 The Tidewright's Daughter Finished$/);
  assert.match(places[2], /3 Not in the library$/);
  assert.match(places[3], /4 The Drowned Assize Reading, 38%$/);
  assert.match(places[5], /6 Saltglass To be read$/);
  ui.pass('covers and gaps stand in series order with the reading status');

  // The missing number goes along to manual entry and to the new book.
  await ui.click(byLabel('Add book 3'));
  await ui.until(
    body(`The next book you add becomes number 3 in ${SERIES}.`),
    'the dialog names the number',
  );
  await delay(300);
  await ui.proof('02-add-into-gap');
  await ui.click(byText('button', 'Manual entry'));
  await ui.click(byText('button', 'Start manual entry'));
  await ui.until(
    `[...document.querySelectorAll('input')].some(i=>i.value===${JSON.stringify(SERIES)})&&[...document.querySelectorAll('input')].some(i=>i.value==='3')`,
    'the editor starts with the series and the number',
  );
  await ui.proof('03-manual-entry');
  ui.pass('manual entry starts with the series and the number');

  // An uploaded file fills the gap.
  await ui.navigate(`/series/${seriesId}`);
  await ui.until(byLabel('Add book 5'), 'the gaps again');
  await ui.click(byLabel('Add book 5'));
  await ui.setFiles(`document.querySelector('input[type=file]')`, [
    path.join(worktree, 'review/demo/ordinary.epub'),
  ]);
  await ui.click(byText('button', 'Upload'));
  await ui.until(
    `${body('5 books · 3 is missing')}||${byText('button', 'Upload anyway')}`,
    'the upload ends',
  );
  if (await ui.evaluate(`Boolean(${byText('button', 'Upload anyway')})`)) {
    await ui.click(byText('button', 'Upload anyway'));
  }
  await ui.until(body('5 books · 3 is missing'), 'the page reloads itself');
  await delay(400);
  await ui.proof('04-gap-filled');
  const saved = await ui.api(`/api/series/${seriesId}/books`);
  const added = saved.json.data.books.find((b) => b.seriesIndex === 5);
  assert.ok(added, saved.text);
  ui.pass('an upload from a gap gets the series and the number', added.id);

  // Finishing book 2 offers book 4, and Read next opens it.
  await ui.navigate(`/books/${second}`);
  await ui.navigate(`/books/${second}/read`);
  await ui.until(
    `${byLabel('Table of contents')}&&${FRAME}`,
    'book opened',
    20000,
  );
  await ui.click(byLabel('Table of contents'));
  await ui.click(byText('button', 'Chapter 6'));
  await ui.until(`${SECTION_TEXT}.includes('Chapter 6')`, 'chapter 6 opened');
  await ui.click(byLabel('Close table of contents'));
  await turnPastTheEnd(ui);
  await ui.until(byText('button', 'Mark as finished'), 'the end panel opens');
  assert.ok(!(await ui.evaluate(body(`Next in ${SERIES}`))), 'not yet offered');
  await ui.click(byText('button', 'Mark as finished'));
  await ui.until(
    `${body(`Next in ${SERIES}`)}&&${body('Book 4. Book 3 is not in the library.')}`,
    'the next book',
  );
  await delay(400);
  await ui.proof('05-next-in-series');
  await ui.click(byText('button', 'Read next'));
  await ui.until(
    `location.pathname==='/books/${fourth}/read'&&${FRAME}&&${body('The Drowned Assize')}`,
    'the next book opens',
    20000,
  );
  await delay(600);
  await ui.proof('06-next-book');
  ui.pass('Read next opens the next book in the reader');

  // The same page on a phone, for a Reader, who cannot add books.
  await ui.call('Network.clearBrowserCookies');
  await ui.call('Network.setCookies', { cookies: reader.cookies });
  await ui.call('Emulation.setDeviceMetricsOverride', {
    width: 390,
    height: 844,
    deviceScaleFactor: 2,
    mobile: true,
  });
  await ui.navigate(`/series/${seriesId}`);
  await ui.until(body('3 is missing'), 'the gap for a Reader');
  await delay(600);
  await ui.proof('07-reader-phone');
  assert.ok(!(await ui.evaluate(`Boolean(${byLabel('Add book 3')})`)));
  places = await ui.evaluate(PLACES);
  assert.ok(!/Finished|Reading|To be read/.test(places.join()), places.join());
  assert.ok(
    await ui.evaluate(
      'document.documentElement.scrollWidth<=document.documentElement.clientWidth',
    ),
    'no sideways scrolling',
  );
  ui.pass("a Reader sees the gap, no Add book, and none of the owner's status");
});
