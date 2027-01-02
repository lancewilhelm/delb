<script setup lang="ts">
import { useMediaQuery, useWakeLock, useWindowSize } from '@vueuse/core';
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
import { useUserSettingsStore } from '~/stores/userSettings';
import type { ReaderTheme } from '~/stores/userSettings';
import { useReaderJumps } from '~/composables/useReaderJumps';
import { useReaderMarks } from '~/composables/useReaderMarks';
import { $fetch } from '~/utils/apiFetch';
import ReaderCard from '~/components/Readers/ReaderCard.vue';
import ReaderDimming from '~/components/Readers/ReaderDimming.vue';
import ReaderFinish from '~/components/Readers/ReaderFinish.vue';
import ReaderMarkCards from '~/components/Readers/ReaderMarkCards.vue';
import ReaderMarks from '~/components/Readers/ReaderMarks.vue';
import ReaderJumps from '~/components/Readers/ReaderJumps.vue';
import ReaderProgress from '~/components/Readers/ReaderProgress.vue';
import ReaderThemes from '~/components/Readers/ReaderThemes.vue';
import { installReaderFonts, READER_FONT_FACES } from '~/utils/epub/fonts';
import {
  FONT_STACKS,
  type ReaderColumns,
  type ReaderFontFamily,
  type ReaderPageWidth,
  type ReaderSpacing,
  type ReaderTextAlign,
  type ReaderTypography,
} from '~/utils/epub/layout';
import {
  createProgressModel,
  flattenToc,
  lastTextSection,
  type FlatTocEntry,
  type Publication,
} from '~/utils/epub/publication';
import {
  searchPublication,
  type SearchCursor,
  type SearchResult,
} from '~/utils/epub/search';
import { readerPalette, readerRootStyle } from '~/utils/epub/themes';
import {
  EpubView,
  type NotePreview,
  type Relocation,
  type TapZone,
  type ViewTarget,
} from '~/utils/epub/view';
import { readerEndpoints, type ReaderSource } from '~/utils/readerFile';
import { progressSegments } from '~/utils/readerProgress';
import {
  createPaceTracker,
  createWordEstimate,
  formatReadingTime,
} from '~/utils/readingPace';
import {
  highlightsAsMarkdown,
  parseEpubAnchor,
  type Bookmark,
  type Highlight,
} from '~/utils/readerMarks';
import { createReadingPositionQueue } from '~/utils/readingPositionQueue';
import { extractFetchErrorMessage } from '~/utils/responseError';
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

const endpoints = computed(() => readerEndpoints(props.source));
const host = ref<HTMLElement | null>(null);
const searchInput = ref<HTMLInputElement | null>(null);
const publication = shallowRef<Publication | null>(null);
const baseUrl = ref('');
const opening = ref(true);
const sectionLoading = ref(false);
const errorMessage = ref<string | null>(null);
const saveErrorMessage = ref<string | null>(null);
const relocation = shallowRef<Relocation | null>(null);
const panel = ref<'contents' | 'search' | 'marks' | null>(null);
const PANELS = {
  contents: { label: 'Contents', close: 'Close table of contents' },
  search: { label: 'Search', close: 'Close search' },
  marks: { label: 'Highlights', close: 'Close highlights' },
};
const settingsOpen = ref(false);
const chromeVisible = ref(true);
const focusHint = ref(false);
let view: EpubView | null = null;
let focusHintTimer: ReturnType<typeof setTimeout> | undefined;

const coarsePointer =
  typeof window !== 'undefined' &&
  window.matchMedia?.('(pointer: coarse)').matches;

// On touch screens the bars float over the page and a tap in the middle
// shows or hides them, so the text never moves. With a mouse they take
// their own space until focus mode hides them.
const pinnedChrome = computed(() => !coarsePointer && chromeVisible.value);

// On wide screens the contents and search panel sits beside the text, so the
// book stays readable while it is open. Narrower screens show it over a
// dimmed page.
const PANEL_WIDTH = 320;
const wideScreen = useMediaQuery('(min-width: 1024px)');
const dockedPanel = computed(() => panel.value != null && wideScreen.value);
const { width: windowWidth } = useWindowSize();

const userSettings = useUserSettingsStore();
const fontSize = userSettings.settingRef<number>('reader.fontSize');
const spacing = userSettings.settingRef<ReaderSpacing>('reader.spacing');
const columns = userSettings.settingRef<ReaderColumns>('reader.columns');
const theme = userSettings.settingRef<ReaderTheme>('reader.theme');
const displayMode = userSettings.settingRef<'pages' | 'scroll'>(
  'reader.displayMode',
);
const minSpreadWidth = userSettings.settingRef<number>('reader.minSpreadWidth');
const fontFamily = userSettings.settingRef<ReaderFontFamily>('reader.typeface');
const textAlign = userSettings.settingRef<ReaderTextAlign>('reader.textAlign');
const pageWidth = userSettings.settingRef<ReaderPageWidth>('reader.pageWidth');
const textOpacity = userSettings.settingRef<number>('reader.textOpacity');
const dimInterface = userSettings.settingRef<boolean>('reader.dimInterface');

