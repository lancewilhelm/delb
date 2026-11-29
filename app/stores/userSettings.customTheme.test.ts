import { defaultBookFields, normalizeBookFields } from '../utils/bookFields';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';
import { transformSync } from 'esbuild';
import { createPinia, defineStore } from 'pinia';
import { computed, ref } from 'vue';
import type { UserSettings } from './userSettings';
import { defaultCustomTheme, normalizeCustomTheme } from '../utils/customTheme';
import { normalizeBookTitleFont } from '../utils/fontFamilies';
import {
  DEFAULT_APPEARANCE_CONTRAST,
  normalizeAppearanceContrast,
} from '../utils/appearanceContrast';
import {
  defaultThemePreference,
  normalizeThemePreference,
} from '../utils/themePreference';
import {
  defaultDashboardSettings,
  normalizeDashboardSettings,
} from '../utils/dashboardArt';
import { normalizeBrowseCardArt } from '../utils/browseCards';
import type { CoverGloss } from '../utils/covers';

// Supply Nuxt auto-imports to exercise the actual store without a Nuxt server.
function createStore() {
  const source = readFileSync(
    new URL('./userSettings.ts', import.meta.url),
    'utf8',
  )
    .replace(/import [\s\S]*?from '~\/utils\/bookFields';/, '')
    .replace(/import [\s\S]*?from '~\/utils\/customTheme';/, '')
    .replace(/import [\s\S]*?from '~\/utils\/appearanceContrast';/, '')
    .replace(/import [\s\S]*?from '~\/utils\/themePreference';/, '')
    .replace(/import [\s\S]*?from '~\/utils\/dashboardArt';/, '')
    .replace(/import [\s\S]*?from '~\/utils\/browseCards';/, '');
  const code = transformSync(source, { loader: 'ts', format: 'cjs' }).code;
  const mobile = ref(false);
  const module = {
    exports: {} as typeof import('./userSettings'),
  };
  runInNewContext(code, {
    module,
    exports: module.exports,
    defineStore,
    computed,
    ref,
    defaultBookFields,
    normalizeBookFields,
    normalizeCustomTheme,
    DEFAULT_APPEARANCE_CONTRAST,
    normalizeAppearanceContrast,
    normalizeBookTitleFont,
    defaultThemePreference,
    normalizeThemePreference,
    defaultDashboardSettings,
    normalizeDashboardSettings,
    normalizeBrowseCardArt,
    useIsMobileDevice: () => mobile,
    useAuth: () => ({ session: ref(null) }),
    useDebounceFn: () => () => {},
  });
  return { store: module.exports.useUserSettingsStore(createPinia()), mobile };
}

test('contrast persists independently without modifying theme palettes', async () => {
  const { store, mobile } = createStore();
  assert.equal(store.activeSettings.appearanceContrast, 100);
  await store.updateSettings({
    customTheme: defaultCustomTheme,
    appearanceContrast: 75,
  });
  const originalPalette = JSON.stringify(store.activeSettings.customTheme);
  store.setMobileEnabled(true);
  mobile.value = true;
  assert.equal(store.activeSettings.appearanceContrast, 75);
  await store.updateSettings({ appearanceContrast: 175 });
  assert.equal(store.activeSettings.appearanceContrast, 175);
  assert.equal(
    JSON.stringify(store.activeSettings.customTheme),
    originalPalette,
  );
  mobile.value = false;
  assert.equal(store.activeSettings.appearanceContrast, 75);
  assert.equal(
    JSON.stringify(store.activeSettings.customTheme),
    originalPalette,
  );

  const restored = createStore();
  restored.store.applyRemoteSettings(
    JSON.parse(JSON.stringify(store.settings)),
  );
  assert.equal(restored.store.activeSettings.appearanceContrast, 75);
  restored.mobile.value = true;
  assert.equal(restored.store.activeSettings.appearanceContrast, 175);
  restored.store.$reset();
  assert.equal(restored.store.activeSettings.appearanceContrast, 100);
});

test('invalid saved contrast is repaired in both device profiles', () => {
  const { store, mobile } = createStore();
  const saved = JSON.parse(JSON.stringify(store.settings));
  saved.appearanceContrast = '150';
  saved.mobile.enabled = true;
  saved.mobile.settings.appearanceContrast = 900;
  store.applyRemoteSettings(saved);
  assert.equal(store.activeSettings.appearanceContrast, 100);
  mobile.value = true;
  assert.equal(store.activeSettings.appearanceContrast, 200);
});

