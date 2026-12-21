import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';
import { transformSync } from 'esbuild';
import fuzzysort from 'fuzzysort';
import { computed, nextTick, reactive, ref, shallowRef, watch } from 'vue';
import { normalizeCustomTheme } from '../utils/customTheme';
import { searchPaletteOptions } from '../utils/commandPaletteSearch';
import { scrollSearchOptionIntoView } from '../utils/searchOptionScroll';
import { COVER_GLOSS_OPTIONS, type CoverGloss } from '../utils/covers';

function createPalette() {
  const source = readFileSync(
    new URL('./useCommandPalette.ts', import.meta.url),
    'utf8',
  )
    .replace(/import[\s\S]*?from 'fuzzysort';/, '')
    .replace(/import themesList from [^;]+;/, '')
    .replace(/import \{ normalizeCustomTheme \} from [^;]+;/, '')
    .replace(/import \{[\s\S]*?\} from '~\/utils\/appearanceContrast';/, '')
    .replace(/import \{ searchPaletteOptions \} from [^;]+;/, '')
    .replace(/import \{[\s\S]*?\} from '~\/utils\/dashboardArt';/, '')
    .replace(/import \{ scrollSearchOptionIntoView \} from [^;]+;/, '');
  const code = transformSync(source, { loader: 'ts', format: 'cjs' }).code;
  const settings = reactive({
    appearanceContrast: 100,
    coverStyle: {
      gloss: ref<CoverGloss>('classic'),
      detailSpineGloss: true,
      showDetailSpine: true,
      showReadingStatus: false,
      authorsMaxCovers: 8,
    },
    themePreference: {
      mode: 'fixed',
      fixed: 'paper',
      light: 'paper',
      dark: 'night',
    },
    themeSorting: { sortedByName: false, reverseSort: false },
    favoriteThemes: [],
    customTheme: undefined,
    bookGrid: { gap: 12, coverWidthPresetPx: 172 },
    bookList: { rowHeightPx: 84 },
    dashboard: { wallMotion: 'off', wallDriftSpeed: 3 },
    navigation: { layout: 'top', sidebarCollapsed: false },
  });
  const mobile = reactive({ enabled: false, searchButton: true });
  function settingRef(path: string) {
    if (path === 'coverStyle.gloss') {
      return computed({
        get: () => settings.coverStyle.gloss,
        set: (value: CoverGloss) => {
          settings.coverStyle.gloss = value;
        },
      });
    }
    if (path === 'coverStyle.authorsMaxCovers') {
      return computed({
        get: () => settings.coverStyle.authorsMaxCovers,
        set: (value: number) => {
          settings.coverStyle.authorsMaxCovers = value;
        },
      });
    }
    if (path === 'coverStyle.showReadingStatus') {
      return computed({
        get: () => settings.coverStyle.showReadingStatus,
        set: (value: boolean) => {
          settings.coverStyle.showReadingStatus = value;
        },
      });
    }
    if (path === 'dashboard.wallDriftSpeed') {
      return computed({
        get: () => settings.dashboard.wallDriftSpeed,
        set: (value: number) => {
          settings.dashboard.wallDriftSpeed = value;
        },
      });
    }
    if (path === 'dashboard.wallMotion') {
      return computed({
        get: () => settings.dashboard.wallMotion,
        set: (value: string) => {
          settings.dashboard.wallMotion = value;
        },
      });
    }
    if (path === 'navigation.layout') {
      return computed({
        get: () => settings.navigation.layout,
        set: (value: string) => {
          settings.navigation.layout = value;
        },
      });
    }
    if (path === 'coverStyle.showDetailSpine') {
      return computed({
        get: () => settings.coverStyle.showDetailSpine,
        set: (value: boolean) => {
          settings.coverStyle.showDetailSpine = value;
        },
      });
    }
    return ref(false);
  }

  const store = {
    activeSettings: settings,
    settingRef,
    mobileSettingRef: (path: string) =>
      computed({
        get: () => (path === 'enabled' ? mobile.enabled : mobile.searchButton),
        set: (value) => {
          if (path === 'enabled') mobile.enabled = value;
          else mobile.searchButton = value;
        },
      }),
    updateSettings: (patch: object) => Object.assign(settings, patch),
  };
  const ui = reactive({
    commandPaletteVisible: true,
    setCommandPaletteVisible(value: boolean) {
      this.commandPaletteVisible = value;
    },
  });
  const appearance = {
    preview: ref(null),
    resolved: ref('paper'),
    selectFixed: (theme: string) => {
      settings.themePreference.mode = 'fixed';
      settings.themePreference.fixed = theme;
    },
    assignSlot: (slot: 'light' | 'dark', theme: string) => {
      settings.themePreference.mode = 'system';
      settings.themePreference[slot] = theme;
    },
    useSystem: () => {
      settings.themePreference.mode = 'system';
    },
  };
  const module = { exports: {} as typeof import('./useCommandPalette') };
  runInNewContext(code, {
    module,
    exports: module.exports,
    computed,
    nextTick,
    reactive,
    ref,
    shallowRef,
    watch,
    fuzzysort,
    normalizeCustomTheme,
    searchPaletteOptions,
    scrollSearchOptionIntoView,
    themesList: [{ name: 'paper' }, { name: 'night' }],
    fontFamilyOptions: ['Nunito'],
    bookTitleFonts: ['interface', 'PT Serif', 'Noto Serif'],
    COVER_GLOSS_OPTIONS,
    DEFAULT_APPEARANCE_CONTRAST: 100,
    MIN_APPEARANCE_CONTRAST: 50,
    MAX_APPEARANCE_CONTRAST: 200,
    MIN_WALL_DRIFT_SPEED: 1,
    MAX_WALL_DRIFT_SPEED: 10,
    useUiStore: () => ui,
    useAuth: () => ({ canEditCatalog: ref(true), signOut: () => {} }),
    useUserSettingsStore: () => store,
    useThemeAppearance: () => appearance,
    useBookViewFields: () => ({
      paletteOptions: [{ label: 'title', toggle: { model: ref(true) } }],
    }),
    onBeforeUnmount: () => {},
    debounce: (fn: unknown) => fn,
  });
  return { palette: module.exports.useCommandPalette(), settings, ui };
}

