// Journey: punctuation on bookshelf spines. Curly quotes in upright titles and
// authors take no more room than in horizontal text, Japanese stays upright,
// and stacked books and the book editor's spine placeholder read normally.
//
//   scripts/drive.sh <run-name> spine-punctuation.mjs
//
// Registers its own owner through the API, so it needs a fresh run.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { base, journey } from '../cdp.mjs';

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

const JAPANESE = '架空の“港”物語';
// Invented books.
const BOOKS = [
  ['The Clockmaker’s Apprentice', 'M. Orrin'],
  ['The Botanist’s Daughter', 'Nora O’Vale'],
  ['The Orchard Keeper’s Almanac', 'I. Vale'],
  ["The Miller's Straight Quote", 'T. Askeld'],
  ['‘Low’ “Tide” Letters', 'L. Merrow'],
  ['Salt – Ash — Ember…', 'S. Quill'],
  ['9½ Harbors × 2 ©', 'J. Tallis'],
  [JAPANESE, '架空 花子'],
];

// Each spine text with its length and the length of the same text laid out
// horizontally in the same font.
const TEXTS = `[...document.querySelectorAll('.shelf-spine')].flatMap(spine =>
  [...spine.querySelectorAll('.spine-title, .spine-author')].map(el => {
    const horizontal = spine.classList.contains('horizontal');
    const length = (node, across) => { const r = document.createRange(); r.selectNodeContents(node); const b = r.getBoundingClientRect(); return across ? b.width : b.height; };
    const flat = el.cloneNode(true); flat.style.cssText += ';position:absolute;writing-mode:horizontal-tb;overflow:visible;white-space:nowrap';
    el.parentElement.append(flat); const expected = length(flat, true); flat.remove();
    return { text: el.textContent, horizontal, orientation: getComputedStyle(el).textOrientation, length: length(el, horizontal), expected };
  }))`;

await journey('spine-punctuation', { width: 1280, height: 860 }, async (ui) => {
  await ui.call('Network.setCookies', {
    cookies: pairs.map((pair) => {
      const i = pair.indexOf('=');
      return { name: pair.slice(0, i), value: pair.slice(i + 1), url: base };
    }),
  });
  await ui.navigate('/');
  const ids = [];
  for (const [title, author] of BOOKS) {
    const { status, json, text } = await ui.api('/api/books', {
      method: 'POST',
      body: { title, authors: [author], pages: 420 },
    });
    assert.ok(status < 300, text);
    ids.push(json.data.book?.id ?? json.data.id);
  }

  const check = async (stacked) => {
    const texts = await ui.evaluate(TEXTS);
    for (const [title] of BOOKS)
      assert.ok(
        texts.some((t) => t.text === title),
        title,
      );
    assert.equal(
      new Set(texts.filter((t) => t.horizontal).map((t) => t.text)).size > 0,
      stacked,
    );
    for (const t of texts)
      if (/\p{sc=Han}/u.test(t.text))
        assert.equal(t.orientation, 'mixed', JSON.stringify(t));
      else
        assert.ok(
          Math.abs(t.length - t.expected) < 1.5,
          `no gap: ${JSON.stringify(t)}`,
        );
    return texts;
  };

  const drawn = `document.querySelectorAll('.spine-title').length >= ${BOOKS.length}`;
  await ui.navigate('/books');
  await ui.click(ui.byLabel('Bookshelf View'));
  await ui.until(drawn, 'the bookshelf draws titles');
  await ui.proof('01-upright');
  ui.pass('upright spines have no gaps', await check(false));

  // Lay the first books flat in a stack on an empty shelf.
  const layout = await ui.api('/api/library/bookshelf');
  const { revision, token, arrangement } = layout.json.data ?? layout.json;
  const [first, , empty] = arrangement.bookcases[0].shelves;
  const books = first.items.splice(0, 3).flatMap((item) => item.books);
  empty.items = [{ x: 2, horizontal: true, books }];
  const saved = await ui.api('/api/library/bookshelf', {
    method: 'PUT',
    body: { revision, token, arrangement },
  });
  assert.equal(saved.status, 200, saved.text);
  await ui.navigate('/books');
  await ui.until(
    `${drawn} && document.querySelector('.shelf-spine.horizontal')`,
    'the stack is drawn',
  );
  await ui.proof('02-stacked');
  ui.pass('stacked spines have no gaps', await check(true));

  // The editor shows the title in place of spine artwork that is removed.
  const uploaded = await ui.evaluate(`(async () => {
    const canvas = document.createElement('canvas');
    canvas.width = 60; canvas.height = 240;
    canvas.getContext('2d').fillRect(0, 0, 60, 240);
    const form = new FormData();
    form.append('file', await new Promise(r => canvas.toBlob(r)), 'spine.png');
    form.append('revision', '');
    form.append('edits', '{"left":0,"right":0,"top":0,"bottom":0,"stretch":false}');
    return (await fetch('/api/books/${ids[0]}/spine', { method: 'POST', body: form })).status;
  })()`);
  assert.equal(uploaded, 200);
  await ui.navigate(`/books/${ids[0]}?edit=1`);
  await ui.until(
    `document.querySelector('.edit-spine-preview img')?.naturalWidth > 0`,
    'the editor shows the artwork',
  );
  await ui.click(ui.byText('button', 'Edit spine'));
  await ui.click(ui.byText('button', 'Remove'));
  await ui.click(ui.byText('button', 'Done'));
  const placeholder = `[...document.querySelectorAll('div')].find(el => !el.children.length && getComputedStyle(el).writingMode === 'vertical-rl' && el.textContent.trim() === ${JSON.stringify(BOOKS[0][0])})`;
  await ui.until(placeholder, 'the editor draws the spine placeholder');
  assert.equal(
    await ui.evaluate(`getComputedStyle(${placeholder}).textOrientation`),
    'sideways',
  );
  await ui.proof('03-editor');
  ui.pass('the editor placeholder turns the whole title');

  const book = await ui.api(`/api/books/${ids[0]}`);
  assert.ok(book.text.includes(BOOKS[0][0]), 'the stored title is unchanged');
  ui.pass('the stored title keeps its curly apostrophe');
});