test('dashboard exclusions apply across device profiles and can be removed', async () => {
  const { store, mobile } = createStore();
  await store.setDashboardBookHidden('first', true);
  store.setMobileEnabled(true);
  mobile.value = true;
  await store.setDashboardBookHidden('second', true);
  await store.setDashboardBookHidden('first', false);

  const restored = createStore();
  restored.store.applyRemoteSettings(
    JSON.parse(JSON.stringify(store.settings)),
  );
  assert.deepEqual(Object.keys(restored.store.settings.dashboardHiddenBooks), [
    'second',
  ]);
  assert.equal(
    Object.hasOwn(restored.store.activeSettings, 'dashboardHiddenBooks'),
    false,
  );
});

test('legacy settings remain uninitialized until a palette is saved', () => {
  const { store } = createStore();
  assert.equal(store.activeSettings.customTheme, undefined);
  store.applyRemoteSettings({
    theme: 'paper',
    fontFamily: 'Nunito',
  } as unknown as Partial<UserSettings>);
  assert.equal(store.activeSettings.customTheme, undefined);
  store.applyRemoteSettings({
    theme: 'custom',
    customTheme: { bgColor: '#123' },
  } as unknown as Partial<UserSettings>);
  assert.deepEqual(
    JSON.parse(JSON.stringify(store.activeSettings.customTheme)),
    { ...defaultCustomTheme, bgColor: '#112233' },
  );
});

test('custom edits persist independently in default and mobile profiles', async () => {
  const { store, mobile } = createStore();
  await store.updateSettings({
    themePreference: {
      ...defaultThemePreference(),
      mode: 'fixed',
      fixed: 'custom',
    },
    customTheme: defaultCustomTheme,
  });
  store.setMobileEnabled(true);
  mobile.value = true;
  await store.updateSettings({
    customTheme: { ...defaultCustomTheme, bgColor: '#112233' },
  });
  assert.equal(store.activeSettings.customTheme?.bgColor, '#112233');
  assert.equal(store.settings.customTheme?.bgColor, '#dddddd');
  mobile.value = false;
  assert.equal(store.activeSettings.customTheme?.bgColor, '#dddddd');
  const saved = JSON.parse(JSON.stringify(store.settings));
  const restored = createStore();
  restored.store.applyRemoteSettings(saved);
  restored.mobile.value = true;
  assert.equal(restored.store.activeSettings.customTheme?.bgColor, '#112233');
  restored.store.$reset();
  assert.equal(restored.store.activeSettings.customTheme, undefined);
});

test('legacy desktop and mobile selections migrate independently before defaults', () => {
  const { store, mobile } = createStore();
  assert.equal(store.activeSettings.themePreference.mode, 'system');
  assert.equal(store.activeSettings.themePreference.light, 'guage_light');
  assert.equal(store.activeSettings.themePreference.dark, 'guage_dark');
  store.applyRemoteSettings({
    theme: 'paper',
    mobile: {
      enabled: true,
      searchButton: true,
      settings: { theme: 'serika_dark' },
    },
  } as unknown as Partial<UserSettings>);
  assert.deepEqual(JSON.parse(JSON.stringify(store.settings.themePreference)), {
    mode: 'fixed',
    fixed: 'paper',
    light: 'guage_light',
    dark: 'guage_dark',
  });
  mobile.value = true;
  assert.equal(store.activeSettings.themePreference.mode, 'fixed');
  assert.equal(store.activeSettings.themePreference.fixed, 'serika_dark');
  assert.equal('theme' in store.settings, false);
  assert.equal('theme' in store.activeSettings, false);
});

test('legacy mobile overrides retain their independent theme', () => {
  const { store, mobile } = createStore();
  store.applyRemoteSettings({
    theme: 'paper',
    mobile: {
      enabled: true,
      searchButton: true,
      overrides: { theme: 'custom', customTheme: { bgColor: '#123' } },
    },
  } as unknown as Partial<UserSettings>);
  mobile.value = true;
  assert.equal(store.activeSettings.themePreference.fixed, 'custom');
  assert.equal(store.activeSettings.themePreference.mode, 'fixed');
  assert.equal(store.activeSettings.customTheme?.bgColor, '#112233');
  mobile.value = false;
  assert.equal(store.activeSettings.themePreference.fixed, 'paper');
});

