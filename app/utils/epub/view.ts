import {
  cfiFromPoint,
  parseCfi,
  resolveCfi,
  sectionBase,
  type CfiPoint,
} from './cfi';
import {
  buildSectionCss,
  computePageLayout,
  type PageLayout,
  type ReaderColumns,
  type ReaderFlow,
  type ReaderPageWidth,
  type ReaderTypography,
} from './layout';
import { copyNote, findNote, mayReferToNote, picture } from './notes';
import {
  createProgressModel,
  entryUrl,
  resolveBookLink,
  type ProgressModel,
  type Publication,
} from './publication';
import { loadSection, parseSection } from './search';
import { countWords } from '../readingPace';
import {
  epubAnchor,
  highlightName,
  parseEpubAnchor,
  sameWords,
  type Highlight,
  type Selected,
} from '../readerMarks';
import { rangeContains, selectedText, watchSelection } from '../textSelection';

export type Relocation = {
  section: number;
  cfi: string;
  /** Book fraction from 0 to 1. */
  fraction: number;
  sectionFraction: number;
  /** Page within the section, in paginated flow. */
  page: number | null;
  pages: number | null;
  /** Words in the section, or 0 when its pages are fixed. */
  words: number;
  atBookStart: boolean;
  atBookEnd: boolean;
  atSectionEnd: boolean;
};

export type ViewTarget =
  | { cfi: string }
  | { fraction: number }
  | { section: number; fragment?: string; at?: 'start' | 'end' };

/** Where something in the book sits, in pixels from the host's corner. */
export type ViewBox = {
  left: number;
  right: number;
  top: number;
  bottom: number;
};

export type NotePreview = {
  /** The link's text, such as 12. */
  label: string;
  content: DocumentFragment;
  /** Where the note is, or null when it is not in the reading order. */
  target: ViewTarget | null;
  /** The address of a linked file that is not in the reading order. */
  url?: string;
  box: ViewBox;
};

export type TapZone = 'prev' | 'next' | 'center';

export type ViewSettings = {
  flow: ReaderFlow;
  pageWidth: ReaderPageWidth;
  columns: ReaderColumns;
  minSpreadWidth: number;
  typography: ReaderTypography;
};

export type EpubViewOptions = ViewSettings & {
  host: HTMLElement;
  publication: Publication;
  baseUrl: string;
  onRelocate(relocation: Relocation): void;
  onTap(zone: TapZone): void;
  /** Return true when the reader page handled the key. */
  onKeydown(event: KeyboardEvent): boolean;
  /** A link to a note, or to a file outside the reading order. */
  onNote(note: NotePreview): void;
  /** The reader selected text, or null when the selection is gone. */
  onSelect(selection: (Selected & { box: ViewBox }) | null): void;
  /** The reader clicked one of the highlights. */
  onHighlight(id: string, box: ViewBox): void;
  /** A link to another part of the book. */
  onBookLink(target: ViewTarget): void;
  onExternalLink(url: string): void;
  onLoading(loading: boolean): void;
  /**
   * The reader turns past the end of a section, or of the book when `next` is
   * null. Return true to stay on the page.
   */
  onSectionEnd(section: number, next: number | null): boolean;
};

type Anchor = { node: Node; offset: number };
type Candidate = { node: Node; start: number; end: number };
type SectionTarget =
  | { at: 'start' | 'end' }
  | { sectionFraction: number }
  | { point: CfiPoint }
  | { fragment: string }
  | { anchor: Anchor };

const XHTML_NS = 'http://www.w3.org/1999/xhtml';
const ATOMIC = new Set([
  'img',
  'svg',
  'video',
  'audio',
  'canvas',
  'math',
  'hr',
]);
const SKIPPED = new Set(['script', 'style', 'head', 'template', 'noscript']);
const SECTION_TIMEOUT_MS = 30_000;

function sleep(ms: number) {
  return new Promise<void>((resolve) => setTimeout(resolve, ms));
}

function prefersReducedMotion() {
  return (
    typeof window !== 'undefined' &&
    window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  );
}

function isEditable(target: EventTarget | null) {
  const el = target as HTMLElement | null;
  if (!el || typeof el.closest !== 'function') return false;
  return Boolean(
    el.closest(
      'input, textarea, select, [contenteditable=""], [contenteditable="true"]',
    ),
  );
}

function loadFrame(frame: HTMLIFrameElement, url: string): Promise<Document> {
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      cleanup();
      reject(new Error('This part of the book took too long to load.'));
    }, SECTION_TIMEOUT_MS);
    const cleanup = () => {
      clearTimeout(timer);
      frame.removeEventListener('load', onLoad);
    };
    const onLoad = () => {
      cleanup();
      const doc = frame.contentDocument;
      if (!doc) reject(new Error('This part of the book could not be opened.'));
      else resolve(doc);
    };
    frame.addEventListener('load', onLoad);
    frame.src = url;
  });
}

function isBrokenDocument(doc: Document) {
  return (
    doc.getElementsByTagName('parsererror').length > 0 ||
    doc.contentType === 'application/json'
  );
}

/** A reader view for one publication, drawn into `host`. */
export class EpubView {
  private readonly opts: EpubViewOptions;
  private settings: ViewSettings;
  private readonly progress: ProgressModel;
  private readonly host: HTMLElement;

  private frame: HTMLIFrameElement | null = null;
  private doc: Document | null = null;
  private styleEl: Element | null = null;
  private words = 0;
  private highlightSelected = false;
  private marks: Highlight[] = [];
  private drawnMarks: { id: string; range: Range }[] = [];
  private rtlBody = false;
  private fixed = false;
  private sectionIndex = -1;
  private layout: PageLayout | null = null;
  private page = 0;
  private pages = 1;
  private candidates: Candidate[] = [];
  private anchor: Anchor | null = null;
  private loadToken = 0;
  private loading = false;
  private destroyed = false;
  private resizeObserver: ResizeObserver | null = null;
  private resizeTimer: ReturnType<typeof setTimeout> | undefined;
  /** The scroll offset that the view set itself, in scrolled flow. */
  private ownScrollTop: number | null = null;
  private reflowTimer: ReturnType<typeof setTimeout> | undefined;
  private scrollFrame = 0;
  private wheelAccum = 0;
  private wheelLockUntil = 0;
  private pointer: { x: number; y: number; t: number; type: string } | null =
    null;
  private detachDoc: (() => void) | null = null;
  private highlightRange: Range | null = null;

