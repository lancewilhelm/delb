<script setup lang="ts">
import { useBookPaging } from '~/composables/useBookPaging';
import { useBookSelectionStore } from '~/stores/bookSelection';
import { useUserSettingsStore } from '~/stores/userSettings';
import type { BooksSortKey } from '~/stores/ui';
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  reactive,
  ref,
  watch,
} from 'vue';
import BooksListRow from '~/components/Books/BooksListRow.vue';
import { bookColumnStyle, bookFieldDefinition } from '~/utils/bookFields';
import { bookListOffsets, bookListWindow } from '~/utils/bookListLayout';
defineOptions({ name: 'BooksInfiniteList' });

const props = withDefaults(
  defineProps<{
    /**
     * API endpoint to fetch from.
     * Must return `{ data: { books: Book[], nextCursor: string | null } }`.
     *
     * Examples:
     * - "/api/books"
     * - `/api/authors/${id}/books`
     * - `/api/publishers/${id}/books`
     */
    endpoint?: string;
    emptyMessage?: string;
    /**
     * Server-side sort mode.
     * Defaults should be enforced by the server (date added desc).
     */
    sort?: BooksSortKey;
    /**
     * Server-side sort direction.
     * Defaults should be enforced by the server (desc for dateAdded/publishedDate, asc for alphabetical/pages).
     */
    sortDir?: 'asc' | 'desc';
    /**
     * Prefetch distance for the infinite scroll sentinel.
     * Default matches our preferred behavior.
     */
    rootMargin?: string;
    /**
     * Additional buffer rows beyond one viewport.
     */
    bufferRows?: number;
    /**
     * Show a simple debug line with counts/cursor/limit.
     */
    debug?: boolean;

    /**
     * Enable selection UI controls within the list.
     */
    selectionEnabled?: boolean;
  }>(),
  {
    endpoint: '/api/books',
    emptyMessage: 'No books yet. Use Upload in the header to add one.',
    sort: 'dateAdded',
    sortDir: 'desc',
    rootMargin: '1000px',
    bufferRows: 4,
    debug: false,
    selectionEnabled: true,
  },
);

const emit = defineEmits<{
  (e: 'error', message: string): void;
  (e: 'update:count', count: number): void;
}>();

const selectionStore = useBookSelectionStore();

const userSettingsStore = useUserSettingsStore();

function clampInt(
  n: number,
  opts: { min: number; max: number; fallback: number },
) {
  if (!Number.isFinite(n)) return opts.fallback;
  return Math.max(opts.min, Math.min(opts.max, Math.trunc(n)));
}

const listRowHeightPx = computed<number>(() => {
  const raw = userSettingsStore.activeSettings.bookList?.rowHeightPx;
  return clampInt(Number(raw), { min: 40, max: 220, fallback: 84 });
});

const listRowGapPx = 0;

const rowPaddingY = 6;
const rowPaddingX = 10;
const listColumnGapPx = 16;
const visibleFields = computed(() =>
  userSettingsStore.activeSettings.bookList.fields.filter(
    (field) => field.visible,
  ),
);
const measuredRowHeights = reactive(new Map<string, number>());
function measureRow(id: string, height: number) {
  measuredRowHeights.set(id, height);
}

const headerCoverHeightPx = computed(() =>
  Math.max(24, listRowHeightPx.value - rowPaddingY * 2),
);

const headerCoverWidthPx = computed(() =>
  Math.max(16, Math.round(headerCoverHeightPx.value * (2 / 3))),
);

const headerPaddingStyle = computed<Record<string, string>>(() => ({
  padding: `${rowPaddingY}px ${rowPaddingX}px`,
}));

const headerCoverStyle = computed<Record<string, string>>(() => ({
  width: `${headerCoverWidthPx.value}px`,
}));

const listContentMinWidthPx = computed(() => {
  const columnsTotal = visibleFields.value.reduce(
    (sum, field) => sum + bookFieldDefinition(field.id).width,
    0,
  );
  const gapTotal = listColumnGapPx * visibleFields.value.length;
  return headerCoverWidthPx.value + columnsTotal + gapTotal + rowPaddingX * 2;
});

const listRowLayoutStyle = computed<Record<string, string>>(() => ({
  minWidth: `${listContentMinWidthPx.value}px`,
}));

