/** A quote that a reader highlighted in the book. */
export type Highlight = {
  id: string;
  text: string;
  location: string;
  /** The place of the words, from `epubAnchor` or `pdfAnchor`. */
  anchor: string;
  color: HighlightColor | '';
  note: string;
  progress: number | null;
  createdAt: string;
};

export type Bookmark = {
  id: string;
  location: string;
  label: string;
  progress: number;
  createdAt: string;
};

/** Selected words, ready to highlight or look up. */
export type Selected = {
  text: string;
  /** Null when the words cannot be highlighted, such as across two PDF pages. */
  place: { anchor: string; progress: number } | null;
};

export type HighlightColor = 'yellow' | 'green' | 'blue' | 'pink';

export const HIGHLIGHT_COLORS: Record<
  HighlightColor,
  { label: string; rgb: string }
> = {
  yellow: { label: 'Yellow', rgb: '250 204 21' },
  green: { label: 'Green', rgb: '74 222 128' },
  blue: { label: 'Blue', rgb: '96 165 250' },
  pink: { label: 'Pink', rgb: '244 114 182' },
};

export const highlightName = (color: Highlight['color']) =>
  `delb-mark-${color || 'yellow'}`;

export function epubAnchor(startCfi: string, endCfi: string): string {
  return `${startCfi}\n${endCfi}`;
}

export function parseEpubAnchor(anchor: string): [string, string] | null {
  const [start, end] = anchor.split('\n');
  return start?.startsWith('epubcfi(') && end?.startsWith('epubcfi(')
    ? [start, end]
    : null;
}

/** Character offsets in the text layer of a page. */
export type PdfAnchor = { page: number; from: number; to: number };

export function pdfAnchor({ page, from, to }: PdfAnchor): string {
  return `pdf:${page}:${from}-${to}`;
}

export function parsePdfAnchor(anchor: string): PdfAnchor | null {
  const match = /^pdf:([1-9]\d*):(\d+)-(\d+)$/.exec(anchor);
  return match
    ? { page: Number(match[1]), from: Number(match[2]), to: Number(match[3]) }
    : null;
}

export function pdfBookmark(page: number): string {
  return `pdf:${page}`;
}

export function parsePdfBookmark(location: string): number | null {
  const match = /^pdf:([1-9]\d*)$/.exec(location);
  return match ? Number(match[1]) : null;
}

/**
 * Whether two passages have the same words. Line breaks and soft hyphens
 * differ between a selection and the text of the document.
 */
export function sameWords(a: string, b: string): boolean {
  const plain = (text: string) => text.replace(/[\s\u00ad]+/g, '');
  return plain(a) === plain(b);
}

/** Where the reader opens a passage that was highlighted in it. */
export function readerLink(
  bookId: string,
  { id, anchor }: Pick<Highlight, 'id' | 'anchor'>,
) {
  const format = anchor.startsWith('pdf:') ? 'pdf' : 'epub';
  return {
    path: `/books/${encodeURIComponent(bookId)}/read`,
    query: { format, quote: id },
  };
}

/** Highlights and their notes as Markdown quotes. */
export function highlightsAsMarkdown(
  title: string,
  highlights: Pick<Highlight, 'text' | 'note' | 'location'>[],
): string {
  const entries = highlights.map(({ text, note, location }) =>
    [
      text.replace(/^/gm, '> '),
      ...(location ? [`— ${location}`] : []),
      ...(note ? [note] : []),
    ].join('\n\n'),
  );
  return `${[`# ${title}`, ...entries].join('\n\n')}\n`;
}