  constructor(opts: EpubViewOptions) {
    this.opts = opts;
    this.host = opts.host;
    this.settings = {
      flow: opts.flow,
      pageWidth: opts.pageWidth,
      columns: opts.columns,
      minSpreadWidth: opts.minSpreadWidth,
      typography: opts.typography,
    };
    this.progress = createProgressModel(opts.publication.sections);
    this.host.addEventListener('wheel', this.onWheel, { passive: false });
    window.addEventListener('keydown', this.onWindowKeydown);
    this.resizeObserver = new ResizeObserver(() => {
      clearTimeout(this.resizeTimer);
      this.resizeTimer = setTimeout(() => this.relayout(), 120);
    });
    this.resizeObserver.observe(this.host);
  }

  get publication() {
    return this.opts.publication;
  }

  get currentSection() {
    return this.sectionIndex;
  }

  destroy() {
    this.destroyed = true;
    this.loadToken += 1;
    clearTimeout(this.resizeTimer);
    clearTimeout(this.reflowTimer);
    cancelAnimationFrame(this.scrollFrame);
    this.resizeObserver?.disconnect();
    this.host.removeEventListener('wheel', this.onWheel);
    window.removeEventListener('keydown', this.onWindowKeydown);
    this.detachDoc?.();
    this.frame?.remove();
    this.frame = null;
    this.doc = null;
  }

  /** Open the book at a target, or at the start. */
  async goTo(target: ViewTarget | null): Promise<void> {
    const sections = this.opts.publication.sections;
    if (target && 'cfi' in target) {
      const point = parseCfi(target.cfi);
      const section = point ? this.sectionForPoint(point) : -1;
      if (point && section >= 0) {
        await this.display(section, { point });
        return;
      }
    } else if (target && 'fraction' in target) {
      const { section, sectionFraction } = this.progress.locate(
        target.fraction,
      );
      await this.display(section, { sectionFraction });
      return;
    } else if (target && 'section' in target) {
      if (target.section >= 0 && target.section < sections.length) {
        await this.display(
          target.section,
          target.fragment
            ? { fragment: target.fragment }
            : { at: target.at ?? 'start' },
        );
        return;
      }
    }
    const first = sections.findIndex((s) => s.linear);
    await this.display(Math.max(0, first), { at: 'start' });
  }

  /** Change the flow, page width, or typography and keep the position. */
  updateSettings(next: Partial<ViewSettings>) {
    this.settings = { ...this.settings, ...next };
    this.relayout();
  }

  async next() {
    if (this.loading || !this.doc || !this.layout) return;
    if (!this.fixed && this.settings.flow === 'paginated') {
      if (this.page < this.pages - 1) {
        this.setPage(this.page + 1, true);
        return;
      }
    } else if (!this.fixed) {
      const win = this.frame?.contentWindow;
      const el = this.doc.scrollingElement;
      if (win && el && el.scrollTop + el.clientHeight < el.scrollHeight - 2) {
        win.scrollBy({
          top: Math.round(this.layout.height * 0.88),
          behavior: prefersReducedMotion() ? 'auto' : 'smooth',
        });
        return;
      }
    }
    const nextSection = this.progress.nextReadable(this.sectionIndex, 1);
    if (this.opts.onSectionEnd(this.sectionIndex, nextSection)) return;
    if (nextSection != null) await this.display(nextSection, { at: 'start' });
  }

  async prev() {
    if (this.loading || !this.doc || !this.layout) return;
    if (!this.fixed && this.settings.flow === 'paginated') {
      if (this.page > 0) {
        this.setPage(this.page - 1, true);
        return;
      }
    } else if (!this.fixed) {
      const win = this.frame?.contentWindow;
      const el = this.doc.scrollingElement;
      if (win && el && el.scrollTop > 2) {
        win.scrollBy({
          top: -Math.round(this.layout.height * 0.88),
          behavior: prefersReducedMotion() ? 'auto' : 'smooth',
        });
        return;
      }
    }
    const prevSection = this.progress.nextReadable(this.sectionIndex, -1);
    if (prevSection != null) await this.display(prevSection, { at: 'end' });
  }

  /**
   * Where an element of the current section sits relative to the reading
   * position: negative or zero when it is at or before it.
   */
  compareFragment(fragment: string): number | null {
    const doc = this.doc;
    const layout = this.layout;
    if (!doc || !layout) return null;
    const el = doc.getElementById(fragment);
    if (!el) return null;
    const rect = el.getBoundingClientRect();
    if (this.fixed) return 0;
    if (this.settings.flow === 'paginated') {
      return Math.floor((rect.left + 1) / layout.width) - this.page;
    }
    // Headings near the top of the view count as current.
    return rect.top - layout.padTop - 4;
  }

  /** Highlight the text between two CFIs in the current section. */
  highlight(startCfi: string, endCfi: string) {
    this.clearHighlight();
    const doc = this.doc;
    const win = this.frame?.contentWindow as
      | (Window & {
          Highlight?: new (...ranges: Range[]) => { priority: number };
          CSS?: { highlights?: Map<string, unknown> };
        })
      | null
      | undefined;
    const range = this.rangeOf(startCfi, endCfi);
    if (!doc || !win || !range) return;
    this.highlightRange = range;
    this.highlightSelected = !(win.Highlight && win.CSS?.highlights);
    if (win.Highlight && win.CSS?.highlights) {
      const found = new win.Highlight(range);
      // A match shows over the reader's own highlights.
      found.priority = 1;
      win.CSS.highlights.set('delb-search', found);
    } else {
      const selection = doc.getSelection();
      selection?.removeAllRanges();
      selection?.addRange(range);
    }
  }