const chapterStatusChoice = userSettings.settingRef<'time' | 'book' | 'pages'>(
  'reader.chapterStatus',
);
const savedPace = userSettings.settingRef<number>('reader.wordsPerMinute');

const palette = computed(() => readerPalette(theme.value));
const flow = computed(() =>
  displayMode.value === 'scroll' ? 'scrolled' : 'paginated',
);
const typography = computed<ReaderTypography>(() => ({
  fontSize: fontSize.value ?? 100,
  spacing: spacing.value ?? 'normal',
  fontFamily: fontFamily.value ?? 'charis',
  fontFaces: READER_FONT_FACES,
  textAlign: textAlign.value ?? 'publisher',
  colors: {
    bg: palette.value.bg,
    text: palette.value.text,
    link: palette.value.link,
  },
  forceColors: palette.value.dark,
  highlight: palette.value.dark
    ? 'rgba(250, 204, 21, 0.35)'
    : 'rgba(250, 204, 21, 0.5)',
}));

const rootStyle = computed(() =>
  readerRootStyle(palette.value, {
    textOpacity: textOpacity.value,
    dimInterface: dimInterface.value,
  }),
);

const FONT_CHOICES: Array<{
  value: ReaderFontFamily;
  label: string;
  preview: Record<string, string>;
}> = [
  {
    value: 'charis',
    label: 'Charis',
    preview: { fontFamily: FONT_STACKS.charis },
  },
  {
    value: 'literata',
    label: 'Literata',
    preview: { fontFamily: FONT_STACKS.literata },
  },
  {
    value: 'geist',
    label: 'Geist',
    preview: { fontFamily: FONT_STACKS.geist },
  },
  {
    value: 'publisher',
    label: 'Original',
    preview: { fontFamily: 'Georgia, serif', fontStyle: 'italic' },
  },
];
const SPACING_CHOICES: Array<{ value: ReaderSpacing; label: string }> = [
  { value: 'compact', label: 'Compact' },
  { value: 'normal', label: 'Normal' },
  { value: 'relaxed', label: 'Relaxed' },
];
const COLUMN_CHOICES: Array<{ value: ReaderColumns; label: string }> = [
  { value: 'single', label: 'Single' },
  { value: 'double', label: 'Double' },
];
const ALIGN_CHOICES: Array<{ value: ReaderTextAlign; label: string }> = [
  { value: 'publisher', label: 'Original' },
  { value: 'start', label: 'Left' },
  { value: 'justify', label: 'Justified' },
];
const WIDTH_CHOICES: Array<{ value: ReaderPageWidth; label: string }> = [
  { value: 'narrow', label: 'Narrow' },
  { value: 'medium', label: 'Medium' },
  { value: 'wide', label: 'Wide' },
  { value: 'full', label: 'Full' },
];
const LAYOUT_CHOICES: Array<{ value: 'pages' | 'scroll'; label: string }> = [
  { value: 'pages', label: 'Pages' },
  { value: 'scroll', label: 'Scroll' },
];

/** Whether the window is wide enough for the Double columns choice. */
const spreadFits = computed(
  () =>
    windowWidth.value - (dockedPanel.value ? PANEL_WIDTH : 0) >=
    (minSpreadWidth.value ?? 1100),
);

const flatToc = computed(() => flattenToc(publication.value?.toc));
const bookTitle = computed(
  () => props.title || publication.value?.title || 'Reader',
);

/** The contents entry for the reading position. */
const activeTocEntry = computed<FlatTocEntry | null>(() => {
  const at = relocation.value;
  if (!at || !view) return null;
  let best: FlatTocEntry | null = null;
  for (const entry of flatToc.value) {
    if (entry.section < 0 || entry.section > at.section) continue;
    if (entry.section < at.section || !entry.fragment) {
      best = entry;
      continue;
    }
    const offset = view.compareFragment(entry.fragment);
    if (offset == null || offset <= 0) best = entry;
  }
  return best;
});

/** The section where the text ends, before any notes or index. */
const textEnd = computed(() =>
  publication.value
    ? lastTextSection(publication.value.sections, flatToc.value)
    : -1,
);
// Turning past the end of the text offers to finish the book, once each time
// that the reader opens it.
const finished = ref(props.reading?.finished ?? false);
const ending = ref(false);
const endingOffered = ref(false);
const canOfferEnding = computed(
  () => props.reading != null && !finished.value && !endingOffered.value,
);

function onSectionEnd(section: number): boolean {
  if (section !== textEnd.value || !canOfferEnding.value) return false;
  closeOverlays();
  endingOffered.value = true;
  ending.value = true;
  return true;
}

function closeEnding() {
  ending.value = false;
  host.value?.querySelector('iframe')?.focus({ preventScroll: true });
}

function continueAfterText() {
  closeEnding();
  goNext();
}

