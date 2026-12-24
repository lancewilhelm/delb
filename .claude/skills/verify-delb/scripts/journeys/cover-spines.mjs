// Journey: bookshelf spines drawn from book covers, on the library bookshelf,
// a personal Shelf, and the dashboard, for dark, pale, and busy covers. A book
// without a cover keeps its colored spine.
//
//   scripts/drive.sh <run-name> cover-spines.mjs
//
// Registers its own owner through the API, so it needs a fresh run.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { setTimeout as delay } from 'node:timers/promises';
import { base, journey } from '../cdp.mjs';

const email = `verify-reader-${randomBytes(3).toString('hex')}@example.invalid`;
const signUp = await fetch(`${base}/api/auth/sign-up/email`, {
  method: 'POST',
  headers: { Origin: base, 'Content-Type': 'application/json' },
  body: JSON.stringify({
    name: 'Verify Reader',
    email,
    password: randomBytes(12).toString('hex'),
  }),
});
assert.equal(signUp.status, 200, await signUp.clone().text());
const pairs = signUp.headers.getSetCookie().map((c) => c.split(';')[0]);
const headers = { Origin: base, Cookie: pairs.join('; ') };

async function send(method, path, body) {
  const form = body instanceof FormData;
  const res = await fetch(base + path, {
    method,
    headers: form
      ? headers
      : { ...headers, 'Content-Type': 'application/json' },
    body: form ? body : JSON.stringify(body),
  });
  const text = await res.text();
  assert.ok(res.ok, `${method} ${path}: ${res.status} ${text}`);
  return JSON.parse(text).data;
}

// Invented books: title, author, background, ink, pages, drawing.
const BOOKS = [
  ['The Salt Lantern', 'M. Orrin', '#143a52', '#e2a33d', 620, 'waves'],
  ['Quiet Harbor', 'I. Vale', '#f3ede0', '#b4472f', 210, 'plain'],
  ['Nine Winters', 'T. Askeld', '#22303f', '#dfe8ee', 780, 'hills'],
  ['A Field of Copper', 'R. Danvers', '#c4622d', '#3b1f14', 480, 'noise'],
  ['Glasshouse', 'L. Merrow', '#1f5a43', '#cfe39a', 420, 'leaves'],
  ['The Cartographer', 'S. Quill', '#e7d3a1', '#33506b', 640, 'lines'],
  ['Moth & Ember', 'J. Tallis', '#17131c', '#d8542a', 300, 'sun'],
  ['Small Hours', 'E. Pryce', '#4b3b78', '#f0b7c5', 180, 'noise'],
  ['Orchard Law', 'D. Finch', '#9fb8a0', '#7a2f2f', 560, 'leaves'],
  ['White Paper', 'P. Lunn', '#ffffff', '#111111', 330, 'noise'],
  // A mid-toned cover, and titles too long for one line at full size.
  ['Mosswood', 'E. Hallam', '#8fa37f', '#c9d6b4', 450, 'leaves'],
  [
    'The Return of the Heron',
    'Joanna R. Tallis',
    '#b5a184',
    '#4a3724',
    300,
    'lines',
  ],
  [
    'The Debts of Our Mothers',
    'James S. A. Merrow',
    '#a9b0b8',
    '#eef1f4',
    190,
    'noise',
  ],
  [
    'A Complete and Unhurried History of Small Harbors',
    'I. Vale',
    '#7fa9b8',
    '#1d3a47',
    640,
    'waves',
  ],
  ['No Cover Yet', 'A. Blank', null, null, 350, null],
];

