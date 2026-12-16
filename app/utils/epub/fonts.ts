// The typefaces that the reader bundles. Each book section is its own
// document, so the reader adds these @font-face rules to every section, and
// once to the page for the previews in the settings panel. The files are
// served from the app's own origin, which the section CSP allows.
import charis400Italic from '@fontsource/charis-sil/400-italic.css?inline';
import charis400 from '@fontsource/charis-sil/400.css?inline';
import charis700Italic from '@fontsource/charis-sil/700-italic.css?inline';
import charis700 from '@fontsource/charis-sil/700.css?inline';
import literataItalic from '@fontsource-variable/literata/opsz-italic.css?inline';
import literata from '@fontsource-variable/literata/opsz.css?inline';
import geist400Italic from '@fontsource/geist/latin-400-italic.css?inline';
import geist400 from '@fontsource/geist/latin-400.css?inline';
import geist600 from '@fontsource/geist/latin-600.css?inline';
import geist700 from '@fontsource/geist/latin-700.css?inline';

export const READER_FONT_FACES = [
  charis400,
  charis400Italic,
  charis700,
  charis700Italic,
  literata,
  literataItalic,
  geist400,
  geist400Italic,
  geist600,
  geist700,
].join('\n');

let installed = false;

/** Add the reader's @font-face rules to the page, once. */
export function installReaderFonts() {
  if (installed || typeof document === 'undefined') return;
  installed = true;
  const style = document.createElement('style');
  style.dataset.readerFonts = '';
  style.textContent = READER_FONT_FACES;
  document.head.append(style);
}