/** The chapter label of a section, for search results and the scrubber. */
function sectionLabel(section: number): string {
  let label = '';
  for (const entry of flatToc.value) {
    if (entry.section >= 0 && entry.section <= section) label = entry.label;
  }
  return label;
}

const percent = computed(() =>
  relocation.value ? Math.floor(relocation.value.fraction * 100) : null,
);
// The reader's pace, learned while the book is open. It is saved when the
// reader closes or the tab is hidden, not on every page.
const pace = createPaceTracker(savedPace.value);
const wordsPerMinute = ref(pace.wordsPerMinute);
function savePace() {
  if (savedPace.value !== wordsPerMinute.value) {
    savedPace.value = wordsPerMinute.value;
  }
}
function timePage() {
  const at = relocation.value;
  const covered =
    (panel.value != null && !dockedPanel.value) ||
    settingsOpen.value ||
    ending.value ||
    note.value != null ||
    marks.selection.value != null ||
    marks.opened.value != null;
  if (
    !at ||
    at.page == null ||
    at.pages == null ||
    covered ||
    document.visibilityState === 'hidden'
  ) {
    pace.pause();
    return;
  }
  pace.show({
    section: at.section,
    page: at.page,
    pages: at.pages,
    words: at.words,
  });
  wordsPerMinute.value = pace.wordsPerMinute;
}

const wordEstimate = computed(() => {
  const sections = publication.value?.sections;
  if (!sections) return null;
  // Non-linear sections, such as pop-up notes, are not read through.
  const all = !sections.some((s) => s.linear);
  return createWordEstimate(
    sections.map((s) => ({ size: all || s.linear ? s.size : 0 })),
  );
});

const canShowTime = computed(() => (relocation.value?.words ?? 0) > 0);
const chapterStatus = computed(() => {
  const at = relocation.value;
  if (!at) return '';
  const words = at.words * (1 - at.sectionFraction);
  const timeFor = (count: number) =>
    formatReadingTime(count, wordsPerMinute.value);
  // The notes and index after the text have only a chapter time.
  if (
    chapterStatusChoice.value === 'book' &&
    canShowTime.value &&
    at.section <= textEnd.value
  ) {
    const after =
      wordEstimate.value?.wordsAfter(at.section, textEnd.value) ?? 0;
    return `${timeFor(words + after)} left in book`;
  }
  if (at.pages != null && at.page === at.pages - 1) {
    return 'Last page in chapter';
  }
  if (chapterStatusChoice.value !== 'pages' && canShowTime.value) {
    return `${timeFor(words)} left in chapter`;
  }
  if (at.pages != null && at.page != null) {
    const left = at.pages - at.page - 1;
    return left === 1
      ? '1 page left in chapter'
      : `${left} pages left in chapter`;
  }
  return '';
});
const nextChapterStatus = computed(() => {
  if (chapterStatusChoice.value === 'time') return 'book';
  const hasPages = relocation.value?.pages != null;
  return chapterStatusChoice.value === 'book' && hasPages ? 'pages' : 'time';
});
const CHAPTER_STATUS_TITLES = {
  time: 'Show the time left in the chapter',
  book: 'Show the time left in the book',
  pages: 'Show the pages left',
};
const progressModel = computed(() =>
  publication.value ? createProgressModel(publication.value.sections) : null,
);
function scrubLabel(fraction: number): string {
  const model = progressModel.value;
  const label = model ? sectionLabel(model.locate(fraction).section) : '';
  return `${label ? `${label} · ` : ''}${Math.floor(fraction * 100)}%`;
}

/** One progress bar segment per top-level chapter, sized by its share. */
const chapterSegments = computed(() => {
  const model = progressModel.value;
  if (!model) return progressSegments([]);
  return progressSegments(
    flatToc.value
      .filter((entry) => entry.depth === 0 && entry.section >= 0)
      .map((entry) => model.fractionOf(entry.section, 0)),
  );
});

const positionQueue = createReadingPositionQueue({
  debounceMs: 1500,
  getEndpoint: () => endpoints.value.tracking?.position,
  async save(endpoint, body) {
    try {
      await $fetch(endpoint, { method: 'PUT', body });
      saveErrorMessage.value = null;
    } catch {
      saveErrorMessage.value = 'Could not save your position.';
      return 'retry';
    }
  },
});

function onRelocate(next: Relocation) {
  relocation.value = next;
  wordEstimate.value?.measure(next.section, next.words);
  note.value = null;
  marks.closeSelection();
  const card = marks.opened.value;
  const box = card && view?.highlightBox(card.id);
  if (box) marks.opened.value = { ...card, box };
  timePage();
  positionQueue.schedule(next.cfi, Math.round(next.fraction * 1000) / 10);
}

type SavedPosition = { location: string | null; progress: number | null };
type LatestLog = { progressPercent: number; location: string | null };

async function loadSavedPosition(): Promise<SavedPosition | null> {
  const tracking = endpoints.value.tracking;
  if (!tracking) return null;
  try {
    const res = await $fetch<{ data: SavedPosition }>(tracking.position);
    return res.data;
  } catch {
    return null;
  }
}

