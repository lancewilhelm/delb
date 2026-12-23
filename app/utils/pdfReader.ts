import type { PDFDocumentProxy } from 'pdfjs-dist';
import { foldForSearch, snippetSide } from './epub/search';
import { selectedText } from './textSelection';

export type PdfOutlineEntry = {
  key: string;
  label: string;
  depth: number;
  /** First page of the entry, or null when its destination is missing. */
  page: number | null;
};

export type PdfSearchResult = {
  page: number;
  /** Which match on the page this is, counting from 0. */
  occurrence: number;
  before: string;
  match: string;
  after: string;
};

/** The name of the CSS highlight that marks the current search match. */
export const PDF_SEARCH_HIGHLIGHT = 'delb-pdf-search';

const CONTEXT_CHARS = 48;
const MAX_OUTLINE_ENTRIES = 1000;

type OutlineNode = {
  title: string;
  dest: string | unknown[] | null;
  items: OutlineNode[];
};

/**
 * The page that a spread starts on. A two-page spread keeps the first page
 * alone, like a book's cover, and then pairs even pages with the next odd
 * page.
 */
export function spreadStart(page: number, double: boolean): number {
  if (!double || page <= 1) return Math.max(1, page);
  return page % 2 === 0 ? page : page - 1;
}

/** The pages of the spread that holds `page`. */
export function spreadPages(
  page: number,
  pageCount: number,
  double: boolean,
): number[] {
  const first = spreadStart(page, double);
  if (!double || first === 1 || first + 1 > pageCount) return [first];
  return [first, first + 1];
}

/**
 * The text of a page as the reader searches it. Each text item adds its
 * string, and an item that ends a line adds a space. The text layer that
 * pdf.js draws follows the same order, so a match's position in this string
 * is also its position in the layer.
 */
export function pageSearchText(
  items: ReadonlyArray<{ str?: string; hasEOL?: boolean }>,
): string {
  let text = '';
  for (const item of items) {
    if (typeof item.str !== 'string') continue;
    text += item.str;
    if (item.hasEOL) text += ' ';
  }
  return text;
}

/** Every match of a folded needle in a folded haystack. */
function matchOffsets(haystack: string, needle: string): number[] {
  const out: number[] = [];
  for (
    let at = haystack.indexOf(needle);
    at >= 0;
    at = haystack.indexOf(needle, at + needle.length)
  ) {
    out.push(at);
  }
  return out;
}

/** Flatten the PDF outline and resolve each entry to a page number. */
export async function loadPdfOutline(
  pdf: PDFDocumentProxy,
): Promise<PdfOutlineEntry[]> {
  const outline = (await pdf.getOutline().catch(() => null)) as
    OutlineNode[] | null;
  if (!outline?.length) return [];
  const flat: Array<{ node: OutlineNode; depth: number }> = [];
  const walk = (nodes: OutlineNode[], depth: number) => {
    for (const node of nodes) {
      if (flat.length >= MAX_OUTLINE_ENTRIES) return;
      flat.push({ node, depth });
      if (node.items?.length) walk(node.items, depth + 1);
    }
  };
  walk(outline, 0);
  return Promise.all(
    flat.map(async ({ node, depth }, index) => ({
      key: String(index),
      label: node.title?.trim() || 'Untitled',
      depth,
      page: await resolveDestination(pdf, node.dest),
    })),
  );
}

async function resolveDestination(
  pdf: PDFDocumentProxy,
  dest: OutlineNode['dest'],
): Promise<number | null> {
  try {
    const explicit =
      typeof dest === 'string' ? await pdf.getDestination(dest) : dest;
    const target = Array.isArray(explicit) ? explicit[0] : null;
    if (typeof target === 'number') return target + 1;
    if (target && typeof target === 'object') {
      return (
        (await pdf.getPageIndex(
          target as Parameters<typeof pdf.getPageIndex>[0],
        )) + 1
      );
    }
  } catch {
    // A broken destination leaves the entry without a page.
  }
  return null;
}

