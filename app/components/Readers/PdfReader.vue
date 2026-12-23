<script setup lang="ts">
import { useMediaQuery, useWakeLock, useWindowSize } from '@vueuse/core';
import type { PDFDocumentLoadingTask, PDFDocumentProxy } from 'pdfjs-dist';
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  shallowRef,
  watch,
} from 'vue';
import { onBeforeRouteLeave } from 'vue-router';
import PdfPage from '~/components/Readers/PdfPage.vue';
import ReaderDimming from '~/components/Readers/ReaderDimming.vue';
import ReaderFinish from '~/components/Readers/ReaderFinish.vue';
import ReaderMarkCards from '~/components/Readers/ReaderMarkCards.vue';
import ReaderMarks from '~/components/Readers/ReaderMarks.vue';
import ReaderProgress from '~/components/Readers/ReaderProgress.vue';
import { useReaderJumps } from '~/composables/useReaderJumps';
import { useReaderMarks } from '~/composables/useReaderMarks';
import { useUserSettingsStore } from '~/stores/userSettings';
import type { ReaderTheme } from '~/stores/userSettings';
import { $fetch } from '~/utils/apiFetch';
import type { ReaderColumns } from '~/utils/epub/layout';
import {
  READER_THEMES,
  readerPalette,
  readerRootStyle,
  readerThemeId,
} from '~/utils/epub/themes';
import {
  layerOffsets,
  loadPdfOutline,
  PDF_SEARCH_HIGHLIGHT,
  searchPdf,
  spreadPages,
  spreadStart,
  type PdfOutlineEntry,
  type PdfSearchResult,
} from '~/utils/pdfReader';
import {
  pdfLocation,
  pdfPage,
  readerEndpoints,
  type ReaderSource,
} from '~/utils/readerFile';
import { progressSegments } from '~/utils/readerProgress';
import type { ViewBox } from '~/utils/epub/view';
import {
  highlightsAsMarkdown,
  parsePdfAnchor,
  parsePdfBookmark,
  pdfAnchor,
  pdfBookmark,
  type Bookmark,
  type Highlight,
} from '~/utils/readerMarks';
import { watchSelection } from '~/utils/textSelection';
import { createReadingPositionQueue } from '~/utils/readingPositionQueue';
import './reader-chrome.css';

const props = defineProps<{
  source: ReaderSource;
  fileId: string;
  title: string;
  progressSyncEnabled: boolean;
  reading: { finished: boolean; rating: number | null } | null;
  /** The highlight to open, from a link on the book page. */
  openQuote?: string;
}>();
const emit = defineEmits<{ back: [] }>();

const viewport = ref<HTMLElement | null>(null);
const searchInput = ref<HTMLInputElement | null>(null);
const pdf = shallowRef<PDFDocumentProxy | null>(null);
const areaWidth = ref(0);
const areaHeight = ref(0);
const defaultRatio = ref(1.4);
const pageNumber = ref(1);
const pageCount = ref(0);
const zoom = ref(1);
const loading = ref(true);
const rendering = ref(false);
const error = ref('');
const saveError = ref('');
const outline = shallowRef<PdfOutlineEntry[]>([]);
const panel = ref<'contents' | 'search' | 'marks' | null>(null);
const PANELS = {
  contents: { label: 'Contents', close: 'Close table of contents' },
  search: { label: 'Search', close: 'Close search' },
  marks: { label: 'Highlights', close: 'Close highlights' },
};
const settingsOpen = ref(false);
const chromeVisible = ref(true);
const focusHint = ref(false);
const highlight = shallowRef<{
  page: number;
  query: string;
  occurrence: number;
} | null>(null);
const endpoints = computed(() => readerEndpoints(props.source));
const downloadUrl = computed(
  () =>
    `${endpoints.value.download}?format=pdf&fileId=${encodeURIComponent(props.fileId)}`,
);
let loadingTask: PDFDocumentLoadingTask | null = null;
let disposed = false;
let initialReady = false;
let scrollFrame = 0;
let resizeObserver: ResizeObserver | null = null;
let resizeFrame = 0;
let focusHintTimer: ReturnType<typeof setTimeout> | undefined;

const coarsePointer =
  typeof window !== 'undefined' &&
  window.matchMedia?.('(pointer: coarse)').matches;
const pinnedChrome = computed(() => !coarsePointer && chromeVisible.value);

// The settings are shared with the EPUB reader, except the layout: a PDF
// opens in Scroll layout unless the reader chooses Pages for PDFs.
const userSettings = useUserSettingsStore();
const theme = userSettings.settingRef<ReaderTheme>('reader.theme');
const displayMode = userSettings.settingRef<'pages' | 'scroll'>(
  'reader.pdfDisplayMode',
);
const columns = userSettings.settingRef<ReaderColumns>('reader.columns');
const minSpreadWidth = userSettings.settingRef<number>('reader.minSpreadWidth');
const textOpacity = userSettings.settingRef<number>('reader.textOpacity');
const dimInterface = userSettings.settingRef<boolean>('reader.dimInterface');
const themeChoice = computed({
  get: () => readerThemeId(theme.value),
  set: (value) => {
    theme.value = value;
  },
});
const palette = computed(() => readerPalette(theme.value));
const rootStyle = computed(() =>
  readerRootStyle(palette.value, {
    textOpacity: textOpacity.value,
    dimInterface: dimInterface.value,
  }),
);
const layout = computed(() =>
  displayMode.value === 'pages' ? 'pages' : 'scroll',
);

const LAYOUT_CHOICES: Array<{ value: 'pages' | 'scroll'; label: string }> = [
  { value: 'pages', label: 'Pages' },
  { value: 'scroll', label: 'Scroll' },
];
const COLUMN_CHOICES: Array<{ value: ReaderColumns; label: string }> = [
  { value: 'single', label: 'Single' },
  { value: 'double', label: 'Double' },
];