async function loadLatestLog(): Promise<LatestLog | null> {
  const tracking = endpoints.value.tracking;
  if (!tracking || !props.progressSyncEnabled) return null;
  try {
    const res = await $fetch<{ data: { logs: LatestLog[] } }>(
      `${tracking.progressLogs}?limit=1`,
    );
    const log = res.data.logs[0];
    return log && Number.isFinite(Number(log.progressPercent))
      ? { progressPercent: Number(log.progressPercent), location: log.location }
      : null;
  } catch {
    return null;
  }
}

/**
 * Open at the saved position, unless progress synced from another device
 * (such as KOReader) is newer. Positions from this reader carry a CFI.
 */
function chooseStart(
  saved: SavedPosition | null,
  log: LatestLog | null,
): ViewTarget | null {
  const cfi = saved?.location?.startsWith('epubcfi(') ? saved.location : null;
  if (log && !log.location?.startsWith('epubcfi(')) {
    // The server logs a change of one percentage point or more.
    const moved =
      saved?.progress == null ||
      Math.abs(log.progressPercent - saved.progress) >= 1;
    if (moved || !cfi) return { fraction: log.progressPercent / 100 };
  }
  return cfi ? { cfi } : null;
}

async function open() {
  opening.value = true;
  errorMessage.value = null;
  view?.destroy();
  view = null;
  clearJumps();
  try {
    const url = `${endpoints.value.book}/files/${encodeURIComponent(props.fileId)}/publication`;
    const [res, saved, log] = await Promise.all([
      $fetch<{ data: { publication: Publication; baseUrl: string } }>(url),
      loadSavedPosition(),
      loadLatestLog(),
    ]);
    const pub = res.data.publication;
    if (pub.encrypted) {
      throw new Error(
        'This EPUB is protected with DRM, so Delb cannot display it. Upload a DRM-free copy to read it here.',
      );
    }
    publication.value = pub;
    baseUrl.value = res.data.baseUrl;
    await nextTick();
    if (!host.value) return;
    view = new EpubView({
      host: host.value,
      publication: pub,
      baseUrl: res.data.baseUrl,
      flow: flow.value,
      pageWidth: pageWidth.value ?? 'medium',
      columns: columns.value ?? 'single',
      minSpreadWidth: minSpreadWidth.value ?? 1100,
      typography: typography.value,
      onRelocate,
      onSectionEnd,
      onTap,
      onKeydown,
      onNote: (next) => {
        note.value = next;
      },
      onSelect: marks.select,
      onHighlight: (id, box) => {
        marks.opened.value = { id, box, writing: false };
      },
      onBookLink: (target) => void jumpTo(target),
      onExternalLink: (href) =>
        window.open(href, '_blank', 'noopener,noreferrer'),
      onLoading: (loading) => {
        sectionLoading.value = loading;
      },
    });
    await view.goTo(chooseStart(saved, log));
    void marks.load().then(openRequested);
    if (coarsePointer) chromeVisible.value = false;
  } catch (err) {
    errorMessage.value =
      extractFetchErrorMessage(err) ?? 'This book could not be opened.';
  } finally {
    opening.value = false;
  }
}

async function navigate(action: () => Promise<void> | undefined) {
  try {
    await action();
  } catch (err) {
    errorMessage.value =
      extractFetchErrorMessage(err) ??
      'This part of the book could not be opened.';
  }
}

const {
  jump,
  goBack,
  goForward,
  clear: clearJumps,
  backTo,
  forwardTo,
} = useReaderJumps<Relocation>({
  current: () => relocation.value,
  same: (a, b) => a.cfi === b.cfi,
  open: (place) => navigate(() => view?.goTo({ cfi: place.cfi })),
});

// The note that a link in the text points at, shown over the page.
const note = shallowRef<NotePreview | null>(null);
const noteBody = ref<HTMLElement | null>(null);
watch(noteBody, (el) => {
  if (el && note.value) el.replaceChildren(note.value.content);
});

// The card follows the size of the book's text, within what it can hold.
const noteScale = computed(() =>
  Math.min(1.5, Math.max(0.9, (fontSize.value ?? 100) / 100)),
);

function closeNote() {
  note.value = null;
  // Keys go back to the page.
  host.value?.querySelector('iframe')?.focus({ preventScroll: true });
}

// Highlights and bookmarks. A click on a highlight, or a selection, opens a card.
const marks = useReaderMarks(
  props.source.kind === 'book' ? props.source.bookId : null,
  {
    describe: ({ progress }) => placeLabel(progress / 100),
    clearSelection: () => view?.clearSelection(),
  },
);
const { highlights, bookmarks } = marks;
watch(highlights, (list) => view?.setHighlights(list));

/** Describe a place on the page that is open. */
function placeLabel(fraction: number): string {
  const label = activeTocEntry.value?.label;
  const place = `${Math.floor(fraction * 100)}%`;
  return label ? `${label.slice(0, 80)} · ${place}` : place;
}

