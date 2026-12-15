import { cfiFromPoint, sectionBase } from './cfi';
import { entryUrl, type Publication } from './publication';

export type SearchResult = {
  section: number;
  startCfi: string;
  endCfi: string;
  before: string;
  match: string;
  after: string;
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

function parseSection(text: string, mediaType: string): Document {
  const parser = new DOMParser();
  if (mediaType.includes('xhtml') || mediaType.includes('xml')) {
    const doc = parser.parseFromString(text, 'application/xhtml+xml');
    if (!doc.getElementsByTagName('parsererror').length) return doc;
  }
  return parser.parseFromString(text, 'text/html');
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
 * arrive one section at a time, so the first matches show quickly.
 */
export async function* searchPublication(
  publication: Publication,
  baseUrl: string,
  query: string,
  signal: AbortSignal,
  limit = 500,
): AsyncGenerator<SearchResult[]> {
  const needle = foldForSearch(query.trim());
  if (!needle) return;
  let count = 0;
  for (let index = 0; index < publication.sections.length; index++) {
    if (signal.aborted || count >= limit) return;
    const section = publication.sections[index]!;
    const res = await fetch(entryUrl(baseUrl, section.path), {
      signal,
      credentials: 'same-origin',
    });
    if (!res.ok) continue;
    const doc = parseSection(
      await res.text(),
      res.headers.get('content-type') ?? '',
    );
    const nodes = collectText(doc);
    const starts: number[] = [];
    let joined = '';
    for (const node of nodes) {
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
      let at = haystack.indexOf(needle);
      at >= 0 && count < limit;
      at = haystack.indexOf(needle, at + needle.length)
    ) {
      const start = locate(at, false);
      const end = locate(at + needle.length, true);
      found.push({
        section: index,
        startCfi: cfiFromPoint(base, start.node, start.offset),
        endCfi: cfiFromPoint(base, end.node, end.offset),
        before: joined
          .slice(Math.max(0, at - CONTEXT_CHARS), at)
          .replace(/\s+/g, ' ')
          .trimStart(),
        match: joined.slice(at, at + needle.length),
        after: joined
          .slice(at + needle.length, at + needle.length + CONTEXT_CHARS)
          .replace(/\s+/g, ' ')
          .trimEnd(),
      });
      count += 1;
    }
    if (found.length) yield found;
  }
}
