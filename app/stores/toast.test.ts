import assert from 'node:assert/strict';
import test from 'node:test';
import { createPinia, setActivePinia } from 'pinia';
import { DEFAULT_TOAST_MS, useToastStore } from './toast';

test('toast store shows, holds, releases, and dismisses messages', (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  setActivePinia(createPinia());
  const store = useToastStore();

  store.show('   ');
  assert.equal(store.active, null);

  store.show('Profile updated', { tone: 'success' });
  assert.equal(store.active?.message, 'Profile updated');
  assert.equal(store.active?.tone, 'success');
  const firstId = store.active?.id;

  store.hold();
  t.mock.timers.tick(DEFAULT_TOAST_MS * 2);
  assert.equal(store.active?.id, firstId);

  store.release();
  t.mock.timers.tick(DEFAULT_TOAST_MS);
  assert.equal(store.active, null);

  store.show('Sticky notice', { durationMs: 0 });
  store.hold();
  store.release();
  t.mock.timers.tick(DEFAULT_TOAST_MS * 2);
  assert.equal(store.active?.message, 'Sticky notice');

  store.show('Could not copy', { tone: 'error', durationMs: 3000 });
  assert.equal(store.active?.tone, 'error');
  store.dismiss();
  assert.equal(store.active, null);
});
