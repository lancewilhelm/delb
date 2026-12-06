<script setup lang="ts">
import { useBookPaging } from '~/composables/useBookPaging';
import { useBookSelectionStore } from '~/stores/bookSelection';
import { useUserSettingsStore } from '~/stores/userSettings';
import { computed, reactive, ref, watch } from 'vue';
import BooksListRow from '~/components/Books/BooksListRow.vue';
import { bookColumnStyle, bookFieldDefinition } from '~/utils/bookFields';
import { bookListOffsets, bookListWindow } from '~/utils/bookListLayout';
import {
  infiniteBookViewDefaults,
  type InfiniteBookViewProps,
} from './infiniteBookViewProps';
import BookViewResults from './BookViewResults.vue';
import { useBookViewViewport } from './useBookViewViewport';
defineOptions({ name: 'BooksInfiniteList' });

const props = withDefaults(defineProps<InfiniteBookViewProps>(), {
  ...infiniteBookViewDefaults,
  bufferRows: 4,
});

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
const actionsColumnWidthPx = 32;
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
  const gapTotal = listColumnGapPx * (visibleFields.value.length + 1);
  return (
    headerCoverWidthPx.value +
    columnsTotal +
    gapTotal +
    actionsColumnWidthPx +
    rowPaddingX * 2
  );
});

const listRowLayoutStyle = computed<Record<string, string>>(() => ({
  minWidth: `${listContentMinWidthPx.value}px`,
}));

const {
  scrollContainerRef,
  contentRef,
  containerSize,
  scrollTop,
  onScroll,
  resetScroll,
  isNearBottom,
  trackLayout,
} = useBookViewViewport(() => maybeLoadMoreNearBottom());
const sentinelRef = ref<HTMLElement | null>(null);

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

const {
  books,
  nextCursor,
  loading,
  errorMessage,
  hasMore,
  onBookToggleSelect,
  onBookStatusChanged,
  onBookDeleted,
  onBookShelvesChanged,
  loadFirstPage,
  maybeLoadMoreNearBottom,
} = useBookPaging({
  props,
  limit: () => limit.value,
  scrollContainerRef,
  sentinelRef,
  resetView,
  isNearBottom: () => isNearBottom(listMetrics.value.totalHeight),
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
  resetScroll();
}

trackLayout({
  dimension: () => listRowHeightPx.value,
  hasBooks: () => books.value.length > 0,
  loadFirstPage,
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
      <BookViewResults
        :has-loaded-books="books.length > 0"
        :loading="loading"
        :has-more="hasMore"
        :error-message="errorMessage"
        :empty-message="emptyMessage"
        footer-class="mt-4 flex flex-col items-center"
      >
        <template #debug>
          <div v-if="debug" class="text-xs opacity-70 mb-3">
            books={{ books.length }} limit={{ limit }} row={{
              listRowHeightPx
            }}
            range={{ listMetrics.startIndex }}-{{
              listMetrics.endIndex
            }}
            scroll={{ Math.round(scrollTop) }} total={{
              Math.round(listMetrics.totalHeight)
            }}
            loading={{ loading }} hasMore={{ hasMore }} nextCursor={{
              nextCursor ?? 'null'
            }}
          </div>
        </template>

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
            <div class="ml-auto shrink-0 w-8" aria-hidden="true" />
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
              @shelves-change="onBookShelvesChanged"
              @deleted="onBookDeleted"
              @measure="measureRow"
            />
          </div>
        </div>

        <template #sentinel>
          <div ref="sentinelRef" class="h-1 w-full" />
        </template>
      </BookViewResults>
    </div>
  </div>
</template>
