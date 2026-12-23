import { HIGHLIGHT_COLORS } from '../readerMarks';
export type ReaderFlow = 'paginated' | 'scrolled';
export type ReaderFontFamily = 'charis' | 'literata' | 'geist' | 'publisher';
export type ReaderSpacing = 'compact' | 'normal' | 'relaxed';
export type ReaderColumns = 'single' | 'double';
export type ReaderTextAlign = 'publisher' | 'start' | 'justify';
export type ReaderPageWidth = 'narrow' | 'medium' | 'wide' | 'full';

export type ReaderTypography = {
  /** Percent of the reader's base font size, which is 18px at 100. */
  fontSize: number;
  spacing: ReaderSpacing;
  fontFamily: ReaderFontFamily;
  /** @font-face rules for the bundled typefaces. */
  fontFaces?: string;
  textAlign: ReaderTextAlign;
  colors: { bg: string; text: string; link: string };
  /** Replace the book's own text and background colors, for dark themes. */
  forceColors: boolean;
  /** Highlight color for search matches. */
  highlight: string;
};

export type PageLayout = {
  flow: ReaderFlow;
  /** Size of the visible page area (the iframe viewport for one page). */
  width: number;
  height: number;
  /** Columns per page: 2 shows a spread on wide screens. */
  columns: number;
  columnWidth: number;
  /** Gap between columns. Half of it is the side margin of each page. */
  gap: number;
  padTop: number;
  padBottom: number;
};

/** The reader's base font size at 100%, in CSS pixels. */
const BASE_FONT_PX = 18;

/** Line height of each spacing choice, as a multiple of the font size. */
const LINE_HEIGHTS: Record<ReaderSpacing, number> = {
  compact: 1.35,
  normal: 1.55,
  relaxed: 1.8,
};

/** Maximum line length, in ems of the reader's font size. */
const LINE_LENGTH_EM: Record<ReaderPageWidth, number> = {
  narrow: 30,
  medium: 38,
  wide: 48,
  full: Infinity,
};

export function computePageLayout(opts: {
  flow: ReaderFlow;
  width: number;
  height: number;
  fontSize: number;
  pageWidth: ReaderPageWidth;
  columns: ReaderColumns;
  /** Viewports at least this wide can show two columns in paginated flow. */
  minSpreadWidth: number;
}): PageLayout {
  const compact = opts.width < 600;
  const columns =
    opts.flow === 'paginated' &&
    opts.columns === 'double' &&
    opts.width >= opts.minSpreadWidth
      ? 2
      : 1;
  // Side margins grow with the window, so a spread keeps a clear gutter.
  const margin = compact
    ? 22
    : Math.round(Math.min(80, Math.max(32, opts.width * 0.045)));
  const padTop = compact ? 24 : 40;
  const padBottom = compact ? 28 : 44;
  const em = BASE_FONT_PX * (Math.max(50, opts.fontSize) / 100);
  const maxLine =
    (LINE_LENGTH_EM[opts.pageWidth] ?? LINE_LENGTH_EM.medium) * em;
  // Whole pixels keep the page stride exact: each page is `width` wide.
  const width = Math.max(200, Math.floor(opts.width / columns) * columns);
  const height = Math.max(200, Math.floor(opts.height));
  const slot = width / columns;
  const columnWidth = Math.floor(Math.min(slot - margin * 2, maxLine));
  return {
    flow: opts.flow,
    width,
    height,
    columns,
    columnWidth,
    gap: slot - columnWidth,
    padTop,
    padBottom,
  };
}

export const FONT_STACKS: Record<
  Exclude<ReaderFontFamily, 'publisher'>,
  string
> = {
  charis: "'Charis SIL', Charter, 'Bitstream Charter', Georgia, serif",
  literata: "'Literata Variable', Literata, Georgia, serif",
  geist: "Geist, system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif",
};