const scrollContainerRef = ref<HTMLElement | null>(null);
const contentRef = ref<HTMLElement | null>(null);
const sentinelRef = ref<HTMLElement | null>(null);
const scrollTop = ref(0);
const containerSize = ref({ width: 0, height: 0 });

let resizeObserver: ResizeObserver | null = null;
const layoutKey = ref<string | null>(null);

const measurementGeneration = ref(0);
watch(
  () =>
    JSON.stringify([
      userSettingsStore.activeSettings.bookList.fields,
      listRowHeightPx.value,
      containerSize.value.width,
      userSettingsStore.activeSettings.fontFamily,
    ]),
  () => {
    measuredRowHeights.clear();
    measurementGeneration.value += 1;
  },
  { flush: 'sync' },
);

function updateContainerSize() {
  const container = scrollContainerRef.value;
  if (!container) return;
  let width = container.clientWidth;
  const content = contentRef.value;
  if (content) {
    const style = window.getComputedStyle(content);
    const left = Number.parseFloat(style.paddingLeft || '0') || 0;
    const right = Number.parseFloat(style.paddingRight || '0') || 0;
    const next = content.clientWidth - left - right;
    width = Number.isFinite(next) ? Math.max(0, next) : width;
  }
  containerSize.value = {
    width,
    height: container.clientHeight,
  };
}

function onScroll() {
  const container = scrollContainerRef.value;
  if (!container) return;
  scrollTop.value = container.scrollTop;
  maybeLoadMoreNearBottom();
}

const {
  books,
  nextCursor,
  loading,
  errorMessage,
  hasMore,
  onBookToggleSelect,
  onBookStatusChanged,
  loadFirstPage,
  loadNextPage,
} = useBookPaging({
  props,
  limit: () => limit.value,
  scrollContainerRef,
  sentinelRef,
  resetView,
  maybeLoadMoreNearBottom,
  onError: (message) => emit('error', message),
  debugLog,
});

function debugLog(message: string, data?: Record<string, unknown>) {
  if (!props.debug) return;
  if (data) {
    console.debug('[BooksInfiniteList]', message, data);
    return;
  }
  console.debug('[BooksInfiniteList]', message);
}

watch(
  () => books.value.length,
  (n) => {
    emit('update:count', n);
  },
  { immediate: true, flush: 'post' },
);

const limit = computed(() => {
  const h = containerSize.value.height;
  const row = listRowHeightPx.value;
  const gap = listRowGapPx;
  if (!h || !row) return 48;

  const rows = Math.max(
    1,
    Math.ceil((h + gap) / (row + gap)) + Math.max(0, props.bufferRows),
  );

  return clampInt(rows, { min: 1, max: 200, fallback: 48 });
});

const rowOffsets = computed(() =>
  bookListOffsets(
    books.value.map((book) => book.id),
    measuredRowHeights,
    Math.max(listRowHeightPx.value + 1, visibleFields.value.length ? 85 : 0),
  ),
);
const listMetrics = computed(() =>
  bookListWindow(
    rowOffsets.value,
    scrollTop.value,
    containerSize.value.height,
    Math.max(0, props.bufferRows),
  ),
);

const listSpacerStyle = computed<Record<string, string>>(() => ({
  position: 'relative',
  height: `${listMetrics.value.totalHeight}px`,
}));

const listOffsetStyle = computed<Record<string, string>>(() => ({
  position: 'absolute',
  top: '0',
  left: '0',
  right: '0',
  transform: `translateY(${listMetrics.value.offsetY}px)`,
  display: 'flex',
  flexDirection: 'column',
}));

const visibleBooks = computed(() =>
  books.value.slice(listMetrics.value.startIndex, listMetrics.value.endIndex),
);

function resetView() {
  measuredRowHeights.clear();
  if (scrollContainerRef.value) {
    scrollContainerRef.value.scrollTop = 0;
    scrollTop.value = 0;
  }
}

function maybeLoadMoreNearBottom() {
  if (!hasMore.value || loading.value) return;
  const container = scrollContainerRef.value;
  if (!container) return;
  const thresholdPx = Math.max(1000, containerSize.value.height);
  const remainingPx =
    listMetrics.value.totalHeight -
    (scrollTop.value + containerSize.value.height);
  if (remainingPx <= thresholdPx) {
    void loadNextPage();
  }
}

