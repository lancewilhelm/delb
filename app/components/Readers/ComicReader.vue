<script setup lang="ts">
import { useMediaQuery, useWakeLock } from '@vueuse/core';
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  reactive,
  ref,
  shallowRef,
  watch,
} from 'vue';
import { onBeforeRouteLeave } from 'vue-router';
import ReaderDimming from '~/components/Readers/ReaderDimming.vue';
import ReaderFinish from '~/components/Readers/ReaderFinish.vue';
import ReaderJumps from '~/components/Readers/ReaderJumps.vue';
import ReaderProgress from '~/components/Readers/ReaderProgress.vue';
import ReaderThemes from '~/components/Readers/ReaderThemes.vue';
import { useReaderJumps } from '~/composables/useReaderJumps';
import { useUserSettingsStore } from '~/stores/userSettings';
import type { ReaderTheme } from '~/stores/userSettings';
import { $fetch } from '~/utils/apiFetch';
import {
  imagePanels,
  panelStyle,
  WHOLE_PAGE,
  type Panel,
} from '~/utils/comicPanels';
import {
  comicSpreads,
  pageRatio,
  spreadSizes,
  type Comic,
} from '~/utils/comicReader';
import type { ReaderColumns } from '~/utils/epub/layout';
import { readerPalette, readerRootStyle } from '~/utils/epub/themes';
import {
  pageLocation,
  readerEndpoints,
  savedPage,
  type ReaderSource,
} from '~/utils/readerFile';
import { progressSegments } from '~/utils/readerProgress';
import { createReadingPositionQueue } from '~/utils/readingPositionQueue';
import { readResponseError } from '~/utils/responseError';
import './reader-chrome.css';

const props = defineProps<{
  source: ReaderSource;
  fileId: string;
  title: string;
  progressSyncEnabled: boolean;
  reading: { finished: boolean; rating: number | null } | null;
}>();
const emit = defineEmits<{ back: [] }>();

const viewport = ref<HTMLElement | null>(null);
const comic = shallowRef<Comic | null>(null);
const baseUrl = ref('');
const loading = ref(true);
const error = ref('');
const saveError = ref('');
const pageNumber = ref(1);
const zoom = ref(1);
const areaWidth = ref(0);
const areaHeight = ref(0);
const contentsOpen = ref(false);
const settingsOpen = ref(false);
const chromeVisible = ref(true);
const focusHint = ref(false);
const failedPages = reactive(new Set<number>());

const endpoints = computed(() => readerEndpoints(props.source));
const downloadUrl = computed(
  () =>
    `${endpoints.value.download}?format=cbz&fileId=${encodeURIComponent(props.fileId)}`,
);
let disposed = false;
let ready = false;
let scrollFrame = 0;
let resizeFrame = 0;
let resizeObserver: ResizeObserver | null = null;
let focusHintTimer: ReturnType<typeof setTimeout> | undefined;

const coarsePointer = window.matchMedia?.('(pointer: coarse)').matches ?? false;
const narrowScreen = useMediaQuery('(max-width: 639px)');
const pinnedChrome = computed(() => !coarsePointer && chromeVisible.value);

const userSettings = useUserSettingsStore();
const theme = userSettings.settingRef<ReaderTheme>('reader.theme');
const layout = userSettings.settingRef<'pages' | 'panels' | 'scroll'>(
  'reader.comicDisplayMode',
);
const paged = computed(() => layout.value !== 'scroll');
const columns = userSettings.settingRef<ReaderColumns>('reader.comicColumns');
const fit = userSettings.settingRef<'page' | 'width'>('reader.comicFit');
const textOpacity = userSettings.settingRef<number>('reader.textOpacity');
const dimInterface = userSettings.settingRef<boolean>('reader.dimInterface');
const rootStyle = computed(() =>
  readerRootStyle(readerPalette(theme.value), {
    textOpacity: textOpacity.value,
    dimInterface: dimInterface.value,
  }),
);

