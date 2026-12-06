import assert from 'node:assert/strict';
import test from 'node:test';
import {
  confirmDialog,
  resolveConfirmDialog,
  useConfirmDialogState,
} from '~/composables/useConfirmDialog';

test('confirmDialog opens state with defaults and resolves true on confirm', async () => {
  const { activeDialog } = useConfirmDialogState();
  assert.equal(activeDialog.value, null);

  const pending = confirmDialog({
    title: 'Delete quote?',
    message: 'This quote will be removed.',
    confirmLabel: 'Delete quote',
    tone: 'danger',
  });

  assert.deepEqual(activeDialog.value, {
    title: 'Delete quote?',
    message: 'This quote will be removed.',
    confirmLabel: 'Delete quote',
    cancelLabel: 'Cancel',
    tone: 'danger',
  });

  resolveConfirmDialog(true);
  assert.equal(await pending, true);
  assert.equal(activeDialog.value, null);
});

test('confirmDialog resolves false on cancel and cancels any superseded dialog', async () => {
  const first = confirmDialog({
    title: 'First',
    message: 'First message',
  });
  const second = confirmDialog({
    title: 'Second',
    message: 'Second message',
  });

  assert.equal(await first, false);
  const { activeDialog } = useConfirmDialogState();
  assert.equal(activeDialog.value?.title, 'Second');

  resolveConfirmDialog(false);
  assert.equal(await second, false);
  assert.equal(activeDialog.value, null);
});
