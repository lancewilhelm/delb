import assert from 'node:assert/strict';
import { test } from 'node:test';
import { orderedIds, type OrderedBook } from './bookshelf-order';

const saga = { id: 'saga', name: 'Saga' };
const books: OrderedBook[] = [
  {
    id: 'ten',
    title: 'Ten',
    authorSort: 'Bell',
    series: saga,
    seriesIndex: 10,
  },
  { id: 'two', title: 'Two', authorSort: 'Bell', series: saga, seriesIndex: 2 },
  {
    id: 'the',
    title: 'The Apple',
    titleSort: 'Apple',
    authorSort: 'Ash',
    published: '1999',
  },
  { id: 'none', title: 'Zed' },
];
const sizes = new Map([
  ['ten', { width: 20, height: 200 }],
  ['two', { width: 30, height: 180 }],
  ['the', { width: 25, height: 220 }],
  ['none', { width: 40, height: 190 }],
]);
const order = (by: Parameters<typeof orderedIds>[1]) =>
  orderedIds(books, by, (id) => sizes.get(id));

test('series books follow their number, and books without a value come last', () => {
  assert.deepEqual(order('series'), ['two', 'ten', 'the', 'none']);
  assert.deepEqual(order('author'), ['the', 'two', 'ten', 'none']);
  assert.deepEqual(order('title'), ['the', 'ten', 'two', 'none']);
  assert.deepEqual(order('published'), ['the', 'two', 'ten', 'none']);
});
test('sizes order from largest to smallest', () => {
  assert.deepEqual(order('height'), ['the', 'ten', 'none', 'two']);
  assert.deepEqual(order('width'), ['none', 'two', 'the', 'ten']);
});
