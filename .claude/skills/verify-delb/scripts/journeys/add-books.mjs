// Journey: the Add books window. Uploads with Undo and a duplicate review,
// manual entry, More fields, and scans of books that the library already has.
// Scans look in the library first, so these never ask a metadata provider. Do
// not scan an unknown ISBN here: the server would send it to Google Books.
//
//   scripts/drive.sh <run-name> add-books.mjs
//
// Needs a fresh run.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { base, journey, worktree } from '../cdp.mjs';

const EPUB = 'Synthetic ordinary book';
const res = await fetch(`${base}/api/auth/sign-up/email`, {
  method: 'POST',
  headers: { Origin: base, 'Content-Type': 'application/json' },
  body: JSON.stringify({
    name: 'Verify Owner',
    email: `add-${randomBytes(3).toString('hex')}@example.invalid`,
    password: randomBytes(12).toString('hex'),
  }),
});
assert.equal(res.status, 200, await res.clone().text());
const cookies = res.headers.getSetCookie().map((line) => {
  const pair = line.split(';')[0];
  const i = pair.indexOf('=');
  return { name: pair.slice(0, i), value: pair.slice(i + 1), url: base };
});
const epub = path.join(worktree, 'review/demo/ordinary.epub');
await readFile(epub);

async function run(ui) {
  const { q, byText } = ui;
  // Hidden tabs stay in the page and can list the same book.
  const byLabel = (label) =>
    `[...document.querySelectorAll('[aria-label]')].find(e=>e.ariaLabel===${JSON.stringify(label)}&&e.checkVisibility())`;
  await ui.call('Network.setCookies', { cookies });
  const shows = (text) =>
    `document.querySelector('[role=dialog]')?.innerText.includes(${JSON.stringify(text)})`;
  const field = (label) =>
    `[...document.querySelectorAll('[role=dialog] label')].find(l=>l.textContent.trim().startsWith(${JSON.stringify(label)}))?.querySelector('input')`;
  const books = async () => {
    const { json, text } = await ui.api('/api/books');
    const list = json?.data?.books ?? json?.data;
    assert.ok(Array.isArray(list), text);
    return list;
  };
  const titles = async () => (await books()).map((book) => book.title).sort();
  const open = async () => {
    await ui.until(byLabel('Add book'), 'Add book');
    await ui.click(byLabel('Add book'));
    await ui.until(byText('h2', 'Add books'), 'the window');
    await delay(300);
  };
  // Types like a handheld scanner: digits, then Enter, wherever focus is.
  const scan = async (isbn) => {
    for (const text of `${isbn}\r`)
      await ui.call('Input.dispatchKeyEvent', {
        type: 'keyDown',
        key: text === '\r' ? 'Enter' : text,
        text,
      });
  };

  // The second size starts from an empty library too.
  for (const book of await books())
    await ui.api(`/api/books/${book.id}`, { method: 'DELETE' });
  await ui.navigate('/books');
  await open();
  await ui.proof('01-upload-empty');
  await ui.setFiles(q('input[type="file"]'), [epub]);
  await ui.until(byLabel(`Undo ${EPUB}`), 'the upload', 20000);
  await ui.proof('02-uploaded');
  assert.deepEqual(await titles(), [EPUB]);
  await ui.click(byLabel(`Undo ${EPUB}`));
  await ui.until(shows('Files you choose upload right away'), 'an empty list');
  assert.deepEqual(await titles(), []);
  ui.pass('a file uploads when it is chosen, and Undo deletes the book');

  await ui.setFiles(q('input[type="file"]'), [epub]);
  await ui.until(byLabel(`Undo ${EPUB}`), 'the upload again', 20000);
  await ui.setFiles(q('input[type="file"]'), [epub]);
  await ui.until(byText('button', 'Review'), 'the duplicate', 20000);
  await ui.click(byText('button', 'Review'));
  await ui.until(byText('button', 'Different book'), 'the review');
  await ui.proof('03-duplicate-review');
  await ui.click(byText('button', 'Same book, replace file'));
  await ui.until(shows('1 to review') + ' === false', 'the review ends');
  await delay(500);
  assert.deepEqual(await titles(), [EPUB]);
  ui.pass('a second copy asks first, and replacing keeps one book');

  const isbn = '9780000000019';
  await ui.click(byText('button', 'Manual'));
  await ui.fill(field('Title'), 'The Paper Orchard');
  await ui.fill(field('Author'), 'Mira Vale');
  await ui.fill(field('ISBN'), isbn);
  await ui.proof('04-manual');
  await ui.click(byText('button', 'Add book'));
  await ui.until(byLabel('Undo The Paper Orchard'), 'the manual book');
  assert.equal(await ui.evaluate(`${field('Title')}.value`), '');
  assert.deepEqual(await titles(), [EPUB, 'The Paper Orchard']);
  ui.pass('manual entry adds a book and clears the form');

  // The mark, Undo of the mark, and a scan while the button has focus.
  const copy = async () => {
    const book = (await books()).find((b) => b.title === 'The Paper Orchard');
    const detail = await ui.api(`/api/books/${book.id}`);
    return /"hasPhysicalCopy":true/.test(detail.text);
  };
  await ui.click(byText('button', 'Scan'));
  await ui.until(shows('Books you scan appear here'), 'the Scan tab');
  await ui.click(`document.querySelector('[role=dialog] h2')`);
  await scan(isbn);
  await ui.until(byLabel('Undo The Paper Orchard'), 'the marked book');
  assert.equal(await copy(), true);
  await ui.proof('05-scan-marked');
  await ui.evaluate(`${byLabel('Undo The Paper Orchard')}.focus()`);
  await scan(isbn);
  await ui.until(shows('Already marked as physical'), 'the second scan');
  await ui.click(byLabel('Undo The Paper Orchard'));
  await ui.until(`!${byLabel('Undo The Paper Orchard')}`, 'the mark undone');
  assert.equal(await copy(), false);
  assert.deepEqual(await titles(), [EPUB, 'The Paper Orchard']);
  ui.pass('a scan marks a known book from any focus, and Undo unmarks it');

  // An unfinished scan stays, also after a reload.
  await scan('123');
  await ui.until(byLabel('Remove ISBN 123'), 'the invalid ISBN');
  await ui.proof('06-scan-invalid');
  await ui.evaluate(`window.beforeReload = true`);
  await ui.navigate('/books');
  await ui.until(`!window.beforeReload`, 'the new page');
  await ui.until(
    `document.body.innerText.includes('The Paper Orchard')`,
    'the books after a reload',
  );
  // The window was open, so it opens again.
  await ui.until(byText('h2', 'Add books'), 'the window');
  const scanTab = `[...document.querySelectorAll('[role=dialog] button')].find(b=>/^\\s*Scan\\s*1 to review/.test(b.textContent))`;
  await ui.until(scanTab, 'the badge');
  await ui.click(scanTab);
  await ui.click(byLabel('Remove ISBN 123'));
  await ui.until(shows('Books you scan appear here'), 'an empty list');
  ui.pass('unfinished scans survive a reload');

  await ui.click(byText('button', 'Manual'));
  await ui.fill(field('Title'), 'Lanterns at Low Tide');
  await ui.fill(field('Author'), 'Oren Pike');
  await ui.click(byText('button', 'More fields'));
  await ui.until(
    `location.pathname==='/books/new'&&[...document.querySelectorAll('input')].some(i=>i.value==='Lanterns at Low Tide')`,
    'the full editor with the title',
  );
  await ui.proof('07-more-fields');
  ui.pass('More fields opens the full editor with what was typed');
}

await journey('add-books', { width: 1280, height: 860 }, run);
await journey(
  'add-books-phone',
  { width: 390, height: 844, mobile: true, app: true },
  run,
);
