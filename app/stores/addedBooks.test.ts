import assert from 'node:assert/strict';
import test, { mock } from 'node:test';
import { createPinia, setActivePinia } from 'pinia';
import {
  ADDED_BOOKS_TOAST_MS,
  addedBooksToastText,
  useAddedBooksStore,
} from '~/stores/addedBooks';

function createStore() {
  setActivePinia(createPinia());
  return useAddedBooksStore();
}

const atlas = { id: 'b1', title: 'Sand Atlas' };
const tide = { id: 'b2', title: 'Tide Ledger' };

test('each added book bumps the revision that pages reload on', () => {
  const store = createStore();
  assert.equal(store.revision, 0);
  store.notify(atlas);
  store.notify(tide, 'replaced');
  store.notify(atlas, 'kept');
  assert.equal(store.revision, 3);
  store.dismissToast();
});

test('a batch of uploads updates one toast instead of replacing it', () => {
  const store = createStore();
  store.notify(atlas);
  const first = store.toast;
  assert.ok(first);
  assert.deepEqual(addedBooksToastText(first), {
    lead: 'Added',
    title: 'Sand Atlas',
  });

  store.notify(tide);
  assert.equal(store.toast?.id, first.id, 'the toast stays mounted');
  assert.equal(store.toast?.count, 2);
  assert.deepEqual(store.toast?.book, tide);
  assert.deepEqual(addedBooksToastText(store.toast!), {
    lead: 'Added 2 books',
    title: null,
  });

  // A different action starts a new toast for its own book.
  store.notify(atlas, 'replaced');
  assert.notEqual(store.toast?.id, first.id);
  assert.equal(store.toast?.count, 1);
  assert.deepEqual(addedBooksToastText(store.toast!), {
    lead: 'Replaced',
    title: 'Sand Atlas',
  });
  store.dismissToast();
});

test('toast text covers kept books and books without a title', () => {
  const base = { id: 1, count: 1 };
  assert.deepEqual(
    addedBooksToastText({ ...base, action: 'kept', book: tide }),
    { lead: 'Kept existing', title: 'Tide Ledger' },
  );
  assert.deepEqual(
    addedBooksToastText({
      ...base,
      action: 'added',
      book: { id: 'x', title: ' ' },
    }),
    { lead: 'Added a book', title: null },
  );
});

test('the toast closes on its own unless the reader holds it', () => {
  mock.timers.enable({ apis: ['setTimeout'] });
  try {
    const store = createStore();
    store.notify(atlas);
    mock.timers.tick(ADDED_BOOKS_TOAST_MS - 1);
    assert.ok(store.toast);
    mock.timers.tick(1);
    assert.equal(store.toast, null);

    store.notify(tide);
    store.holdToast();
    mock.timers.tick(ADDED_BOOKS_TOAST_MS * 2);
    assert.ok(store.toast, 'a held toast stays up');
    store.releaseToast();
    mock.timers.tick(ADDED_BOOKS_TOAST_MS / 2);
    assert.equal(store.toast, null);

    // Another upload restarts the full delay.
    store.notify(atlas);
    mock.timers.tick(ADDED_BOOKS_TOAST_MS - 1);
    store.notify(tide);
    mock.timers.tick(ADDED_BOOKS_TOAST_MS - 1);
    assert.equal(store.toast?.count, 2);
    mock.timers.tick(1);
    assert.equal(store.toast, null);
  } finally {
    mock.timers.reset();
  }
});
