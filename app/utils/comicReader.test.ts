import assert from 'node:assert/strict';
import test from 'node:test';
import { comicSpreads, spreadSizes } from './comicReader';

const tall = { width: 100, height: 150 };
const wide = { width: 200, height: 150 };
const unknown = { width: 0, height: 0 };

test('spreads keep the cover and wide pages alone', () => {
  assert.deepEqual(comicSpreads([tall, tall, tall, tall], true), [
    [1],
    [2, 3],
    [4],
  ]);
  assert.deepEqual(
    comicSpreads([tall, tall, wide, tall, unknown, tall, wide], true),
    [[1], [2], [3], [4, 5], [6], [7]],
  );
  assert.deepEqual(comicSpreads([tall, tall, tall], false), [[1], [2], [3]]);
  assert.deepEqual(comicSpreads([], true), []);
});

test('pages fit the area, and a pair shares one height', () => {
  const area = { width: 300, height: 150 };
  assert.deepEqual(spreadSizes([tall], area, 'page', 1), [tall]);
  assert.deepEqual(spreadSizes([tall], area, 'width', 1), [
    { width: 300, height: 450 },
  ]);
  assert.deepEqual(spreadSizes([tall, wide], area, 'page', 1), [tall, wide]);
  assert.deepEqual(
    spreadSizes([tall, wide], { width: 150, height: 150 }, 'page', 2),
    [tall, wide],
  );
});