const PANEL_WIDTH = 320;
const PAGE_GAP = 24;
const PAD = 24;
const wideScreen = useMediaQuery('(min-width: 1024px)');
const narrowScreen = useMediaQuery('(max-width: 639px)');
const dockedPanel = computed(() => panel.value != null && wideScreen.value);
const { width: windowWidth } = useWindowSize();
const spreadFits = computed(
  () =>
    windowWidth.value - (dockedPanel.value ? PANEL_WIDTH : 0) >=
    (minSpreadWidth.value ?? 1100),
);
const double = computed(
  () =>
    layout.value === 'pages' &&
    columns.value === 'double' &&
    areaWidth.value >= (minSpreadWidth.value ?? 1100),
);

/** The box that each page fits inside at 100% zoom. */
const pageBox = computed(() => {
  const across = double.value ? 2 : 1;
  return {
    width: Math.max(
      1,
      (areaWidth.value - PAD * 2 - PAGE_GAP * (across - 1)) / across,
    ),
    height: Math.max(1, areaHeight.value - PAD * 2),
  };
});

const shownPages = computed(() => {
  if (!pageCount.value) return [];
  if (layout.value === 'pages') {
    return spreadPages(pageNumber.value, pageCount.value, double.value);
  }
  return Array.from({ length: pageCount.value }, (_, i) => i + 1);
});
const atStart = computed(
  () => spreadStart(pageNumber.value, double.value) <= 1,
);
const atEnd = computed(() => {
  const pages = shownPages.value;
  return layout.value === 'pages'
    ? (pages[pages.length - 1] ?? 1) >= pageCount.value
    : pageNumber.value >= pageCount.value;
});

const bookTitle = computed(() => props.title || 'PDF');
const fraction = computed(() =>
  pageCount.value ? pageNumber.value / pageCount.value : null,
);
const percent = computed(() =>
  fraction.value == null ? null : Math.floor(fraction.value * 100),
);

/** The outline entry for the current page. */
const activeEntry = computed<PdfOutlineEntry | null>(() => {
  let best: PdfOutlineEntry | null = null;
  for (const entry of outline.value) {
    if (entry.page == null || entry.page > pageNumber.value) continue;
    if (!best || entry.page >= (best.page ?? 0)) best = entry;
  }
  return best;
});

function entryLabel(page: number): string {
  let best: PdfOutlineEntry | null = null;
  for (const entry of outline.value) {
    if (entry.page == null || entry.page > page) continue;
    if (!best || entry.page >= (best.page ?? 0)) best = entry;
  }
  return best?.label ?? '';
}

const chapterSegments = computed(() =>
  progressSegments(
    outline.value
      .filter((entry) => entry.depth === 0 && entry.page != null)
      .map((entry) => (entry.page! - 1) / Math.max(1, pageCount.value)),
  ),
);

function pageForFraction(value: number): number {
  return Math.max(
    1,
    Math.min(pageCount.value, Math.round(value * pageCount.value)),
  );
}

function scrubLabel(value: number): string {
  const page = pageForFraction(value);
  const label = entryLabel(page);
  return `${label ? `${label} · ` : ''}Page ${page}`;
}

const positionQueue = createReadingPositionQueue({
  debounceMs: 500,
  getEndpoint: () => endpoints.value.tracking?.position,
  async save(endpoint, body) {
    try {
      await $fetch(endpoint, { method: 'PUT', body });
      saveError.value = '';
    } catch {
      saveError.value = 'Could not save your position.';
      return 'retry';
    }
  },
});

function scheduleSave(page: number) {
  positionQueue.schedule(
    pdfLocation(props.fileId, page),
    (page / pageCount.value) * 100,
  );
}

function onPageHide() {
  void positionQueue.sendOnPageHide('latest')?.catch(() => {});
}

function updateArea() {
  if (!viewport.value) return;
  areaWidth.value = Math.max(1, viewport.value.clientWidth);
  areaHeight.value = Math.max(1, viewport.value.clientHeight);
}

function scrollToPage(page: number) {
  const container = viewport.value;
  const target = container?.querySelector<HTMLElement>(
    `[data-pdf-page="${page}"]`,
  );
  if (!container || !target) return;
  // Leave less room above the page than the gap between pages, so that no
  // edge of the previous page shows under the toolbar.
  const margin = PAGE_GAP - 8;
  container.scrollTop +=
    target.getBoundingClientRect().top -
    container.getBoundingClientRect().top -
    margin;
}

function onScroll() {
  marks.closeSelection();
  if (layout.value !== 'scroll') return;
  cancelAnimationFrame(scrollFrame);
  scrollFrame = requestAnimationFrame(() => {
    const container = viewport.value;
    if (!container || !initialReady) return;
    const marker =
      container.getBoundingClientRect().top + container.clientHeight / 3;
    let current = 1;
    for (const page of container.querySelectorAll<HTMLElement>(
      '[data-pdf-page]',
    )) {
      if (page.getBoundingClientRect().top > marker) break;
      current = Number(page.dataset.pdfPage);
    }
    if (current !== pageNumber.value) {
      pageNumber.value = current;
      scheduleSave(current);
    }
  });
}

function pageRendered(page: number) {
  if (initialReady && shownPages.value.includes(page) && rendering.value) {
    rendering.value = false;
    scheduleSave(pageNumber.value);
  }
}

function changeZoom(delta: number) {
  const container = viewport.value;
  const page = container?.querySelector<HTMLElement>(
    `[data-pdf-page="${pageNumber.value}"]`,
  );
  const offset =
    container && page && layout.value === 'scroll'
      ? (container.scrollTop - page.offsetTop) / page.offsetHeight
      : 0;
  zoom.value = Math.max(
    0.5,
    Math.min(3, Math.round((zoom.value + delta) * 4) / 4),
  );
  void nextTick(() => {
    if (container && page && layout.value === 'scroll') {
      container.scrollTop = page.offsetTop + page.offsetHeight * offset;
    }
  });
}

