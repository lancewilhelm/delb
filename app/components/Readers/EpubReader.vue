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
import { $fetch } from '~/utils/apiFetch';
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
  type FlatTocEntry,
  type Publication,
} from '~/utils/epub/publication';
import { searchPublication, type SearchResult } from '~/utils/epub/search';
import {
  READER_THEMES,
  readerPalette,
  readerThemeId,
} from '~/utils/epub/themes';
import {
  EpubView,
  type Relocation,
  type TapZone,
  type ViewTarget,
} from '~/utils/epub/view';
import { readerEndpoints, type ReaderSource } from '~/utils/readerFile';
import { createReadingPositionQueue } from '~/utils/readingPositionQueue';
import { extractFetchErrorMessage } from '~/utils/responseError';

const props = defineProps<{
  source: ReaderSource;
  fileId: string;
  title: string;
  progressSyncEnabled: boolean;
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
const panel = ref<'contents' | 'search' | null>(null);
const settingsOpen = ref(false);
const chromeVisible = ref(true);
const focusHint = ref(false);
const scrubValue = ref<number | null>(null);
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

const themeChoice = computed({
  get: () => readerThemeId(theme.value),
  set: (value) => {
    theme.value = value;
  },
});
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

const rootStyle = computed(() => ({
  '--reader-bg': palette.value.bg,
  '--reader-text': palette.value.text,
  '--reader-link': palette.value.link,
}));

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
const chapterStatus = computed(() => {
  const at = relocation.value;
  if (!at) return '';
  if (at.pages != null && at.page != null) {
    const left = at.pages - at.page - 1;
    if (left <= 0) return 'Last page in chapter';
    return left === 1
      ? '1 page left in chapter'
      : `${left} pages left in chapter`;
  }
  return '';
});
const progressModel = computed(() =>
  publication.value ? createProgressModel(publication.value.sections) : null,
);
const scrubLabel = computed(() => {
  const model = progressModel.value;
  if (scrubValue.value == null || !model) return '';
  const label = sectionLabel(model.locate(scrubValue.value / 1000).section);
  return `${label ? `${label} · ` : ''}${Math.floor(scrubValue.value / 10)}%`;
});
const sliderValue = computed(
  () =>
    scrubValue.value ?? Math.round((relocation.value?.fraction ?? 0) * 1000),
);

/**
 * One segment of the progress bar per top-level chapter, sized by its share
 * of the book. Books with very many chapters get one plain bar.
 */
const chapterSegments = computed(() => {
  const model = progressModel.value;
  if (!model) return [{ start: 0, end: 1 }];
  const starts = [
    ...new Set(
      flatToc.value
        .filter((entry) => entry.depth === 0 && entry.section >= 0)
        .map((entry) => model.fractionOf(entry.section, 0)),
    ),
  ].sort((a, b) => a - b);
  if (!starts.length || starts.length > 60) return [{ start: 0, end: 1 }];
  starts[0] = 0;
  return starts
    .map((start, i) => ({ start, end: starts[i + 1] ?? 1 }))
    .filter((segment) => segment.end - segment.start > 0.002);
});

function segmentFill(segment: { start: number; end: number }): number {
  const at = sliderValue.value / 1000;
  const fill = (at - segment.start) / (segment.end - segment.start);
  return Math.min(1, Math.max(0, fill)) * 100;
}

const positionQueue = createReadingPositionQueue({
  debounceMs: 1500,
  getEndpoint: () => endpoints.value.tracking?.position,
  async save(endpoint, body) {
    try {
      await $fetch(endpoint, { method: 'PUT', body });
      saveErrorMessage.value = null;
    } catch (err) {
      saveErrorMessage.value =
        extractFetchErrorMessage(err) ?? 'Could not save your place.';
      return 'retry';
    }
  },
});

function onRelocate(next: Relocation) {
  relocation.value = next;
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
      onTap,
      onKeydown,
      onExternalLink: (href) =>
        window.open(href, '_blank', 'noopener,noreferrer'),
      onLoading: (loading) => {
        sectionLoading.value = loading;
      },
    });
    await view.goTo(chooseStart(saved, log));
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

