import type { ReaderTheme } from '~/stores/userSettings';
import { relativeLuminance } from '~/utils/appearanceContrast';

export type ReaderThemeId = Exclude<ReaderTheme, 'system'>;

export type ReaderPalette = {
  bg: string;
  text: string;
  link: string;
  /** Dark palettes replace the book's own text and background colors. */
  dark: boolean;
};

export const READER_THEMES: Record<
  ReaderThemeId,
  { label: string; palette: ReaderPalette | null }
> = {
  light: {
    label: 'Light',
    palette: { bg: '#ffffff', text: '#1c1c1c', link: '#1d4ed8', dark: false },
  },
  sepia: {
    label: 'Sepia',
    palette: { bg: '#f5ecd9', text: '#3d3024', link: '#8a4a12', dark: false },
  },
  gray: {
    label: 'Gray',
    palette: { bg: '#1f1f1f', text: '#d8d8d8', link: '#93c5fd', dark: true },
  },
  shadow: {
    label: 'Shadow',
    palette: { bg: '#000000', text: '#e2e2e2', link: '#c8c8c8', dark: true },
  },
  app: { label: 'Delb', palette: null },
};

export function readerThemeId(theme: ReaderTheme | undefined): ReaderThemeId {
  return theme && theme !== 'system' && theme in READER_THEMES ? theme : 'app';
}

/** The palette of a reader theme. The Delb theme follows the app's colors. */
export function readerPalette(theme: ReaderTheme | undefined): ReaderPalette {
  const preset = READER_THEMES[readerThemeId(theme)].palette;
  if (preset) return preset;
  const styles = getComputedStyle(document.documentElement);
  const read = (name: string, fallback: string) =>
    styles.getPropertyValue(name).trim() || fallback;
  const bg = read('--bg-color', '#ffffff');
  return {
    bg,
    text: read('--text-color', '#1c1c1c'),
    link: read('--main-color', '#1d4ed8'),
    dark: relativeLuminance(bg) <= 0.179,
  };
}