async function openHighlight(highlight: Highlight) {
  if (!dockedPanel.value) panel.value = null;
  await nextTick();
  const start = parseEpubAnchor(highlight.anchor)?.[0];
  await jumpTo(
    start
      ? { cfi: start }
      : { fraction: Math.min(1, (highlight.progress ?? 0) / 100) },
  );
}

async function openBookmark(bookmark: Bookmark) {
  if (!dockedPanel.value) panel.value = null;
  await nextTick();
  await jumpTo(
    bookmark.location.startsWith('epubcfi(')
      ? { cfi: bookmark.location }
      : { fraction: Math.min(1, bookmark.progress / 100) },
  );
}

/** Open the highlight that a link from the book page asks for. */
function openRequested() {
  const id = props.openQuote;
  const highlight = id && highlights.value.find((item) => item.id === id);
  if (highlight) void openHighlight(highlight);
}

const bookmarkHere = computed(() =>
  relocation.value
    ? bookmarks.value.find((bookmark) => view?.shows(bookmark.location))
    : undefined,
);

function toggleBookmark() {
  const at = relocation.value;
  if (!at || props.source.kind !== 'book') return;
  if (bookmarkHere.value) void marks.removeBookmark(bookmarkHere.value);
  else {
    void marks.addBookmark({
      location: at.cfi,
      label: placeLabel(at.fraction),
      progress: at.fraction * 100,
    });
  }
}

function openNote() {
  const target = note.value?.target;
  note.value = null;
  if (target) void jumpTo(target);
}

/** Go to a target and keep the place that it left, for Back. */
function jumpTo(target: ViewTarget) {
  return jump(() => navigate(() => view?.goTo(target)));
}

function goNext() {
  void navigate(() => view?.next());
}

function goPrev() {
  void navigate(() => view?.prev());
}

function onTap(zone: TapZone) {
  if (marks.selection.value) {
    marks.closeSelection();
    return;
  }
  if (settingsOpen.value || panel.value) {
    closeOverlays();
    return;
  }
  if (zone === 'next') goNext();
  else if (zone === 'prev') goPrev();
  else chromeVisible.value = !chromeVisible.value;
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

// The hint only makes sense while the toolbars are hidden.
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

function onKeydown(e: KeyboardEvent): boolean {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'f') {
    e.preventDefault();
    if (panel.value !== 'search') togglePanel('search');
    else searchInput.value?.focus();
    return true;
  }
  if (e.key === 'Escape') {
    e.preventDefault();
    if (ending.value) closeEnding();
    else if (note.value) closeNote();
    else if (marks.selection.value) marks.closeSelection();
    else if (settingsOpen.value) settingsOpen.value = false;
    else if (panel.value) panel.value = null;
    else if (!chromeVisible.value && !coarsePointer) chromeVisible.value = true;
    else emit('back');
    return true;
  }
  // These cover the page, so their keys do not turn pages.
  if (ending.value || marks.opened.value) return true;
  const target = e.target as HTMLElement | null;
  if (target?.closest?.('input, textarea, select')) return false;
  if (e.metaKey || e.ctrlKey || e.altKey) return false;
  if (e.key === 'f' || e.key === 'F') {
    toggleFocus();
    return true;
  }
  if (e.key === 'b' || e.key === 'B') {
    toggleBookmark();
    return true;
  }
  if (e.key === 'Backspace') {
    e.preventDefault();
    void (e.shiftKey ? goForward() : goBack());
    return true;
  }
  if (e.key === '/') {
    e.preventDefault();
    togglePanel('search');
    return true;
  }
  return false;
}

async function goToTocEntry(entry: FlatTocEntry) {
  if (entry.section < 0) return;
  if (!dockedPanel.value) panel.value = null;
  await jumpTo({
    section: entry.section,
    ...(entry.fragment ? { fragment: entry.fragment } : {}),
  });
}

async function onScrubCommit(fraction: number) {
  await jumpTo({ fraction });
}

// Search
const searchQuery = ref('');
const searchResults = shallowRef<SearchResult[]>([]);
// Where the search continues, after it stopped at its limit.
const searchMore = shallowRef<SearchCursor | null>(null);
const searching = ref(false);
const searchedFor = ref('');
let searchAbort: AbortController | null = null;

async function runSearch() {
  clearTimeout(searchTimer);
  const query = searchQuery.value.trim();
  searchAbort?.abort();
  searchResults.value = [];
  searchMore.value = null;
  searchedFor.value = query;
  view?.clearHighlight();
  await collectResults(query, null);
}

function searchOn() {
  if (searching.value || !searchMore.value) return;
  void collectResults(searchedFor.value, searchMore.value);
}

