import assert from 'node:assert/strict';
import test from 'node:test';
import {
  pageLocation,
  readerEndpoints,
  savedPage,
  selectReaderFile,
} from './readerFile';

test('reader selection keeps EPUB preferred and supports PDF-only and explicit PDF', () => {
  const pdf = { id: 'pdf', format: ' PDF ' };
  const epub = { id: 'epub', format: 'EPUB' };
  const mobi = { id: 'mobi', format: 'mobi' };
  assert.equal(selectReaderFile([pdf, epub]), epub);
  assert.equal(selectReaderFile([pdf, mobi]), pdf);
  assert.equal(selectReaderFile([epub, pdf], 'pdf'), pdf);
  assert.equal(selectReaderFile([epub], 'pdf'), null);
  assert.equal(selectReaderFile([mobi]), null);
  const comic = { id: 'comic', format: 'CBZ' };
  assert.equal(selectReaderFile([comic, pdf]), pdf);
  assert.equal(selectReaderFile([mobi, comic]), comic);
  assert.equal(selectReaderFile([pdf, comic], 'cbz'), comic);
  assert.equal(selectReaderFile([]), null);
});

test('PDF positions restore only the same file, reject malformed input, and clamp stale pages', () => {
  const file = 'file:with/slashes';
  assert.equal(savedPage('pdf', pageLocation('pdf', file, 3), file, 10), 3);
  assert.equal(savedPage('pdf', pageLocation('pdf', file, 30), file, 10), 10);
  assert.equal(
    savedPage('pdf', pageLocation('pdf', file, 3), 'replacement', 10),
    1,
  );
  assert.equal(savedPage('cbz', pageLocation('cbz', file, 3), file, 10), 3);
  assert.equal(savedPage('cbz', pageLocation('pdf', file, 3), file, 10), 1);
  for (const location of [
    null,
    '',
    'epubcfi(/6/2)',
    'pdf:file:0',
    'pdf:file:-1',
    'pdf:file:1.5',
    'pdf:file:Infinity',
    'pdf:file:9007199254740992',
  ]) {
    assert.equal(savedPage('pdf', location, 'file', 10), 1);
  }
});

test('a temporary link reads through the shared API and never touches reading data', () => {
  const shared = readerEndpoints({ kind: 'shared', token: 'a/b?c' });
  assert.equal(shared.book, '/api/shared/a%2Fb%3Fc');
  assert.equal(shared.download, '/api/shared/a%2Fb%3Fc/download');
  assert.equal(shared.back, '/s/a%2Fb%3Fc');
  assert.equal(shared.tracking, null);

  const book = readerEndpoints({ kind: 'book', bookId: 'book 1' });
  assert.equal(book.book, '/api/books/book%201');
  assert.equal(book.download, '/api/books/book%201/download');
  assert.equal(book.back, '/books/book%201');
  assert.deepEqual(book.tracking, {
    position: '/api/books/book%201/reading-position',
    progressLogs: '/api/books/book%201/progress-logs',
  });
});