async function openPdf() {
  loading.value = true;
  error.value = '';
  initialReady = false;
  pdf.value = null;
  outline.value = [];
  clearJumps();
  await nextTick();
  await loadingTask?.destroy();
  loadingTask = null;
  try {
    const pdfjs = await import('pdfjs-dist');
    const { default: workerUrl } =
      await import('pdfjs-dist/build/pdf.worker.min.mjs?url');
    if (disposed) return;
    pdfjs.GlobalWorkerOptions.workerSrc = workerUrl;
    loadingTask = pdfjs.getDocument({
      url: downloadUrl.value,
      cMapUrl: '/pdfjs/cmaps/',
      cMapPacked: true,
      standardFontDataUrl: '/pdfjs/standard_fonts/',
      wasmUrl: '/pdfjs/wasm/',
      disableRange: true,
      enableXfa: false,
      canvasMaxAreaInBytes: 64_000_000,
    });
    const tracking = endpoints.value.tracking;
    const [loadedPdf, saved] = await Promise.all([
      loadingTask.promise,
      tracking
        ? $fetch<{ data: { location: string | null } }>(tracking.position)
        : { data: { location: null } },
    ]);
    if (disposed) return;
    pageCount.value = loadedPdf.numPages;
    const firstPage = await loadedPdf.getPage(1);
    const firstViewport = firstPage.getViewport({ scale: 1 });
    defaultRatio.value = firstViewport.height / firstViewport.width;
    firstPage.cleanup();
    let initialPage = pdfPage(
      saved.data.location,
      props.fileId,
      loadedPdf.numPages,
    );
    if (tracking && props.progressSyncEnabled) {
      const history = await $fetch<{
        data: { logs: Array<{ progressPercent: number }> };
      }>(`${tracking.progressLogs}?limit=1`);
      const logged = history.data.logs[0]?.progressPercent;
      if (logged != null && Number.isFinite(logged)) {
        initialPage = Math.max(
          1,
          Math.min(
            loadedPdf.numPages,
            Math.ceil((logged / 100) * loadedPdf.numPages),
          ),
        );
      }
    }
    if (disposed) return;
    pageNumber.value = initialPage;
    updateArea();
    rendering.value = true;
    pdf.value = loadedPdf;
    await nextTick();
    if (layout.value === 'scroll') scrollToPage(initialPage);
    initialReady = true;
    void marks.load().then(openRequested);
    if (coarsePointer) chromeVisible.value = false;
    void loadPdfOutline(loadedPdf).then((entries) => {
      if (!disposed && pdf.value === loadedPdf) outline.value = entries;
    });
  } catch (cause) {
    if (disposed) return;
    const name = cause instanceof Error ? cause.name : '';
    error.value =
      name === 'PasswordException'
        ? 'Password-protected PDFs are not supported. Download the file to open it in another reader.'
        : 'Could not open this PDF or load your saved position. Try again or download the file.';
    await loadingTask?.destroy();
    loadingTask = null;
    pdf.value = null;
    rendering.value = false;
  } finally {
    if (!disposed) loading.value = false;
  }
}

function goToPage(value: number) {
  if (!Number.isInteger(value) || !pageCount.value) return;
  const page = Math.max(1, Math.min(pageCount.value, value));
  pageNumber.value = page;
  if (layout.value === 'scroll') {
    scrollToPage(page);
  } else if (viewport.value) {
    viewport.value.scrollTop = 0;
  }
  scheduleSave(page);
}

const {
  jump,
  goBack,
  clear: clearJumps,
  backTo,
} = useReaderJumps<number>({
  current: () => pageNumber.value,
  same: (a, b) => a === b,
  open: goToPage,
});

/** Go to a page and keep the one that it left, for Back. */
function jumpToPage(page: number) {
  return jump(() => goToPage(page));
}

// Turning past the last page offers to finish the book, once each time that
// the reader opens it.
const finished = ref(props.reading?.finished ?? false);
const ending = ref(false);
const endingOffered = ref(false);
const canOfferEnding = computed(
  () => props.reading != null && !finished.value && !endingOffered.value,
);

function goNext() {
  if (atEnd.value) {
    if (canOfferEnding.value) {
      closeOverlays();
      endingOffered.value = true;
      ending.value = true;
    }
    return;
  }
  if (layout.value === 'pages') {
    const pages = shownPages.value;
    goToPage((pages[pages.length - 1] ?? pageNumber.value) + 1);
  } else {
    goToPage(pageNumber.value + 1);
  }
}

function goPrev() {
  if (layout.value === 'pages') {
    goToPage(spreadStart(pageNumber.value, double.value) - 1);
  } else {
    goToPage(pageNumber.value - 1);
  }
}

function commitPage(event: Event) {
  const input = event.target as HTMLInputElement;
  void jumpToPage(Number(input.value));
  input.value = String(pageNumber.value);
}

function closeOverlays() {
  settingsOpen.value = false;
  panel.value = null;
}

function togglePanel(next: 'contents' | 'search' | 'marks') {
  settingsOpen.value = false;
  panel.value = panel.value === next ? null : next;
  if (panel.value === 'search') {
    void nextTick(() => searchInput.value?.focus());
  }
  if (panel.value === 'contents') {
    void nextTick(() =>
      document
        .querySelector('[data-toc-active="true"]')
        ?.scrollIntoView({ block: 'center' }),
    );
  }
}

function toggleSettings() {
  panel.value = null;
  settingsOpen.value = !settingsOpen.value;
}

watch(chromeVisible, (visible) => {
  if (visible) {
    clearTimeout(focusHintTimer);
    focusHint.value = false;
  }
});

function toggleFocus() {
  closeOverlays();
  chromeVisible.value = !chromeVisible.value;
  clearTimeout(focusHintTimer);
  focusHint.value = !chromeVisible.value && !coarsePointer;
  if (focusHint.value) {
    focusHintTimer = setTimeout(() => {
      focusHint.value = false;
    }, 2500);
  }
}

