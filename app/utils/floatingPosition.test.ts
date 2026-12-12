import assert from 'node:assert/strict';
import test from 'node:test';
import { clampFixedPosition, getNextMenuIndex } from '~/utils/floatingPosition';

test('clampFixedPosition keeps fixed panels inside the viewport with padding', () => {
  assert.deepEqual(
    clampFixedPosition({
      x: 950,
      y: 760,
      panelWidth: 200,
      panelHeight: 150,
      viewportWidth: 1000,
      viewportHeight: 800,
      padding: 8,
    }),
    { x: 792, y: 642 },
  );

  assert.deepEqual(
    clampFixedPosition({
      x: -20,
      y: -10,
      panelWidth: 200,
      panelHeight: 150,
      viewportWidth: 1000,
      viewportHeight: 800,
      padding: 8,
    }),
    { x: 8, y: 8 },
  );
});

test('getNextMenuIndex wraps across items for ArrowDown, ArrowUp, Home, and End', () => {
  assert.equal(getNextMenuIndex(-1, 3, 'ArrowDown'), 0);
  assert.equal(getNextMenuIndex(2, 3, 'ArrowDown'), 0);
  assert.equal(getNextMenuIndex(-1, 3, 'ArrowUp'), 2);
  assert.equal(getNextMenuIndex(0, 3, 'ArrowUp'), 2);
  assert.equal(getNextMenuIndex(1, 3, 'Home'), 0);
  assert.equal(getNextMenuIndex(1, 3, 'End'), 2);
  assert.equal(getNextMenuIndex(0, 0, 'ArrowDown'), -1);
});
