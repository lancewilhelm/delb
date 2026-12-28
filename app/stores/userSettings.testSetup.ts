import { defaultBookFields, normalizeBookFields } from '../utils/bookFields';
import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';
import { transformSync } from 'esbuild';
import { createPinia, defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { normalizeCustomTheme } from '../utils/customTheme';
import {
  defaultFontFamily,
  normalizeBookTitleFont,
} from '../utils/fontFamilies';
import {
  DEFAULT_APPEARANCE_CONTRAST,
  normalizeAppearanceContrast,
} from '../utils/appearanceContrast';
import {
  defaultThemePreference,
  normalizeFavoriteThemes,
  normalizeThemePreference,
} from '../utils/themePreference';
import {
  defaultDashboardSettings,
  isReadingGoal,
  normalizeDashboardSettings,
} from '../utils/dashboardArt';
import { normalizeBrowseCardArt } from '../utils/browseCards';
import { NAVIGATION_LAYOUTS } from '../utils/navItems';
import {
  DEFAULT_WORDS_PER_MINUTE,
  normalizeWordsPerMinute,
} from '../utils/readingPace';

export function createUserSettingsTestStore(globals: Record<string, unknown>) {
  const source = readFileSync(
    new URL('./userSettings.ts', import.meta.url),
    'utf8',
  )
    .replace(/import [\s\S]*?from '~\/utils\/bookFields';/, '')
    .replace(/import [\s\S]*?from '~\/utils\/customTheme';/, '')
    .replace(/import [\s\S]*?from '~\/utils\/appearanceContrast';/, '')
    .replace(/import [\s\S]*?from '~\/utils\/themePreference';/, '')
    .replace(/import [\s\S]*?from '~\/utils\/dashboardArt';/, '')
    .replace(/import [\s\S]*?from '~\/utils\/browseCards';/, '')
    .replace(/import [\s\S]*?from '~\/utils\/navItems';/, '')
    .replace(/import [\s\S]*?from '~\/utils\/readingPace';/, '');
  const code = transformSync(source, { loader: 'ts', format: 'cjs' }).code;
  const module = { exports: {} as typeof import('./userSettings') };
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
    defaultFontFamily,
    defaultThemePreference,
    normalizeFavoriteThemes,
    normalizeThemePreference,
    defaultDashboardSettings,
    isReadingGoal,
    normalizeDashboardSettings,
    normalizeBrowseCardArt,
    NAVIGATION_LAYOUTS,
    DEFAULT_WORDS_PER_MINUTE,
    normalizeWordsPerMinute,
    useDebounceFn: () => () => {},
    ...globals,
  });
  return module.exports.useUserSettingsStore(createPinia());
}