function onKeydown(event: KeyboardEvent) {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'f') {
    event.preventDefault();
    if (panel.value !== 'search') togglePanel('search');
    else searchInput.value?.focus();
    return;
  }
  if (event.key === 'Escape') {
    event.preventDefault();
    if (ending.value) ending.value = false;
    else if (marks.selection.value) marks.closeSelection();
    else if (settingsOpen.value) settingsOpen.value = false;
    else if (panel.value) panel.value = null;
    else if (!chromeVisible.value && !coarsePointer) chromeVisible.value = true;
    else emit('back');
    return;
  }
  // These cover the page, so their keys do not turn pages.
  if (ending.value || marks.opened.value) return;
  const target = event.target as HTMLElement | null;
  if (target?.closest?.('input, textarea, select')) return;
  if (event.metaKey || event.ctrlKey || event.altKey) return;
  const paged = layout.value === 'pages';
  switch (event.key) {
    case 'ArrowRight':
    case 'ArrowLeft':
      event.preventDefault();
      if (event.key === 'ArrowRight') goNext();
      else goPrev();
      return;
    case 'PageDown':
    case ' ':
      if (!paged || target?.closest?.('button, a')) return;
      event.preventDefault();
      goNext();
      return;
    case 'PageUp':
      if (!paged) return;
      event.preventDefault();
      goPrev();
      return;
    case 'f':
    case 'F':
      toggleFocus();
      return;
    case 'b':
    case 'B':
      toggleBookmark();
      return;
    case 'Backspace':
      event.preventDefault();
      void goBack();
      return;
    case '/':
      event.preventDefault();
      togglePanel('search');
      return;
    case '+':
    case '=':
      changeZoom(0.25);
      return;
    case '-':
      changeZoom(-0.25);
      return;
    case '0':
      changeZoom(1 - zoom.value);
  }
}

// On touch screens a tap near an edge turns the page in Pages layout, a tap
// in the middle shows or hides the toolbars, and a swipe turns the page.
let touchStart: { x: number; y: number } | null = null;
let swiped = false;

function onTouchStart(event: TouchEvent) {
  const touch = event.touches[0];
  touchStart =
    event.touches.length === 1 && touch
      ? { x: touch.clientX, y: touch.clientY }
      : null;
  swiped = false;
}

function onTouchEnd(event: TouchEvent) {
  const touch = event.changedTouches[0];
  if (!touchStart || !touch || layout.value !== 'pages' || zoom.value > 1) {
    return;
  }
  const dx = touch.clientX - touchStart.x;
  const dy = touch.clientY - touchStart.y;
  touchStart = null;
  if (Math.abs(dx) > 50 && Math.abs(dx) > Math.abs(dy) * 1.5) {
    swiped = true;
    if (dx < 0) goNext();
    else goPrev();
  }
}

function onAreaClick(event: MouseEvent) {
  if (!coarsePointer || swiped) return;
  if (marks.selection.value) {
    marks.closeSelection();
    return;
  }
  if (!window.getSelection()?.isCollapsed) return;
  if (settingsOpen.value || panel.value) {
    closeOverlays();
    return;
  }
  const box = viewport.value?.getBoundingClientRect();
  if (!box) return;
  const x = (event.clientX - box.left) / box.width;
  if (layout.value === 'pages' && x < 0.25) goPrev();
  else if (layout.value === 'pages' && x > 0.75) goNext();
  else chromeVisible.value = !chromeVisible.value;
}

// Highlights and bookmarks. A click on a highlight, or a selection, opens a card.
const marks = useReaderMarks(
  props.source.kind === 'book' ? props.source.bookId : null,
  {
    describe: ({ anchor }) => placeLabel(parsePdfAnchor(anchor)?.page ?? 1),
    clearSelection: () => window.getSelection()?.removeAllRanges(),
  },
);
const { highlights, bookmarks } = marks;

function placeLabel(page: number): string {
  const entry = outline.value.findLast(
    (item) => item.page != null && item.page <= page,
  );
  return entry ? `${entry.label.slice(0, 80)} · p. ${page}` : `p. ${page}`;
}

/** Convert a box in the window to one in the reading area. */
function boxInArea(rect: DOMRect): ViewBox {
  const origin = viewport.value!.getBoundingClientRect();
  return {
    left: rect.left - origin.left,
    right: rect.right - origin.left,
    top: rect.top - origin.top,
    bottom: rect.bottom - origin.top,
  };
}

function onSelection(selected: { range: Range; text: string } | null) {
  if (!selected || !viewport.value?.contains(selected.range.startContainer)) {
    marks.select(null);
    return;
  }
  const { range } = selected;
  const host =
    range.startContainer.parentElement?.closest<HTMLElement>('[data-pdf-page]');
  const layer = host?.querySelector<HTMLElement>('.pdf-text-layer');
  const offsets = layer && layerOffsets(layer, range);
  const page = Number(host?.dataset.pdfPage);
  marks.select({
    // Lines in a PDF end where the page does, not where a paragraph does.
    text: selected.text.replace(/\s+/g, ' '),
    place: offsets
      ? {
          anchor: pdfAnchor({ page, from: offsets.from, to: offsets.to }),
          progress:
            ((page - 1 + offsets.from / offsets.length) / pageCount.value) *
            100,
        }
      : null,
    box: boxInArea(range.getBoundingClientRect()),
  });
}

let stopSelection: (() => void) | null = null;
onMounted(() => {
  if (props.source.kind === 'book')
    stopSelection = watchSelection(document, onSelection);
});
onBeforeUnmount(() => stopSelection?.());
watch([pageNumber, zoom, layout], marks.closeSelection);

async function openMark(page: number) {
  if (!dockedPanel.value) panel.value = null;
  await nextTick();
  await jumpToPage(Math.min(page, pageCount.value));
}
/** The page of a mark that was made in another file of this book. */
function pageNear(progress: number | null) {
  return Math.floor(((progress ?? 0) / 100) * pageCount.value) + 1;
}
function openHighlight(highlight: Highlight) {
  return openMark(
    parsePdfAnchor(highlight.anchor)?.page ?? pageNear(highlight.progress),
  );
}
function openBookmark(bookmark: Bookmark) {
  return openMark(
    parsePdfBookmark(bookmark.location) ?? pageNear(bookmark.progress),
  );
}
/** Open the highlight that a link from the book page asks for. */
function openRequested() {
  const id = props.openQuote;
  const highlight = id && highlights.value.find((item) => item.id === id);
  if (highlight) void openHighlight(highlight);
}

