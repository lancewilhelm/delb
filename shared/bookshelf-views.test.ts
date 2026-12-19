import assert from 'node:assert/strict';
import { test } from 'node:test';
import { parseBookshelf, type Bookshelf } from './bookshelf';
import { readingOrder } from './bookshelf-arrange';
import {
  automaticBookshelf,
  customFromView,
  parseAutomaticView,
  presetOf,
  SHELF_GROUPS,
  SHELF_SPACINGS,
  VIEW_PRESETS,
  type ViewedBook,
} from './bookshelf-views';

const genres = ['Poetry', 'Fiction', null, 'History'];
function library(count: number) {
  const catalog: ViewedBook[] = Array.from({ length: count }, (_, i) => ({
    id: `b${i}`,
    title: `Book ${i}`,
    titleSort: `Book ${i}`,
    authorNames: [`Author ${i % 5}`],
    authorSort: `${i % 5}, Author`,
    genre: genres[i % 4],
    series: i % 3 ? null : { id: `s${i % 2}`, name: `Series ${i % 2}` },
    seriesIndex: i % 3 ? null : i,
  }));
  const custom: Bookshelf = {
    version: 2,
    pictures: [],
    bookcases: [
      {
        id: 'case',
        width: 340,
        shelves: [
          { id: 'low', height: 150, items: [] },
          { id: 'high', height: 400, items: [] },
        ],
      },
      {
        id: 'narrow',
        width: 130,
        shelves: [{ id: 'n', height: 245, items: [] }],
      },
    ],
  };
  // A single stack holds every size. Its own geometry does not matter here.
  custom.bookcases[0]!.shelves[1]!.items = [
    {
      x: 2,
      horizontal: true,
      books: catalog.map((book, i) => ({
        id: book.id,
        width: 20 + ((i * 7) % 36),
        height: 120 + ((i * 37) % 111),
        manualWidth: false,
        manualHeight: false,
        sourcePages: null,
      })),
    },
  ];
  return { catalog, custom };
}

test('every combination places each book once in a layout that can be saved', () => {
  for (const count of [0, 1, 60]) {
    const { catalog, custom } = library(count);
    const before = structuredClone(custom);
    for (const { id: group } of SHELF_GROUPS)
      for (const { id: spacing } of SHELF_SPACINGS)
        for (const newShelf of [false, true])
          for (const order of ['author', 'height'] as const) {
            const view = { group, spacing, newShelf, order, labels: true };
            const result = automaticBookshelf(catalog, custom, view);
            const name = JSON.stringify({ count, ...view });
            const saved = parseBookshelf(customFromView(result));
            assert.ok(saved, name);
            assert.deepEqual(
              new Set(readingOrder(saved)),
              new Set(catalog.map((book) => book.id)),
              name,
            );
            assert.ok(!JSON.stringify(saved).includes('"view-'), name);
          }
    assert.deepEqual(custom, before, 'the custom arrangement does not change');
  }
});

test('groups follow their name, books without one come last, and labels continue', () => {
  const { catalog, custom } = library(60);
  const { layout, labels } = automaticBookshelf(
    catalog,
    custom,
    VIEW_PRESETS[0]!.view,
  );
  const order = readingOrder(layout).map(
    (id) => catalog.find((book) => book.id === id)!.genre ?? 'No genre',
  );
  const sequence = order.filter((genre, i) => genre !== order[i - 1]);
  assert.deepEqual(sequence, ['Fiction', 'History', 'Poetry', 'No genre']);
  for (const shelf of layout.bookcases.flatMap((entry) => entry.shelves)) {
    if (!shelf.items.length) continue;
    const first = labels.get(shelf.id)?.[0];
    assert.equal(first?.x, shelf.items[0]!.x, 'each shelf starts with a label');
    for (const { width, text } of labels.get(shelf.id)!)
      assert.ok(width >= text.length * 5, `${text} fits its label`);
  }
});

test('a new shelf for each group leaves the rest of the shelf empty', () => {
  const { catalog, custom } = library(12);
  const { layout, labels } = automaticBookshelf(catalog, custom, {
    ...VIEW_PRESETS[0]!.view,
    newShelf: true,
  });
  for (const shelf of layout.bookcases.flatMap((entry) => entry.shelves))
    assert.ok((labels.get(shelf.id)?.length ?? 0) <= 1);
});

test('stored views are checked before use', () => {
  for (const { id, view } of VIEW_PRESETS) {
    const read = parseAutomaticView(JSON.parse(JSON.stringify(view)));
    assert.deepEqual(read, view);
    assert.equal(presetOf(read!)?.id, id);
  }
  for (const invalid of [
    null,
    'genre',
    {},
    { ...VIEW_PRESETS[0]!.view, order: 'x' },
  ])
    assert.equal(parseAutomaticView(invalid), null);
});
