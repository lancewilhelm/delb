import { cfiFromPoint, sectionBase } from './cfi';
import { entryUrl, type Publication } from './publication';

export type SearchResult = {
  section: number;
  startCfi: string;
  endCfi: string;
  /** Context before the match, starting with an ellipsis when it was cut. */
  before: string;
  match: string;
  after: string;
};

/** Where the next batch of a search starts. */
export type SearchCursor = {
  section: number;
  /** Position in the section's searched text. */
  offset: number;
};

const CONTEXT_CHARS = 48;

/** Lowercase and strip accents, keeping one output character per input. */
export function foldForSearch(text: string): string {
  let out = '';
  for (const ch of text) {
    const base = ch.normalize('NFD').replace(/[̀-ͯ]/g, '');
    const folded = (base.length === 1 ? base : ch).toLowerCase();
    // Keep the string aligned with the source: one UTF-16 unit per unit.
    out += folded.length === ch.length ? folded : ch;
  }
  return out;
}

/** Fetch and parse a section without drawing it, or null if it is missing. */
export async function loadSection(
  publication: Publication,
  baseUrl: string,
  index: number,
  signal?: AbortSignal,
): Promise<Document | null> {
  const res = await fetch(
    entryUrl(baseUrl, publication.sections[index]!.path),
    { signal, credentials: 'same-origin' },
  );
  if (!res.ok) return null;
  return parseSection(await res.text(), res.headers.get('content-type') ?? '');
}

export function parseSection(text: string, mediaType: string): Document {
  const parser = new DOMParser();
  if (mediaType.includes('xhtml') || mediaType.includes('xml')) {
    const doc = parser.parseFromString(text, 'application/xhtml+xml');
    if (!doc.getElementsByTagName('parsererror').length) return doc;
  }
  return parser.parseFromString(text, 'text/html');
}

const BLOCKS = new Set([
  'address',
  'article',
  'aside',
  'blockquote',
  'body',
  'br',
  'dd',
  'div',
  'dl',
  'dt',
  'figcaption',
  'figure',
  'footer',
  'h1',
  'h2',
  'h3',
  'h4',
  'h5',
  'h6',
  'header',
  'hr',
  'li',
  'main',
  'nav',
  'ol',
  'p',
  'pre',
  'section',
  'table',
  'td',
  'th',
  'tr',
  'ul',
]);

/** The nearest block-level ancestor, so that paragraphs stay apart. */
function blockOf(node: Node): Element | null {
  for (let el = node.parentElement; el; el = el.parentElement) {
    if (BLOCKS.has(el.localName.toLowerCase())) return el;
  }
  return null;
}

/**
 * The context on one side of a match. It stops at the edge of the paragraph
 * and otherwise at a word boundary, with an ellipsis where it was cut.
 */
export function snippetSide(
  text: string,
  side: 'before' | 'after',
  atEdge: boolean,
): string {
  const nl = side === 'before' ? text.lastIndexOf('\n') : text.indexOf('\n');
  let part = text;
  let whole = atEdge;
  if (nl >= 0) {
    part = side === 'before' ? text.slice(nl + 1) : text.slice(0, nl);
    whole = true;
  }
  const flat = part.replace(/\s+/g, ' ');
  if (side === 'before') {
    if (whole) return flat.trimStart();
    const space = flat.indexOf(' ');
    return `…${(space >= 0 ? flat.slice(space + 1) : flat).trimStart()}`;
  }
  if (whole) return flat.trimEnd();
  const space = flat.lastIndexOf(' ');
  return `${(space >= 0 ? flat.slice(0, space) : flat).trimEnd()}…`;
}

function collectText(doc: Document): Text[] {
  const out: Text[] = [];
  const root = doc.querySelector('body') ?? doc.documentElement;
  const walker = doc.createTreeWalker(root, NodeFilter.SHOW_TEXT, {
    acceptNode(node) {
      const parent = node.parentElement?.localName.toLowerCase();
      return parent === 'script' || parent === 'style'
        ? NodeFilter.FILTER_REJECT
        : NodeFilter.FILTER_ACCEPT;
    },
  });
  for (let n = walker.nextNode(); n; n = walker.nextNode()) out.push(n as Text);
  return out;
}

/**
 * Search every section of the book for `query`, in reading order. Results
 * arrive one section at a time, so the first matches show quickly. After
 * `limit` results, it returns the place of the next match, from which another
 * call can continue. It returns null when there are no more matches.
 */
export async function* searchPublication(
  publication: Publication,
  baseUrl: string,
  query: string,
  signal: AbortSignal,
  { limit = 500, from }: { limit?: number; from?: SearchCursor | null } = {},
): AsyncGenerator<SearchResult[], SearchCursor | null> {
  const needle = foldForSearch(query.trim());
  if (!needle) return null;
  let count = 0;
  for (
    let index = from?.section ?? 0;
    index < publication.sections.length;
    index++
  ) {
    if (signal.aborted) return null;
    const section = publication.sections[index]!;
    const doc = await loadSection(publication, baseUrl, index, signal);
    if (!doc) continue;
    const nodes = collectText(doc);
    const starts: number[] = [];
    let joined = '';
    let lastBlock: Element | null = null;
    for (const node of nodes) {
      // A line break between blocks keeps a match or a snippet from running
      // two paragraphs together.
      const block = blockOf(node);
      if (joined && block !== lastBlock) joined += '\n';
      lastBlock = block;
      starts.push(joined.length);
      joined += node.data;
    }
    const haystack = foldForSearch(joined);
    const locate = (pos: number, preferEnd: boolean) => {
      let lo = 0;
      let hi = nodes.length - 1;
      while (lo < hi) {
        const mid = (lo + hi + 1) >> 1;
        if (starts[mid]! < pos || (!preferEnd && starts[mid] === pos)) lo = mid;
        else hi = mid - 1;
      }
      return { node: nodes[lo]!, offset: pos - starts[lo]! };
    };
    const base = sectionBase(publication.spineStep, index, section.idref);
    const found: SearchResult[] = [];
    for (
      let at = haystack.indexOf(
        needle,
        index === from?.section ? from.offset : 0,
      );
      at >= 0;
      at = haystack.indexOf(needle, at + needle.length)
    ) {
      if (count >= limit) {
        if (found.length) yield found;
        return { section: index, offset: at };
      }
      const start = locate(at, false);
      const end = locate(at + needle.length, true);
      const first = Math.max(0, at - CONTEXT_CHARS);
      const to = Math.min(joined.length, at + needle.length + CONTEXT_CHARS);
      found.push({
        section: index,
        startCfi: cfiFromPoint(base, start.node, start.offset),
        endCfi: cfiFromPoint(base, end.node, end.offset),
        before: snippetSide(joined.slice(first, at), 'before', first === 0),
        match: joined.slice(at, at + needle.length),
        after: snippetSide(
          joined.slice(at + needle.length, to),
          'after',
          to === joined.length,
        ),
      });
      count += 1;
    }
    if (found.length) yield found;
  }
  return null;
}