  clearHighlight() {
    const win = this.frame?.contentWindow as
      | (Window & { CSS?: { highlights?: Map<string, unknown> } })
      | null
      | undefined;
    win?.CSS?.highlights?.delete('delb-search');
    if (this.highlightRange) {
      this.doc?.getSelection()?.removeAllRanges();
      this.highlightRange = null;
    }
  }

  /** The text between two CFIs in the section that is open. */
  private rangeOf(startCfi: string, endCfi: string): Range | null {
    const doc = this.doc;
    const start = parseCfi(startCfi);
    const end = parseCfi(endCfi);
    if (!doc || !start || !end) return null;
    const a = resolveCfi(doc, start);
    const b = resolveCfi(doc, end);
    if (!a || !b) return null;
    const range = doc.createRange();
    try {
      range.setStart(a.node as Node, a.offset);
      range.setEnd(b.node as Node, b.offset);
    } catch {
      return null;
    }
    return range;
  }

  private placeOf(range: Range): Selected['place'] {
    const ends = selectedText(range);
    const body = this.doc?.body;
    if (!ends || !body) return null;
    const before = this.doc!.createRange();
    before.setStart(body, 0);
    before.setEnd(...ends.start);
    const fraction =
      before.toString().length / Math.max(1, body.textContent!.length);
    return {
      anchor: epubAnchor(
        cfiFromPoint(this.base(), ...ends.start),
        cfiFromPoint(this.base(), ...ends.end),
      ),
      progress: this.progress.fractionOf(this.sectionIndex, fraction) * 100,
    };
  }

  /** Draw the reader's highlights, in this section and in those opened later. */
  setHighlights(highlights: Highlight[]) {
    this.marks = highlights;
    this.drawMarks();
  }

  private drawMarks() {
    const win = this.frame?.contentWindow as
      | (Window & {
          Highlight?: new (...ranges: Range[]) => unknown;
          CSS?: { highlights?: Map<string, unknown> };
        })
      | null
      | undefined;
    const registry = win?.CSS?.highlights;
    this.drawnMarks = [];
    if (!win?.Highlight || !registry) return;
    const byColor = new Map<string, Range[]>();
    for (const mark of this.marks) {
      const ends = parseEpubAnchor(mark.anchor);
      const start = ends && parseCfi(ends[0]);
      if (!start || this.sectionForPoint(start) !== this.sectionIndex) continue;
      const range = this.rangeOf(...ends);
      // The book file may have been replaced since.
      if (!range || !sameWords(range.toString(), mark.text)) continue;
      this.drawnMarks.push({ id: mark.id, range });
      const name = highlightName(mark.color);
      byColor.set(name, [...(byColor.get(name) ?? []), range]);
    }
    for (const name of [...registry.keys()]) {
      if (name.startsWith('delb-mark-')) registry.delete(name);
    }
    for (const [name, ranges] of byColor) {
      registry.set(name, new win.Highlight(...ranges));
    }
  }

  private markAt(x: number, y: number) {
    return this.drawnMarks.find(({ range }) => rangeContains(range, x, y));
  }

  /** The box of a drawn highlight, or null when it is not on this page. */
  highlightBox(id: string): ViewBox | null {
    const mark = this.drawnMarks.find((m) => m.id === id);
    return mark && this.onScreen(mark.range)
      ? this.boxOf(mark.range.getBoundingClientRect())
      : null;
  }

  /** Whether a saved position is on the page that is open. */
  shows(cfi: string): boolean {
    const point = parseCfi(cfi);
    if (!this.doc || !point) return false;
    if (this.sectionForPoint(point) !== this.sectionIndex) return false;
    const at = resolveCfi(this.doc, point);
    if (!at) return false;
    const node = at.node as Node;
    const range = this.doc.createRange();
    if (node.nodeType === Node.TEXT_NODE) {
      const length = (node as Text).length;
      const from = Math.min(at.offset, Math.max(0, length - 1));
      range.setStart(node, from);
      range.setEnd(node, Math.min(length, from + 1));
    } else {
      range.selectNode(node);
    }
    return this.onScreen(range);
  }

  clearSelection() {
    this.doc?.getSelection()?.removeAllRanges();
  }

  private sectionForPoint(point: CfiPoint): number {
    const sections = this.opts.publication.sections;
    if (point.idref) {
      const byId = sections.findIndex((s) => s.idref === point.idref);
      if (byId >= 0) return byId;
    }
    return point.section < sections.length ? point.section : -1;
  }

  private base(section = this.sectionIndex) {
    const s = this.opts.publication.sections[section];
    return sectionBase(this.opts.publication.spineStep, section, s?.idref);
  }

  private isFixed(section: number) {
    const s = this.opts.publication.sections[section];
    if (s?.layout) return s.layout === 'pre-paginated';
    return this.opts.publication.layout === 'pre-paginated';
  }

  private async display(index: number, target: SectionTarget) {
    if (this.destroyed) return;
    if (index === this.sectionIndex && this.doc) {
      this.positionAt(target, false);
      this.emitRelocate();
      return;
    }
    const token = ++this.loadToken;
    this.loading = true;
    const spinner = setTimeout(() => this.opts.onLoading(true), 150);
    const section = this.opts.publication.sections[index]!;
    const url = entryUrl(this.opts.baseUrl, section.path);
    const frame = document.createElement('iframe');
    // Scripts in the book are blocked by the server's CSP. allow-scripts is
    // needed only so that WebKit runs the listeners that this view adds.
    frame.setAttribute('sandbox', 'allow-same-origin allow-scripts');
    frame.setAttribute('title', 'Book text');
    Object.assign(frame.style, {
      position: 'absolute',
      left: '0',
      top: '0',
      border: '0',
      width: `${Math.max(1, this.host.clientWidth)}px`,
      height: `${Math.max(1, this.host.clientHeight)}px`,
      visibility: 'hidden',
      transformOrigin: '0 0',
    });
    this.host.append(frame);
    try {
      let doc = await loadFrame(frame, url);
      if (token !== this.loadToken) return frame.remove();
      if (isBrokenDocument(doc)) {
        doc = await loadFrame(frame, `${url}?as=html`);
        if (token !== this.loadToken) return frame.remove();
      }
      if (isBrokenDocument(doc)) {
        throw new Error('This part of the book could not be displayed.');
      }
      await Promise.race([doc.fonts?.ready, sleep(1500)]);
      if (token !== this.loadToken) return frame.remove();

      this.detachDoc?.();
      this.frame?.remove();
      this.clearHighlight();
      this.frame = frame;
      this.doc = doc;
      this.sectionIndex = index;
      this.fixed = this.isFixed(index);
      this.words = this.fixed ? 0 : countWords(doc.body?.textContent ?? '');
      this.prepareDocument(doc);
      this.drawMarks();
      this.applyLayout();
      this.positionAt(target, false);
      frame.style.visibility = 'visible';
      this.emitRelocate();
      this.preload(index);
    } catch (err) {
      frame.remove();
      throw err;
    } finally {
      clearTimeout(spinner);
      if (token === this.loadToken) {
        this.loading = false;
        this.opts.onLoading(false);
      }
    }
  }

