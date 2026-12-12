import assert from 'node:assert/strict';
import test from 'node:test';
import { createPinia, setActivePinia } from 'pinia';
import { useBookSelectionStore } from './bookSelection';

test('book selection toggles ids and applies ranges', () => {
  setActivePinia(createPinia());
  const store = useBookSelectionStore();
  store.setMode({ enabled: true });
  assert.equal(store.selectMode, true);

  store.toggle(' a ');
  store.toggle('');
  assert.equal(store.isSelected('a'), true);
  assert.deepEqual([...store.selectedBookIds], ['a']);
  store.toggle('a');
  assert.equal(store.isSelected('a'), false);

  store.applySelectionRange(['a', 'b', ' ', 'c'], true);
  assert.deepEqual([...store.selectedBookIds], ['a', 'b', 'c']);
  store.applySelectionRange(['b'], false);
  assert.deepEqual([...store.selectedBookIds], ['a', 'c']);
  assert.equal(store.isSelected(''), false);

  store.setMode({ enabled: false });
  assert.equal(store.selectMode, false);
  assert.equal(store.selectedBookIds.size, 0);
});

test('select all tracks exclusions and clears picks', () => {
  setActivePinia(createPinia());
  const store = useBookSelectionStore();
  store.setMode({ enabled: true });
  store.toggle('a');

  store.setSelectedAllInScope(true);
  assert.equal(store.allSelectedInScope, true);
  assert.equal(store.selectedBookIds.size, 0);
  assert.equal(store.isSelected('anything'), true);

  store.toggle('x');
  assert.equal(store.isSelected('x'), false);
  assert.deepEqual([...store.excludedBookIds], ['x']);
  store.applySelectionRange(['y', 'z'], false);
  assert.deepEqual([...store.excludedBookIds], ['x', 'y', 'z']);
  store.applySelectionRange(['x', 'y'], true);
  assert.deepEqual([...store.excludedBookIds], ['z']);
  store.toggle('z');
  assert.equal(store.excludedBookIds.size, 0);

  store.toggle('q');
  store.setSelectedAllInScope(false);
  assert.equal(store.allSelectedInScope, false);
  assert.equal(store.excludedBookIds.size, 0);
  assert.equal(store.isSelected('anything'), false);

  store.toggle('a');
  store.clearSelection();
  assert.equal(store.selectedBookIds.size, 0);
});
