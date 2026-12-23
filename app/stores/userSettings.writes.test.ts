import assert from 'node:assert/strict';
import { test } from 'node:test';
import { ref } from 'vue';
import type { UserSettings } from './userSettings';
import { createUserSettingsTestStore } from './userSettings.testSetup';

type Profile = {
  appearanceContrast: number;
  funboxModes?: string[];
  mobileSpecific?: { searchButton?: boolean };
};
type Saved = Profile & {
  reader: { fontFamily?: string };
  mobile: { enabled: boolean; settings: Profile };
};

function createStore() {
  const mobile = ref(false);
  const puts: Saved[] = [];
  const store = createUserSettingsTestStore({
    useIsMobileDevice: () => mobile,
    useAuth: () => ({ session: ref({ id: 'session' }) }),
    $fetch: async (_url: string, options: { body: { settings: Saved } }) => {
      puts.push(JSON.parse(JSON.stringify(options.body.settings)));
      return { success: true, accepted: true };
    },
  });
  return { store, mobile, puts };
}

test('a saved blob with retired keys loads and keeps them on the next save', async () => {
  const { store, mobile, puts } = createStore();
  store.applyRemoteSettings(
    {
      funboxModes: ['confetti'],
      reader: { fontFamily: 'Sans', fontSize: 130, theme: 'dark' },
      mobile: {
        enabled: true,
        searchButton: false,
        settings: {
          funboxModes: ['snow'],
          appearanceContrast: 150,
          mobileSpecific: { searchButton: true },
        },
      },
    } as unknown as Partial<UserSettings>,
    new Date('2040-01-01'),
  );
  assert.equal(store.activeSettings.reader.fontSize, 130);
  assert.equal(store.activeSettings.reader.theme, 'gray');
  assert.equal(store.activeSettings.reader.spacing, 'normal');
  assert.equal(store.activeSettings.appearanceContrast, 100);
  mobile.value = true;
  assert.equal(store.activeSettings.appearanceContrast, 150);
  assert.equal(
    store.mobileSettingRef<boolean>('mobileSpecific.searchButton').value,
    true,
  );

  await store.flushPush();
  assert.equal(puts.length, 1);
  assert.deepEqual(puts[0]!.funboxModes, ['confetti']);
  assert.equal(puts[0]!.reader.fontFamily, 'Sans');
  assert.deepEqual(puts[0]!.mobile.settings.funboxModes, ['snow']);
});

test('reader themes keep known values, map legacy dark to gray, and default to app', () => {
  const { store } = createStore();
  for (const [saved, loaded] of [
    ['system', 'system'],
    ['light', 'light'],
    ['gray', 'gray'],
    ['shadow', 'shadow'],
    ['app', 'app'],
    ['dark', 'gray'],
    ['sepia', 'sepia'],
    ['solarized', 'app'],
    [undefined, 'app'],
  ]) {
    store.applyRemoteSettings({
      reader: { theme: saved },
    } as unknown as Partial<UserSettings>);
    assert.equal(store.activeSettings.reader.theme, loaded);
  }
});

test('reader text opacity defaults to full and stays in range', () => {
  const { store } = createStore();
  assert.equal(store.activeSettings.reader.textOpacity, 100);
  assert.equal(store.activeSettings.reader.dimInterface, false);
  for (const [saved, loaded] of [
    [undefined, 100],
    ['50', 100],
    [Number.NaN, 100],
    [55, 55],
    [62.4, 62],
    [5, 30],
    [180, 100],
  ] as const) {
    store.applyRemoteSettings({
      reader: { textOpacity: saved, dimInterface: 'yes' },
    } as unknown as Partial<UserSettings>);
    assert.equal(store.activeSettings.reader.textOpacity, loaded);
    assert.equal(store.activeSettings.reader.dimInterface, false);
  }
  store.applyRemoteSettings({
    reader: { textOpacity: 40, dimInterface: true },
  } as unknown as Partial<UserSettings>);
  assert.equal(store.activeSettings.reader.dimInterface, true);
});