  private preload(index: number) {
    const next = this.progress.nextReadable(index, 1);
    if (next == null) return;
    const url = entryUrl(
      this.opts.baseUrl,
      this.opts.publication.sections[next]!.path,
    );
    void fetch(url, { credentials: 'same-origin' }).catch(() => {});
  }

  private prepareDocument(doc: Document) {
    const root = doc.documentElement;
    const isXhtml =
      root.namespaceURI === XHTML_NS && doc.contentType !== 'text/html';
    const style = isXhtml
      ? doc.createElementNS(XHTML_NS, 'style')
      : doc.createElement('style');
    style.setAttribute('data-delb-reader', '');
    // Appending keeps the element indexes of <body> and its subtree, which
    // the saved CFI positions depend on.
    (doc.head ?? root).appendChild(style);
    this.styleEl = style;
    if (!root.getAttribute('lang') && !root.getAttribute('xml:lang')) {
      if (this.opts.publication.language) {
        root.setAttribute('lang', this.opts.publication.language);
      }
    }
    const win = doc.defaultView;
    this.rtlBody =
      Boolean(win) &&
      doc.body != null &&
      win!.getComputedStyle(doc.body).direction === 'rtl';

    const onKeydown = (e: KeyboardEvent) => this.handleKeydown(e);
    const onPointerDown = (e: PointerEvent) => {
      this.pointer = {
        x: e.clientX,
        y: e.clientY,
        t: performance.now(),
        type: e.pointerType,
      };
    };
    const onPointerUp = (e: PointerEvent) => this.handlePointerUp(e);
    const onPointerCancel = () => {
      this.pointer = null;
    };
    const onClick = (e: MouseEvent) => this.handleClick(e);
    const onLoad = (e: Event) => {
      if ((e.target as Element | null)?.localName === 'img') {
        this.scheduleReflow();
      }
    };
    const onScroll = () => {
      if (this.settings.flow !== 'scrolled' || this.fixed) return;
      // A scroll that the view did not make moves the reading position, so
      // the kept anchor no longer applies.
      const top = doc.scrollingElement?.scrollTop ?? 0;
      if (this.ownScrollTop == null || Math.abs(top - this.ownScrollTop) > 1) {
        this.anchor = null;
        this.ownScrollTop = null;
      }
      cancelAnimationFrame(this.scrollFrame);
      this.scrollFrame = requestAnimationFrame(() => this.emitRelocate());
    };
    doc.addEventListener('keydown', onKeydown);
    doc.addEventListener('pointerdown', onPointerDown);
    doc.addEventListener('pointerup', onPointerUp);
    doc.addEventListener('pointercancel', onPointerCancel);
    doc.addEventListener('click', onClick, true);
    doc.addEventListener('load', onLoad, true);
    doc.addEventListener('wheel', this.onWheel, { passive: false });
    win?.addEventListener('scroll', onScroll, { passive: true });
    const stopSelection = watchSelection(doc, (selected) => {
      // Without CSS highlights, a search result is shown as a selection.
      if (selected && this.highlightRange && this.highlightSelected) return;
      this.opts.onSelect(
        selected && {
          text: selected.text,
          place: this.placeOf(selected.range),
          box: this.boxOf(selected.range.getBoundingClientRect()),
        },
      );
    });
    const fonts = doc.fonts;
    const onFonts = () => this.scheduleReflow();
    fonts?.addEventListener?.('loadingdone', onFonts);
    this.detachDoc = () => {
      stopSelection();
      doc.removeEventListener('keydown', onKeydown);
      doc.removeEventListener('pointerdown', onPointerDown);
      doc.removeEventListener('pointerup', onPointerUp);
      doc.removeEventListener('pointercancel', onPointerCancel);
      doc.removeEventListener('click', onClick, true);
      doc.removeEventListener('load', onLoad, true);
      doc.removeEventListener('wheel', this.onWheel);
      win?.removeEventListener('scroll', onScroll);
      fonts?.removeEventListener?.('loadingdone', onFonts);
      this.detachDoc = null;
    };
  }

  private scheduleReflow() {
    clearTimeout(this.reflowTimer);
    this.reflowTimer = setTimeout(() => this.relayout(), 100);
  }

  /** Fit the page to the host's current size and keep the position. */
  relayout() {
    if (!this.doc || !this.frame || this.loading || this.destroyed) return;
    const anchor = this.anchor ?? this.computeAnchor();
    this.applyLayout();
    this.positionAt(anchor ? { anchor } : { at: 'start' }, false);
    this.emitRelocate();
  }