test('book views retain independent selection, order, mobile settings and saved legacy choices', async () => {
  const { store, mobile } = createStore();
  store.applyRemoteSettings({
    bookGrid: { showTitle: false, showAuthors: true, showSeries: false },
  } as unknown as Partial<UserSettings>);
  assert.deepEqual(
    Array.from(
      store.activeSettings.bookGrid.fields.filter((f) => f.visible),
      (f) => f.id,
    ),
    ['authors'],
  );
  const fields =
    store.settingRef<UserSettings['bookGrid']['fields']>('bookGrid.fields');
  fields.value = [
    { id: 'tags', visible: true },
    ...fields.value.filter((f) => f.id !== 'tags'),
  ];
  assert.equal(store.activeSettings.bookGrid.fields[0]?.id, 'tags');
  assert.equal(store.activeSettings.bookList.fields[0]?.id, 'title');
  store.setMobileEnabled(true);
  mobile.value = true;
  fields.value = fields.value.map((f) => ({ ...f, visible: false }));
  assert.equal(
    store.activeSettings.bookGrid.fields.some((f) => f.visible),
    false,
  );
  mobile.value = false;
  assert.equal(
    store.activeSettings.bookGrid.fields.find((f) => f.id === 'tags')?.visible,
    true,
  );
  const restored = createStore();
  restored.store.applyRemoteSettings(
    JSON.parse(JSON.stringify(store.settings)),
  );
  assert.equal(restored.store.activeSettings.bookGrid.fields[0]?.id, 'tags');
  restored.mobile.value = true;
  assert.equal(
    restored.store.activeSettings.bookGrid.fields.some((f) => f.visible),
    false,
  );
});

test('legacy mobile layout overrides inherit field choices except explicit visibility overrides', () => {
  const { store, mobile } = createStore();
  store.applyRemoteSettings({
    bookGrid: { showTitle: false, showAuthors: true, showSeries: false },
    mobile: {
      enabled: true,
      searchButton: true,
      overrides: { bookGrid: { gap: 18, showSeries: true } },
    },
  } as unknown as Partial<UserSettings>);
  mobile.value = true;
  assert.deepEqual(
    Array.from(
      store.activeSettings.bookGrid.fields.filter((f) => f.visible),
      (f) => f.id,
    ),
    ['authors', 'series'],
  );
  assert.equal(store.activeSettings.bookGrid.gap, 18);
});

test('legacy mobile layout-only overrides retain the desktop field order and cover-only list', () => {
  const { store, mobile } = createStore();
  store.applyRemoteSettings({
    bookGrid: {
      fields: [
        { id: 'tags', visible: true },
        { id: 'title', visible: false },
      ],
    },
    bookList: { fields: [] },
    mobile: {
      enabled: true,
      searchButton: true,
      overrides: { bookGrid: { gap: 18 }, bookList: { rowHeightPx: 100 } },
    },
  } as unknown as Partial<UserSettings>);
  mobile.value = true;
  assert.deepEqual(
    Array.from(
      store.activeSettings.bookGrid.fields.filter((f) => f.visible),
      (f) => f.id,
    ),
    ['tags'],
  );
  assert.equal(store.activeSettings.bookGrid.fields[0]?.id, 'tags');
  assert.equal(
    store.activeSettings.bookList.fields.some((f) => f.visible),
    false,
  );
});

test('cover status badges default off and retain independent desktop and mobile choices', () => {
  const { store, mobile } = createStore();
  assert.equal(store.activeSettings.coverStyle.showReadingStatus, false);
  const badges = store.settingRef<boolean>('coverStyle.showReadingStatus');
  badges.value = true;
  store.setMobileEnabled(true);
  mobile.value = true;
  assert.equal(badges.value, true);
  badges.value = false;
  mobile.value = false;
  assert.equal(badges.value, true);
  const restored = createStore();
  restored.store.applyRemoteSettings(
    JSON.parse(JSON.stringify(store.settings)),
  );
  assert.equal(
    restored.store.activeSettings.coverStyle.showReadingStatus,
    true,
  );
  restored.mobile.value = true;
  assert.equal(
    restored.store.activeSettings.coverStyle.showReadingStatus,
    false,
  );
  restored.store.$reset();
  assert.equal(
    restored.store.activeSettings.coverStyle.showReadingStatus,
    false,
  );
});

