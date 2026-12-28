// Journey: a reader combines filters in the Books view, reads the counts,
// removes a chip, saves the filters, and gets them back after a reload. Another
// account sees no saved filters, and the panel fits a phone.
//
//   scripts/drive.sh <run-name> book-filters.mjs [folder-with-covers]
//
// The optional folder holds 0.png to 5.png, for screenshots with covers.
// Registers its own owner through the API, so it needs a fresh run.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { base, journey } from '../cdp.mjs';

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

// Title, author, series, pages, genres, tags, status
const BOOKS = [
  [
    "The Tidewright's Daughter",
    'Maren Oldacre',
    'The Saltglass Cycle',
    212,
    ['Fantasy', 'Adventure'],
    ['Favorites'],
    'finished',
  ],
  [
    'A Harbor of Knives',
    'Maren Oldacre',
    'The Saltglass Cycle',
    448,
    ['Fantasy'],
    [],
    'to_be_read',
  ],
  [
    'The Drowned Assize',
    'Maren Oldacre',
    'The Saltglass Cycle',
    503,
    ['Fantasy'],
    [],
    'finished',
  ],
  [
    'Saltglass',
    'Maren Oldacre',
    'The Saltglass Cycle',
    561,
    ['Fantasy'],
    [],
    'to_be_read',
  ],
  [
    'Orbital Kitchen',
    'Teodor Vance',
    '',
    318,
    ['Science Fiction'],
    ['Book club'],
    null,
  ],
  [
    'The Quiet Meridian',
    'Ines Calloway',
    '',
    187,
    ['Literary Fiction'],
    ['Book club'],
    null,
  ],
];
for (const [
  i,
  [title, author, series, pages, genres, tags, status],
] of BOOKS.entries()) {
  const { book } = await request('POST', '/api/books', {
    title,
    authors: [author],
    pages,
    genres,
    tags,
    ...(series ? { seriesName: series } : {}),
  });
  if (status) await request('POST', `/api/books/${book.id}/status`, { status });
  if (covers) {
    const form = new FormData();
    const bytes = await readFile(path.join(covers, `${i}.png`));
    form.append('file', new Blob([bytes], { type: 'image/png' }), 'cover.png');
    await request('POST', `/api/books/${book.id}/cover`, form);
  }
}

const PANEL = `document.querySelector('[role=dialog][aria-label="Filters"]')`;
const CHIPS = `document.querySelector('[aria-label="Active filters"]')`;
const section = (name) =>
  `[...${PANEL}.querySelectorAll('button[aria-expanded]')].find(b=>b.innerText.trim().startsWith('${name}'))`;
const option = (name) =>
  `[...${PANEL}.querySelectorAll('label')].find(l=>l.innerText.trim()==='${name}')`;
const chipText = `(${CHIPS}?.innerText ?? '').replace(/\\s+/g,' ').trim()`;
const FILTERS = `[...document.querySelectorAll('button[aria-haspopup=dialog]')].find(b=>b.innerText.trim()==='Filters'||b.querySelector('svg')&&b.className.includes('gap-2'))`;