const LAYOUT_CHOICES = [
  { value: 'pages', label: 'Pages' },
  { value: 'panels', label: 'Panels' },
  { value: 'scroll', label: 'Scroll' },
];
const COLUMN_CHOICES = [
  { value: 'single', label: 'One page' },
  { value: 'double', label: 'Two pages' },
];
const FIT_CHOICES = [
  { value: 'page', label: 'Whole page' },
  { value: 'width', label: 'Width' },
];
const DIRECTION_CHOICES = [
  { value: 'ltr', label: 'Left to right' },
  { value: 'rtl', label: 'Right to left' },
];

// The file says which way a comic reads, but many files do not, so the reader
// can correct it. This browser remembers the choice for this file.
const directionKey = computed(() => `delb:comic-direction:${props.fileId}`);
const chosenDirection = ref<string | null>(null);
const direction = computed({
  get: () =>
    chosenDirection.value ?? (comic.value?.rightToLeft ? 'rtl' : 'ltr'),
  set: (value) => {
    chosenDirection.value = value;
    try {
      localStorage.setItem(directionKey.value, value);
    } catch {
      // The choice lasts until the reader closes.
    }
  },
});
const rightToLeft = computed(() => paged.value && direction.value === 'rtl');

const pages = computed(() => comic.value?.pages ?? []);
const pageCount = computed(() => pages.value.length);
/** Two pages need an area that is wider than it is tall. */
const spreadFits = computed(
  () => areaWidth.value >= 700 && areaWidth.value > areaHeight.value,
);
const spreads = computed(() =>
  comicSpreads(
    pages.value,
    layout.value === 'pages' && columns.value === 'double' && spreadFits.value,
  ),
);
const spreadIndex = computed(() =>
  Math.max(
    0,
    spreads.value.findIndex((spread) => spread.includes(pageNumber.value)),
  ),
);
/** A scrolling comic is one strip, so its pages touch and keep one width. */
const SCROLL_WIDTH = 900;

const shown = computed(() => {
  if (!pageCount.value || !areaWidth.value) return [];
  if (layout.value === 'scroll') {
    const width = Math.floor(
      Math.min(areaWidth.value, SCROLL_WIDTH) * zoom.value,
    );
    return pages.value.map((page, i) => ({
      page: i + 1,
      width,
      height: Math.round(width * pageRatio(page)),
    }));
  }
  const spread = spreads.value[spreadIndex.value] ?? [];
  const sizes = spreadSizes(
    spread.map((page) => pages.value[page - 1]),
    { width: areaWidth.value, height: areaHeight.value },
    layout.value === 'panels' ? 'page' : fit.value,
    layout.value === 'panels' ? 1 : zoom.value,
  );
  return spread.map((page, i) => ({ page, ...sizes[i]! }));
});

/** The last page on screen, which is how far the reader has read. */
const lastShown = computed(() =>
  paged.value
    ? (spreads.value[spreadIndex.value]?.at(-1) ?? 1)
    : pageNumber.value,
);

// In the Panels layout, a turn goes to the next panel of the page first.
const panels = shallowRef<Panel[]>([WHOLE_PAGE]);
const panelIndex = ref(0);
const atStart = computed(
  () =>
    panelIndex.value === 0 &&
    (paged.value ? spreadIndex.value === 0 : pageNumber.value <= 1),
);
const atEnd = computed(
  () =>
    lastShown.value >= pageCount.value &&
    panelIndex.value >= panels.value.length - 1,
);
const fraction = computed(() =>
  pageCount.value ? lastShown.value / pageCount.value : null,
);
const bookTitle = computed(() => props.title || 'Comic');
const bookmarks = computed(() => comic.value?.bookmarks ?? []);
const segments = computed(() =>
  progressSegments(
    bookmarks.value.map(
      (item) => (item.page - 1) / Math.max(1, pageCount.value),
    ),
  ),
);