const bookmarkHere = computed(() =>
  bookmarks.value.find((bookmark) => {
    const page = parsePdfBookmark(bookmark.location);
    return page != null && layout.value === 'pages'
      ? shownPages.value.includes(page)
      : page === pageNumber.value;
  }),
);

function toggleBookmark() {
  if (!pdf.value || props.source.kind !== 'book') return;
  if (bookmarkHere.value) void marks.removeBookmark(bookmarkHere.value);
  else {
    void marks.addBookmark({
      location: pdfBookmark(pageNumber.value),
      label: placeLabel(pageNumber.value),
      progress: ((pageNumber.value - 1) / pageCount.value) * 100,
    });
  }
}

async function goToEntry(entry: PdfOutlineEntry) {
  if (entry.page == null) return;
  if (!dockedPanel.value) panel.value = null;
  await nextTick();
  await jumpToPage(entry.page);
}

// Search
const searchQuery = ref('');
const searchResults = shallowRef<PdfSearchResult[]>([]);
const searching = ref(false);
const searchedFor = ref('');
let searchAbort: AbortController | null = null;
let searchTimer: ReturnType<typeof setTimeout> | undefined;

function clearHighlight() {
  highlight.value = null;
  if (typeof CSS !== 'undefined' && 'highlights' in CSS) {
    CSS.highlights.delete(PDF_SEARCH_HIGHLIGHT);
  }
}

async function runSearch() {
  clearTimeout(searchTimer);
  const query = searchQuery.value.trim();
  searchAbort?.abort();
  searchResults.value = [];
  searchedFor.value = query;
  clearHighlight();
  if (!query || !pdf.value) return;
  const abort = new AbortController();
  searchAbort = abort;
  searching.value = true;
  try {
    for await (const batch of searchPdf(pdf.value, query, abort.signal)) {
      if (abort.signal.aborted) return;
      searchResults.value = [...searchResults.value, ...batch];
    }
  } catch {
    if (!abort.signal.aborted) error.value = 'Search failed.';
  } finally {
    if (searchAbort === abort) searching.value = false;
  }
}

watch(searchQuery, (query) => {
  clearTimeout(searchTimer);
  const trimmed = query.trim();
  if (trimmed === searchedFor.value) return;
  if (trimmed && trimmed.length < 2) return;
  searchTimer = setTimeout(() => void runSearch(), trimmed ? 350 : 0);
});

async function openSearchResult(result: PdfSearchResult) {
  if (!dockedPanel.value) panel.value = null;
  clearHighlight();
  await nextTick();
  await jumpToPage(result.page);
  highlight.value = {
    page: result.page,
    query: searchedFor.value,
    occurrence: result.occurrence,
  };
}

// Closing search removes the highlight. Opening a result in a narrow window
// also closes the panel, but this watcher runs before the new highlight is set.
watch(panel, (now, before) => {
  if (before === 'search' && now !== 'search') clearHighlight();
});

// The highlight goes away once its page leaves the screen.
watch(pageNumber, (page) => {
  const marked = highlight.value?.page;
  if (marked == null) return;
  const away =
    layout.value === 'pages'
      ? !shownPages.value.includes(marked)
      : page !== marked;
  if (away) clearHighlight();
});

const searchStatus = computed(() => {
  if (!searchedFor.value) return '';
  const count = searchResults.value.length;
  if (searching.value)
    return count ? `Searching… ${count} found` : 'Searching…';
  if (!count) return 'No matches';
  return count === 1 ? '1 match' : `${count >= 500 ? '500+' : count} matches`;
});

// Changing the layout keeps the page.
watch([layout, double], async () => {
  await nextTick();
  if (layout.value === 'scroll') scrollToPage(pageNumber.value);
  else if (viewport.value) viewport.value.scrollTop = 0;
});

const wakeLock = useWakeLock();

onBeforeRouteLeave(positionQueue.flush);
onMounted(() => {
  window.addEventListener('keydown', onKeydown);
  window.addEventListener('pagehide', onPageHide);
  if (wakeLock.isSupported.value)
    void wakeLock.request('screen').catch(() => {});
  resizeObserver = new ResizeObserver(() => {
    cancelAnimationFrame(resizeFrame);
    resizeFrame = requestAnimationFrame(updateArea);
  });
  if (viewport.value) resizeObserver.observe(viewport.value);
  void openPdf();
});
onBeforeUnmount(() => {
  disposed = true;
  cancelAnimationFrame(scrollFrame);
  clearTimeout(focusHintTimer);
  clearTimeout(searchTimer);
  searchAbort?.abort();
  clearHighlight();
  void positionQueue.flush();
  resizeObserver?.disconnect();
  cancelAnimationFrame(resizeFrame);
  window.removeEventListener('keydown', onKeydown);
  window.removeEventListener('pagehide', onPageHide);
  void wakeLock.release().catch(() => {});
  void loadingTask?.destroy();
});
</script>

