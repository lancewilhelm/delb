import assert from 'node:assert/strict';
import { test } from 'node:test';
import { ref } from 'vue';
import { createUserSettingsTestStore } from './userSettings.testSetup';

function createStore(mobile = false) {
  return createUserSettingsTestStore({
    Date,
    useIsMobileDevice: () => ref(mobile),
    useAuth: () => ({ session: ref(null) }),
    $fetch: async () => ({}),
  });
}
// The store runs in another realm, so compare plain copies.
const plain = (value: unknown) => JSON.parse(JSON.stringify(value));
const OFF = { shareReading: false, allowRemoteUpdates: false };

test('the tablet display shares nothing by default', () => {
  const store = createStore();
  assert.deepEqual(plain(store.settings.tabletDisplay), OFF);
  store.applyRemoteSettings({ fontFamily: 'Inter' }, new Date('2040-01-01'));
  assert.deepEqual(plain(store.settings.tabletDisplay), OFF);
});

test('only true turns sharing on, and updates need sharing', () => {
  for (const [saved, expected] of [
    [null, OFF],
    ['yes', OFF],
    [{ shareReading: 'true', allowRemoteUpdates: 1 }, OFF],
    [{ shareReading: false, allowRemoteUpdates: true }, OFF],
    [{ shareReading: true }, { shareReading: true, allowRemoteUpdates: false }],
  ] as const) {
    const store = createStore();
    store.applyRemoteSettings(
      { tabletDisplay: saved as never },
      new Date('2040-01-01'),
    );
    assert.deepEqual(plain(store.settings.tabletDisplay), expected);
  }
});

test('turning sharing off also turns updates off for good', () => {
  const store = createStore();
  const share = store.settingRef<boolean>('tabletDisplay.shareReading');
  const updates = store.settingRef<boolean>('tabletDisplay.allowRemoteUpdates');
  updates.value = true;
  assert.equal(updates.value, false, 'updates need sharing first');
  share.value = true;
  updates.value = true;
  assert.equal(updates.value, true);
  share.value = false;
  assert.equal(updates.value, false);
  share.value = true;
  assert.equal(updates.value, false);
});

test('a phone with its own profile changes the account choice', () => {
  const store = createStore(true);
  store.setMobileEnabled(true);
  assert.equal(store.usingMobileOverrides, true);
  const share = store.settingRef<boolean>('tabletDisplay.shareReading');
  share.value = true;
  assert.equal(share.value, true);
  assert.equal(store.settings.tabletDisplay.shareReading, true);
  share.value = false;
  assert.equal(store.settings.tabletDisplay.shareReading, false);
  assert.equal(
    store.settings.mobile.settings.tabletDisplay.shareReading,
    false,
  );
});
