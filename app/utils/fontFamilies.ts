export const fontFamilies = [
  ['Allo', 'sans-serif'],
  ['Fira Code', 'monospace'],
  ['Geist', 'sans-serif'],
  ['IBM Plex Mono', 'monospace'],
  ['Inter', 'sans-serif'],
  ['Katagami Text', 'sans-serif'],
  ['Montserrat', 'sans-serif'],
  ['Noto Serif', 'serif'],
  ['Nunito', 'sans-serif'],
  ['Paper Mono', 'monospace'],
  ['Poppins', 'sans-serif'],
  ['PT Serif', 'serif'],
  ['Roboto Mono', 'monospace'],
] as const;

export type FontFamily = (typeof fontFamilies)[number][0];
export const fontFamilyOptions = fontFamilies.map(([family]) => family);
export const defaultFontFamily: FontFamily = 'Nunito';

export const bookTitleFonts = ['interface', 'PT Serif', 'Noto Serif'] as const;
export type BookTitleFont = (typeof bookTitleFonts)[number];

export function normalizeBookTitleFont(value: unknown): BookTitleFont {
  return bookTitleFonts.find((font) => font === value) ?? 'interface';
}