test('search results operate the nested setting and preserve back navigation', async () => {
  const { palette, settings } = createPalette();
  palette.query.value = 'reading status badges';
  const result = palette.filteredOptions.value.find(
    (item) => item.option.label === 'reading status badges',
  );
  assert.equal(result?.path, 'cover style');
  palette.selectOption(result?.option);
  assert.equal(settings.coverStyle.showReadingStatus, true);
  palette.query.value = '';
  palette.selectOption(
    palette.filteredOptions.value.find(
      (item) => item.option.label === 'cover style',
    )?.option,
  );
  palette.selectOption(
    palette.filteredOptions.value.find(
      (item) => item.option.label === 'authors max cover count',
    )?.option,
  );
  if (!palette.selectedOption.value?.numberInput)
    throw new Error('Missing number input');
  palette.selectedOption.value.numberInput.model = -1;
  assert.equal(settings.coverStyle.authorsMaxCovers, -1);
  palette.goBack();
  assert.equal(palette.selectedOption.value?.label, 'cover style');
  await nextTick();
});

test('system theme assignment and close retain the intended mode', async () => {
  const { palette, settings, ui } = createPalette();
  palette.selectOption(
    palette.filteredOptions.value.find(
      (item) => item.option.label === 'system dark theme',
    )?.option,
  );
  const theme = palette.filteredThemes.value.find(
    (item) => item.name === 'paper',
  );
  palette.selectTheme(theme);
  assert.equal(settings.themePreference.mode, 'system');
  assert.equal(settings.themePreference.dark, 'paper');
  assert.equal(ui.commandPaletteVisible, false);
  await nextTick();
  assert.equal(palette.selectedOption.value, undefined);
});

test('command palette toggles show spine on book details', () => {
  const { palette, settings } = createPalette();
  palette.query.value = 'show spine on book details';
  const result = palette.filteredOptions.value.find(
    (item) => item.option.label === 'show spine on book details',
  );
  assert.equal(result?.path, 'cover style');
  assert.equal(settings.coverStyle.showDetailSpine, true);
  palette.selectOption(result?.option);
  assert.equal(settings.coverStyle.showDetailSpine, false);
  palette.selectOption(result?.option);
  assert.equal(settings.coverStyle.showDetailSpine, true);
});

test('command palette selects the rounded cover gloss', () => {
  const { palette, settings, ui } = createPalette();
  palette.query.value = 'rounded cover gloss';
  const result = palette.filteredOptions.value.find(
    (item) => item.option.label === 'Rounded cover gloss',
  );
  assert.equal(result?.path, 'cover style › cover gloss');
  palette.selectOption(result?.option);
  assert.equal(settings.coverStyle.gloss, 'rounded');
  assert.equal(ui.commandPaletteVisible, false);
});