test('spine gloss can be changed independently of cover gloss and saved per device profile', () => {
  const legacy = createStore();
  legacy.store.applyRemoteSettings({
    coverStyle: { glossySpine: false },
  } as unknown as Partial<UserSettings>);
  assert.equal(legacy.store.activeSettings.coverStyle.gloss, 'off');
  assert.equal(legacy.store.activeSettings.coverStyle.detailSpineGloss, true);
  legacy.store.applyRemoteSettings({
    coverStyle: { glossySpine: true },
    mobile: {
      enabled: true,
      overrides: { coverStyle: { glossySpine: false } },
    },
  } as unknown as Partial<UserSettings>);
  assert.equal(legacy.store.activeSettings.coverStyle.gloss, 'classic');
  legacy.mobile.value = true;
  assert.equal(legacy.store.activeSettings.coverStyle.gloss, 'off');
  const { store, mobile } = createStore();
  const spineGloss = store.settingRef<boolean>('coverStyle.detailSpineGloss');
  const coverGloss = store.settingRef<CoverGloss>('coverStyle.gloss');
  assert.equal(spineGloss.value, true);
  spineGloss.value = false;
  assert.equal(coverGloss.value, 'classic');
  store.setMobileEnabled(true);
  mobile.value = true;
  spineGloss.value = true;
  coverGloss.value = 'rounded';
  const restored = createStore();
  restored.store.applyRemoteSettings(
    JSON.parse(JSON.stringify(store.settings)),
  );
  assert.equal(
    restored.store.activeSettings.coverStyle.detailSpineGloss,
    false,
  );
  assert.equal(restored.store.activeSettings.coverStyle.gloss, 'classic');
  restored.mobile.value = true;
  assert.equal(restored.store.activeSettings.coverStyle.detailSpineGloss, true);
  assert.equal(restored.store.activeSettings.coverStyle.gloss, 'rounded');
});

test('detail spine visibility defaults on, normalizes invalid values, and persists per device profile', () => {
  const legacy = createStore();
  legacy.store.applyRemoteSettings({
    coverStyle: { glossySpine: false, detailSpineGloss: false },
  } as unknown as Partial<UserSettings>);
  assert.equal(legacy.store.activeSettings.coverStyle.gloss, 'off');
  assert.equal(legacy.store.activeSettings.coverStyle.detailSpineGloss, false);
  assert.equal(legacy.store.activeSettings.coverStyle.showDetailSpine, true);

  const invalid = createStore();
  const corrupted = JSON.parse(JSON.stringify(invalid.store.settings));
  corrupted.coverStyle.showDetailSpine = 'false';
  corrupted.mobile.enabled = true;
  corrupted.mobile.settings.coverStyle.showDetailSpine = null;
  invalid.store.applyRemoteSettings(corrupted);
  assert.equal(invalid.store.activeSettings.coverStyle.showDetailSpine, true);
  invalid.mobile.value = true;
  assert.equal(invalid.store.activeSettings.coverStyle.showDetailSpine, true);

  const { store, mobile } = createStore();
  const showDetailSpine = store.settingRef<boolean>(
    'coverStyle.showDetailSpine',
  );
  const spineGloss = store.settingRef<boolean>('coverStyle.detailSpineGloss');
  assert.equal(showDetailSpine.value, true);
  showDetailSpine.value = false;
  assert.equal(store.activeSettings.coverStyle.showDetailSpine, false);
  assert.equal(spineGloss.value, true);

  store.setMobileEnabled(true);
  mobile.value = true;
  assert.equal(showDetailSpine.value, false);
  showDetailSpine.value = true;
  mobile.value = false;
  assert.equal(showDetailSpine.value, false);

  const restored = createStore();
  restored.store.applyRemoteSettings(
    JSON.parse(JSON.stringify(store.settings)),
  );
  assert.equal(restored.store.activeSettings.coverStyle.showDetailSpine, false);
  assert.equal(restored.store.activeSettings.coverStyle.detailSpineGloss, true);
  restored.mobile.value = true;
  assert.equal(restored.store.activeSettings.coverStyle.showDetailSpine, true);

  restored.store.$reset();
  assert.equal(restored.store.activeSettings.coverStyle.showDetailSpine, true);
});
