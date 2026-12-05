import assert from 'node:assert/strict';
import test from 'node:test';
import { resolveComboboxKey } from '~/utils/comboboxNavigation';

test('ArrowDown opens closed combobox with options and wraps while open', () => {
  assert.deepEqual(
    resolveComboboxKey({
      key: 'ArrowDown',
      open: false,
      count: 3,
      highlightedIndex: -1,
    }),
    { type: 'highlight', index: 0, open: true },
  );

  assert.deepEqual(
    resolveComboboxKey({
      key: 'ArrowDown',
      open: true,
      count: 3,
      highlightedIndex: 2,
    }),
    { type: 'highlight', index: 0 },
  );

  assert.deepEqual(
    resolveComboboxKey({
      key: 'ArrowDown',
      open: false,
      count: 0,
      highlightedIndex: -1,
    }),
    { type: 'none' },
  );
});

test('ArrowUp wraps backward when open and does nothing when closed', () => {
  assert.deepEqual(
    resolveComboboxKey({
      key: 'ArrowUp',
      open: false,
      count: 3,
      highlightedIndex: -1,
    }),
    { type: 'none' },
  );

  assert.deepEqual(
    resolveComboboxKey({
      key: 'ArrowUp',
      open: true,
      count: 3,
      highlightedIndex: 0,
    }),
    { type: 'highlight', index: 2 },
  );
});

test('Enter selects highlighted option or submits freeform text', () => {
  assert.deepEqual(
    resolveComboboxKey({
      key: 'Enter',
      open: true,
      count: 3,
      highlightedIndex: 1,
    }),
    { type: 'select', index: 1 },
  );

  assert.deepEqual(
    resolveComboboxKey({
      key: 'Enter',
      open: true,
      count: 3,
      highlightedIndex: -1,
    }),
    { type: 'submit' },
  );

  assert.deepEqual(
    resolveComboboxKey({
      key: 'Enter',
      open: false,
      count: 3,
      highlightedIndex: 1,
    }),
    { type: 'submit' },
  );
});

test('Escape closes only when open', () => {
  assert.deepEqual(
    resolveComboboxKey({
      key: 'Escape',
      open: true,
      count: 2,
      highlightedIndex: 0,
    }),
    { type: 'close' },
  );

  assert.deepEqual(
    resolveComboboxKey({
      key: 'Escape',
      open: false,
      count: 2,
      highlightedIndex: -1,
    }),
    { type: 'none' },
  );
});
