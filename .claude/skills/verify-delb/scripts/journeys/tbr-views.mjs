// Journey: To be read shows its queue as details, a grid, a list, and a pile,
// each with the rank and rationale, and Books offers the details view too.
//
//   scripts/drive.sh <run-name> tbr-views.mjs [queue-size]
//
// Registers its own owner through the API, so it needs a fresh run. A queue
// size above 6 adds plain books, to check a long queue.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { base, journey } from '../cdp.mjs';

const queueSize = Math.max(6, Number(process.argv[2]) || 6);

const signUp = await fetch(`${base}/api/auth/sign-up/email`, {
  method: 'POST',
  headers: { Origin: base, 'Content-Type': 'application/json' },
  body: JSON.stringify({
    name: 'Verify Reader',
    email: `verify-reader-${randomBytes(3).toString('hex')}@example.invalid`,
    password: randomBytes(12).toString('hex'),
  }),
});
assert.equal(signUp.status, 200, await signUp.clone().text());
const pairs = signUp.headers.getSetCookie().map((c) => c.split(';')[0]);
const cookies = pairs.map((pair) => {
  const i = pair.indexOf('=');
  return { name: pair.slice(0, i), value: pair.slice(i + 1), url: base };
});

async function request(method, route, body) {
  const res = await fetch(base + route, {
    method,
    headers: {
      Origin: base,
      Cookie: pairs.join('; '),
      'Content-Type': 'application/json',
    },
    body: body && JSON.stringify(body),
  });
  const text = await res.text();
  assert.equal(res.status, 200, `${method} ${route}: ${text}`);
  return JSON.parse(text).data;
}

const long =
  'Mara lent me her copy and wants it back before the trip in March, so it goes ahead of everything else. She also says to read the maps at the back first, and to skip the introduction until the end.';
const library = [
  ['The Salt Cartographer', 'Iris Vale', 412, long],
  ['Night Trains North', 'Tomas Reed', 288, 'Short one, for after the maps.'],
  ['A Field Guide to Quiet', 'Nell Okoro', 196, ''],
  ['The Glass Orchard', 'Iris Vale', 534, ''],
  ['Copper & Rain', 'Jun Halloran', 348, 'Book club, May.'],
  ['Small Hours', 'Ada Lindqvist', 240, ''],
];
for (let i = library.length; i < queueSize; i++)
  library.push([`Queued Volume ${i + 1}`, 'Verify Author', 100 + i, '']);
const ids = [];
for (const [title, author, pages, rationale] of library) {
  const { book } = await request('POST', '/api/books', {
    title,
    authors: [author],
    pages,
    description: `<p>${title} is an invented book. It has a description that is long enough to wrap over more than one line on a phone, and to show where the text ends.</p>`,
  });
  ids.push(book.id);
  await request('POST', `/api/books/${book.id}/status`, {
    status: 'to_be_read',
  });
  if (rationale)
    await request('PUT', `/api/books/${book.id}/rationale`, { rationale });
}
const queue = async () =>
  (await request('GET', '/api/tbr')).books.map((b) => b.title);

const rankButton = (rank) =>
  `document.querySelector('main button[aria-label^="Rank ${rank}. "]:not(:disabled)')`;
const noOverflow =
  'document.documentElement.scrollWidth <= document.documentElement.clientWidth';

async function moveTo(ui, from, to) {
  const { q, byText } = ui;
  await ui.click(rankButton(from));
  await ui.until(q('[role=dialog] input[type=number]'), 'position dialog');
  await ui.fill(q('[role=dialog] input[type=number]'), String(to));
  await ui.proof(`move-${from}-to-${to}`);
  await ui.click(byText('[role=dialog] button', 'Move'));
  await ui.until(`!${q('[role=dialog]')}`, 'dialog closed');
}