function goNext() {
  void navigate(() => view?.next());
}

function goPrev() {
  void navigate(() => view?.prev());
}

function onTap(zone: TapZone) {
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

function togglePanel(next: 'contents' | 'search') {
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
    if (settingsOpen.value) settingsOpen.value = false;
    else if (panel.value) panel.value = null;
    else if (!chromeVisible.value && !coarsePointer) chromeVisible.value = true;
    else emit('back');
    return true;
  }
  const target = e.target as HTMLElement | null;
  if (target?.closest?.('input, textarea, select')) return false;
  if (e.metaKey || e.ctrlKey || e.altKey) return false;
  if (e.key === 'f' || e.key === 'F') {
    toggleFocus();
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
  await navigate(() =>
    view?.goTo({
      section: entry.section,
      ...(entry.fragment ? { fragment: entry.fragment } : {}),
    }),
  );
}

function onScrubInput(event: Event) {
  scrubValue.value = Number((event.target as HTMLInputElement).value);
}

async function onScrubCommit(event: Event) {
  const value = Number((event.target as HTMLInputElement).value);
  scrubValue.value = null;
  await navigate(() => view?.goTo({ fraction: value / 1000 }));
}

// Search
const searchQuery = ref('');
const searchResults = shallowRef<SearchResult[]>([]);
const searching = ref(false);
const searchedFor = ref('');
let searchAbort: AbortController | null = null;

async function runSearch() {
  clearTimeout(searchTimer);
  const query = searchQuery.value.trim();
  searchAbort?.abort();
  searchResults.value = [];
  searchedFor.value = query;
  view?.clearHighlight();
  if (!query || !publication.value || !view) return;
  const abort = new AbortController();
  searchAbort = abort;
  searching.value = true;
  try {
    for await (const batch of searchPublication(
      publication.value,
      baseUrl.value,
      query,
      abort.signal,
    )) {
      if (abort.signal.aborted) return;
      searchResults.value = [...searchResults.value, ...batch];
    }
  } catch (err) {
    if (!abort.signal.aborted) {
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

async function openSearchResult(result: SearchResult) {
  if (!dockedPanel.value) panel.value = null;
  await navigate(async () => {
    await view?.goTo({ cfi: result.startCfi });
    view?.highlight(result.startCfi, result.endCfi);
  });
}

const searchStatus = computed(() => {
  if (!searchedFor.value) return '';
  const count = searchResults.value.length;
  if (searching.value)
    return count ? `Searching… ${count} found` : 'Searching…';
  if (!count) return 'No matches';
  return count === 1 ? '1 match' : `${count >= 500 ? '500+' : count} matches`;
});

// Keep the screen on while reading on phones and tablets.
const wakeLock = useWakeLock();

function flushOnHide() {
  if (document.visibilityState === 'hidden') {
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

onMounted(() => {
  installReaderFonts();
  document.addEventListener('visibilitychange', flushOnHide);
  window.addEventListener('pagehide', flushOnPageHide);
  if (wakeLock.isSupported.value)
    void wakeLock.request('screen').catch(() => {});
  void open();
});

onBeforeRouteLeave(async () => {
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
      :aria-label="panel === 'contents' ? 'Contents' : 'Search'"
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
        </div>
        <button
          type="button"
          :aria-label="
            panel === 'contents' ? 'Close table of contents' : 'Close search'
          "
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
          class="reader-host absolute inset-0 overflow-hidden"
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
            :disabled="relocation?.atBookEnd"
            @click.stop="goNext"
          >
            <Icon name="lucide:chevron-right" class="text-2xl" />
          </button>
        </template>

        <button
          v-if="
            flow === 'scrolled' &&
            relocation?.atSectionEnd &&
            !relocation.atBookEnd &&
            !sectionLoading
          "
          type="button"
          class="reader-pill absolute bottom-6 left-1/2 z-10 -translate-x-1/2"
          @click="goNext"
        >
          Next chapter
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
        <div class="reader-progress relative">
          <div class="flex h-1 gap-[3px]" aria-hidden="true">
            <span
              v-for="(segment, i) in chapterSegments"
              :key="i"
              class="reader-segment"
              :style="{ flexGrow: segment.end - segment.start }"
              ><span :style="{ width: `${segmentFill(segment)}%` }"
            /></span>
          </div>
          <input
            type="range"
            min="0"
            max="1000"
            step="1"
            aria-label="Book progress"
            :aria-valuetext="`${percent ?? 0}%`"
            class="reader-progress-input"
            :value="sliderValue"
            :disabled="!relocation"
            @input="onScrubInput"
            @change="onScrubCommit"
          />
          <span
            v-if="scrubLabel"
            class="reader-pill pointer-events-none absolute -top-12 left-1/2 max-w-full -translate-x-1/2 truncate whitespace-nowrap"
          >
            {{ scrubLabel }}
          </span>
        </div>
        <div class="flex items-center justify-between gap-3 tabular-nums">
          <span class="min-w-0 truncate reader-muted">{{ chapterStatus }}</span>
          <span
            v-if="saveErrorMessage"
            role="alert"
            class="min-w-0 truncate text-(--contrast-error-color)"
            :title="saveErrorMessage"
          >
            {{ saveErrorMessage }}
          </span>
          <span class="shrink-0 reader-muted" aria-label="Progress">
            {{ percent == null ? '—' : `${percent}%` }}
          </span>
        </div>
      </footer>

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

<style scoped>
.reader-root {
  --reader-accent: var(--reader-link);
  --reader-line: color-mix(in srgb, var(--reader-text) 14%, transparent);
  --reader-muted: color-mix(in srgb, var(--reader-text) 64%, var(--reader-bg));
  --reader-hover: color-mix(in srgb, var(--reader-text) 8%, transparent);
  --reader-raised: color-mix(in srgb, var(--reader-text) 5%, var(--reader-bg));
  --reader-accent-tint: color-mix(
    in srgb,
    var(--reader-accent) 16%,
    transparent
  );
  background: var(--reader-bg);
  color: var(--reader-text);
  font-family: Geist, system-ui, sans-serif;
}
.reader-muted {
  color: var(--reader-muted);
}
/* The app's global button style uses app colors; the reader follows its own
   theme instead. */
.reader-root button:hover {
  background: var(--reader-hover);
}
.reader-root button:active {
  background-color: var(--reader-hover);
}
.reader-main {
  transition: left 200ms ease;
}
.reader-bar {
  background: var(--reader-bg);
  transition:
    opacity 160ms ease,
    transform 160ms ease;
}
.reader-bar--shown {
  opacity: 1;
  transform: none;
}
.reader-bar--hidden {
  opacity: 0;
  transform: translateY(-100%);
  pointer-events: none;
}
.reader-bar--hidden-bottom {
  opacity: 0;
  transform: translateY(100%);
  pointer-events: none;
}
.reader-icon-btn {
  display: inline-flex;
  height: 2.25rem;
  width: 2.25rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 0.625rem;
  cursor: pointer;
  color: var(--reader-muted);
  transition:
    color 120ms ease,
    background-color 120ms ease;
}
.reader-icon-btn:hover {
  color: var(--reader-text);
}
.reader-root .reader-icon-btn[aria-pressed='true'],
.reader-root .reader-icon-btn[aria-expanded='true'] {
  color: var(--reader-accent);
  background: var(--reader-accent-tint);
}
.reader-icon-btn:disabled {
  cursor: default;
  opacity: 0.4;
}
.reader-icon-btn:focus-visible,
.reader-row:focus-visible,
.reader-tab:focus-visible {
  outline: 2px solid var(--reader-accent);
  outline-offset: -2px;
}
.reader-aa {
  font-family: 'Charis SIL', Georgia, serif;
  font-size: 1.0625rem;
  letter-spacing: -0.02em;
  line-height: 1;
}
.reader-edge-btn {
  position: absolute;
  top: 0;
  bottom: 0;
  z-index: 10;
  display: flex;
  width: 2rem;
  align-items: center;
  justify-content: center;
  color: var(--reader-muted);
  cursor: pointer;
  opacity: 0;
  transition: opacity 150ms ease;
}
.reader-edge-btn:hover,
.reader-edge-btn:focus-visible {
  opacity: 1;
  background: var(--reader-hover);
}
.reader-edge-btn:disabled {
  cursor: default;
  opacity: 0;
}
.reader-pill {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  border-radius: 999px;
  background: var(--reader-raised);
  padding: 0.4rem 0.9rem;
  font-size: 0.8125rem;
  box-shadow:
    0 0 0 1px var(--reader-line),
    0 6px 20px rgb(0 0 0 / 0.14);
  cursor: pointer;
}

/* Progress: one segment per chapter */
.reader-segment {
  position: relative;
  min-width: 2px;
  overflow: hidden;
  border-radius: 2px;
  background: var(--reader-line);
}
.reader-segment > span {
  position: absolute;
  inset: 0 auto 0 0;
  background: var(--reader-accent);
}
.reader-progress-input {
  position: absolute;
  inset: -10px 0;
  width: 100%;
  height: calc(100% + 20px);
  margin: 0;
  opacity: 0;
  cursor: pointer;
}
.reader-progress-input:disabled {
  cursor: default;
}
.reader-progress:has(.reader-progress-input:focus-visible) {
  outline: 2px solid var(--reader-accent);
  outline-offset: 6px;
  border-radius: 4px;
}
.reader-track {
  background: var(--reader-line);
}
.reader-track-fill {
  background: var(--reader-accent);
  opacity: 0.7;
}

/* Contents and search */
.reader-panel {
  background: var(--reader-raised);
  color: var(--reader-text);
}
.reader-panel--floating {
  box-shadow: 12px 0 40px rgb(0 0 0 / 0.25);
}
.reader-scrim {
  background: rgb(0 0 0 / 0.38);
}
.reader-tab {
  padding: 0.5rem 0;
  font-size: 0.875rem;
  color: var(--reader-muted);
  cursor: pointer;
}
.reader-root .reader-tab:hover {
  background: none;
  color: var(--reader-text);
}
.reader-tab[aria-selected='true'] {
  color: var(--reader-text);
  box-shadow: inset 0 -2px var(--reader-accent);
}
.reader-row {
  display: block;
  width: 100%;
  padding: 0.55rem 1.125rem;
  border-left: 3px solid transparent;
  text-align: left;
  font-size: 0.9375rem;
  line-height: 1.35;
  cursor: pointer;
}
.reader-row--sub {
  font-size: 0.875rem;
  color: var(--reader-muted);
}
.reader-row:disabled {
  cursor: default;
  color: var(--reader-muted);
  background: none;
}
.reader-row--active,
.reader-root .reader-row--active:hover {
  border-left-color: var(--reader-accent);
  background: var(--reader-accent-tint);
  color: var(--reader-text);
}
.reader-result {
  padding-top: 0.75rem;
  padding-bottom: 0.75rem;
}
.reader-snippet {
  font-family: 'Charis SIL', Georgia, serif;
  font-size: 0.9375rem;
  line-height: 1.45;
  color: color-mix(in srgb, var(--reader-text) 85%, var(--reader-bg));
}
.reader-search {
  display: flex;
  align-items: center;
  gap: 0.625rem;
  border-radius: 0.75rem;
  background: var(--reader-bg);
  padding: 0.625rem 0.875rem;
  font-size: 0.9375rem;
  box-shadow: inset 0 0 0 1px var(--reader-line);
}
.reader-search:focus-within {
  box-shadow: inset 0 0 0 2px var(--reader-accent);
}
.reader-mark {
  background: color-mix(in srgb, var(--reader-accent) 32%, transparent);
  color: inherit;
  border-radius: 3px;
  padding: 0 1px;
}

/* Settings */
.reader-sheet {
  background: var(--reader-raised);
  color: var(--reader-text);
  border-radius: 1.25rem 1.25rem 0 0;
  box-shadow:
    0 0 0 1px var(--reader-line),
    0 -12px 40px rgb(0 0 0 / 0.3);
}
@media (min-width: 640px) {
  .reader-sheet {
    border-radius: 1rem;
    box-shadow:
      0 0 0 1px var(--reader-line),
      0 18px 50px rgb(0 0 0 / 0.3);
  }
}
.reader-grab {
  width: 2.5rem;
  height: 4px;
  margin: 0 auto 1rem;
  border-radius: 4px;
  background: var(--reader-line);
}
.reader-label {
  display: block;
  width: 100%;
  margin-bottom: 0.625rem;
  font-size: 0.6875rem;
  font-weight: 500;
  letter-spacing: 0.1em;
  text-transform: uppercase;
  color: var(--reader-muted);
}
.reader-label--row {
  display: flex;
  justify-content: space-between;
}
.reader-search input::-webkit-search-cancel-button {
  display: none;
}
.reader-face {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.25rem;
  border-radius: 0.75rem;
  padding: 0.625rem 0 0.5rem;
  background: var(--reader-bg);
  box-shadow: inset 0 0 0 1px var(--reader-line);
}
.reader-face-glyph {
  font-size: 1.5rem;
  line-height: 1.1;
}
.reader-face-name {
  font-size: 0.6875rem;
  color: var(--reader-muted);
}
input:checked + .reader-face {
  box-shadow: inset 0 0 0 2px var(--reader-accent);
}
input:checked + .reader-face .reader-face-name {
  color: var(--reader-text);
}
input:focus-visible + .reader-face,
input:focus-visible + .reader-theme .reader-swatch {
  outline: 2px solid var(--reader-accent);
  outline-offset: 2px;
}
.reader-theme {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.375rem;
}
.reader-swatch {
  display: flex;
  width: 2.75rem;
  height: 2.75rem;
  align-items: center;
  justify-content: center;
  border-radius: 999px;
  font-family: 'Charis SIL', Georgia, serif;
  font-size: 0.9375rem;
  box-shadow: inset 0 0 0 1px rgb(128 128 128 / 0.35);
}
input:checked + .reader-theme .reader-swatch {
  outline: 2px solid var(--reader-accent);
  outline-offset: 2px;
}
.reader-theme-name {
  font-size: 0.6875rem;
  color: var(--reader-muted);
}
input:checked + .reader-theme .reader-theme-name {
  color: var(--reader-text);
}
.reader-size {
  display: flex;
  align-items: center;
  gap: 0.875rem;
  border-radius: 0.75rem;
  background: var(--reader-bg);
  padding: 0.625rem 1rem;
  font-family: 'Charis SIL', Georgia, serif;
  color: var(--reader-muted);
  box-shadow: inset 0 0 0 1px var(--reader-line);
}
.reader-slider {
  accent-color: var(--reader-accent);
}
.reader-segmented {
  display: grid;
  gap: 0.25rem;
  border-radius: 0.75rem;
  background: var(--reader-hover);
  padding: 0.25rem;
}
.reader-segmented label {
  cursor: pointer;
}
.reader-segmented span {
  display: block;
  border-radius: 0.5rem;
  padding: 0.375rem 0.25rem;
  text-align: center;
  font-size: 0.8125rem;
  color: var(--reader-muted);
}
.reader-segmented input:checked + span {
  background: var(--reader-bg);
  color: var(--reader-text);
  font-weight: 500;
  box-shadow: 0 1px 3px rgb(0 0 0 / 0.15);
}
.reader-segmented input:focus-visible + span {
  outline: 2px solid var(--reader-accent);
}
.reader-more summary {
  display: flex;
  cursor: pointer;
  list-style: none;
  align-items: center;
  justify-content: space-between;
  font-size: 0.8125rem;
  color: var(--reader-muted);
}
.reader-more summary::-webkit-details-marker {
  display: none;
}
.reader-more summary:hover {
  color: var(--reader-text);
}
.reader-more-icon {
  transition: transform 150ms ease;
}
.reader-more[open] .reader-more-icon {
  transform: rotate(180deg);
}
@media (prefers-reduced-motion: reduce) {
  .reader-bar,
  .reader-main,
  .reader-more-icon {
    transition: none;
  }
}
</style>
