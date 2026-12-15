export type ReaderFlow = 'paginated' | 'scrolled';
export type ReaderFontFamily = 'publisher' | 'serif' | 'sans';
export type ReaderTextAlign = 'publisher' | 'start' | 'justify';
export type ReaderPageWidth = 'narrow' | 'medium' | 'wide' | 'full';

export type ReaderTypography = {
  /** Percent of the book's base font size. */
  fontSize: number;
  /** Percent of the font size. */
  lineHeight: number;
  fontFamily: ReaderFontFamily;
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
  /** Viewports at least this wide show two columns in paginated flow. */
  minSpreadWidth: number;
}): PageLayout {
  const compact = opts.width < 600;
  const margin = compact ? 16 : 32;
  const padTop = compact ? 20 : 36;
  const padBottom = compact ? 24 : 40;
  const em = 16 * (Math.max(50, opts.fontSize) / 100);
  const maxLine =
    (LINE_LENGTH_EM[opts.pageWidth] ?? LINE_LENGTH_EM.medium) * em;
  const columns =
    opts.flow === 'paginated' && opts.width >= opts.minSpreadWidth ? 2 : 1;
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

const FONT_STACKS: Record<Exclude<ReaderFontFamily, 'publisher'>, string> = {
  serif:
    "Charter, 'Bitstream Charter', 'Iowan Old Style', 'Sitka Text', Cambria, 'Noto Serif', Georgia, serif",
  sans: "system-ui, -apple-system, 'Segoe UI', Roboto, 'Noto Sans', 'Helvetica Neue', Arial, sans-serif",
};

/** The stylesheet that the reader adds to each section document. */
export function buildSectionCss(
  type: ReaderTypography,
  layout: PageLayout,
): string {
  const { colors } = type;
  const contentHeight = layout.height - layout.padTop - layout.padBottom;
  const rules: string[] = [];

  rules.push(`html {
  -webkit-text-size-adjust: none;
  text-size-adjust: none;
  font-size: ${type.fontSize}% !important;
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
::highlight(delb-search) { background-color: ${type.highlight}; color: inherit; }`);

  rules.push(`body, p, li, blockquote, dd, dt, div, span, td, th {
  line-height: ${type.lineHeight / 100} !important;
}`);

  if (type.fontFamily !== 'publisher') {
    rules.push(`body { font-family: ${FONT_STACKS[type.fontFamily]} !important; }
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