  private applyLayout() {
    const doc = this.doc!;
    const frame = this.frame!;
    const width = Math.max(1, this.host.clientWidth);
    const height = Math.max(1, this.host.clientHeight);
    if (this.fixed) {
      this.applyFixedLayout(width, height);
      return;
    }
    const layout = computePageLayout({
      flow: this.settings.flow,
      width,
      height,
      fontSize: this.settings.typography.fontSize,
      pageWidth: this.settings.pageWidth,
      columns: this.settings.columns,
      minSpreadWidth: this.settings.minSpreadWidth,
    });
    this.layout = layout;
    frame.style.transition = 'none';
    frame.style.transform = 'none';
    frame.style.width = `${layout.width}px`;
    frame.style.height = `${layout.height}px`;
    // Center the page area when the host is a few pixels wider than it.
    frame.style.left = `${Math.floor((width - layout.width) / 2)}px`;
    const direction = this.rtlBody
      ? '\nhtml { direction: ltr !important; } body { direction: rtl; }'
      : '';
    this.styleEl!.textContent =
      buildSectionCss(this.settings.typography, layout) + direction;
    if (layout.flow === 'paginated') {
      doc.defaultView?.scrollTo(0, 0);
      const range = doc.createRange();
      range.selectNodeContents(doc.body ?? doc.documentElement);
      const right = range.getBoundingClientRect().right;
      const extent = right > 0 ? right : doc.documentElement.scrollWidth;
      this.pages = Math.max(1, Math.ceil(extent / layout.width - 0.01));
      frame.style.width = `${this.pages * layout.width}px`;
    } else {
      this.pages = 1;
      this.page = 0;
    }
    this.indexCandidates();
  }

  private applyFixedLayout(width: number, height: number) {
    const doc = this.doc!;
    const frame = this.frame!;
    let vw = 0;
    let vh = 0;
    const meta = doc.querySelector('meta[name="viewport"]');
    const content = meta?.getAttribute('content') ?? '';
    const w = /width\s*=\s*(\d+)/.exec(content);
    const h = /height\s*=\s*(\d+)/.exec(content);
    if (w && h) {
      vw = Number(w[1]);
      vh = Number(h[1]);
    } else {
      const svg =
        doc.documentElement.localName === 'svg'
          ? doc.documentElement
          : doc.querySelector('svg');
      const box = svg
        ?.getAttribute('viewBox')
        ?.split(/[\s,]+/)
        .map(Number);
      if (box && box.length === 4 && box[2]! > 0 && box[3]! > 0) {
        vw = box[2]!;
        vh = box[3]!;
      } else {
        const img = doc.querySelector('img');
        vw = img?.naturalWidth || width;
        vh = img?.naturalHeight || height;
      }
    }
    this.layout = {
      flow: 'paginated',
      width,
      height,
      columns: 1,
      columnWidth: width,
      gap: 0,
      padTop: 0,
      padBottom: 0,
    };
    this.styleEl!.textContent = `html, body { margin: 0 !important; overflow: hidden !important; }
html { background: ${this.settings.typography.colors.bg}; }`;
    const scale = Math.min(width / vw, height / vh);
    frame.style.transition = 'none';
    frame.style.width = `${vw}px`;
    frame.style.height = `${vh}px`;
    frame.style.left = '0';
    frame.style.transform = `translate(${Math.round((width - vw * scale) / 2)}px, ${Math.round((height - vh * scale) / 2)}px) scale(${scale})`;
    this.pages = 1;
    this.page = 0;
    this.candidates = [];
  }

  /** Record where each text node and image sits, for fast position lookups. */
  private indexCandidates() {
    const doc = this.doc!;
    const layout = this.layout!;
    const paginated = layout.flow === 'paginated';
    const scrollY = doc.defaultView?.scrollY ?? 0;
    const range = doc.createRange();
    const out: Candidate[] = [];
    const visit = (node: Node) => {
      for (let child = node.firstChild; child; child = child.nextSibling) {
        if (child.nodeType === Node.TEXT_NODE) {
          if (!/\S/.test((child as Text).data)) continue;
          range.selectNodeContents(child);
          this.pushCandidate(
            out,
            child,
            range.getClientRects(),
            paginated,
            scrollY,
          );
        } else if (child.nodeType === Node.ELEMENT_NODE) {
          const name = (child as Element).localName.toLowerCase();
          if (SKIPPED.has(name) || child === this.styleEl) continue;
          if (ATOMIC.has(name)) {
            this.pushCandidate(
              out,
              child,
              (child as Element).getClientRects(),
              paginated,
              scrollY,
            );
          } else {
            visit(child);
          }
        }
      }
    };
    visit(doc.body ?? doc.documentElement);
    this.candidates = out;
  }

  private pushCandidate(
    out: Candidate[],
    node: Node,
    rects: DOMRectList,
    paginated: boolean,
    scrollY: number,
  ) {
    let start = Infinity;
    let end = -Infinity;
    for (const rect of rects) {
      if (!rect.width && !rect.height) continue;
      if (paginated) {
        const page = Math.floor((rect.left + 1) / this.layout!.width);
        start = Math.min(start, page);
        end = Math.max(end, page);
      } else {
        start = Math.min(start, rect.top + scrollY);
        end = Math.max(end, rect.bottom + scrollY);
      }
    }
    if (start !== Infinity) out.push({ node, start, end });
  }

