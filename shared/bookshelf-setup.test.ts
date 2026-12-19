import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  emptyBookcase,
  parseBookshelf,
  type Bookshelf,
  type ShelfItem,
} from './bookshelf';
import { makeSpace, readingOrder } from './bookshelf-arrange';
import { setUpBookcases, shapeOf, smallestShelf } from './bookshelf-setup';

const book = (id: string, width = 30, height = 200) => ({
  id,
  width,
  height,
  manualWidth: false,
  manualHeight: false,
  sourcePages: null,
});
const item = (id: string, x: number, width?: number, height?: number) =>
  ({ x, horizontal: false, books: [book(id, width, height)] }) as ShelfItem;
/** Bookcases of three shelves, with ten touching books on each shelf. */
function library(cases: number): Bookshelf {
  return {
    version: 2,
    pictures: [],
    bookcases: Array.from({ length: cases }, (_, c) => ({
      id: `c${c}`,
      width: 340,
      shelves: [0, 1, 2].map((s) => ({
        id: `c${c}s${s}`,
        height: 245,
        items: Array.from({ length: 10 }, (_, i) =>
          item(`c${c}s${s}b${i}`, 2 + i * 30),
        ),
      })),
    })),
  };
}

test('taller and wider bookcases hold the same books in the same order', () => {
  const layout = library(30);
  const before = structuredClone(layout);
  const setup = { shelves: 6, height: 260, width: 700, fill: true };
  const result = setUpBookcases(layout, setup);
  assert.ok(parseBookshelf(result));
  assert.deepEqual(readingOrder(result), readingOrder(layout));
  // 23 books of 30 mm fit on a shelf, so 900 books need 40 shelves.
  assert.equal(result.bookcases.length, 7);
  assert.deepEqual(shapeOf(result), { shelves: 6, height: 260, width: 700 });
  assert.equal(result.bookcases[0]!.id, 'c0');
  assert.deepEqual(layout, before, 'the original layout does not change');
});

test('without filling, each shelf keeps its books and its gaps', () => {
  const layout = library(2);
  layout.bookcases[0]!.shelves[0]!.items = [item('a', 2), item('b', 200)];
  layout.bookcases[0]!.shelves[1]!.items = [];
  const result = setUpBookcases(layout, {
    shelves: 5,
    height: 245,
    width: 400,
    fill: false,
  });
  assert.equal(result.bookcases.length, 2);
  const shelves = result.bookcases.flatMap((entry) => entry.shelves);
  assert.deepEqual(
    shelves[0]!.items.map((entry) => entry.x),
    [2, 200],
  );
  assert.equal(shelves[1]!.items.length, 0, 'an empty shelf stays empty');
  assert.equal(shelves.length, 10);
});

test('narrower bookcases continue a shelf on the next one', () => {
  const layout = library(1);
  for (const fill of [true, false]) {
    const result = setUpBookcases(layout, {
      shelves: 4,
      height: 245,
      width: 200,
      fill,
    });
    assert.ok(parseBookshelf(result));
    assert.deepEqual(readingOrder(result), readingOrder(layout));
  }
});

test('shelves never become too small for a book or a stack', () => {
  const layout = library(1);
  layout.bookcases[0]!.shelves[2]!.items = [
    { x: 2, horizontal: true, books: [book('flat', 30, 230)] },
    item('tall', 232, 30, 230),
  ];
  assert.deepEqual(smallestShelf(layout), { height: 244, width: 234 });
  const result = setUpBookcases(layout, {
    shelves: 1,
    height: 120,
    width: 120,
    fill: true,
  });
  assert.ok(parseBookshelf(result));
  assert.deepEqual(readingOrder(result), readingOrder(layout));
});

test('an empty bookshelf keeps one bookcase', () => {
  const layout = library(2);
  for (const shelf of layout.bookcases.flatMap((entry) => entry.shelves))
    shelf.items = [];
  const result = setUpBookcases(layout, {
    shelves: 5,
    height: 300,
    width: 500,
    fill: false,
  });
  assert.equal(result.bookcases.length, 1);
  assert.equal(result.bookcases[0]!.shelves.length, 5);
});

test('a bookcase that is added later copies the last one', () => {
  const layout = setUpBookcases(library(1), {
    shelves: 1,
    height: 220,
    width: 140,
    fill: true,
  });
  for (const entry of layout.bookcases)
    for (const shelf of entry.shelves)
      shelf.items = [0, 1, 2, 3].map((i) =>
        item(`${shelf.id}-${i}`, 2 + i * 30),
      );
  const { id, items } = layout.bookcases[0]!.shelves[0]!;
  const added = makeSpace(
    layout,
    id,
    [item('new', 2, 30, 200), ...items],
    new Set(['new']),
  )!.layout.bookcases.at(-1)!;
  assert.equal(added.width, 140);
  assert.deepEqual(
    added.shelves.map((shelf) => shelf.height),
    [220],
  );
  assert.equal(emptyBookcase().shelves.length, 3);
});