await journey('book-filters', { width: 1280, height: 860 }, async (ui) => {
  const { byLabel, byText } = ui;
  await ui.call('Network.setCookies', { cookies: owner.cookies });
  await ui.navigate('/books');
  await ui.until(FILTERS, 'the Books view');
  await ui.click(FILTERS);
  await ui.until(PANEL, 'the panel');

  await ui.click(section('Status'));
  await ui.until(option('To be read'), 'the statuses');
  await ui.click(option('To be read'));
  await ui.click(option('No status'));
  await ui.until(`${chipText}.startsWith('4 books')`, 'four unread books');
  await ui.click(section('Genre'));
  await ui.until(option('Fantasy'), 'the genres');
  // Counts follow the other filters: only two of the four fantasy books are unread.
  assert.equal(
    await ui.evaluate(
      `${option('Fantasy')}.parentElement.innerText.replace(/\\s+/g,' ').trim()`,
    ),
    'Fantasy 2',
  );
  assert.ok(!(await ui.evaluate(`Boolean(${option('Adventure')})`)));
  await ui.click(option('Fantasy'));
  await ui.click(option('Science Fiction'));
  await ui.until(`${chipText}.startsWith('3 books')`, 'three books');
  await delay(600);
  await ui.proof('01-combined');
  assert.equal(
    await ui.evaluate(chipText),
    '3 books Status To be read or No status Genre Fantasy or Science Fiction Clear',
  );
  ui.pass('options widen one filter, and filters narrow each other');

  await ui.click(byText('button', 'Save filters'));
  await ui.fill(
    byLabel('Name of the saved filters'),
    'Unread fantasy and sci-fi',
  );
  await ui.click(byText('button', 'Save'));
  await ui.until(byText('button', 'Unread fantasy and sci-fi'), 'saved');
  await delay(300);
  await ui.proof('02-saved');
  const saved = await ui.api('/api/saved-filters');
  assert.equal(saved.json.data.filters.length, 1, saved.text);
  ui.pass(
    'the filters are saved under a name',
    saved.json.data.filters[0].query,
  );

  await ui.press('Escape');
  await ui.until(`!${PANEL}`, 'the panel closes');
  await ui.click(byLabel('Remove the genre filter'));
  await ui.until(`${chipText}.startsWith('4 books')`, 'the genre is gone');
  await ui.click(byText('button', 'Clear'));
  await ui.until(`!${CHIPS}`, 'no filters');
  ui.pass('a chip removes its own filter, and Clear removes all');

  await ui.navigate('/books');
  await ui.until(FILTERS, 'the Books view again');
  await ui.click(FILTERS);
  await ui.until(byText('button', 'Unread fantasy and sci-fi'), 'still saved');
  await ui.click(byText('button', 'Unread fantasy and sci-fi'));
  await ui.until(`${chipText}.startsWith('3 books')`, 'applied');
  await ui.until(`${chipText}.includes('Fantasy or Science Fiction')`, 'named');
  ui.pass('a saved filter comes back after a reload');

  await ui.click(byLabel('Delete Unread fantasy and sci-fi'));
  await ui.click(byLabel('Confirm deleting Unread fantasy and sci-fi'));
  await ui.until(
    `!${byText('button', 'Unread fantasy and sci-fi')}`,
    'deleted',
  );
  ui.pass('deleting asks once');

  await ui.call('Emulation.setEmulatedMedia', {
    features: [{ name: 'prefers-color-scheme', value: 'dark' }],
  });
  await ui.navigate('/books');
  await ui.until(FILTERS, 'the Books view in a dark theme');
  await ui.click(FILTERS);
  await ui.click(section('Author'));
  await ui.until(option('Maren Oldacre'), 'the authors');
  await delay(500);
  await ui.proof('03-dark');
  await ui.call('Emulation.setEmulatedMedia', { features: [] });

  // Saved again, and another account on a phone has its own empty list.
  const query = saved.json.data.filters[0].query;
  await request('POST', '/api/saved-filters', { name: 'Unread', query });
  await ui.evaluate('localStorage.clear()');
  await ui.call('Network.clearBrowserCookies');
  await ui.call('Network.setCookies', { cookies: reader.cookies });
  await ui.call('Emulation.setDeviceMetricsOverride', {
    width: 390,
    height: 844,
    deviceScaleFactor: 2,
    mobile: true,
  });
  await ui.navigate('/books');
  await ui.until(FILTERS, 'the Books view on a phone');
  await ui.click(FILTERS);
  await ui.until(PANEL, 'the panel on a phone');
  await ui.click(section('Length'));
  await ui.until(option('Under 250 pages'), 'the lengths');
  await ui.click(option('Under 250 pages'));
  await ui.until(`${chipText}.startsWith('2 books')`, 'two short books');
  await delay(500);
  await ui.proof('04-phone');
  assert.ok(!(await ui.evaluate(`${PANEL}.innerText.includes('Unread')`)));
  assert.ok(
    await ui.evaluate(
      `document.documentElement.scrollWidth<=innerWidth&&${PANEL}.getBoundingClientRect().right<=innerWidth&&${PANEL}.getBoundingClientRect().left>=0`,
    ),
    'the panel fits',
  );
  ui.pass('another account sees no saved filters, and the panel fits a phone');
});
