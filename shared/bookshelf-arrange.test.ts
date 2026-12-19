import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  emptyBookshelf,
  parseBookshelf,
  type Bookshelf,
  type ShelfBook,
  type ShelfItem,
} from './bookshelf';
import {
  changeBooks,
  dropItems,
  findBook,
  gatherBooks,
  layFlat,
  liftBooks,
  neighborSizes,
  orderBooks,
  readingOrder,
  snapSize,
  standUp,
  type Arranged,
} from './bookshelf-arrange';

const book = (id: string, width = 50, height = 200): ShelfBook => ({
  id,
  width,
  height,
  manualWidth: false,
  manualHeight: false,
  sourcePages: null,
});
// Stand books next to each other from the left edge, one list for each shelf.
function layout(...shelves: (string | ShelfBook)[][]): Bookshelf {
  const result = emptyBookshelf();
  shelves.forEach((books, i) => {
    let x = 2;
    result.bookcases[0]!.shelves[i]!.items = books.map((entry): ShelfItem => {
      const placed = typeof entry === 'string' ? book(entry) : entry;
      const item = { x, horizontal: false, books: [placed] };
      x += placed.width;
      return item;
    });
  });
  return result;
}
const shelves = (value: Bookshelf) =>
  value.bookcases.flatMap((bookcase) =>
    bookcase.shelves.map((shelf) =>
      shelf.items
        .map((item) => item.books.map((entry) => entry.id).join('/'))
        .join(' '),
    ),
  );
// Every result must be a layout that the server accepts, with the same books.
function valid(before: Bookshelf, result: Arranged | null): Arranged {
  assert.ok(result);
  assert.ok(parseBookshelf(structuredClone(result.layout)));
  assert.deepEqual(
    readingOrder(result.layout).sort(),
    readingOrder(before).sort(),
  );
  return result;
}
function untouched<T>(value: Bookshelf, run: () => T): T {
  const before = structuredClone(value);
  const result = run();
  assert.deepEqual(value, before);
  return result;
}

const full = ['a', 'b', 'c', 'd', 'e', 'f'];

test('a drop on a full shelf moves its last books to the nearest space', () => {
  const start = layout(full, ['x'], ['y']);
  const result = untouched(start, () =>
    valid(
      start,
      dropItems(
        liftBooks(start, new Set(['y'])),
        start.bookcases[0]!.shelves[0]!.id,
        60,
      ),
    ),
  );
  assert.deepEqual(shelves(result.layout), ['a y b c d e', 'x f', '']);
  assert.deepEqual(result.displaced, ['f']);
});

test('a displaced book gets a new bookcase when no shelf has space', () => {
  const row = (name: string) =>
    Array.from({ length: 7 }, (_, i) => book(`${name}${i}`, 48));
  const start = layout(row('a'), row('b'), row('c'));
  const result = valid(
    start,
    changeBooks(start, new Set(['a0']), (entry) => ({ ...entry, width: 55 })),
  );
  assert.deepEqual(result.displaced, ['a6']);
  assert.equal(result.layout.bookcases.length, 2);
  assert.deepEqual(shelves(result.layout).slice(3), ['a6', '', '']);
});

test('a group keeps its gaps when they fit and closes them when they do not', () => {
  const start = layout(['a', 'b'], ['x', 'y', 'z', 'w']);
  start.bookcases[0]!.shelves[0]!.items[1]!.x = 72;
  const lifted = () => liftBooks(start, new Set(['a', 'b']));
  const [, second, third] = start.bookcases[0]!.shelves;
  const loose = valid(start, dropItems(lifted(), third!.id, 30));
  assert.deepEqual(
    loose.layout.bookcases[0]!.shelves[2]!.items.map((item) => item.x),
    [30, 100],
  );
  const tight = valid(start, dropItems(lifted(), second!.id, 2));
  assert.deepEqual(shelves(tight.layout), ['', 'a b x y z w', '']);
  assert.deepEqual(tight.displaced, []);
});