  /** The first character or image that is visible in the view. */
  private computeAnchor(): Anchor | null {
    const doc = this.doc;
    const layout = this.layout;
    if (!doc || !layout) return null;
    if (this.fixed || !this.candidates.length) {
      return doc.body ? { node: doc.body, offset: 0 } : null;
    }
    const paginated = layout.flow === 'paginated';
    const viewStart = paginated
      ? this.page
      : (doc.defaultView?.scrollY ?? 0) + 1;
    const list = this.candidates;
    let lo = 0;
    let hi = list.length;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      const c = list[mid]!;
      if (paginated ? c.end < viewStart : c.end <= viewStart) lo = mid + 1;
      else hi = mid;
    }
    const found = list[Math.min(lo, list.length - 1)]!;
    if (found.node.nodeType !== Node.TEXT_NODE || found.start >= viewStart) {
      return { node: found.node, offset: 0 };
    }
    return {
      node: found.node,
      offset: this.firstVisibleOffset(found.node as Text, viewStart),
    };
  }

  /** Binary search for the first character of a text node that is in view. */
  private firstVisibleOffset(text: Text, viewStart: number): number {
    const doc = this.doc!;
    const paginated = this.layout!.flow === 'paginated';
    const scrollY = doc.defaultView?.scrollY ?? 0;
    const range = doc.createRange();
    const position = (i: number): number | null => {
      range.setStart(text, i);
      range.setEnd(text, i + 1);
      const rect = Array.from(range.getClientRects()).find(
        (r) => r.width || r.height,
      );
      if (!rect) return null;
      return paginated
        ? Math.floor((rect.left + 1) / this.layout!.width)
        : rect.bottom + scrollY;
    };
    let lo = 0;
    let hi = text.length;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      let probe = mid;
      let pos = position(probe);
      // Collapsed white space has no box; use the next character that does.
      while (pos == null && probe < Math.min(hi - 1, mid + 16)) {
        probe += 1;
        pos = position(probe);
      }
      if (pos != null && (paginated ? pos < viewStart : pos <= viewStart)) {
        lo = probe + 1;
      } else {
        hi = mid;
      }
    }
    return Math.min(lo, text.length);
  }

  private rectOf(anchor: Anchor): DOMRect | null {
    const doc = this.doc!;
    if (anchor.node.nodeType === Node.TEXT_NODE) {
      const text = anchor.node as Text;
      const range = doc.createRange();
      const start = Math.min(anchor.offset, Math.max(0, text.length - 1));
      range.setStart(text, start);
      range.setEnd(text, Math.min(text.length, start + 1));
      const rect = Array.from(range.getClientRects()).find(
        (r) => r.width || r.height,
      );
      if (rect) return rect;
      range.selectNodeContents(text);
      return range.getClientRects()[0] ?? null;
    }
    const el = anchor.node as Element;
    const rects = el.getClientRects?.();
    return rects?.[0] ?? null;
  }

  private positionAt(target: SectionTarget, animate: boolean) {
    const doc = this.doc;
    const layout = this.layout;
    if (!doc || !layout) return;
    this.anchor = null;
    if (this.fixed) return;
    const paginated = layout.flow === 'paginated';
    const win = doc.defaultView;
    const scroller = doc.scrollingElement;

    let anchor: Anchor | null = null;
    if ('anchor' in target) {
      anchor = target.anchor.node.isConnected ? target.anchor : null;
    } else if ('point' in target) {
      const resolved = resolveCfi(doc, target.point);
      if (resolved)
        anchor = {
          node: resolved.node as unknown as Node,
          offset: resolved.offset,
        };
    } else if ('fragment' in target) {
      const el = doc.getElementById(target.fragment);
      if (el) anchor = { node: el, offset: 0 };
    }

    if (anchor) {
      const rect = this.rectOf(anchor) ?? this.rectOfFollowing(anchor.node);
      if (rect) {
        if (paginated) {
          const page = Math.floor((rect.left + 1) / layout.width);
          this.setPage(Math.min(Math.max(page, 0), this.pages - 1), animate);
        } else {
          this.scrollTo(
            Math.max(0, rect.top + (win?.scrollY ?? 0) - layout.padTop),
          );
        }
        // Keep the exact anchor, so that resizing returns to the same word.
        this.anchor = anchor;
        return;
      }
    }

    if ('sectionFraction' in target) {
      if (paginated) {
        this.setPage(
          Math.min(
            this.pages - 1,
            Math.floor(target.sectionFraction * this.pages),
          ),
          animate,
        );
      } else if (scroller) {
        this.scrollTo(target.sectionFraction * scroller.scrollHeight);
      }
      return;
    }
    const atEnd = 'at' in target && target.at === 'end';
    if (paginated) this.setPage(atEnd ? this.pages - 1 : 0, animate);
    else this.scrollTo(atEnd && scroller ? scroller.scrollHeight : 0);
  }

  /** Scroll the section and remember the offset, in scrolled flow. */
  private scrollTo(top: number) {
    const doc = this.doc;
    doc?.defaultView?.scrollTo(0, top);
    this.ownScrollTop = doc?.scrollingElement?.scrollTop ?? null;
  }

  /** The box of the first candidate after a node that has no box itself. */
  private rectOfFollowing(node: Node): DOMRect | null {
    for (const c of this.candidates) {
      const order = node.compareDocumentPosition(c.node);
      if (
        order & Node.DOCUMENT_POSITION_FOLLOWING ||
        order & Node.DOCUMENT_POSITION_CONTAINED_BY
      ) {
        return this.rectOf({ node: c.node, offset: 0 });
      }
    }
    return null;
  }

  private setPage(page: number, animate: boolean) {
    const frame = this.frame;
    const layout = this.layout;
    if (!frame || !layout) return;
    this.page = page;
    this.anchor = null;
    frame.style.transition =
      animate && !prefersReducedMotion() ? 'transform 220ms ease-out' : 'none';
    frame.style.transform = `translate3d(${-page * layout.width}px, 0, 0)`;
    if (animate) this.emitRelocate();
  }

  /** Whether the search highlight is on the visible page. */
  private onScreen(range: Range): boolean {
    const layout = this.layout;
    if (!layout) return false;
    if (this.fixed) return true;
    const rect =
      [...range.getClientRects()].find((r) => r.width > 0) ??
      range.getBoundingClientRect();
    if (this.settings.flow === 'paginated') {
      return Math.floor((rect.left + 1) / layout.width) === this.page;
    }
    return rect.bottom > 0 && rect.top < layout.height;
  }

  private emitRelocate() {
    const doc = this.doc;
    const layout = this.layout;
    if (!doc || !layout || this.sectionIndex < 0) return;
    // The highlight goes away once its page leaves the screen.
    if (this.highlightRange && !this.onScreen(this.highlightRange)) {
      this.clearHighlight();
    }
    const anchor = this.anchor ?? this.computeAnchor();
    this.anchor = anchor;
    const cfi = anchor
      ? cfiFromPoint(this.base(), anchor.node, anchor.offset)
      : `epubcfi(${this.base()}!/4)`;

    let sectionFraction = 0;
    let atSectionEnd = true;
    let page: number | null = null;
    let pages: number | null = null;
    const scroller = doc.scrollingElement;
    if (this.fixed) {
      sectionFraction = 0;
    } else if (layout.flow === 'paginated') {
      page = this.page;
      pages = this.pages;
      sectionFraction = this.pages > 0 ? this.page / this.pages : 0;
      atSectionEnd = this.page >= this.pages - 1;
    } else if (scroller) {
      const max = scroller.scrollHeight - scroller.clientHeight;
      sectionFraction = scroller.scrollHeight
        ? scroller.scrollTop / scroller.scrollHeight
        : 0;
      atSectionEnd = scroller.scrollTop >= max - 2;
    }
    const isLastSection =
      this.progress.nextReadable(this.sectionIndex, 1) == null;
    const isFirstSection =
      this.progress.nextReadable(this.sectionIndex, -1) == null;
    const atBookEnd = isLastSection && atSectionEnd;
    const atBookStart =
      isFirstSection &&
      (layout.flow === 'paginated' || this.fixed
        ? this.page === 0
        : (scroller?.scrollTop ?? 0) <= 2);
    const fraction = atBookEnd
      ? 1
      : this.progress.fractionOf(this.sectionIndex, sectionFraction);
    this.opts.onRelocate({
      section: this.sectionIndex,
      cfi,
      fraction,
      sectionFraction,
      page,
      pages,
      words: this.words,
      atBookStart,
      atBookEnd,
      atSectionEnd,
    });
  }

  private readonly onWindowKeydown = (e: KeyboardEvent) => {
    this.handleKeydown(e);
  };

  private handleKeydown(e: KeyboardEvent) {
    if (this.opts.onKeydown(e) || e.defaultPrevented) return;
    if (isEditable(e.target) || e.metaKey || e.ctrlKey || e.altKey) return;
    const rtl = this.opts.publication.direction === 'rtl';
    const forward = rtl ? 'ArrowLeft' : 'ArrowRight';
    const backward = rtl ? 'ArrowRight' : 'ArrowLeft';
    const paginated = this.settings.flow === 'paginated' || this.fixed;
    let action: 'next' | 'prev' | null = null;
    if (e.key === forward || e.key === 'PageDown') action = 'next';
    else if (e.key === backward || e.key === 'PageUp') action = 'prev';
    else if (e.key === ' ') action = e.shiftKey ? 'prev' : 'next';
    else if (paginated && e.key === 'ArrowDown') action = 'next';
    else if (paginated && e.key === 'ArrowUp') action = 'prev';
    else if (!paginated && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
      // Let the browser scroll when focus is in the book; otherwise scroll it.
      if (e.target instanceof Node && e.target.ownerDocument === this.doc)
        return;
      e.preventDefault();
      this.frame?.contentWindow?.scrollBy({
        top: e.key === 'ArrowDown' ? 48 : -48,
      });
      return;
    }
    if (!action) return;
    e.preventDefault();
    void (action === 'next' ? this.next() : this.prev());
  }

  private readonly onWheel = (e: WheelEvent) => {
    if (e.ctrlKey) return; // Pinch zoom on trackpads.
    const now = performance.now();
    if (!this.fixed && this.settings.flow === 'scrolled') {
      const el = this.doc?.scrollingElement;
      if (!el) return;
      const atEnd = el.scrollTop + el.clientHeight >= el.scrollHeight - 2;
      const atStart = el.scrollTop <= 2;
      if ((e.deltaY > 0 && atEnd) || (e.deltaY < 0 && atStart)) {
        if (now < this.wheelLockUntil) return;
        this.wheelAccum += e.deltaY;
        if (Math.abs(this.wheelAccum) > 360) {
          const forward = this.wheelAccum > 0;
          this.wheelAccum = 0;
          this.wheelLockUntil = now + 600;
          void (forward ? this.next() : this.prev());
        }
      } else {
        this.wheelAccum = 0;
      }
      return;
    }
    e.preventDefault();
    if (now < this.wheelLockUntil) {
      // Trackpad momentum keeps sending events; wait for it to stop.
      this.wheelLockUntil = now + 160;
      return;
    }
    const delta = Math.abs(e.deltaX) > Math.abs(e.deltaY) ? e.deltaX : e.deltaY;
    this.wheelAccum += delta;
    if (Math.abs(this.wheelAccum) >= 24) {
      const forward = this.wheelAccum > 0;
      this.wheelAccum = 0;
      this.wheelLockUntil = now + 320;
      void (forward ? this.next() : this.prev());
    }
  };

  private handlePointerUp(e: PointerEvent) {
    const start = this.pointer;
    this.pointer = null;
    const layout = this.layout;
    if (!start || !layout || start.type === 'mouse') return;
    if ((e.target as Element | null)?.closest?.('a[href], a')) return;
    if (this.doc?.getSelection()?.toString()) return;
    const dx = e.clientX - start.x;
    const dy = e.clientY - start.y;
    const dt = performance.now() - start.t;
    const rtl = this.opts.publication.direction === 'rtl';
    const paginated = this.settings.flow === 'paginated' || this.fixed;
    if (
      paginated &&
      Math.abs(dx) > 40 &&
      Math.abs(dx) > Math.abs(dy) * 1.5 &&
      dt < 800
    ) {
      const forward = rtl ? dx > 0 : dx < 0;
      void (forward ? this.next() : this.prev());
      return;
    }
    if (Math.abs(dx) > 10 || Math.abs(dy) > 10 || dt > 600) return;
    // The click that follows opens the highlight.
    if (this.markAt(e.clientX, e.clientY)) return;
    const hostRect = this.host.getBoundingClientRect();
    const frameRect = this.frame!.getBoundingClientRect();
    // Convert the point in the book to a point in the host, which also
    // accounts for the page offset and for fixed-layout scaling.
    const scale = frameRect.width / (this.frame!.offsetWidth || 1);
    const x = frameRect.left + e.clientX * scale - hostRect.left;
    const ratio = x / hostRect.width;
    let zone: TapZone = 'center';
    if (ratio < 0.25) zone = rtl ? 'next' : 'prev';
    else if (ratio > 0.75) zone = rtl ? 'prev' : 'next';
    this.opts.onTap(zone);
  }

  /** Show a note over the page, or follow a link that is not to a note. */
  private async openBookLink(link: Element, section: number, fragment: string) {
    const target = { section, ...(fragment ? { fragment } : {}) };
    const token = this.loadToken;
    if (fragment && mayReferToNote(link)) {
      const doc =
        section === this.sectionIndex
          ? this.doc
          : await loadSection(
              this.opts.publication,
              this.opts.baseUrl,
              section,
            ).catch(() => null);
      // The reader moved to another section in the meantime.
      if (this.destroyed || token !== this.loadToken) return;
      const note = doc && findNote(doc, fragment);
      if (note) {
        this.opts.onNote({
          label: link.textContent?.trim() ?? '',
          content: copyNote(note, link, document),
          target,
          box: this.boxOf(link.getBoundingClientRect()),
        });
        return;
      }
    }
    this.opts.onBookLink(target);
  }

  /** The address of a file in the book, or null if the path leads out of it. */
  private fileUrl(path: string): string | null {
    const base = new URL(this.opts.baseUrl, window.location.href).href;
    const url = new URL(entryUrl(base, path)).href;
    return resolveBookLink(base, url)?.path === path ? url : null;
  }

  /**
   * Show a file that is in the book but not in its reading order, such as an
   * appendix or a large picture. It has no place in the book to go to, so it
   * shows in a card, as a copy that holds none of the book's own markup.
   */
  private async openBookFile(link: Element, path: string, fragment: string) {
    const token = this.loadToken;
    const url = this.fileUrl(path);
    const label = link.textContent?.trim() ?? '';
    const say = (text: string) => {
      const content = document.createDocumentFragment();
      content
        .appendChild(document.createElement('p'))
        .appendChild(document.createTextNode(text));
      return content;
    };
    let content: DocumentFragment | null = null;
    let found = false;
    try {
      const res = url && (await fetch(url, { credentials: 'same-origin' }));
      if (res && res.ok) {
        found = true;
        const type = (res.headers.get('content-type') ?? '').toLowerCase();
        if (type.startsWith('image/')) {
          void res.body?.cancel().catch(() => {});
          content = document.createDocumentFragment();
          content.appendChild(picture(document, url, label));
        } else if (type.includes('html')) {
          const doc = parseSection(await res.text(), type);
          content = this.copyPage(doc, link, url, fragment);
        } else {
          void res.body?.cancel().catch(() => {});
        }
      }
    } catch {
      // The card says that the file could not be opened.
    }
    // The reader moved to another section in the meantime.
    if (this.destroyed || token !== this.loadToken) return;
    this.opts.onNote({
      label,
      content:
        content ??
        say(
          found
            ? 'Delb cannot show this file here.'
            : 'The book links to a file that could not be opened.',
        ),
      target: null,
      ...(found && url
        ? { url: fragment ? `${url}#${encodeURIComponent(fragment)}` : url }
        : {}),
      box: this.boxOf(link.getBoundingClientRect()),
    });
  }

  /** Copy the note at a fragment, or the page from the fragment on. */
  private copyPage(
    doc: Document,
    link: Element,
    url: string,
    fragment: string,
  ): DocumentFragment | null {
    const note = fragment && mayReferToNote(link) && findNote(doc, fragment);
    if (note) return copyNote(note, link, document);
    const body = doc.querySelector('body') ?? doc.documentElement;
    let from: Node = body;
    const start = fragment ? doc.getElementById(fragment) : null;
    if (start && start !== body && body.contains(start)) {
      const range = doc.createRange();
      range.selectNodeContents(body);
      range.setStartBefore(start);
      from = range.cloneContents();
    }
    const base = new URL(this.opts.baseUrl, window.location.href).href;
    const content = copyNote(from, link, document, (src) => {
      try {
        const inBook = resolveBookLink(base, new URL(src, url).href);
        return inBook && this.fileUrl(inBook.path);
      } catch {
        return null;
      }
    });
    return content.textContent?.trim() || content.querySelector('img')
      ? content
      : null;
  }

  /** Convert a box in the book to one in the host. */
  private boxOf(rect: DOMRect): ViewBox {
    const host = this.host.getBoundingClientRect();
    const frame = this.frame!.getBoundingClientRect();
    const scale = frame.width / (this.frame!.offsetWidth || 1);
    const x = frame.left - host.left;
    const y = frame.top - host.top;
    return {
      left: x + rect.left * scale,
      right: x + rect.right * scale,
      top: y + rect.top * scale,
      bottom: y + rect.bottom * scale,
    };
  }

  private handleClick(e: MouseEvent) {
    const target = e.target as Element | null;
    const link = target?.closest?.('a');
    if (!link) {
      const mark = this.markAt(e.clientX, e.clientY);
      if (mark && !this.doc?.getSelection()?.toString()) {
        this.opts.onHighlight(
          mark.id,
          this.boxOf(mark.range.getBoundingClientRect()),
        );
      }
      return;
    }
    const raw =
      link.getAttribute('href') ??
      link.getAttributeNS('http://www.w3.org/1999/xlink', 'href');
    if (!raw) return;
    e.preventDefault();
    let url: URL;
    try {
      url = new URL(raw, this.doc!.baseURI);
    } catch {
      return;
    }
    const absoluteBase = new URL(this.opts.baseUrl, window.location.href).href;
    const inBook = resolveBookLink(absoluteBase, url.href);
    if (inBook) {
      const section = this.opts.publication.sections.findIndex(
        (s) => s.path === inBook.path,
      );
      if (section >= 0) {
        void this.openBookLink(link, section, inBook.fragment);
      } else {
        void this.openBookFile(link, inBook.path, inBook.fragment);
      }
      return;
    }
    if (['http:', 'https:', 'mailto:'].includes(url.protocol)) {
      this.opts.onExternalLink(url.href);
    }
  }
}
