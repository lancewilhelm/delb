import assert from 'node:assert/strict';
import test from 'node:test';
import {
  gapLabel,
  missingNumbersText,
  nextInSeries,
  nextInSeriesNote,
  seriesEntries,
  type SeriesBook,
} from './series';

const books = (...numbers: (number | null)[]): SeriesBook[] =>
  numbers.map((seriesIndex, i) => ({
    id: `b${i}`,
    title: `Book ${seriesIndex}`,
    coverImagePath: null,
    seriesIndex,
    status: null,
    progressPercent: null,
    formats: [],
  }));

const layout = (...numbers: (number | null)[]) =>
  seriesEntries(books(...numbers))
    .map((e) =>
      e.kind === 'gap' ? `[${gapLabel(e.gap)}]` : String(e.book.seriesIndex),
    )
    .join(' ');

test('missing whole numbers appear between the books around them', () => {
  assert.equal(layout(1, 2, 4, 6), '1 2 [3] 4 [5] 6');
  assert.equal(layout(1, 2, 3), '1 2 3');
  assert.equal(layout(0, 2), '0 [1] 2');
  assert.equal(layout(), '');
});

test('nothing is missing before the first book or among unnumbered ones', () => {
  assert.equal(layout(3, 4), '3 4');
  assert.equal(layout(1, null, null), '1 null null');
});

test('duplicate and decimal numbers do not create or fill gaps', () => {
  assert.equal(layout(1, 1, 2), '1 1 2');
  assert.equal(layout(1, 1.5, 2), '1 1.5 2');
  assert.equal(layout(1, 2.5, 3), '1 [2] 2.5 3');
  assert.equal(layout(1.5, 2.5), '1.5 [2] 2.5');
});

test('a long run of missing numbers takes one place', () => {
  assert.equal(layout(1, 5), '1 [2] [3] [4] 5');
  assert.equal(layout(1, 6), '1 [2–5] 6');
  assert.equal(layout(1, 1_000_000), '1 [2–999999] 1000000');
});

test('the summary names the missing numbers, or counts many of them', () => {
  const text = (...n: number[]) =>
    missingNumbersText(seriesEntries(books(...n)));
  assert.equal(text(1, 2), '');
  assert.equal(text(1, 3), '2 is missing');
  assert.equal(text(1, 2, 4, 6), '3 and 5 are missing');
  assert.equal(text(1, 3, 5, 7), '2, 4, and 6 are missing');
  assert.equal(text(1, 9), '2–8 are missing');
  assert.equal(text(1, 3, 5, 7, 9, 11, 21), '14 numbers are missing');
});

test('the next book has the next higher number', () => {
  const series = { id: 's', name: 'Example Cycle' };
  const next = (id: string, ...n: (number | null)[]) =>
    nextInSeries({ series, books: books(...n) }, id);

  assert.equal(next('b0', 1, 2)?.book.id, 'b1');
  assert.equal(nextInSeriesNote(next('b0', 1, 2)!), 'Book 2.');
  assert.equal(
    nextInSeriesNote(next('b0', 2, 4)!),
    'Book 4. Book 3 is not in the library.',
  );
  assert.equal(
    nextInSeriesNote(next('b0', 1, 9)!),
    'Book 9. Books 2–8 are not in the library.',
  );
  // A second copy of the same number is not the next book.
  assert.equal(next('b0', 1, 1, 2)?.book.id, 'b2');
  assert.equal(next('b1', 1, 2, null), null);
  assert.equal(next('b1', 1, null), null);
  assert.equal(next('gone', 1, 2), null);
});
