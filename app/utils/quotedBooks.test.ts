import assert from 'node:assert/strict';
import test from 'node:test';
import {
  filterQuotedBooks,
  quotedBooksAsMarkdown,
  quotedBooksSummary,
  type QuotedBook,
} from './quotedBooks';

const quote = (
  text: string,
  color: QuotedBook['quotes'][number]['color'],
  note = '',
) => ({
  id: text,
  text,
  location: '',
  anchor: '',
  color,
  note,
  progress: null,
  createdAt: '2026-01-02T00:00:00Z',
});
const book = (
  title: string,
  author: string,
  quotes: QuotedBook['quotes'],
): QuotedBook => ({
  id: title,
  title,
  authors: [author],
  coverImagePath: null,
  updatedAt: '2026-01-02T00:00:00Z',
  quotes,
});
const books = [
  book('Harbor Lights', 'Ines Calloway', [
    quote('The tide waits', 'yellow'),
    quote('A café by the pier', 'blue', 'Ask Sam'),
  ]),
  book('Orbit', 'Teodor Vance', [quote('No tide here', '')]),
];
const texts = (found: QuotedBook[]) =>
  found.map((b) => b.quotes.map((q) => q.text));

test('search finds words, notes, and accents, and drops empty books', () => {
  assert.deepEqual(texts(filterQuotedBooks(books, ' TIDE ', [])), [
    ['The tide waits'],
    ['No tide here'],
  ]);
  assert.deepEqual(texts(filterQuotedBooks(books, 'cafe', [])), [
    ['A café by the pier'],
  ]);
  assert.deepEqual(texts(filterQuotedBooks(books, 'ask sam', [])), [
    ['A café by the pier'],
  ]);
  assert.deepEqual(filterQuotedBooks(books, 'nothing', []), []);
});

test('a search for the book or its author keeps all of its passages', () => {
  assert.equal(filterQuotedBooks(books, 'calloway', [])[0]?.quotes.length, 2);
});

test('colors combine with each other and with the search', () => {
  assert.deepEqual(texts(filterQuotedBooks(books, '', ['yellow', 'blue'])), [
    ['The tide waits', 'A café by the pier'],
  ]);
  assert.deepEqual(filterQuotedBooks(books, 'orbit', ['yellow']), []);
});

test('the summary and the Markdown cover every book', () => {
  assert.equal(quotedBooksSummary(books), '3 from 2 books');
  assert.equal(
    quotedBooksAsMarkdown(filterQuotedBooks(books, 'tide', [])),
    '# Harbor Lights\n\n> The tide waits\n\n# Orbit\n\n> No tide here\n',
  );
});