/**
 * Search every page for `query`, in page order. Results arrive a few pages
 * at a time, so the first matches show quickly in a long document.
 */
export async function* searchPdf(
  pdf: PDFDocumentProxy,
  query: string,
  signal: AbortSignal,
  limit = 500,
): AsyncGenerator<PdfSearchResult[]> {
  const needle = foldForSearch(query.trim());
  if (!needle) return;
  let count = 0;
  let batch: PdfSearchResult[] = [];
  for (let page = 1; page <= pdf.numPages; page++) {
    if (signal.aborted || count >= limit) break;
    const proxy = await pdf.getPage(page);
    const content = await proxy.getTextContent();
    proxy.cleanup();
    const text = pageSearchText(content.items as Array<{ str?: string }>);
    const offsets = matchOffsets(foldForSearch(text), needle);
    offsets.forEach((at, occurrence) => {
      if (count >= limit) return;
      const from = Math.max(0, at - CONTEXT_CHARS);
      const to = Math.min(text.length, at + needle.length + CONTEXT_CHARS);
      batch.push({
        page,
        occurrence,
        before: snippetSide(text.slice(from, at), 'before', from === 0),
        match: text.slice(at, at + needle.length),
        after: snippetSide(
          text.slice(at + needle.length, to),
          'after',
          to === text.length,
        ),
      });
      count += 1;
    });
    if (batch.length && (page % 10 === 0 || batch.length >= 20)) {
      yield batch;
      batch = [];
    }
  }
  if (batch.length && !signal.aborted) yield batch;
}

/**
 * The range of one match inside a page's text layer. The layer holds one
 * text node per text item and a line break after each item that ends a
 * line, in the same order as `pageSearchText`.
 */
export function textLayerRange(
  layer: HTMLElement,
  query: string,
  occurrence: number,
): Range | null {
  const needle = foldForSearch(query.trim());
  if (!needle) return null;
  const at = matchOffsets(foldForSearch(layerText(layer).text), needle)[
    occurrence
  ];
  return at == null ? null : layerRange(layer, at, at + needle.length);
}

function layerText(layer: HTMLElement) {
  const walker = layer.ownerDocument.createTreeWalker(
    layer,
    NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT,
  );
  const parts: Array<{ node: Text; start: number }> = [];
  let text = '';
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    if (node.nodeType === Node.TEXT_NODE) {
      parts.push({ node: node as Text, start: text.length });
      text += (node as Text).data;
    } else if ((node as Element).localName === 'br') {
      text += ' ';
    }
  }
  return { text, parts };
}

/** The offsets of a selection in a text layer, or null if it leaves the page. */
export function layerOffsets(
  layer: HTMLElement,
  range: Range,
): { from: number; to: number; length: number } | null {
  const ends = selectedText(range);
  if (!ends) return null;
  const { text, parts } = layerText(layer);
  const offsetOf = ([node, offset]: [Text, number]) => {
    const part = parts.find((item) => item.node === node);
    return part && part.start + offset;
  };
  const from = offsetOf(ends.start);
  const to = offsetOf(ends.end);
  return from == null || to == null ? null : { from, to, length: text.length };
}

/** The range between two offsets in a text layer. */
export function layerRange(
  layer: HTMLElement,
  from: number,
  to: number,
): Range | null {
  const { parts } = layerText(layer);
  if (!parts.length) return null;
  const locate = (pos: number, end: boolean) => {
    let found = parts[0]!;
    for (const part of parts) {
      if (part.start > pos || (end && part.start === pos && pos > 0)) break;
      found = part;
    }
    return {
      node: found.node,
      offset: Math.min(found.node.data.length, Math.max(0, pos - found.start)),
    };
  };
  const start = locate(from, false);
  const end = locate(to, true);
  const range = layer.ownerDocument.createRange();
  range.setStart(start.node, start.offset);
  range.setEnd(end.node, end.offset);
  return range;
}
