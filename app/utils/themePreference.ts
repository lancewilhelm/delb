import themes from '../assets/json/themes.json';

export const themeNamePattern = /^[a-zA-Z0-9_-]+$/;

const knownThemeNames = new Set<string>([
  'custom',
  ...themes.map((theme) => theme.name),
]);

export function isKnownThemeName(value: unknown): value is string {
  return (
    typeof value === 'string' &&
    themeNamePattern.test(value) &&
    knownThemeNames.has(value)
  );
}

export interface ThemePreference {
  mode: 'fixed' | 'system';
  fixed: string;
  light: string;
  dark: string;
}

export function defaultThemePreference(): ThemePreference {
  return {
    mode: 'system',
    fixed: 'guage_light',
    light: 'guage_light',
    dark: 'guage_dark',
  };
}

export function normalizeThemePreference(
  value: unknown,
  legacy?: unknown,
): ThemePreference {
  const defaults = defaultThemePreference();
  if (typeof legacy === 'string' && legacy) {
    return isKnownThemeName(legacy)
      ? { ...defaults, mode: 'fixed', fixed: legacy }
      : defaults;
  }
  if (!value || typeof value !== 'object') return defaults;
  const source = value as Record<string, unknown>;
  const theme = (name: unknown, fallback: string) =>
    isKnownThemeName(name) ? name : fallback;
  return {
    mode: source.mode === 'fixed' ? 'fixed' : 'system',
    fixed: theme(source.fixed, defaults.fixed),
    light: theme(source.light, defaults.light),
    dark: theme(source.dark, defaults.dark),
  };
}

export function normalizeFavoriteThemes(value: unknown): string[] {
  if (!Array.isArray(value)) return [];
  const seen = new Set<string>();
  const normalized: string[] = [];
  for (const item of value) {
    if (!isKnownThemeName(item) || seen.has(item)) continue;
    seen.add(item);
    normalized.push(item);
  }
  return normalized;
}

export function resolveTheme(
  preference: ThemePreference,
  dark: boolean,
): string {
  return preference.mode === 'fixed'
    ? preference.fixed
    : dark
      ? preference.dark
      : preference.light;
}