await journey('tbr-views', { width: 1280, height: 900 }, async (ui) => {
  const { q, byText, byLabel } = ui;
  await ui.call('Network.setCookies', { cookies });
  await ui.navigate('/to-be-read');
  await ui.until(rankButton(1), 'queue');
  assert.equal(
    await ui.evaluate(
      `${byLabel('Details View')}.getAttribute('aria-pressed')`,
    ),
    'true',
  );
  await ui.proof('details');
  await ui.click(byLabel('Move The Salt Cartographer down'));
  await ui.until(
    `${rankButton(2)}?.ariaLabel.includes('Salt Cartographer')`,
    'moved down',
  );
  assert.equal((await queue())[1], 'The Salt Cartographer');
  ui.pass('Details is the first view, and its arrows reorder the queue');

  // The drag handle, with real pointer events.
  const point = (el) =>
    ui.evaluate(
      `(() => { const r = ${el}.getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; })()`,
    );
  await ui.click(byLabel('List View'));
  await ui.until(byLabel('Reorder Night Trains North'), 'list');
  await ui.proof('list');
  const from = await point(byLabel('Reorder The Salt Cartographer'));
  const to = await point(byLabel('Reorder Night Trains North'));
  const mouse = (type, at) =>
    ui.call('Input.dispatchMouseEvent', {
      type,
      ...at,
      button: 'left',
      buttons: type === 'mouseReleased' ? 0 : 1,
      clickCount: 1,
    });
  await mouse('mousePressed', from);
  await mouse('mouseMoved', { x: to.x, y: to.y + 4 });
  await mouse('mouseMoved', to);
  await mouse('mouseReleased', to);
  await ui.until(
    `${rankButton(1)}?.ariaLabel.includes('Salt Cartographer')`,
    'dragged to the top',
  );
  assert.equal((await queue())[0], 'The Salt Cartographer');
  ui.pass('The list shows the queue, and dragging a row reorders it');

  await ui.click(byLabel('Grid View'));
  await ui.until(`!${byLabel('Reorder Night Trains North')}`, 'grid');
  await ui.proof('grid');
  await moveTo(ui, 5, 2);
  await ui.until(
    `${rankButton(2)}?.ariaLabel.includes('Copper & Rain')`,
    'moved to 2',
  );
  assert.equal((await queue())[1], 'Copper & Rain');
  ui.pass('A rank in the grid opens Move to position, which saves');

  await ui.click(byLabel('Grid view settings'));
  await ui.click(
    `[...document.querySelectorAll('label')].find((l) => l.textContent.trim() === 'Show rationale')`,
  );
  await ui.until(`!${byLabel('Add rationale')}`, 'rationales hidden');
  await ui.proof('grid-without-rationale');
  await ui.click(
    `[...document.querySelectorAll('label')].find((l) => l.textContent.trim() === 'Show rationale')`,
  );
  await ui.press('Escape');
  ui.pass('View settings can hide the rationale');

  await ui.click(byLabel('Pile View'));
  await ui.until(byLabel('3. Night Trains North'), 'pile');
  await ui.click(byLabel('3. Night Trains North'));
  await ui.until(
    `${q('section[aria-label="Selected book"]')}?.textContent.includes('Short one')`,
    'selected rationale',
  );
  await ui.click(byLabel('Edit your TBR rationale'));
  await ui.fill(q('textarea'), 'Read this one on the train.');
  await ui.click(byText('button', 'Save'));
  await ui.until(byLabel('Edit your TBR rationale'), 'saved');
  await ui.proof('pile');
  assert.equal(
    (await request('GET', `/api/books/${ids[1]}/rationale`)).rationale,
    'Read this one on the train.',
  );
  ui.pass('A spine in the pile shows the book, and its rationale saves');

  await ui.navigate('/books');
  await ui.until(byLabel('Details View'), 'books');
  assert.equal(
    await ui.evaluate(`${byLabel('Grid View')}.getAttribute('aria-pressed')`),
    'true',
  );
  assert.equal(await ui.evaluate(`!!${byLabel('Pile View')}`), false);
  await ui.click(byLabel('Details View'));
  await ui.until(
    `document.body.textContent.includes('Small Hours is an invented book')`,
    'book details rows',
  );
  await ui.proof('books-details');
  await ui.click(byLabel('Select'));
  await ui.click(byLabel('Select A Field Guide to Quiet'));
  await ui.until(byLabel('Deselect A Field Guide to Quiet'), 'selected');
  await ui.proof('books-details-selected');
  ui.pass('Books keeps its own view, and offers Details with selection');

  await ui.navigate('/to-be-read');
  await ui.until(byLabel('3. Night Trains North'), 'pile after reload');
  ui.pass('To be read remembers the pile after a reload');

  // A book that leaves the queue from the grid's menu leaves the page.
  await ui.click(byLabel('Grid View'));
  await ui.until(q('main img, main [title], main .cover'), 'covers');
  await ui.click(q('main li .cover'), 'right');
  await ui.until(byText('[role=menuitemradio]', 'Reading'), 'actions menu');
  await ui.click(byText('[role=menuitemradio]', 'Reading'));
  await ui.until(
    `${rankButton(1)}?.ariaLabel.includes('Copper & Rain')`,
    'renumbered',
  );
  assert.equal((await queue()).length, queueSize - 1);
  ui.pass('A book marked Reading leaves the queue and the ranks close up');
});

await journey(
  'tbr-views-phone',
  { width: 390, height: 844, mobile: true },
  async (ui) => {
    const { byLabel } = ui;
    await ui.call('Network.setCookies', { cookies });
    await ui.navigate('/to-be-read');
    for (const view of ['Details', 'Grid', 'List', 'Pile']) {
      await ui.until(byLabel(`${view} View`), view);
      await ui.click(byLabel(`${view} View`));
      await ui.until(rankButton(1), `${view} ranks`);
      assert.equal(await ui.evaluate(noOverflow), true, `${view} overflows`);
      await ui.proof(view.toLowerCase());
    }
    await ui.navigate('/books');
    await ui.click(byLabel('Details View'));
    await ui.until(
      `document.body.textContent.includes('is an invented book')`,
      'details',
    );
    assert.equal(await ui.evaluate(noOverflow), true);
    await ui.proof('books-details');
    ui.pass('Every view fits a phone');
  },
);