const DRAW = `(async ([title, author, paper, ink, , kind]) => {
  const c = document.createElement('canvas'); c.width = 400; c.height = 600;
  const x = c.getContext('2d');
  x.fillStyle = paper; x.fillRect(0, 0, 400, 600); x.fillStyle = x.strokeStyle = ink;
  if (kind === 'waves') { x.beginPath(); x.arc(270, 150, 60, 0, 7); x.fill();
    for (let n = 0; n < 5; n++) { x.globalAlpha = .15 + n * .1; x.beginPath(); x.moveTo(0, 600);
      for (let i = 0; i <= 400; i += 5) x.lineTo(i, 200 + n * 45 + Math.sin(i / 30 + n) * 18); x.lineTo(400, 600); x.fill(); } }
  if (kind === 'hills') for (let n = 0; n < 3; n++) { x.globalAlpha = .3 + n * .2; x.beginPath(); x.moveTo(0, 600);
      for (let i = 0; i <= 400; i += 80) x.lineTo(i, 120 + n * 90 + (i / 80 % 2) * 90); x.lineTo(400, 600); x.fill(); }
  if (kind === 'leaves') for (let n = 0; n < 26; n++) { x.globalAlpha = .4 + n % 4 * .15; x.beginPath(); x.ellipse(n * 97 % 400, n * 71 % 420, 60, 18, n, 0, 7); x.fill(); }
  if (kind === 'lines') for (let n = 0; n < 10; n++) { x.lineWidth = 3 + n % 3 * 5; x.beginPath(); x.moveTo(0, 30 + n * 42); x.bezierCurveTo(100, n * 50, 200, 100 + n * 30, 400, 20 + n * 42); x.stroke(); }
  if (kind === 'sun') { x.beginPath(); x.arc(90, 210, 140, 0, 7); x.fill(); }
  if (kind === 'noise') for (let n = 0; n < 900; n++) { x.globalAlpha = .7; x.fillRect(n * 137 % 400, n * 211 % 460, 6 + n % 22, 5 + n % 13); }
  x.globalAlpha = 1; x.font = 'bold 40px Georgia'; x.textAlign = 'center';
  x.fillText(title, 200, 510, 370); x.font = '24px sans-serif'; x.fillText(author, 200, 560);
  return c.toDataURL('image/png').split(',')[1];
})`;

// Every spine with its title, text color, and whether its cover is drawn.
const SPINES = `[...document.querySelectorAll('.shelf-spine')].map(el => ({
  title: el.querySelector('.spine-title')?.textContent,
  color: getComputedStyle(el).color,
  jacketed: el.classList.contains('jacketed'),
  shown: (() => { const i = el.querySelector('.spine-jacket'); return !!i && i.naturalWidth > 0 && getComputedStyle(i).visibility === 'visible'; })(),
}))`;
const WITH_COVER = BOOKS.length - 1;