test('the reading pace and the chapter status are kept within known values', () => {
  const { store } = createStore();
  assert.equal(store.activeSettings.reader.chapterStatus, 'time');
  assert.equal(store.activeSettings.reader.wordsPerMinute, 250);
  store.applyRemoteSettings({
    reader: { chapterStatus: 'pages', wordsPerMinute: 312 },
  } as unknown as Partial<UserSettings>);
  assert.equal(store.activeSettings.reader.chapterStatus, 'pages');
  assert.equal(store.activeSettings.reader.wordsPerMinute, 312);
  store.applyRemoteSettings({
    reader: { chapterStatus: 'words', wordsPerMinute: 'fast' },
  } as unknown as Partial<UserSettings>);
  assert.equal(store.activeSettings.reader.chapterStatus, 'time');
  assert.equal(store.activeSettings.reader.wordsPerMinute, 250);
});

test('enabling mobile settings copies the desktop profile once and saves immediately', async () => {
  const { store, puts } = createStore();
  await store.updateSettings({ appearanceContrast: 75 });
  assert.equal(puts.length, 0);
  assert.equal(store.synced, false);

  store.setMobileEnabled(true, { immediate: true });
  await Promise.resolve();
  assert.equal(puts.length, 1);
  assert.equal(puts[0]!.mobile.enabled, true);
  assert.equal(puts[0]!.mobile.settings.appearanceContrast, 75);

  await store.updateSettings({ appearanceContrast: 125 });
  store.setMobileEnabled(true, { immediate: true });
  await Promise.resolve();
  assert.equal(puts.length, 2);
  assert.equal(puts[1]!.appearanceContrast, 125);
  assert.equal(puts[1]!.mobile.settings.appearanceContrast, 75);

  store.setMobileEnabled(false);
  assert.equal(puts.length, 2);
  assert.equal(store.settings.mobile.enabled, false);
  assert.equal(store.settings.mobile.settings.appearanceContrast, 75);
});

test('each writer edits only its profile and saves immediately when asked', async () => {
  const { store, mobile, puts } = createStore();
  store.setMobileEnabled(true);
  const before = new Date(store.updatedAt).getTime();

  await store.updateSettings({ appearanceContrast: 80 }, { immediate: true });
  assert.equal(puts.length, 1);
  assert.equal(puts[0]!.appearanceContrast, 80);
  assert.equal(puts[0]!.mobile.settings.appearanceContrast, 100);
  assert.ok(new Date(store.updatedAt).getTime() > before);

  mobile.value = true;
  await store.updateSettings({ appearanceContrast: 160 }, { immediate: true });
  assert.equal(puts.length, 2);
  assert.equal(puts[1]!.appearanceContrast, 80);
  assert.equal(puts[1]!.mobile.settings.appearanceContrast, 160);

  mobile.value = false;
  store.mobileSettingRef<boolean>('mobileSpecific.searchButton', {
    immediate: true,
  }).value = true;
  await Promise.resolve();
  assert.equal(puts.length, 3);
  assert.equal(puts[2]!.mobile.settings.mobileSpecific.searchButton, true);
  assert.equal(puts[2]!.mobileSpecific, undefined);

  await store.updateSettingAtPath('mobile.enabled', false, { immediate: true });
  assert.equal(puts.length, 4);
  assert.equal(puts[3]!.mobile.enabled, true);

  await store.updateSettings({});
  await store.updateSettings({ appearanceContrast: 90 });
  assert.equal(puts.length, 4);
  assert.equal(store.synced, false);
  assert.equal(store.settings.appearanceContrast, 90);
});

test('the navigation layout defaults to the top bar and drops unknown values', () => {
  const { store, mobile } = createStore();
  const navigation = () =>
    JSON.parse(JSON.stringify(store.activeSettings.navigation));
  assert.deepEqual(navigation(), {
    layout: 'top',
    sidebarCollapsed: false,
  });
  store.applyRemoteSettings(
    {
      navigation: { layout: 'floating', sidebarCollapsed: 'yes' },
      mobile: {
        enabled: true,
        settings: { navigation: { layout: 'sidebar', sidebarCollapsed: true } },
      },
    } as unknown as Partial<UserSettings>,
    new Date('2040-01-01'),
  );
  assert.deepEqual(navigation(), {
    layout: 'top',
    sidebarCollapsed: false,
  });
  mobile.value = true;
  assert.deepEqual(navigation(), {
    layout: 'sidebar',
    sidebarCollapsed: true,
  });
});