async function collectResults(query: string, from: SearchCursor | null) {
  if (!query || !publication.value || !view) return;
  const kept = searchResults.value;
  const abort = new AbortController();
  searchAbort = abort;
  searching.value = true;
  try {
    const search = searchPublication(
      publication.value,
      baseUrl.value,
      query,
      abort.signal,
      { from },
    );
    while (true) {
      const step = await search.next();
      if (abort.signal.aborted) return;
      if (step.done) {
        searchMore.value = step.value;
        break;
      }
      searchResults.value = [...searchResults.value, ...step.value];
    }
  } catch (err) {
    if (!abort.signal.aborted) {
      // Searching on again starts from the same place.
      if (from) searchResults.value = kept;
      errorMessage.value = extractFetchErrorMessage(err) ?? 'Search failed.';
    }
  } finally {
    if (searchAbort === abort) searching.value = false;
  }
}

// Search as the reader types, after a short pause.
let searchTimer: ReturnType<typeof setTimeout> | undefined;
watch(searchQuery, (query) => {
  clearTimeout(searchTimer);
  const trimmed = query.trim();
  if (trimmed === searchedFor.value) return;
  if (trimmed && trimmed.length < 2) return;
  searchTimer = setTimeout(() => void runSearch(), trimmed ? 350 : 0);
});

// Closing search removes the highlight. Opening a result in a narrow window
// also closes the panel, but this watcher runs before the new highlight is set.
watch(panel, (now, before) => {
  if (before === 'search' && now !== 'search') view?.clearHighlight();
});

async function openSearchResult(result: SearchResult) {
  if (!dockedPanel.value) panel.value = null;
  await jumpTo({ cfi: result.startCfi });
  view?.highlight(result.startCfi, result.endCfi);
}

const searchStatus = computed(() => {
  if (!searchedFor.value) return '';
  const count = searchResults.value.length;
  if (searching.value)
    return count ? `Searching… ${count} found` : 'Searching…';
  if (!count) return 'No matches';
  return count === 1
    ? '1 match'
    : `${count}${searchMore.value ? '+' : ''} matches`;
});

// Keep the screen on while reading on phones and tablets.
const wakeLock = useWakeLock();

function flushOnHide() {
  timePage();
  if (document.visibilityState === 'hidden') {
    savePace();
    void positionQueue.sendOnPageHide('pending')?.catch(() => {});
  }
}
function flushOnPageHide() {
  void positionQueue.sendOnPageHide('pending')?.catch(() => {});
}

watch([typography, flow, pageWidth, columns, minSpreadWidth], () => {
  view?.updateSettings({
    typography: typography.value,
    flow: flow.value,
    pageWidth: pageWidth.value ?? 'medium',
    columns: columns.value ?? 'single',
    minSpreadWidth: minSpreadWidth.value ?? 1100,
  });
});

// Fit the page before the browser paints the new width. Otherwise the text
// first shows off center and then jumps back.
watch(dockedPanel, () => view?.relayout(), { flush: 'post' });

onMounted(() => {
  installReaderFonts();
  document.addEventListener('visibilitychange', flushOnHide);
  window.addEventListener('pagehide', flushOnPageHide);
  if (wakeLock.isSupported.value)
    void wakeLock.request('screen').catch(() => {});
  void open();
});

watch(
  [panel, settingsOpen, ending, note, marks.selection, marks.opened],
  timePage,
);

onBeforeRouteLeave(async () => {
  savePace();
  await positionQueue.flush();
});

onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', flushOnHide);
  window.removeEventListener('pagehide', flushOnPageHide);
  clearTimeout(focusHintTimer);
  clearTimeout(searchTimer);
  searchAbort?.abort();
  void wakeLock.release().catch(() => {});
  void positionQueue.flush();
  view?.destroy();
  view = null;
});
</script>