await journey('cover-spines', { width: 1280, height: 860 }, async (ui) => {
  await ui.call('Network.setCookies', {
    cookies: pairs.map((pair) => {
      const i = pair.indexOf('=');
      return { name: pair.slice(0, i), value: pair.slice(i + 1), url: base };
    }),
  });
  await ui.navigate('/');

  const ids = [];
  for (const book of BOOKS) {
    const [title, author, paper, , pages] = book;
    const created = await send('POST', '/api/books', {
      title,
      authors: [author],
      pages,
    });
    const id = created.book?.id ?? created.id;
    ids.push(id);
    if (!paper) continue;
    const png = await ui.evaluate(`${DRAW}(${JSON.stringify(book)})`);
    const form = new FormData();
    form.append(
      'file',
      new Blob([Buffer.from(png, 'base64')], { type: 'image/png' }),
      'cover.png',
    );
    await send('POST', `/api/books/${id}/cover`, form);
  }

  const allDrawn = `(${SPINES}).filter(s => s.jacketed && s.shown).length >= ${WITH_COVER}`;
  await ui.navigate('/books');
  await ui.click(ui.byLabel('Bookshelf View'));
  await ui.until(allDrawn, 'every cover is on its spine', 20000);
  const spines = await ui.evaluate(SPINES);
  const ink = (title) => spines.find((s) => s.title === title)?.color;
  assert.equal(ink('The Salt Lantern'), 'rgb(255, 255, 255)');
  assert.equal(ink('Moth & Ember'), 'rgb(255, 255, 255)');
  assert.equal(ink('Mosswood'), 'rgb(255, 255, 255)', 'a mid-tone goes dark');
  assert.equal(ink('Quiet Harbor'), 'rgb(31, 28, 24)');
  assert.equal(ink('The Cartographer'), 'rgb(31, 28, 24)');
  assert.equal(
    spines.find((s) => s.title === 'No Cover Yet')?.jacketed,
    false,
    'a book without a cover keeps its colored spine',
  );
  const titles =
    await ui.evaluate(`[...document.querySelectorAll('.spine-title')].map(el => ({
    title: el.textContent,
    author: el.parentElement.querySelector('.spine-author')?.textContent ?? null,
    size: parseFloat(getComputedStyle(el).fontSize),
    lines: (() => { const r = document.createRange(); r.selectNodeContents(el); return new Set([...r.getClientRects()].map(q => Math.round(q.left))).size; })(),
    cut: el.scrollHeight > el.clientHeight + 1,
  }))`);
  for (const t of titles) {
    const long = t.title.startsWith('A Complete');
    assert.equal(t.lines, long ? 2 : 1, JSON.stringify(t));
    assert.ok(!t.cut, `the whole title shows: ${JSON.stringify(t)}`);
  }
  ui.pass('long titles shrink to one line', { titles });
  await delay(300);
  await ui.proof('01-library-bookshelf');
  ui.pass('covers wrap the library bookshelf, with readable text colors');

  // Lay the first books flat in a stack on the empty shelf.
  const layout = await ui.api('/api/library/bookshelf');
  const { revision, token, arrangement } = layout.json;
  const [first, , empty] = arrangement.bookcases[0].shelves;
  const books = first.items.splice(0, 3).flatMap((item) => item.books);
  empty.items = [{ x: 2, horizontal: true, books }];
  await send('PUT', '/api/library/bookshelf', { revision, token, arrangement });
  await ui.navigate('/books');
  await ui.until(allDrawn, 'covers are drawn again', 20000);
  await ui.until(
    `document.querySelectorAll('.shelf-spine.horizontal.jacketed').length === 3`,
    'sideways books wear their covers',
  );
  await delay(300);
  await ui.proof('02-sideways');
  ui.pass('sideways books turn the cover with the spine');

  const sizes = [];
  for (const id of ids.slice(0, WITH_COVER)) {
    const res = await fetch(`${base}/api/books/${id}/cover?variant=spine`, {
      headers,
    });
    assert.equal(res.headers.get('content-type'), 'image/jpeg');
    sizes.push((await res.arrayBuffer()).byteLength);
  }
  assert.ok(Math.max(...sizes) < 24 * 1024, `spine bytes: ${sizes}`);
  ui.pass('spine images are small', { sizes });
  const hidden = await fetch(`${base}/api/books/${ids[0]}/cover?variant=spine`);
  assert.equal(hidden.status, 401, 'a signed-out request gets nothing');
  ui.pass('spine images need a session');

  // A personal Shelf, with a stack of sideways books.
  const shelf = await send('POST', '/api/shelves', { name: 'Shelf of covers' });
  await send('POST', `/api/shelves/${shelf.id}/books`, {
    action: 'add',
    bookIds: ids,
  });
  await ui.navigate(`/shelves/${shelf.id}`);
  await ui.click(ui.byLabel('Bookshelf View'));
  await ui.until(allDrawn, 'the Shelf draws covers', 20000);
  await ui.proof('03-personal-shelf');
  ui.pass('a personal Shelf draws the same spines');

  // The dashboard's Shelf art, for the library and for a personal Shelf's card.
  await ui.navigate('/');
  await ui.evaluate(`(() => {
    const store = document.querySelector('#app').__vue_app__.config.globalProperties.$pinia._s.get('userSettings');
    store.updateSettingAtPath('dashboard.libraryArt', 'shelf');
    store.updateSettingAtPath('dashboard.cardArt.default', 'shelf');
  })()`);
  await ui.until(
    `document.querySelectorAll('.dash-shelf .shelf-spine.jacketed').length >= ${WITH_COVER}`,
    'the dashboard draws covers',
    20000,
  );
  await delay(800);
  await ui.proof('04-dashboard');
  ui.pass('the dashboard draws the same spines', {
    rows: await ui.evaluate(
      `[...document.querySelectorAll('.dash-shelf')].map(s => s.querySelectorAll('.jacketed').length)`,
    ),
  });

  const exceptions = ui.consoleLines.filter((l) => l.startsWith('EXCEPTION'));
  assert.deepEqual(exceptions, [], ui.consoleLines.join('\n'));
});