watch(
  [() => listRowHeightPx.value, () => containerSize.value.height],
  async ([rowHeight, height]) => {
    if (!scrollContainerRef.value) return;
    if (!books.value.length) return;

    const key = `${rowHeight}x${height}`;
    if (layoutKey.value === key) return;
    layoutKey.value = key;

    await loadFirstPage(true);
  },
  { flush: 'post' },
);

onMounted(async () => {
  await nextTick();
  updateContainerSize();
  onScroll();

  const initialKey = `${listRowHeightPx.value}x${containerSize.value.height}`;
  layoutKey.value = initialKey;

  if (scrollContainerRef.value && typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => {
      updateContainerSize();
    });
    resizeObserver.observe(scrollContainerRef.value);
  }

  window.addEventListener('resize', updateContainerSize);

  await loadFirstPage();
});

onBeforeUnmount(() => {
  if (resizeObserver) {
    resizeObserver.disconnect();
    resizeObserver = null;
  }

  window.removeEventListener('resize', updateContainerSize);
});
</script>

<template>
  <!-- This component owns the scroll container so the view selector (outside) does not scroll. -->
  <div
    ref="scrollContainerRef"
    class="flex-1 overflow-auto overflow-x-auto [overflow-anchor:none]"
    @scroll="onScroll"
  >
    <div ref="contentRef" class="pb-4">
      <div
        v-if="errorMessage"
        class="text-sm text-(--contrast-error-color) mb-3"
      >
        {{ errorMessage }}
      </div>

      <div v-if="debug" class="text-xs opacity-70 mb-3">
        books={{ books.length }} limit={{ limit }} row={{
          listRowHeightPx
        }}
        range={{ listMetrics.startIndex }}-{{ listMetrics.endIndex }} scroll={{
          Math.round(scrollTop)
        }}
        total={{ Math.round(listMetrics.totalHeight) }} loading={{
          loading
        }}
        hasMore={{ hasMore }} nextCursor={{ nextCursor ?? 'null' }}
      </div>

      <div v-if="loading && books.length === 0" class="text-sm opacity-80">
        Loading...
      </div>

      <div
        v-else-if="books.length === 0 && !hasMore"
        class="text-sm opacity-80"
      >
        {{ emptyMessage }}
      </div>

      <div v-else class="w-full">
        <div
          class="sticky top-0 z-10 bg-(--bg-color) border-b border-(--contrast-border-color)/50"
          :style="listRowLayoutStyle"
        >
          <div
            class="flex items-center gap-4 w-full bg-(--bg-color)"
            :style="headerPaddingStyle"
          >
            <div
              class="shrink-0 text-xs uppercase tracking-wide opacity-70"
              :style="headerCoverStyle"
            />
            <div
              v-for="field in visibleFields"
              :key="field.id"
              class="text-xs uppercase tracking-wide opacity-70"
              :style="bookColumnStyle(field.id)"
            >
              {{ bookFieldDefinition(field.id).label }}
            </div>
          </div>
        </div>

        <div class="relative w-full" :style="listSpacerStyle">
          <div class="w-full" :style="listOffsetStyle">
            <BooksListRow
              v-for="b in visibleBooks"
              :key="`${measurementGeneration}-${b.id}`"
              :book="b"
              :row-height-px="listRowHeightPx"
              :fields="userSettingsStore.activeSettings.bookList.fields"
              :layout-min-width="listContentMinWidthPx"
              :selectable="props.selectionEnabled && selectionStore.selectMode"
              :selected="selectionStore.isSelected(b.id)"
              @toggle-select="onBookToggleSelect"
              @status-change="onBookStatusChanged"
              @measure="measureRow"
            />
          </div>
        </div>
      </div>

      <div
        v-if="books.length > 0 || hasMore"
        class="mt-4 flex flex-col items-center"
      >
        <div ref="sentinelRef" class="h-1 w-full" />
        <div class="text-sm opacity-70">
          <span v-if="loading">Loading…</span>
          <span v-else-if="!hasMore">No more results</span>
          <span v-else>Scroll to load more…</span>
        </div>
      </div>
    </div>
  </div>
</template>
