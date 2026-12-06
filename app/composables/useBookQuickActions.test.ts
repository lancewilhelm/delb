import assert from 'node:assert/strict';
import test from 'node:test';
import {
  closeBookQuickAction,
  openDeleteBookModal,
  openSendToKindleModal,
  openShelvesModal,
  useBookQuickActionsState,
} from './useBookQuickActions';

test('book quick actions track the active modal and close cleanly', () => {
  const { activeAction } = useBookQuickActionsState();
  closeBookQuickAction();
  assert.equal(activeAction.value, null);

  openShelvesModal({ bookId: 'b1', bookTitle: 'Orbital Atlas' });
  assert.equal(activeAction.value?.kind, 'shelves');
  assert.equal(activeAction.value?.bookId, 'b1');

  openSendToKindleModal({
    bookId: 'b2',
    bookTitle: 'Star Charts',
    files: [{ id: 'f1', format: 'epub' }],
    maxAttachmentBytes: 25 * 1024 * 1024,
    senderAddress: 'library@example.invalid',
  });
  assert.equal(activeAction.value?.kind, 'kindle');
  assert.equal(activeAction.value?.bookId, 'b2');

  openDeleteBookModal({
    bookId: 'b3',
    bookTitle: 'Old Draft',
    bookAuthors: 'Ada Lovelace',
  });
  assert.equal(activeAction.value?.kind, 'delete');
  assert.equal(activeAction.value?.bookAuthors, 'Ada Lovelace');

  closeBookQuickAction();
  assert.equal(activeAction.value, null);
});
