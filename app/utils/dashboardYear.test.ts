import assert from 'node:assert/strict';
import test from 'node:test';
import { isReadingGoal } from './dashboardArt.ts';
import { layoutYearShelf, yearWeeks } from './dashboardYear.ts';

const books = (count: number) =>
  Array.from({ length: count }, (_, i) => ({
    id: `b${i}`,
    title: `B${i}`,
    shelfWidth: 40,
    shelfHeight: 200,
  }));

test('open places fill the last shelf without adding one', () => {
  const few = layoutYearShelf(books(2), 3, 900, 330);
  assert.equal(few.rows.length, 1);
  assert.deepEqual(
    few.rows[0]!.map((item) => [item.number, Boolean(item.book)]),
    [
      [1, true],
      [2, true],
      [3, false],
      [4, false],
      [5, false],
    ],
  );
  const alone = layoutYearShelf(books(11), 0, 900, 330);
  const large = layoutYearShelf(books(11), 200, 900, 330);
  assert.equal(large.rows.length, alone.rows.length);
  assert.equal(large.scale, alone.scale);
});

test('every finished book gets a place inside the box', () => {
  for (const [count, width, height] of [
    [0, 900, 330],
    [1, 340, 250],
    [30, 340, 250],
    [60, 900, 330],
    [200, 340, 250],
  ] as const) {
    const { rows, scale } = layoutYearShelf(books(count), 0, width, height);
    assert.equal(rows.flat().length, count);
    for (const item of rows.flat())
      assert.ok((item.x + item.width) * scale <= width);
  }
});

test('more books use more, smaller shelves', () => {
  const small = layoutYearShelf(books(8), 0, 900, 330);
  const large = layoutYearShelf(books(40), 0, 900, 330);
  assert.equal(small.rows.length, 1);
  assert.ok(large.rows.length > 1);
  assert.ok(large.scale < small.scale);
});

test('the calendar runs from January 1 to today, in weeks', () => {
  // January 1, 2026 is a Thursday.
  const weeks = yearWeeks(2026, '2026-01-12', [
    { date: '2026-01-02', pages: null },
    { date: '2026-01-03', pages: 20 },
    { date: '2026-01-12', pages: 80 },
  ]);
  assert.deepEqual(
    weeks.map((week) => week.map((cell) => cell?.level ?? null)),
    [
      [null, null, null, null, 0, 1, 2],
      [0, 0, 0, 0, 0, 0, 0],
      [0, 3],
    ],
  );
  const past = yearWeeks(2024, '2026-01-12', []).flat().filter(Boolean);
  assert.equal(past.length, 366);
  assert.equal(past.at(-1)!.date, '2024-12-31');
});

test('a goal is a whole number of books', () => {
  assert.deepEqual([1, 999, 0, 1000, 1.5, '12', null].map(isReadingGoal), [
    true,
    true,
    false,
    false,
    false,
    false,
    false,
  ]);
});
