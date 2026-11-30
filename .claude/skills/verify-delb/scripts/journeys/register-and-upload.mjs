// Journey: a first visitor registers through the UI, becomes the system owner,
// uploads the synthetic EPUB through Add book > Upload files, and finds it in
// Books and on its details page. Side effects are checked through the API
// with the browser's session and on disk in the run's managed library.
//
//   scripts/drive.sh <run-name> register-and-upload.mjs
//
// Needs a fresh run: registration must be the installation's first account.
import assert from 'node:assert/strict';
import { createHash, randomBytes } from 'node:crypto';
import { readFile, readdir } from 'node:fs/promises';
import path from 'node:path';
import { journey, worktree } from '../cdp.mjs';

const sha = (bytes) => createHash('sha256').update(bytes).digest('hex');
const epubPath = path.join(worktree, 'review/demo/ordinary.epub');
const title = 'Synthetic ordinary book';

async function filesUnder(dir) {
  const out = [];
  for (const entry of await readdir(dir, {
    withFileTypes: true,
    recursive: true,
  }))
    if (entry.isFile()) out.push(path.join(entry.parentPath, entry.name));
  return out;
}

await journey('register-and-upload', {}, async (ui) => {
  const { q, byText, byLabel } = ui;

  // Precondition: no accounts yet, so the app sends visitors to Register.
  await ui.navigate('/');
  await ui.until(
    `location.pathname === '/register'`,
    'redirect to /register on a fresh install',
  );
  ui.pass('fresh installation redirects a guest to /register');

  const password = randomBytes(12).toString('hex');
  const email = `verify-owner-${randomBytes(3).toString('hex')}@example.invalid`;
  await ui.fill(q('input[placeholder="name"]'), 'Verify Owner');
  await ui.fill(q('input[placeholder="email"]'), email);
  await ui.fill(q('input[placeholder="password"]'), password);
  await ui.fill(q('input[placeholder="retype password"]'), password);
  await ui.proof('01-register-filled');
  await ui.click(byText('button', 'Register'));
  await ui.until(`location.pathname === '/'`, 'dashboard after Register');
  await ui.until(byLabel('Add book'), 'Add book control for the owner');
  await ui.proof('02-dashboard-after-register');
  const session = await ui.api('/api/auth/get-session');
  assert.equal(session.status, 200, session.text);
  assert.equal(session.json?.user?.email, email);
  assert.equal(session.json?.user?.role, 'owner', session.text);
  ui.pass('Register signs in and the first account is the system owner', {
    role: session.json.user.role,
  });

  await ui.click(byLabel('Add book'));
  await ui.until(byText('span', 'Upload files'), 'Add book dialog');
  await ui.click(byText('span', 'Upload files'));
  await ui.setFiles(q('input[type="file"]'), [epubPath]);
  await ui.until(
    byText('div', 'ordinary.epub'),
    'ordinary.epub listed under Pending uploads',
  );
  await ui.proof('03-pending-upload');
  await ui.click(byText('button', 'Upload'));
  await ui.until(
    `!${byText('span', 'Upload files')}`,
    'dialog closes after a successful upload',
    20000,
  );
  ui.pass('Add book > Upload files accepts the EPUB and closes the dialog');

  // Side effects: the stored book, its file bytes, and the managed library on disk.
  const list = await ui.api('/api/books');
  assert.equal(list.status, 200, list.text);
  const books = list.json?.data?.books ?? list.json?.data ?? [];
  const book = (Array.isArray(books) ? books : []).find(
    (b) => b.title === title,
  );
  assert.ok(
    book,
    `GET /api/books lists "${title}": ${list.text.slice(0, 400)}`,
  );
  const original = await readFile(epubPath);
  // Download from inside the page so the request uses the user's own session.
  const download = await ui.evaluate(
    `fetch('/api/books/${book.id}/download').then(async r=>({status:r.status,type:r.headers.get('content-type'),bytes:[...new Uint8Array(await r.arrayBuffer())]}))`,
  );
  assert.equal(download.status, 200);
  assert.equal(download.type, 'application/epub+zip');
  assert.equal(
    sha(Buffer.from(download.bytes)),
    sha(original),
    'downloaded bytes match the uploaded file',
  );
  const stored = (await filesUnder(path.join(worktree, 'library'))).filter(
    (f) => f.endsWith('.epub'),
  );
  assert.ok(
    stored.length === 1,
    `one EPUB in the managed library, found ${stored.length}`,
  );
  assert.equal(
    sha(await readFile(stored[0])),
    sha(original),
    'stored file matches the upload',
  );
  ui.pass(
    'book row, download bytes, and managed library file match the upload',
    {
      bookId: book.id,
      stored: path.relative(worktree, stored[0]),
    },
  );

  // Second user-facing view: Books, then the details page.
  await ui.navigate('/books');
  const card = `[...document.querySelectorAll('a[href^="/books/"]')].find(a=>a.offsetParent!==null&&a.textContent.includes(${JSON.stringify(title)}))`;
  await ui.until(card, `"${title}" in Books`);
  await ui.proof('04-books');
  await ui.click(card);
  await ui.until(
    `location.pathname === '/books/${book.id}'`,
    'details page route',
  );
  await ui.until(
    `document.body.innerText.includes(${JSON.stringify(title)}) && document.body.innerText.includes('Synthetic Author')`,
    'details show title and author',
  );
  await ui.proof('05-details');
  ui.pass(
    'the book appears in Books and its details page shows title and author',
  );
  assert.ok(
    !ui.consoleLines.some((l) => l.startsWith('EXCEPTION')),
    `no uncaught page exceptions:\n${ui.consoleLines.join('\n')}`,
  );
  ui.pass('no uncaught page exceptions during the journey');
});