/** The stylesheet that the reader adds to each section document. */
export function buildSectionCss(
  type: ReaderTypography,
  layout: PageLayout,
): string {
  const { colors } = type;
  const contentHeight = layout.height - layout.padTop - layout.padBottom;
  const rules: string[] = [];
  if (type.fontFaces && type.fontFamily !== 'publisher') {
    rules.push(type.fontFaces);
  }

  rules.push(`html {
  -webkit-text-size-adjust: none;
  text-size-adjust: none;
  font-size: ${(type.fontSize * BASE_FONT_PX) / 16}% !important;
  background: ${colors.bg} !important;
  color: ${colors.text};
  color-scheme: ${type.forceColors ? 'dark' : 'light'};
}`);

  if (layout.flow === 'paginated') {
    rules.push(`html {
  margin: 0 !important;
  width: ${layout.width}px !important;
  height: ${layout.height}px !important;
  max-width: none !important;
  max-height: none !important;
  padding: ${layout.padTop}px ${layout.gap / 2}px ${layout.padBottom}px !important;
  box-sizing: border-box !important;
  overflow: hidden !important;
  column-width: ${layout.columnWidth}px !important;
  column-gap: ${layout.gap}px !important;
  column-fill: auto !important;
  touch-action: pan-y pinch-zoom;
}
body {
  max-height: none !important;
  overflow: visible !important;
}
img, svg, video, canvas, table, figure, image {
  break-inside: avoid;
}
img, svg, video, canvas {
  max-width: 100% !important;
  max-height: ${contentHeight}px !important;
  object-fit: contain;
  box-sizing: border-box;
}`);
  } else {
    rules.push(`html {
  margin: 0 !important;
  padding: ${layout.padTop}px ${layout.gap / 2}px ${layout.padBottom * 2}px !important;
  overflow-x: hidden !important;
  overflow-y: auto !important;
}
body {
  max-width: ${layout.columnWidth}px !important;
  margin-left: auto !important;
  margin-right: auto !important;
}
img, svg, video, canvas {
  max-width: 100% !important;
  max-height: ${Math.round(layout.height * 0.9)}px !important;
  object-fit: contain;
  box-sizing: border-box;
}`);
  }

  rules.push(`body { color: inherit; }
a:link, a:visited { color: ${colors.link}; }
pre { white-space: pre-wrap !important; word-wrap: break-word; }
table { max-width: 100%; }
${Object.entries(HIGHLIGHT_COLORS)
  .map(
    ([id, { rgb }]) =>
      `::highlight(delb-mark-${id}) { background-color: rgb(${rgb} / 0.38); color: inherit; }`,
  )
  .join('\n')}
::highlight(delb-search) { background-color: ${type.highlight}; color: inherit; }`);

  rules.push(`body, p, li, blockquote, dd, dt, div, span, td, th {
  line-height: ${LINE_HEIGHTS[type.spacing] ?? LINE_HEIGHTS.normal} !important;
}`);

  if (type.fontFamily !== 'publisher') {
    rules.push(`body {
  font-family: ${FONT_STACKS[type.fontFamily]} !important;
  font-kerning: normal;
  font-variant-ligatures: common-ligatures;
}
body *:not(code):not(pre):not(kbd):not(samp):not(tt):not(var):not(math):not(math *) {
  font-family: inherit !important;
}`);
  }

  if (type.textAlign === 'justify') {
    rules.push(`p, li, blockquote, dd {
  text-align: justify !important;
  hyphens: auto;
  -webkit-hyphens: auto;
}`);
  } else if (type.textAlign === 'start') {
    rules.push(`p, li, blockquote, dd {
  text-align: start !important;
  hyphens: manual;
  -webkit-hyphens: manual;
}`);
  }

  if (type.forceColors) {
    rules.push(`body, body *:not(img):not(svg):not(svg *):not(video):not(canvas) {
  color: inherit !important;
  background-color: transparent !important;
  border-color: color-mix(in srgb, currentColor 30%, transparent) !important;
}
body a:link, body a:visited, body a * { color: ${colors.link} !important; }`);
  }

  return rules.join('\n');
}