<template>
  <section
    class="reader-root relative h-full w-full overflow-hidden"
    :style="rootStyle"
    aria-label="EPUB reader"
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
        <p v-if="!flatToc.length" class="px-4 py-2 text-sm reader-muted">
          This book has no table of contents.
        </p>
        <button
          v-for="entry in flatToc"
          :key="entry.key"
          type="button"
          class="reader-row"
          :class="{
            'reader-row--active': activeTocEntry?.key === entry.key,
            'reader-row--sub': entry.depth > 0,
          }"
          :data-toc-active="activeTocEntry?.key === entry.key"
          :aria-current="
            activeTocEntry?.key === entry.key ? 'location' : undefined
          "
          :disabled="entry.section < 0"
          :style="{ paddingLeft: `${18 + entry.depth * 16}px` }"
          @click="goToTocEntry(entry)"
        >
          {{ entry.label }}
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
        @copy="marks.copy(highlightsAsMarkdown(bookTitle, highlights))"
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
              aria-label="Search in book"
              placeholder="Search in book"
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
              <span
                v-if="sectionLabel(result.section)"
                class="mb-1 block truncate text-xs reader-muted"
                >{{ sectionLabel(result.section) }}</span
              >
              <span class="reader-snippet block"
                >{{ result.before
                }}<mark class="reader-mark">{{ result.match }}</mark
                >{{ result.after }}</span
              >
            </button>
          </li>
          <li v-if="searchMore" class="px-4 pt-3">
            <button
              type="button"
              class="reader-pill"
              :aria-disabled="searching"
              @click="searchOn"
            >
              {{ searching ? 'Searching…' : 'Search for more' }}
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
      class="absolute inset-y-0 right-0"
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
            v-if="activeTocEntry"
            class="truncate text-xs reader-muted"
            aria-live="polite"
          >
            {{ activeTocEntry.label }}
          </p>
        </div>
        <button
          v-tooltip="'Contents'"
          type="button"
          aria-label="Table of contents"
          class="reader-icon-btn"
          :aria-pressed="panel === 'contents'"
          :disabled="!publication"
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
          :disabled="!publication"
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
            :disabled="!publication"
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
            :disabled="!publication"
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
          ref="host"
          class="reader-host reader-content absolute inset-0 overflow-hidden"
          :aria-busy="opening || sectionLoading"
        />

        <template
          v-if="
            publication &&
            !errorMessage &&
            flow === 'paginated' &&
            !coarsePointer
          "
        >
          <button
            type="button"
            aria-label="Previous page"
            class="reader-edge-btn left-0"
            :disabled="relocation?.atBookStart"
            @click.stop="goPrev"
          >
            <Icon name="lucide:chevron-left" class="text-2xl" />
          </button>
          <button
            type="button"
            aria-label="Next page"
            class="reader-edge-btn right-0"
            :disabled="relocation?.atBookEnd && !canOfferEnding"
            @click.stop="goNext"
          >
            <Icon name="lucide:chevron-right" class="text-2xl" />
          </button>
        </template>

        <button
          v-if="
            flow === 'scrolled' &&
            relocation?.atSectionEnd &&
            (!relocation.atBookEnd || canOfferEnding) &&
            !sectionLoading
          "
          type="button"
          class="reader-pill absolute bottom-6 left-1/2 z-10 -translate-x-1/2"
          @click="goNext"
        >
          {{ relocation.atBookEnd ? 'Finish book' : 'Next chapter' }}
          <Icon name="lucide:arrow-down" class="text-base" />
        </button>

        <div
          v-if="opening"
          role="status"
          class="absolute inset-0 z-10 flex items-center justify-center text-sm reader-muted"
        >
          Opening book…
        </div>
        <div
          v-else-if="sectionLoading"
          role="status"
          class="reader-pill absolute top-3 left-1/2 z-10 -translate-x-1/2 text-xs"
        >
          Loading…
        </div>
        <div
          v-if="errorMessage"
          role="alert"
          class="absolute inset-0 z-20 flex flex-col items-center justify-center gap-3 p-6 text-center"
        >
          <p class="max-w-md text-sm">{{ errorMessage }}</p>
          <div class="flex gap-2">
            <button type="button" class="reader-pill" @click="open">
              Try again
            </button>
            <button type="button" class="reader-pill" @click="emit('back')">
              Back to book
            </button>
          </div>
        </div>

        <ReaderCard
          v-if="note"
          :key="note.label"
          :box="note.box"
          :label="
            note.target ? `Note ${note.label}` : note.label || 'Linked file'
          "
          @close="closeNote"
        >
          <div
            ref="noteBody"
            class="reader-note min-h-0 overflow-y-auto px-4 pt-3.5"
            :style="{ '--reader-note-scale': noteScale }"
          />
          <div class="flex shrink-0 justify-end gap-1 px-2 py-1.5">
            <button
              v-if="note.target"
              type="button"
              class="reader-card-action"
              @click="openNote"
            >
              Go to note
            </button>
            <a
              v-else-if="note.url"
              :href="note.url"
              target="_blank"
              rel="noopener noreferrer"
              class="reader-card-action"
              >Open in new tab</a
            >
            <button type="button" class="reader-card-action" @click="closeNote">
              Close
            </button>
          </div>
        </ReaderCard>

        <ReaderMarkCards :marks="marks" />

        <!-- Clicks outside the settings close them. The book's iframe would
             otherwise receive them. -->
        <div
          v-if="settingsOpen"
          class="absolute inset-0 z-20"
          @pointerdown="closeOverlays"
        />

        <!-- Focus mode: a thin progress line and a way back -->
        <template v-if="!chromeVisible && !coarsePointer">
          <div
            class="pointer-events-none absolute inset-x-0 bottom-0 z-10 h-0.5 reader-track"
          >
            <div
              class="h-full reader-track-fill"
              :style="{ width: `${(relocation?.fraction ?? 0) * 100}%` }"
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
        class="reader-bar absolute inset-x-0 bottom-0 z-30 flex h-16 flex-col justify-center gap-2.5 px-4 text-xs sm:px-6"
        :class="
          chromeVisible ? 'reader-bar--shown' : 'reader-bar--hidden-bottom'
        "
        :aria-hidden="!chromeVisible"
        :inert="!chromeVisible || undefined"
      >
        <ReaderProgress
          :segments="chapterSegments"
          :fraction="relocation ? relocation.fraction : null"
          :value-text="`${percent ?? 0}%`"
          :label="scrubLabel"
          @commit="onScrubCommit"
        />
        <div class="flex items-center justify-between gap-3 tabular-nums">
          <button
            type="button"
            class="reader-status min-w-0 truncate reader-muted"
            :title="CHAPTER_STATUS_TITLES[nextChapterStatus]"
            :disabled="!canShowTime"
            @click="chapterStatusChoice = nextChapterStatus"
          >
            {{ chapterStatus }}
          </button>
          <span
            v-if="saveErrorMessage"
            role="alert"
            class="flex min-w-0 items-center gap-2 text-(--contrast-error-color)"
          >
            <span class="truncate">{{ saveErrorMessage }}</span>
            <button
              type="button"
              class="shrink-0 underline"
              @click="positionQueue.flush"
            >
              Retry save
            </button>
          </span>
          <ReaderJumps
            v-else
            :back="backTo && `${Math.floor(backTo.fraction * 100)}%`"
            :forward="forwardTo && `${Math.floor(forwardTo.fraction * 100)}%`"
            @back="goBack"
            @forward="goForward"
          />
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
        :more-after="!relocation?.atBookEnd"
        @finished="finished = true"
        @continue="continueAfterText"
        @close="closeEnding"
        @leave="emit('back')"
      />

      <!-- Settings -->
      <div
        v-if="settingsOpen"
        class="reader-sheet fixed inset-x-0 bottom-0 z-50 max-h-[calc(var(--viewport-height)*0.85)] overflow-y-auto px-5 pb-6 pt-3 sm:absolute sm:inset-x-auto sm:bottom-auto sm:right-3 sm:top-16 sm:w-[22rem] sm:p-5"
        role="dialog"
        aria-label="Reader settings"
        @click.stop
        @keydown.esc.stop="settingsOpen = false"
      >
        <div class="reader-grab sm:hidden" aria-hidden="true" />
        <div class="space-y-5">
          <fieldset>
            <legend class="reader-label">Typeface</legend>
            <div class="grid grid-cols-4 gap-2">
              <label
                v-for="choice in FONT_CHOICES"
                :key="choice.value"
                class="cursor-pointer"
              >
                <input
                  v-model="fontFamily"
                  type="radio"
                  name="reader-font"
                  :value="choice.value"
                  class="peer sr-only"
                />
                <span class="reader-face">
                  <span class="reader-face-glyph" :style="choice.preview"
                    >Ag</span
                  >
                  <span class="reader-face-name">{{ choice.label }}</span>
                </span>
              </label>
            </div>
          </fieldset>

          <ReaderThemes />

          <ReaderDimming />

          <div>
            <div class="reader-label reader-label--row">
              <span>Size</span>
              <span class="tabular-nums normal-case tracking-normal"
                >{{ fontSize ?? 100 }}%</span
              >
            </div>
            <div class="reader-size">
              <span class="text-xs" aria-hidden="true">A</span>
              <input
                v-model.number="fontSize"
                type="range"
                min="70"
                max="200"
                step="5"
                aria-label="Font size"
                :aria-valuetext="`${fontSize ?? 100}%`"
                class="reader-slider min-w-0 flex-1"
              />
              <span class="text-lg" aria-hidden="true">A</span>
            </div>
          </div>

          <fieldset>
            <legend class="reader-label">Line spacing</legend>
            <div class="reader-segmented grid-cols-3">
              <label v-for="choice in SPACING_CHOICES" :key="choice.value">
                <input
                  v-model="spacing"
                  type="radio"
                  name="reader-spacing"
                  :value="choice.value"
                  class="peer sr-only"
                />
                <span>{{ choice.label }}</span>
              </label>
            </div>
          </fieldset>

          <div
            class="grid gap-5"
            :class="{ 'grid-cols-2': flow === 'paginated' && spreadFits }"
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
            <fieldset v-if="flow === 'paginated' && spreadFits">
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

          <details class="reader-more">
            <summary>
              More options
              <Icon name="lucide:chevron-down" class="reader-more-icon" />
            </summary>
            <div class="space-y-5 pt-4">
              <fieldset>
                <legend class="reader-label">Alignment</legend>
                <div class="reader-segmented grid-cols-3">
                  <label v-for="choice in ALIGN_CHOICES" :key="choice.value">
                    <input
                      v-model="textAlign"
                      type="radio"
                      name="reader-align"
                      :value="choice.value"
                      class="peer sr-only"
                    />
                    <span>{{ choice.label }}</span>
                  </label>
                </div>
              </fieldset>
              <fieldset>
                <legend class="reader-label">Line length</legend>
                <div class="reader-segmented grid-cols-4">
                  <label v-for="choice in WIDTH_CHOICES" :key="choice.value">
                    <input
                      v-model="pageWidth"
                      type="radio"
                      name="reader-width"
                      :value="choice.value"
                      class="peer sr-only"
                    />
                    <span>{{ choice.label }}</span>
                  </label>
                </div>
              </fieldset>
            </div>
          </details>
        </div>
      </div>
    </div>
  </section>
</template>