<template>
  <section
    class="reader-root relative h-full w-full overflow-hidden"
    :style="rootStyle"
    aria-label="PDF reader"
  >
    <!-- Contents and search panel -->
    <aside
      v-if="panel"
      class="reader-panel absolute inset-y-0 left-0 z-40 flex w-full flex-col sm:w-80"
      :class="{ 'reader-panel--floating': !dockedPanel }"
      :aria-label="PANELS[panel].label"
      @keydown.esc.stop="panel = null"
    >
      <div class="flex h-14 shrink-0 items-center gap-1 px-3">
        <div class="flex flex-1 gap-4 pl-1" role="tablist">
          <button
            type="button"
            role="tab"
            class="reader-tab"
            :aria-selected="panel === 'contents'"
            @click="panel = 'contents'"
          >
            Contents
          </button>
          <button
            type="button"
            role="tab"
            class="reader-tab"
            :aria-selected="panel === 'search'"
            @click="togglePanel('search')"
          >
            Search
          </button>
          <button
            v-if="props.source.kind === 'book'"
            type="button"
            role="tab"
            class="reader-tab"
            :aria-selected="panel === 'marks'"
            @click="panel = 'marks'"
          >
            Highlights
          </button>
        </div>
        <button
          type="button"
          :aria-label="PANELS[panel].close"
          class="reader-icon-btn"
          @click="panel = null"
        >
          <Icon name="lucide:x" class="text-lg" />
        </button>
      </div>

      <nav
        v-if="panel === 'contents'"
        class="min-h-0 flex-1 overflow-y-auto pb-4"
        aria-label="Table of contents"
      >
        <p v-if="!outline.length" class="px-4 py-2 text-sm reader-muted">
          This PDF has no table of contents.
        </p>
        <button
          v-for="entry in outline"
          :key="entry.key"
          type="button"
          class="reader-row reader-row--split"
          :class="{
            'reader-row--active': activeEntry?.key === entry.key,
            'reader-row--sub': entry.depth > 0,
          }"
          :data-toc-active="activeEntry?.key === entry.key"
          :aria-current="
            activeEntry?.key === entry.key ? 'location' : undefined
          "
          :disabled="entry.page == null"
          :style="{ paddingLeft: `${18 + entry.depth * 16}px` }"
          @click="goToEntry(entry)"
        >
          <span class="min-w-0 flex-1">{{ entry.label }}</span>
          <span
            v-if="entry.page != null"
            class="shrink-0 text-xs tabular-nums reader-muted"
            >{{ entry.page }}</span
          >
        </button>
      </nav>

      <ReaderMarks
        v-else-if="panel === 'marks'"
        :highlights="highlights"
        :bookmarks="bookmarks"
        :failed="marks.loadFailed.value"
        @highlight="openHighlight"
        @bookmark="openBookmark"
        @remove-bookmark="marks.removeBookmark"
        @copy="marks.copy(highlightsAsMarkdown(props.title, highlights))"
        @retry="marks.load"
      />

      <div v-else class="flex min-h-0 flex-1 flex-col">
        <form class="px-3 pb-2" role="search" @submit.prevent="runSearch">
          <label class="reader-search">
            <Icon
              name="lucide:search"
              class="shrink-0 text-base reader-muted"
            />
            <input
              ref="searchInput"
              v-model="searchQuery"
              type="search"
              aria-label="Search in PDF"
              placeholder="Search in PDF"
              class="min-w-0 flex-1 bg-transparent outline-none"
              enterkeyhint="search"
            />
          </label>
        </form>
        <p
          v-if="searchStatus"
          class="px-4 pb-2 text-xs reader-muted"
          role="status"
        >
          {{ searchStatus }}
        </p>
        <ol class="m-0 min-h-0 flex-1 list-none overflow-y-auto p-0 pb-4">
          <li v-for="(result, i) in searchResults" :key="i">
            <button
              type="button"
              class="reader-row reader-result"
              @click="openSearchResult(result)"
            >
              <span class="mb-1 block truncate text-xs reader-muted"
                >Page {{ result.page
                }}{{
                  entryLabel(result.page) ? ` · ${entryLabel(result.page)}` : ''
                }}</span
              >
              <span class="reader-snippet block"
                >{{ result.before
                }}<mark class="reader-mark">{{ result.match }}</mark
                >{{ result.after }}</span
              >
            </button>
          </li>
        </ol>
      </div>
    </aside>
    <div
      v-if="panel && !dockedPanel"
      class="reader-scrim absolute inset-0 z-[35]"
      @pointerdown="panel = null"
    />

    <div
      class="reader-main absolute inset-y-0 right-0"
      :style="{ left: dockedPanel ? `${PANEL_WIDTH}px` : '0px' }"
    >
      <!-- Top bar -->
      <header
        class="reader-bar absolute inset-x-0 top-0 z-30 flex h-14 items-center gap-1 px-2 sm:px-3"
        :class="chromeVisible ? 'reader-bar--shown' : 'reader-bar--hidden'"
        :aria-hidden="!chromeVisible"
        :inert="!chromeVisible || undefined"
      >
        <button
          type="button"
          aria-label="Back to book"
          class="reader-icon-btn"
          @click="emit('back')"
        >
          <Icon name="lucide:chevron-left" class="text-xl" />
        </button>
        <div class="min-w-0 flex-1 px-1 leading-tight">
          <h1 class="truncate text-sm font-medium">{{ bookTitle }}</h1>
          <p
            v-if="activeEntry"
            class="truncate text-xs reader-muted"
            aria-live="polite"
          >
            {{ activeEntry.label }}
          </p>
        </div>
        <div
          v-if="!narrowScreen"
          class="reader-zoom mr-1"
          role="group"
          aria-label="Zoom"
        >
          <button
            type="button"
            aria-label="Zoom out"
            class="reader-icon-btn"
            :disabled="loading || zoom <= 0.5"
            @click="changeZoom(-0.25)"
          >
            <Icon name="lucide:minus" class="text-base" />
          </button>
          <button
            v-tooltip="'Fit the page (0)'"
            type="button"
            aria-label="Reset zoom"
            class="reader-zoom-value"
            :disabled="loading"
            @click="changeZoom(1 - zoom)"
          >
            {{ Math.round(zoom * 100) }}%
          </button>
          <button
            type="button"
            aria-label="Zoom in"
            class="reader-icon-btn"
            :disabled="loading || zoom >= 3"
            @click="changeZoom(0.25)"
          >
            <Icon name="lucide:plus" class="text-base" />
          </button>
        </div>
        <button
          v-tooltip="'Contents'"
          type="button"
          aria-label="Table of contents"
          class="reader-icon-btn"
          :aria-pressed="panel === 'contents'"
          :disabled="!pdf"
          @click.stop="togglePanel('contents')"
        >
          <Icon name="lucide:list" class="text-lg" />
        </button>
        <button
          v-tooltip="'Search (/)'"
          type="button"
          aria-label="Search in book"
          class="reader-icon-btn"
          :aria-pressed="panel === 'search'"
          :disabled="!pdf"
          @click.stop="togglePanel('search')"
        >
          <Icon name="lucide:search" class="text-lg" />
        </button>
        <template v-if="props.source.kind === 'book'">
          <button
            v-tooltip="'Highlights'"
            type="button"
            aria-label="Highlights and bookmarks"
            class="reader-icon-btn"
            :aria-pressed="panel === 'marks'"
            :disabled="!pdf"
            @click.stop="togglePanel('marks')"
          >
            <Icon name="lucide:highlighter" class="text-lg" />
          </button>
          <button
            v-tooltip="'Bookmark (B)'"
            type="button"
            aria-label="Bookmark this page"
            class="reader-icon-btn"
            :class="{ 'reader-icon-btn--on': bookmarkHere }"
            :aria-pressed="bookmarkHere != null"
            :disabled="!pdf"
            @click.stop="toggleBookmark"
          >
            <Icon name="lucide:bookmark" class="text-lg" />
          </button>
        </template>
        <button
          v-tooltip="'Reader settings'"
          type="button"
          aria-label="Reader settings"
          class="reader-icon-btn"
          :aria-expanded="settingsOpen"
          @click.stop="toggleSettings"
        >
          <span class="reader-aa" aria-hidden="true"
            ><span class="text-[0.8em]">A</span>a</span
          >
        </button>
        <button
          v-if="!coarsePointer"
          v-tooltip="'Focus mode (F)'"
          type="button"
          aria-label="Focus mode"
          class="reader-icon-btn"
          @click.stop="toggleFocus"
        >
          <Icon name="lucide:maximize-2" class="text-base" />
        </button>
      </header>

      <!-- Reading area -->
      <div
        class="absolute inset-x-0 transition-[top,bottom] duration-150"
        :class="pinnedChrome ? 'top-14 bottom-16' : 'top-0 bottom-0'"
      >
        <div
          ref="viewport"
          class="pdf-area absolute inset-0 overflow-auto"
          :aria-busy="loading || rendering"
          @scroll.passive="onScroll"
          @click="onAreaClick"
          @touchstart.passive="onTouchStart"
          @touchend.passive="onTouchEnd"
        >
          <div
            v-if="pdf && viewport"
            class="reader-content flex w-max min-w-full"
            :class="
              layout === 'pages'
                ? 'min-h-full items-center justify-center'
                : 'flex-col items-center'
            "
            :style="{ padding: `${PAD}px`, gap: `${PAGE_GAP}px` }"
          >
            <PdfPage
              v-for="page in shownPages"
              :key="page"
              :pdf="pdf"
              :page="page"
              :viewport="viewport"
              :width="pageBox.width"
              :height="pageBox.height"
              :zoom="zoom"
              :default-ratio="defaultRatio"
              :highlight="highlight?.page === page ? highlight : null"
              :marks="highlights"
              @mark="
                (id, rect) =>
                  (marks.opened.value = {
                    id,
                    box: boxInArea(rect),
                    writing: false,
                  })
              "
              @rendered="pageRendered"
              @failed="
                error =
                  'Could not display this PDF page. Try again or download the file.';
                rendering = false;
              "
            />
          </div>
        </div>

        <template v-if="pdf && layout === 'pages' && !coarsePointer">
          <button
            type="button"
            tabindex="-1"
            aria-hidden="true"
            class="reader-edge-btn left-0"
            :disabled="atStart"
            @click.stop="goPrev"
          >
            <Icon name="lucide:chevron-left" class="text-2xl" />
          </button>
          <button
            type="button"
            tabindex="-1"
            aria-hidden="true"
            class="reader-edge-btn right-0"
            :disabled="atEnd && !canOfferEnding"
            @click.stop="goNext"
          >
            <Icon name="lucide:chevron-right" class="text-2xl" />
          </button>
        </template>

        <div
          v-if="loading || (rendering && !error)"
          role="status"
          class="reader-pill absolute top-3 left-1/2 z-10 -translate-x-1/2 text-xs"
        >
          Loading PDF…
        </div>
        <div
          v-if="error"
          role="alert"
          class="absolute inset-0 z-20 flex flex-col items-center justify-center gap-3 p-6 text-center"
        >
          <p class="max-w-md text-sm">{{ error }}</p>
          <div class="flex flex-wrap justify-center gap-2">
            <a :href="downloadUrl" class="reader-pill">Download PDF</a>
            <button
              type="button"
              class="reader-pill"
              :disabled="loading"
              @click="openPdf()"
            >
              Try again
            </button>
            <button type="button" class="reader-pill" @click="emit('back')">
              Back to book
            </button>
          </div>
        </div>

        <ReaderMarkCards :marks="marks" />

        <div
          v-if="settingsOpen"
          class="absolute inset-0 z-20"
          @pointerdown="closeOverlays"
        />

        <template v-if="!chromeVisible && !coarsePointer">
          <div
            class="pointer-events-none absolute inset-x-0 bottom-0 z-10 h-0.5 reader-track"
          >
            <div
              class="h-full reader-track-fill"
              :style="{ width: `${(fraction ?? 0) * 100}%` }"
            />
          </div>
          <div class="group absolute right-0 top-0 z-10 h-16 w-16">
            <button
              type="button"
              aria-label="Exit focus mode"
              class="reader-icon-btn absolute right-3 top-3 opacity-0 transition-opacity group-hover:opacity-100 focus-visible:opacity-100"
              @click="toggleFocus"
            >
              <Icon name="lucide:minimize-2" class="text-lg" />
            </button>
          </div>
        </template>
        <div
          v-if="focusHint"
          role="status"
          class="reader-pill pointer-events-none absolute bottom-5 left-1/2 z-10 -translate-x-1/2 text-xs"
        >
          Press F or Esc to show the toolbars
        </div>
      </div>

      <!-- Bottom bar -->
      <footer
        class="reader-bar absolute inset-x-0 bottom-0 z-30 flex h-16 flex-col justify-center gap-2 px-4 text-xs sm:px-6"
        :class="
          chromeVisible ? 'reader-bar--shown' : 'reader-bar--hidden-bottom'
        "
        :aria-hidden="!chromeVisible"
        :inert="!chromeVisible || undefined"
      >
        <ReaderProgress
          :segments="chapterSegments"
          :fraction="fraction"
          :steps="Math.max(1, pageCount)"
          :value-text="`Page ${pageNumber} of ${pageCount}`"
          :label="scrubLabel"
          @commit="jumpToPage(pageForFraction($event))"
        />
        <div class="flex items-center justify-between gap-3 tabular-nums">
          <div class="flex items-center gap-1 reader-muted" aria-label="Pages">
            <button
              type="button"
              aria-label="Previous page"
              class="reader-step"
              :disabled="loading || atStart"
              @click="goPrev"
            >
              <Icon name="lucide:chevron-left" class="text-sm" />
            </button>
            <label class="flex items-center gap-1">
              <span>Page</span>
              <input
                :value="pageNumber"
                aria-label="Page number"
                type="number"
                min="1"
                :max="pageCount || 1"
                :disabled="loading || !pageCount"
                class="reader-page-input"
                @change="commitPage"
              />
              <span class="whitespace-nowrap">of {{ pageCount || '—' }}</span>
            </label>
            <button
              type="button"
              aria-label="Next page"
              class="reader-step"
              :disabled="loading || (atEnd && !canOfferEnding)"
              @click="goNext"
            >
              <Icon name="lucide:chevron-right" class="text-sm" />
            </button>
          </div>
          <span
            v-if="saveError"
            role="alert"
            class="flex min-w-0 items-center gap-2 text-(--contrast-error-color)"
          >
            <span class="truncate">{{ saveError }}</span>
            <button
              type="button"
              class="shrink-0 underline"
              @click="positionQueue.flush"
            >
              Retry save
            </button>
          </span>
          <button
            v-else-if="backTo"
            v-tooltip="'Back (Backspace)'"
            type="button"
            class="reader-back"
            @click="goBack"
          >
            <Icon name="lucide:undo-2" class="text-sm" />
            Back to page {{ backTo }}
          </button>
          <span class="shrink-0 reader-muted" aria-label="Progress">
            {{ percent == null ? '—' : `${percent}%` }}
          </span>
        </div>
      </footer>

      <ReaderFinish
        v-if="ending && source.kind === 'book'"
        :book-id="source.bookId"
        :title="bookTitle"
        :rating="reading?.rating ?? null"
        :more-after="false"
        @finished="finished = true"
        @close="ending = false"
        @leave="emit('back')"
      />

      <!-- Settings -->
      <div
        v-if="settingsOpen"
        class="reader-sheet fixed inset-x-0 bottom-0 z-50 max-h-[85dvh] overflow-y-auto px-5 pb-6 pt-3 sm:absolute sm:inset-x-auto sm:bottom-auto sm:right-3 sm:top-16 sm:w-[22rem] sm:p-5"
        role="dialog"
        aria-label="Reader settings"
        @click.stop
        @keydown.esc.stop="settingsOpen = false"
      >
        <div class="reader-grab sm:hidden" aria-hidden="true" />
        <div class="space-y-5">
          <fieldset>
            <legend class="reader-label">Theme</legend>
            <div class="grid grid-cols-5 gap-2">
              <label
                v-for="(choice, value) in READER_THEMES"
                :key="value"
                class="cursor-pointer"
              >
                <input
                  v-model="themeChoice"
                  type="radio"
                  name="reader-theme"
                  :value="value"
                  class="peer sr-only"
                />
                <span class="reader-theme">
                  <span
                    class="reader-swatch"
                    aria-hidden="true"
                    :style="
                      choice.palette
                        ? {
                            background: choice.palette.bg,
                            color: choice.palette.text,
                          }
                        : {
                            background: 'var(--bg-color)',
                            color: 'var(--text-color)',
                          }
                    "
                    >Aa</span
                  >
                  <span class="reader-theme-name">{{ choice.label }}</span>
                </span>
              </label>
            </div>
          </fieldset>

          <ReaderDimming />

          <div v-if="narrowScreen">
            <div class="reader-label">Zoom</div>
            <div class="reader-segmented grid-cols-3">
              <button
                type="button"
                aria-label="Zoom out"
                :disabled="zoom <= 0.5"
                @click="changeZoom(-0.25)"
              >
                <span>−</span>
              </button>
              <button
                type="button"
                aria-label="Reset zoom"
                @click="changeZoom(1 - zoom)"
              >
                <span class="tabular-nums">{{ Math.round(zoom * 100) }}%</span>
              </button>
              <button
                type="button"
                aria-label="Zoom in"
                :disabled="zoom >= 3"
                @click="changeZoom(0.25)"
              >
                <span>+</span>
              </button>
            </div>
          </div>

          <div
            class="grid gap-5"
            :class="{ 'grid-cols-2': layout === 'pages' && spreadFits }"
          >
            <fieldset>
              <legend class="reader-label">Layout</legend>
              <div class="reader-segmented grid-cols-2">
                <label v-for="choice in LAYOUT_CHOICES" :key="choice.value">
                  <input
                    v-model="displayMode"
                    type="radio"
                    name="reader-layout"
                    :value="choice.value"
                    class="peer sr-only"
                  />
                  <span>{{ choice.label }}</span>
                </label>
              </div>
            </fieldset>
            <fieldset v-if="layout === 'pages' && spreadFits">
              <legend class="reader-label">Columns</legend>
              <div class="reader-segmented grid-cols-2">
                <label v-for="choice in COLUMN_CHOICES" :key="choice.value">
                  <input
                    v-model="columns"
                    type="radio"
                    name="reader-columns"
                    :value="choice.value"
                    class="peer sr-only"
                  />
                  <span>{{ choice.label }}</span>
                </label>
              </div>
            </fieldset>
          </div>

          <a :href="downloadUrl" class="reader-more-link">
            Download PDF
            <Icon name="lucide:download" class="text-sm" />
          </a>
        </div>
      </div>
    </div>
  </section>
</template>
