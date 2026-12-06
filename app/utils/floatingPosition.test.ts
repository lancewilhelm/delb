import assert from 'node:assert/strict';
import test from 'node:test';
import {
  clampFixedPosition,
  computeSubmenuPosition,
  getNextMenuIndex,
} from '~/utils/floatingPosition';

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

test('computeSubmenuPosition opens right when space fits and flips left on overflow', () => {
  assert.deepEqual(
    computeSubmenuPosition({
      anchorRect: { left: 100, right: 300, top: 120 },
      panelWidth: 180,
      panelHeight: 100,
      viewportWidth: 1000,
      viewportHeight: 800,
      padding: 8,
    }),
    { x: 300, y: 120 },
  );

  assert.deepEqual(
    computeSubmenuPosition({
      anchorRect: { left: 760, right: 940, top: 750 },
      panelWidth: 180,
      panelHeight: 100,
      viewportWidth: 1000,
      viewportHeight: 800,
      padding: 8,
    }),
    { x: 580, y: 692 },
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
