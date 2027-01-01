/**
 * Footnotes that show in a card over the page. EPUB 3 books mark a note and
 * the links to it. Many others do not, so a short numeric link counts as a
 * note reference when its target looks like a note.
 */

const OPS_NS = 'http://www.idpf.org/2007/ops';
const NOTE_KINDS = new Set([
  'footnote',
  'endnote',
  'rearnote',
  'note',
  'doc-footnote',
  'doc-endnote',
]);
const REFERENCE_KINDS = new Set(['noteref', 'doc-noteref']);
const BACKLINK_KINDS = new Set(['backlink', 'referrer', 'doc-backlink']);
/** Such as 12, [3], (4), *, or a dagger. */
const REFERENCE_TEXT = /^[[(]?(?:\d{1,4}|[a-z]|[*†‡§¶]{1,4})[\])]?\.?$/i;
/** An unmarked target longer than this is a passage, not a note. */
const MAX_UNMARKED_CHARS = 3000;

const NOTE_BLOCKS = 'li, p, dd, td, aside';
/** Elements that a card shows. The text of any other element is kept. */
const KEPT = new Set([
  'b',
  'blockquote',
  'br',
  'cite',
  'code',
  'dd',
  'dl',
  'dt',
  'em',
  'i',
  'li',
  'ol',
  'p',
  'q',
  's',
  'small',
  'strong',
  'sub',
  'sup',
  'u',
  'ul',
]);
const DROPPED = new Set(['script', 'style', 'template', 'noscript', 'head']);
/** Blocks of a whole page that a card shows as plain blocks. */
const PLAIN_BLOCKS = new Set([
  'address',
  'article',
  'aside',
  'div',
  'figcaption',
  'figure',
  'footer',
  'header',
  'main',
  'nav',
  'pre',
  'section',
  'table',
  'tr',
]);
const HEADING = /^h[1-6]$/;
const XLINK_NS = 'http://www.w3.org/1999/xlink';
/** Content that a card cannot show faithfully. The link is followed instead. */
const UNSUPPORTED = 'img, svg, table, math, video, audio, iframe, object';

function kinds(el: Element): string[] {
  const type =
    el.getAttributeNS(OPS_NS, 'type') ?? el.getAttribute('epub:type') ?? '';
  return `${type} ${el.getAttribute('role') ?? ''}`
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean);
}

function isKind(el: Element, set: Set<string>) {
  return kinds(el).some((kind) => set.has(kind));
}

/** Whether a link may lead to a note, judged by the link alone. */
export function mayReferToNote(link: Element): boolean {
  if (isKind(link, BACKLINK_KINDS)) return false;
  if (isKind(link, REFERENCE_KINDS)) return true;
  if (link.parentElement && isKind(link.parentElement, REFERENCE_KINDS)) {
    return true;
  }
  return REFERENCE_TEXT.test(link.textContent?.trim() ?? '');
}

/** The note that a fragment points at, or null when it is another place. */
export function findNote(doc: Document, fragment: string): Element | null {
  const target = doc.getElementById(fragment);
  if (!target) return null;
  for (let el: Element | null = target; el; el = el.parentElement) {
    if (isKind(el, NOTE_KINDS))
      return el.querySelector(UNSUPPORTED) ? null : el;
  }
  // A list item holds the whole note, even when the target is a paragraph in
  // it. The target of a contents entry is a heading or a whole section.
  let block: Element | null =
    target.closest('li') ?? target.closest(NOTE_BLOCKS);
  if (!block && target.localName === 'div') block = target;
  // An empty anchor may stand before the note.
  if (!block && !target.textContent?.trim()) {
    const next = target.nextElementSibling;
    if (next?.matches(NOTE_BLOCKS)) block = next;
  }
  if (!block) return null;
  if (block.querySelector(`h1, h2, h3, h4, h5, h6, ${UNSUPPORTED}`)) {
    return null;
  }
  const text = block.textContent?.trim() ?? '';
  if (!text || text.length > MAX_UNMARKED_CHARS) return null;
  // The link back from a note leads into the middle of a paragraph. A note
  // starts at its target.
  if (block.contains(target) && block !== target) {
    const before = doc.createRange();
    before.setStart(block, 0);
    before.setEndBefore(target);
    if (before.toString().trim()) return null;
  }
  // A note says more than its own number.
  return REFERENCE_TEXT.test(text) ? null : block;
}

/** The ids that a link back from the note can lead to. */
function referenceIds(link: Element): Set<string> {
  const near = [link, link.parentElement, ...link.querySelectorAll('[id]')];
  return new Set(near.map((el) => el?.id ?? '').filter(Boolean));
}

function isBacklink(link: Element, ids: Set<string>) {
  const text = link.textContent?.trim() ?? '';
  // The note's own number often links back. It stays, as plain text.
  if (REFERENCE_TEXT.test(text)) return false;
  if (isKind(link, BACKLINK_KINDS)) return true;
  if (!/[\p{L}\p{N}]/u.test(text)) return true;
  const fragment = link.getAttribute('href')?.split('#')[1];
  return fragment != null && ids.has(fragment);
}

/** An image element for a card. An image cannot run scripts. */
export function picture(into: Document, url: string, alt?: string | null) {
  const img = into.createElement('img');
  img.setAttribute('src', url);
  img.setAttribute('alt', alt ?? '');
  return img;
}

/**
 * Copy a note for display in the app's own page. Only the listed elements are
 * created again, without their attributes, so that nothing in the book can
 * style the reader or run in it. `link` is the reference that led to the
 * note; links back to it have no use in a card and are left out.
 *
 * With `pictureUrl`, the copy is of a whole page: it also keeps headings,
 * blocks, and the pictures that `pictureUrl` gives an address for.
 */
export function copyNote(
  note: Node,
  link: Element,
  into: Document,
  pictureUrl?: (src: string) => string | null,
): DocumentFragment {
  const ids = referenceIds(link);
  const out = into.createDocumentFragment();
  const copy = (from: Node, to: Node) => {
    for (const child of Array.from(from.childNodes)) {
      if (child.nodeType === Node.TEXT_NODE) {
        to.appendChild(into.createTextNode((child as Text).data));
        continue;
      }
      if (child.nodeType !== Node.ELEMENT_NODE) continue;
      const el = child as Element;
      const name = el.localName.toLowerCase();
      if (DROPPED.has(name)) continue;
      if (name === 'a' && isBacklink(el, ids)) continue;
      if (!KEPT.has(name)) {
        if (!pictureUrl) {
          copy(el, to);
        } else if (name === 'img' || name === 'image') {
          const src =
            el.getAttribute('src') ??
            el.getAttribute('href') ??
            el.getAttributeNS(XLINK_NS, 'href');
          const url = src && pictureUrl(src);
          if (url) to.appendChild(picture(into, url, el.getAttribute('alt')));
        } else if (HEADING.test(name)) {
          const strong = into.createElement('strong');
          to.appendChild(into.createElement('p')).appendChild(strong);
          copy(el, strong);
        } else if (PLAIN_BLOCKS.has(name)) {
          copy(el, to.appendChild(into.createElement('div')));
        } else {
          copy(el, to);
          // Keep the cells of a table row apart.
          if (name === 'td' || name === 'th') {
            to.appendChild(into.createTextNode(' '));
          }
        }
        continue;
      }
      const made = into.createElement(name);
      to.appendChild(made);
      copy(el, made);
    }
  };
  copy(note, out);
  return out;
}
