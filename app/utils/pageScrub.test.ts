import assert from 'node:assert/strict';
import test from 'node:test';
import { pagesPerPixel, scrubSpeed, tapePages } from './pageScrub';

test('pulling down slows the slider in two steps', () => {
  assert.deepEqual([-10, 23, 24, 95, 96].map(scrubSpeed), [
    'normal',
    'normal',
    'slow',
    'slow',
    'fine',
  ]);
  const at = (speed: 'normal' | 'slow' | 'fine') =>
    pagesPerPixel(speed, 1200, 600);
  assert.equal(at('normal'), 2);
  assert.equal(at('fine'), 1 / 16);
  assert.ok(at('slow') < at('normal') && at('slow') > at('fine'));
});

test('pulling down never speeds up a short book', () => {
  const normal = pagesPerPixel('normal', 20, 600);
  assert.equal(pagesPerPixel('fine', 20, 600), normal);
  assert.ok(Math.abs(pagesPerPixel('slow', 20, 600) - normal) < 1e-9);
});

test('the tape stays inside the book', () => {
  const start = tapePages(3, 400);
  assert.equal(start[0], 0);
  assert.equal(start.at(-1), 60);
  assert.equal(tapePages(398, 400).at(-1), 400);
  assert.deepEqual(tapePages(0, 2), [0, 1, 2]);
});
