import assert from 'node:assert/strict';
import test from 'node:test';
import { pageSearchText, spreadPages, spreadStart } from './pdfReader';
import { progressSegments, segmentFill } from './readerProgress';

test('two-page spreads keep the first page alone', () => {
  assert.equal(spreadStart(1, true), 1);
  assert.equal(spreadStart(2, true), 2);
  assert.equal(spreadStart(3, true), 2);
  assert.equal(spreadStart(7, false), 7);
  assert.deepEqual(spreadPages(1, 10, true), [1]);
  assert.deepEqual(spreadPages(5, 10, true), [4, 5]);
  assert.deepEqual(spreadPages(10, 10, true), [10]);
  assert.deepEqual(spreadPages(4, 10, false), [4]);
});

test('page search text follows the text layer order', () => {
  const text = pageSearchText([
    { str: 'The salt', hasEOL: true },
    { type: 'beginMarkedContent' } as { str?: string },
    { str: 'road ran', hasEOL: false },
    { str: '', hasEOL: true },
    { str: 'inland.' },
  ]);
  assert.equal(text, 'The salt road ran inland.');
});

test('progress segments cover the book once per chapter', () => {
  assert.deepEqual(progressSegments([]), [{ start: 0, end: 1 }]);
  assert.deepEqual(progressSegments([0.5, 0.1, 0.5]), [
    { start: 0, end: 0.5 },
    { start: 0.5, end: 1 },
  ]);
  const many = Array.from({ length: 80 }, (_, i) => i / 80);
  assert.deepEqual(progressSegments(many), [{ start: 0, end: 1 }]);
  assert.equal(segmentFill({ start: 0.5, end: 1 }, 0.75), 50);
  assert.equal(segmentFill({ start: 0.5, end: 1 }, 0.2), 0);
});