test('command palette toggles the All books wall drift', () => {
  const { palette, settings } = createPalette();
  palette.query.value = 'wall drift';
  const result = palette.filteredOptions.value.find(
    (item) => item.option.label === 'wall drift up',
  );
  assert.equal(result?.path, 'dashboard');
  assert.equal(result?.option.toggle?.model, false);
  palette.selectOption(result?.option);
  assert.equal(settings.dashboard.wallMotion, 'up');
  assert.equal(result?.option.toggle?.model, true);
  palette.selectOption(result?.option);
  assert.equal(settings.dashboard.wallMotion, 'off');
});

test('command palette sets the wall drift speed', () => {
  const { palette, settings } = createPalette();
  palette.query.value = 'drift speed';
  const result = palette.filteredOptions.value.find(
    (item) => item.option.label === 'wall drift speed',
  );
  assert.equal(result?.path, 'dashboard');
  palette.selectOption(result?.option);
  const slider = palette.selectedOption.value?.slider;
  if (!slider) throw new Error('Missing drift speed slider');
  assert.equal(slider.min, 1);
  assert.equal(slider.max, 10);
  assert.equal(slider.model, 3);
  slider.model = 6;
  assert.equal(settings.dashboard.wallDriftSpeed, 6);
});

function key(name: string) {
  let prevented = false;
  return {
    event: {
      key: name,
      preventDefault: () => {
        prevented = true;
      },
      stopPropagation: () => {},
    } as unknown as KeyboardEvent,
    prevented: () => prevented,
  };
}

test('arrow keys wrap through options and Enter opens the highlighted one', async () => {
  const { palette } = createPalette();
  const count = palette.filteredOptions.value.length;
  assert.equal(palette.highlightedIndex.value, 0);
  const up = key('ArrowUp');
  palette.handleInputKeydown(up.event);
  assert.ok(up.prevented());
  assert.equal(palette.highlightedIndex.value, count - 1);
  palette.handleInputKeydown(key('ArrowDown').event);
  assert.equal(palette.highlightedIndex.value, 0);
  palette.handleInputKeydown(key('ArrowDown').event);
  palette.handleInputKeydown(key('ArrowDown').event);
  const highlighted = palette.filteredOptions.value[2]?.option.label;
  const enter = key('Enter');
  palette.handleInputKeydown(enter.event);
  assert.ok(enter.prevented());
  assert.equal(palette.selectedOption.value?.label, highlighted);
  palette.handleInputKeydown(key('Escape').event);
  assert.equal(palette.selectedOption.value, undefined);
  await nextTick();
});

test('arrow keys preview themes, Delete removes a favorite, Enter selects', async () => {
  const { palette, settings } = createPalette();
  settings.favoriteThemes = ['night', 'paper'] as never;
  palette.selectOption(
    palette.filteredOptions.value.find(
      (item) => item.option.label === 'favorite themes',
    )?.option,
  );
  await nextTick();
  assert.equal(
    palette.filteredThemes.value.map((theme) => theme.name).join(),
    'night,paper',
  );
  palette.highlightedIndex.value = 0;
  palette.handleInputKeydown(key('ArrowDown').event);
  assert.equal(palette.highlightedIndex.value, 1);
  assert.equal(palette.hoveredTheme.value, 'paper');
  palette.handleInputKeydown(key('ArrowUp').event);
  assert.equal(palette.highlightedIndex.value, 0);
  assert.equal(palette.hoveredTheme.value, 'night');
  palette.handleInputKeydown(key('Delete').event);
  assert.equal(settings.favoriteThemes.join(), 'paper');
  await nextTick();
  palette.highlightedIndex.value = 0;
  palette.handleInputKeydown(key('Enter').event);
  assert.equal(settings.themePreference.fixed, 'paper');
});

test('command palette switches between the top bar and the sidebar', () => {
  const { palette, settings } = createPalette();
  palette.query.value = 'sidebar navigation';
  const result = palette.filteredOptions.value.find(
    (item) => item.option.label === 'sidebar navigation',
  );
  assert.equal(result?.option.toggle?.model, false);
  palette.selectOption(result?.option);
  assert.equal(settings.navigation.layout, 'sidebar');
  palette.selectOption(result?.option);
  assert.equal(settings.navigation.layout, 'top');
});