test('gathering a series puts it in order beside the chosen book', () => {
  const start = layout(
    ['a', 's3', 'b', 's1', 'c', 'd'],
    ['s2', 'e', 'f'],
    ['g'],
  );
  const result = untouched(start, () =>
    valid(start, gatherBooks(start, ['s1', 's2', 's3'], 's1')),
  );
  assert.deepEqual(shelves(result.layout), ['a b s1 s2 s3 c', 'e f d', 'g']);
  assert.deepEqual(result.displaced, ['d']);
});

test('a series that is wider than the shelf continues on the next shelf', () => {
  const ids = Array.from({ length: 8 }, (_, i) => `s${i}`);
  const start = layout(['a', ...ids.slice(0, 4)], ['b', ...ids.slice(4)]);
  const result = valid(start, gatherBooks(start, ids, 's2'));
  assert.deepEqual(
    readingOrder(result.layout).filter((id) => ids.includes(id)),
    ids,
  );
  assert.equal(shelves(result.layout)[0], 's0 s1 s2 s3 s4 s5');
});

test('gathering refuses a shelf that is too short for the books', () => {
  const start = layout(['a'], [book('tall', 30, 230)]);
  start.bookcases[0]!.shelves[0]!.height = 220;
  assert.equal(gatherBooks(start, ['tall', 'a'], 'a'), null);
});

test('ordering uses only the places that the selection already has', () => {
  const start = layout([book('c', 20), 'keep', book('a', 55)], [book('b', 30)]);
  const result = valid(start, orderBooks(start, ['a', 'b', 'c']));
  assert.deepEqual(shelves(result.layout), ['a keep b', 'c', '']);
  const items = result.layout.bookcases[0]!.shelves[0]!.items;
  assert.deepEqual(
    items.map((item) => item.x),
    [2, 57, 107],
  );
});

test('books can be laid flat and stood up again in the same order', () => {
  const start = layout(['a', 'b', 'c', 'd'].map((id) => book(id, 50, 180)));
  const flat = valid(start, layFlat(start, ['b', 'c']));
  assert.deepEqual(shelves(flat.layout), ['a c/b d', '', '']);
  assert.deepEqual(readingOrder(flat.layout), ['a', 'b', 'c', 'd']);
  const standing = valid(flat.layout, standUp(flat.layout, ['b', 'c']));
  assert.deepEqual(shelves(standing.layout), ['a b c d', '', '']);
  const part = valid(flat.layout, standUp(flat.layout, ['b']));
  assert.deepEqual(shelves(part.layout), ['a c b d', '', '']);
});

test('a stack that is taller than its shelf is refused', () => {
  const start = layout(full);
  assert.equal(layFlat(start, full), null);
  valid(start, layFlat(start, full.slice(0, 4)));
});

test('resizing makes space and refuses a height that the shelf cannot hold', () => {
  const start = layout([book('a', 20), ...full.slice(1)], ['x']);
  const wider = valid(
    start,
    changeBooks(start, new Set(['a']), (entry) => ({ ...entry, width: 55 })),
  );
  assert.equal(findBook(wider.layout, 'b')!.item.x, 57);
  start.bookcases[0]!.shelves[0]!.height = 220;
  assert.equal(
    changeBooks(start, new Set(['a']), (entry) => ({ ...entry, height: 230 })),
    null,
  );
});

test('a book snaps to the sizes beside it and nothing else', () => {
  const start = layout(
    [book('a', 30, 180), book('b', 40, 200), book('c', 35, 210)],
    [book('far', 22, 190)],
  );
  const heights = neighborSizes(start, 'b', 'height');
  assert.deepEqual(heights, [
    { id: 'a', size: 180 },
    { id: 'c', size: 210 },
  ]);
  assert.equal(snapSize(183, heights, 4)?.id, 'a');
  assert.equal(snapSize(190, heights, 4), undefined);
  assert.equal(snapSize(195, heights, 15)?.id, 'a');
  assert.deepEqual(neighborSizes(start, 'a', 'width'), [{ id: 'b', size: 40 }]);
  const stacked = layFlat(start, ['a', 'b'])!.layout;
  assert.deepEqual(neighborSizes(stacked, 'a', 'height'), [
    { id: 'b', size: 200 },
  ]);
  assert.deepEqual(neighborSizes(stacked, 'c', 'height'), [
    { id: 'a', size: 70 },
  ]);
  assert.deepEqual(neighborSizes(stacked, 'c', 'width'), []);
});