function bookmarkAt(page: number) {
  return bookmarks.value.findLast((item) => item.page <= page) ?? null;
}
const activeBookmark = computed(() => bookmarkAt(lastShown.value));

function pageForFraction(value: number): number {
  return Math.max(
    1,
    Math.min(pageCount.value, Math.round(value * pageCount.value)),
  );
}
function scrubLabel(value: number): string {
  const page = pageForFraction(value);
  const label = bookmarkAt(page)?.label;
  return `${label ? `${label} · ` : ''}Page ${page}`;
}

const pageUrl = (page: number) => `${baseUrl.value}${page}`;

// Fetch the next pages early, so that a page turn does not wait.
const preloaded = new Map<number, HTMLImageElement>();
function preload() {
  if (!paged.value) return;
  const near = [0, 1, 2, -1].flatMap(
    (step) => spreads.value[spreadIndex.value + step] ?? [],
  );
  for (const page of preloaded.keys()) {
    if (!near.includes(page)) preloaded.delete(page);
  }
  for (const page of near) {
    if (preloaded.has(page)) continue;
    const image = new Image();
    image.src = pageUrl(page);
    preloaded.set(page, image);
  }
}

let panelRequest = 0;
/** Find the panels of the page on screen, and show the first or the last. */
async function showPanels(at: 'first' | 'last' = 'first') {
  const request = ++panelRequest;
  panels.value = [WHOLE_PAGE];
  panelIndex.value = 0;
  if (layout.value !== 'panels') return;
  const page = pageNumber.value;
  const image = preloaded.get(page);
  if (!image) return;
  try {
    await image.decode();
  } catch {
    return; // The page itself reports that it could not be shown.
  }
  if (disposed || request !== panelRequest) return;
  panels.value = imagePanels(image, rightToLeft.value);
  panelIndex.value = at === 'last' ? panels.value.length - 1 : 0;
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
function scheduleSave() {
  if (!ready) return;
  positionQueue.schedule(
    pageLocation('cbz', props.fileId, pageNumber.value),
    (lastShown.value / pageCount.value) * 100,
  );
}
function onPageHide() {
  void positionQueue.sendOnPageHide('latest')?.catch(() => {});
}

async function openComic() {
  loading.value = true;
  error.value = '';
  ready = false;
  comic.value = null;
  failedPages.clear();
  clearJumps();
  try {
    chosenDirection.value = localStorage.getItem(directionKey.value);
  } catch {
    chosenDirection.value = null;
  }
  try {
    const tracking = endpoints.value.tracking;
    const [response, saved] = await Promise.all([
      fetch(
        `${endpoints.value.book}/files/${encodeURIComponent(props.fileId)}/comic`,
      ),
      tracking
        ? $fetch<{ data: { location: string | null } }>(tracking.position)
        : { data: { location: null } },
    ]);
    if (!response.ok) {
      throw new Error(
        await readResponseError(response, 'This comic could not be opened.'),
      );
    }
    const { data } = (await response.json()) as {
      data: { comic: Comic; baseUrl: string };
    };
    const count = data.comic.pages.length;
    let page = savedPage('cbz', saved.data.location, props.fileId, count);
    if (tracking && props.progressSyncEnabled) {
      const history = await $fetch<{
        data: { logs: Array<{ progressPercent: number }> };
      }>(`${tracking.progressLogs}?limit=1`);
      const logged = history.data.logs[0]?.progressPercent;
      if (logged != null && Number.isFinite(logged)) {
        page = Math.max(1, Math.min(count, Math.ceil((logged / 100) * count)));
      }
    }
    if (disposed) return;
    baseUrl.value = data.baseUrl;
    pageNumber.value = page;
    updateArea();
    comic.value = data.comic;
    await nextTick();
    if (layout.value === 'scroll') scrollToPage(page);
    ready = true;
    preload();
    void showPanels();
    scheduleSave();
    if (coarsePointer) chromeVisible.value = false;
  } catch (cause) {
    if (disposed) return;
    error.value =
      cause instanceof Error
        ? cause.message
        : 'This comic could not be opened.';
  } finally {
    if (!disposed) loading.value = false;
  }
}

function updateArea() {
  if (!viewport.value) return;
  // The scrollbar must not change the size, or the page would jump.
  areaWidth.value = Math.max(1, viewport.value.clientWidth);
  areaHeight.value = Math.max(1, viewport.value.offsetHeight);
}

function scrollToPage(page: number) {
  const target = viewport.value?.querySelector<HTMLElement>(
    `[data-comic-page="${page}"]`,
  );
  if (target) viewport.value!.scrollTop = target.offsetTop;
}

function onScroll() {
  if (layout.value !== 'scroll') return;
  cancelAnimationFrame(scrollFrame);
  scrollFrame = requestAnimationFrame(() => {
    const area = viewport.value;
    if (!area || !ready) return;
    const marker = area.scrollTop + area.clientHeight / 2;
    let current = 1;
    let bottom = 0;
    for (const { page, height } of shown.value) {
      current = page;
      bottom += height;
      if (bottom > marker) break;
    }
    // The last page can be shorter than half of the screen.
    if (area.scrollTop + area.clientHeight >= area.scrollHeight - 2) {
      current = pageCount.value;
    }
    if (current === pageNumber.value) return;
    pageNumber.value = current;
    scheduleSave();
  });
}

function goToPage(value: number, at: 'first' | 'last' = 'first') {
  if (!Number.isInteger(value) || !pageCount.value) return;
  const page = Math.max(1, Math.min(pageCount.value, value));
  pageNumber.value = paged.value
    ? (spreads.value.find((spread) => spread.includes(page))?.[0] ?? page)
    : page;
  if (layout.value === 'scroll') scrollToPage(page);
  else {
    void nextTick(() => {
      // A page that is wider than the screen starts at the side that reads first.
      viewport.value?.scrollTo(
        rightToLeft.value ? viewport.value.scrollWidth : 0,
        0,
      );
    });
    preload();
    void showPanels(at);
  }
  scheduleSave();
}

const {
  jump,
  goBack,
  goForward,
  clear: clearJumps,
  backTo,
  forwardTo,
} = useReaderJumps<number>({
  current: () => pageNumber.value,
  same: (a, b) => a === b,
  open: (page) => goToPage(page),
});
const jumpToPage = (page: number) => jump(() => goToPage(page));

// Turning past the last page offers to finish the book, once each time that
// the reader opens it.
const finished = ref(props.reading?.finished ?? false);
const ending = ref(false);
const endingOffered = ref(false);
const canOfferEnding = computed(
  () => props.reading != null && !finished.value && !endingOffered.value,
);

function goNext() {
  if (panelIndex.value < panels.value.length - 1) {
    panelIndex.value++;
  } else if (!atEnd.value) {
    goToPage(lastShown.value + 1);
  } else if (canOfferEnding.value) {
    closeOverlays();
    endingOffered.value = true;
    ending.value = true;
  }
}
function goPrev() {
  if (panelIndex.value > 0) {
    panelIndex.value--;
  } else if (!atStart.value) {
    goToPage(
      paged.value
        ? spreads.value[spreadIndex.value - 1]![0]!
        : pageNumber.value - 1,
      'last',
    );
  }
}
const goLeft = () => (rightToLeft.value ? goNext() : goPrev());
const goRight = () => (rightToLeft.value ? goPrev() : goNext());
const nextDisabled = computed(() => atEnd.value && !canOfferEnding.value);
/** What the buttons on each side of the screen do. */
const sides = computed(() => {
  const back = { label: 'Previous page', disabled: atStart.value };
  const on = { label: 'Next page', disabled: nextDisabled.value };
  return rightToLeft.value
    ? { left: on, right: back }
    : { left: back, right: on };
});

/** Move down a page that is taller than the screen, or turn it. */
function pageDown(direction: 1 | -1) {
  const area = viewport.value;
  if (!area) return;
  const room =
    direction > 0
      ? area.scrollHeight - area.clientHeight - area.scrollTop
      : area.scrollTop;
  if (room > 4) {
    area.scrollBy({ top: direction * area.clientHeight * 0.9 });
  } else if (direction > 0) goNext();
  else goPrev();
}

function changeZoom(delta: number) {
  zoom.value = Math.max(
    0.5,
    Math.min(3, Math.round((zoom.value + delta) * 4) / 4),
  );
}

function commitPage(event: Event) {
  const input = event.target as HTMLInputElement;
  void jumpToPage(Number(input.value));
  input.value = String(pageNumber.value);
}

function closeOverlays() {
  settingsOpen.value = false;
  contentsOpen.value = false;
}
function toggleContents() {
  settingsOpen.value = false;
  contentsOpen.value = !contentsOpen.value;
}
function toggleSettings() {
  contentsOpen.value = false;
  settingsOpen.value = !settingsOpen.value;
}
function openBookmark(page: number) {
  contentsOpen.value = false;
  void jumpToPage(page);
}

watch(chromeVisible, (visible) => {
  if (!visible) return;
  clearTimeout(focusHintTimer);
  focusHint.value = false;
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
  if (event.key === 'Escape') {
    event.preventDefault();
    if (ending.value) ending.value = false;
    else if (settingsOpen.value || contentsOpen.value) closeOverlays();
    else if (!chromeVisible.value && !coarsePointer) chromeVisible.value = true;
    else emit('back');
    return;
  }
  if (ending.value) return;
  const target = event.target as HTMLElement | null;
  if (target?.closest?.('input, textarea, select')) return;
  if (event.metaKey || event.ctrlKey || event.altKey) return;
  switch (event.key) {
    case 'ArrowRight':
      event.preventDefault();
      goRight();
      return;
    case 'ArrowLeft':
      event.preventDefault();
      goLeft();
      return;
    case 'PageDown':
    case ' ':
      if (target?.closest?.('button, a')) return;
      event.preventDefault();
      pageDown(event.shiftKey ? -1 : 1);
      return;
    case 'PageUp':
      event.preventDefault();
      pageDown(-1);
      return;
    case 'f':
    case 'F':
      toggleFocus();
      return;
    case 'Backspace':
      event.preventDefault();
      void (event.shiftKey ? goForward() : goBack());
      return;
    case '+':
    case '=':
      changeZoom(0.25);
      return;
    case '-':
      changeZoom(-0.25);
      return;
    case '0':
      zoom.value = 1;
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
  const area = viewport.value;
  if (!touchStart || !touch || !area || !paged.value) return;
  // A page that is wider than the screen moves sideways instead.
  if (area.scrollWidth > area.clientWidth + 1) return;
  const dx = touch.clientX - touchStart.x;
  const dy = touch.clientY - touchStart.y;
  touchStart = null;
  if (Math.abs(dx) > 50 && Math.abs(dx) > Math.abs(dy) * 1.5) {
    swiped = true;
    if (dx < 0) goRight();
    else goLeft();
  }
}
function onAreaClick(event: MouseEvent) {
  if (!coarsePointer || swiped) return;
  if (settingsOpen.value || contentsOpen.value) {
    closeOverlays();
    return;
  }
  const box = viewport.value?.getBoundingClientRect();
  if (!box) return;
  const x = (event.clientX - box.left) / box.width;
  if (paged.value && x < 0.25) goLeft();
  else if (paged.value && x > 0.75) goRight();
  else chromeVisible.value = !chromeVisible.value;
}

// A change of size or layout keeps the page.
watch([layout, areaWidth, zoom], async () => {
  if (!ready) return;
  const page = pageNumber.value;
  await nextTick();
  if (layout.value === 'scroll') scrollToPage(page);
});
watch([layout, spreads], preload);
watch([layout, rightToLeft], () => {
  if (ready) void showPanels();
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
  void openComic();
});
onBeforeUnmount(() => {
  disposed = true;
  cancelAnimationFrame(scrollFrame);
  cancelAnimationFrame(resizeFrame);
  clearTimeout(focusHintTimer);
  preloaded.clear();
  void positionQueue.flush();
  resizeObserver?.disconnect();
  window.removeEventListener('keydown', onKeydown);
  window.removeEventListener('pagehide', onPageHide);
  void wakeLock.release().catch(() => {});
});
</script>

<template>
  <section
    class="reader-root relative h-full w-full overflow-hidden"
    :style="rootStyle"
    aria-label="Comic reader"
  >
    <aside
      v-if="contentsOpen"
      class="reader-panel reader-panel--floating absolute inset-y-0 left-0 z-40 flex w-full flex-col sm:w-80"
      aria-label="Contents"
      @keydown.esc.stop="contentsOpen = false"
    >
      <div class="flex h-14 shrink-0 items-center gap-1 px-4">
        <h2 class="flex-1 text-sm font-medium">Contents</h2>
        <button
          type="button"
          aria-label="Close table of contents"
          class="reader-icon-btn"
          @click="contentsOpen = false"
        >
          <Icon name="lucide:x" class="text-lg" />
        </button>
      </div>
      <nav
        class="min-h-0 flex-1 overflow-y-auto pb-4"
        aria-label="Table of contents"
      >
        <button
          v-for="(item, i) in bookmarks"
          :key="i"
          type="button"
          class="reader-row reader-row--split"
          :class="{ 'reader-row--active': item === activeBookmark }"
          :aria-current="item === activeBookmark ? 'location' : undefined"
          @click="openBookmark(item.page)"
        >
          <span class="min-w-0 flex-1">{{ item.label }}</span>
          <span class="shrink-0 text-xs tabular-nums reader-muted">{{
            item.page
          }}</span>
        </button>
      </nav>
    </aside>
    <div
      v-if="contentsOpen"
      class="reader-scrim absolute inset-0 z-[35]"
      @pointerdown="contentsOpen = false"
    />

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
          v-if="activeBookmark"
          class="truncate text-xs reader-muted"
          aria-live="polite"
        >
          {{ activeBookmark.label }}
        </p>
      </div>
      <div
        v-if="!narrowScreen && layout !== 'panels'"
        class="reader-zoom mr-1"
        role="group"
        aria-label="Zoom"
      >
        <button
          type="button"
          aria-label="Zoom out"
          class="reader-icon-btn"
          :disabled="!comic || zoom <= 0.5"
          @click="changeZoom(-0.25)"
        >
          <Icon name="lucide:minus" class="text-base" />
        </button>
        <button
          v-tooltip="'Reset zoom (0)'"
          type="button"
          aria-label="Reset zoom"
          class="reader-zoom-value"
          :disabled="!comic"
          @click="zoom = 1"
        >
          {{ Math.round(zoom * 100) }}%
        </button>
        <button
          type="button"
          aria-label="Zoom in"
          class="reader-icon-btn"
          :disabled="!comic || zoom >= 3"
          @click="changeZoom(0.25)"
        >
          <Icon name="lucide:plus" class="text-base" />
        </button>
      </div>
      <button
        v-if="bookmarks.length"
        v-tooltip="'Contents'"
        type="button"
        aria-label="Table of contents"
        class="reader-icon-btn"
        :aria-pressed="contentsOpen"
        @click.stop="toggleContents"
      >
        <Icon name="lucide:list" class="text-lg" />
      </button>
      <button
        v-tooltip="'Reader settings'"
        type="button"
        aria-label="Reader settings"
        class="reader-icon-btn"
        :aria-expanded="settingsOpen"
        @click.stop="toggleSettings"
      >
        <Icon name="lucide:settings-2" class="text-lg" />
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
        class="comic-area absolute inset-0 overflow-auto"
        :aria-busy="loading"
        @scroll.passive="onScroll"
        @click="onAreaClick"
        @touchstart.passive="onTouchStart"
        @touchend.passive="onTouchEnd"
      >
        <div
          v-if="comic && layout === 'panels'"
          class="reader-content absolute inset-0 overflow-hidden"
        >
          <template v-for="{ page, width, height } in shown" :key="page">
            <p
              v-if="failedPages.has(page)"
              role="alert"
              class="p-8 text-center text-sm reader-muted"
            >
              Page {{ page }} could not be shown.
            </p>
            <img
              v-else
              :src="pageUrl(page)"
              :alt="
                panels.length > 1
                  ? `Page ${page}, panel ${panelIndex + 1} of ${panels.length}`
                  : `Page ${page}`
              "
              class="comic-panel absolute left-0 top-0 max-w-none origin-top-left"
              :data-comic-panel="`${page}.${panelIndex + 1}/${panels.length}`"
              :style="
                panelStyle(
                  panels[panelIndex] ?? WHOLE_PAGE,
                  { width, height },
                  { width: areaWidth, height: areaHeight },
                )
              "
              draggable="false"
              @error="failedPages.add(page)"
            />
          </template>
        </div>
        <div
          v-else-if="comic"
          class="reader-content relative flex w-max min-w-full"
          :class="
            layout === 'scroll'
              ? 'flex-col items-center'
              : [
                  'min-h-full items-center justify-center',
                  { 'flex-row-reverse': rightToLeft },
                ]
          "
        >
          <div
            v-for="{ page, width, height } in shown"
            :key="page"
            class="flex shrink-0 items-center justify-center"
            :data-comic-page="page"
            :style="{ width: `${width}px`, height: `${height}px` }"
          >
            <p
              v-if="failedPages.has(page)"
              role="alert"
              class="p-4 text-center text-sm reader-muted"
            >
              Page {{ page }} could not be shown.
            </p>
            <img
              v-else
              :src="pageUrl(page)"
              :alt="`Page ${page}`"
              class="block h-full w-full object-contain"
              :loading="layout === 'scroll' ? 'lazy' : 'eager'"
              decoding="async"
              draggable="false"
              @error="failedPages.add(page)"
            />
          </div>
        </div>
      </div>

      <template v-if="comic && paged && !coarsePointer">
        <button
          type="button"
          tabindex="-1"
          aria-hidden="true"
          class="reader-edge-btn left-0"
          :disabled="sides.left.disabled"
          @click.stop="goLeft"
        >
          <Icon name="lucide:chevron-left" class="text-2xl" />
        </button>
        <button
          type="button"
          tabindex="-1"
          aria-hidden="true"
          class="reader-edge-btn right-0"
          :disabled="sides.right.disabled"
          @click.stop="goRight"
        >
          <Icon name="lucide:chevron-right" class="text-2xl" />
        </button>
      </template>

      <div
        v-if="loading"
        role="status"
        class="reader-pill absolute top-3 left-1/2 z-10 -translate-x-1/2 text-xs"
      >
        Opening comic…
      </div>
      <div
        v-if="error"
        role="alert"
        class="absolute inset-0 z-20 flex flex-col items-center justify-center gap-3 p-6 text-center"
      >
        <p class="max-w-md text-sm">{{ error }}</p>
        <div class="flex flex-wrap justify-center gap-2">
          <a :href="downloadUrl" class="reader-pill">Download CBZ</a>
          <button type="button" class="reader-pill" @click="openComic">
            Try again
          </button>
          <button type="button" class="reader-pill" @click="emit('back')">
            Back to book
          </button>
        </div>
      </div>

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
      :class="chromeVisible ? 'reader-bar--shown' : 'reader-bar--hidden-bottom'"
      :aria-hidden="!chromeVisible"
      :inert="!chromeVisible || undefined"
    >
      <ReaderProgress
        :segments="segments"
        :fraction="fraction"
        :steps="Math.max(1, pageCount)"
        :value-text="`Page ${lastShown} of ${pageCount}`"
        :label="scrubLabel"
        @commit="jumpToPage(pageForFraction($event))"
      />
      <div class="flex items-center justify-between gap-3 tabular-nums">
        <div class="flex items-center gap-1 reader-muted" aria-label="Pages">
          <button
            type="button"
            :aria-label="sides.left.label"
            class="reader-step"
            :disabled="!comic || sides.left.disabled"
            @click="goLeft"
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
              :disabled="!comic"
              class="reader-page-input"
              @change="commitPage"
            />
            <span class="whitespace-nowrap">of {{ pageCount || '—' }}</span>
          </label>
          <button
            type="button"
            :aria-label="sides.right.label"
            class="reader-step"
            :disabled="!comic || sides.right.disabled"
            @click="goRight"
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
        <ReaderJumps
          v-else
          :back="backTo ? `page ${backTo}` : null"
          :forward="forwardTo ? `page ${forwardTo}` : null"
          @back="goBack"
          @forward="goForward"
        />
        <span class="shrink-0 reader-muted" aria-label="Progress">
          {{ fraction == null ? '—' : `${Math.floor(fraction * 100)}%` }}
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
      class="reader-sheet fixed inset-x-0 bottom-0 z-50 max-h-[calc(var(--viewport-height)*0.85)] overflow-y-auto px-5 pb-6 pt-3 sm:absolute sm:inset-x-auto sm:bottom-auto sm:right-3 sm:top-16 sm:w-[22rem] sm:p-5"
      role="dialog"
      aria-label="Reader settings"
      @click.stop
      @keydown.esc.stop="settingsOpen = false"
    >
      <div class="reader-grab sm:hidden" aria-hidden="true" />
      <div class="space-y-5">
        <ReaderThemes />
        <ReaderDimming />

        <div v-if="narrowScreen && layout !== 'panels'">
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
            <button type="button" aria-label="Reset zoom" @click="zoom = 1">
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

        <fieldset>
          <legend class="reader-label">Layout</legend>
          <div class="reader-segmented grid-cols-3">
            <label v-for="choice in LAYOUT_CHOICES" :key="choice.value">
              <input
                v-model="layout"
                type="radio"
                name="reader-layout"
                :value="choice.value"
                class="peer sr-only"
              />
              <span>{{ choice.label }}</span>
            </label>
          </div>
        </fieldset>
        <template v-if="layout === 'pages'">
          <fieldset v-if="spreadFits">
            <legend class="reader-label">Show</legend>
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
          <fieldset>
            <legend class="reader-label">Fit</legend>
            <div class="reader-segmented grid-cols-2">
              <label v-for="choice in FIT_CHOICES" :key="choice.value">
                <input
                  v-model="fit"
                  type="radio"
                  name="reader-fit"
                  :value="choice.value"
                  class="peer sr-only"
                />
                <span>{{ choice.label }}</span>
              </label>
            </div>
          </fieldset>
        </template>
        <fieldset v-if="paged">
          <legend class="reader-label">Direction of this comic</legend>
          <div class="reader-segmented grid-cols-2">
            <label v-for="choice in DIRECTION_CHOICES" :key="choice.value">
              <input
                v-model="direction"
                type="radio"
                name="reader-direction"
                :value="choice.value"
                class="peer sr-only"
              />
              <span>{{ choice.label }}</span>
            </label>
          </div>
        </fieldset>

        <a :href="downloadUrl" class="reader-more-link">
          Download CBZ
          <Icon name="lucide:download" class="text-sm" />
        </a>
      </div>
    </div>
  </section>
</template>

<style>
.comic-panel {
  transition:
    transform 0.28s ease,
    clip-path 0.28s ease;
}
@media (prefers-reduced-motion: reduce) {
  .comic-panel {
    transition: none;
  }
}
</style>
