<script setup lang="ts">
import { useBookPaging } from '~/composables/useBookPaging';
import { useBookSelectionStore } from '~/stores/bookSelection';
import { useUserSettingsStore } from '~/stores/userSettings';
import { computed, reactive, ref, watch } from 'vue';
import BookDetailsRow from '~/components/Books/BookDetailsRow.vue';
import BooksListHeader from '~/components/Books/BooksListHeader.vue';
import BooksListRow from '~/components/Books/BooksListRow.vue';
import {
  bookListMinWidth,
  bookListOffsets,
  bookListRowAt,
  bookListWindow,
} from '~/utils/bookListLayout';
import {
  clampInt,
  createDebugLog,
  infiniteBookViewDefaults,
  type InfiniteBookViewProps,
} from './infiniteBookViewProps';
import BookViewResults from './BookViewResults.vue';
import { useBookViewViewport } from './useBookViewViewport';
defineOptions({ name: 'BooksInfiniteList' });

const props = withDefaults(
  defineProps<
    InfiniteBookViewProps & {
      /** Large rows with a cover and description, in place of columns. */
      details?: boolean;
    }
  >(),
  {
    ...infiniteBookViewDefaults,
    bufferRows: 4,
    details: false,
  },
);

const emit = defineEmits<{
  /** A book's status changed or it was deleted, so other counts are stale. */
  (e: 'changed'): void;
  (e: 'error', message: string): void;
  (e: 'update:count', count: number): void;
}>();

const selectionStore = useBookSelectionStore();
const debugLog = createDebugLog('BooksInfiniteList', props);

const userSettingsStore = useUserSettingsStore();

const listRowHeightPx = computed<number>(() => {
  const raw = userSettingsStore.activeSettings.bookList?.rowHeightPx;
  return clampInt(Number(raw), { min: 40, max: 220, fallback: 84 });
});

const listRowGapPx = 0;

const visibleFields = computed(() =>
  userSettingsStore.activeSettings.bookList.fields.filter(
    (field) => field.visible,
  ),
);
const measuredRowHeights = reactive(new Map<string, number>());
function measureRow(id: string, height: number) {
  measuredRowHeights.set(id, height);
}

const listContentMinWidthPx = computed(() =>
  bookListMinWidth(
    userSettingsStore.activeSettings.bookList.fields,
    listRowHeightPx.value,
  ),
);

const {
  scrollContainerRef,
  contentRef,
  containerSize,
  scrollTop,
  onScroll,
  resetScroll,
  isNearBottom,
  currentAnchor,
  holdAnchor,
  trackLayout,
} = useBookViewViewport(() => maybeLoadMoreNearBottom());
const sentinelRef = ref<HTMLElement | null>(null);

/** A row's height until it is measured. */
const estimatedRowHeightPx = computed(() => {
  if (props.details) return containerSize.value.width < 640 ? 161 : 281;
  return Math.max(
    listRowHeightPx.value + 1,
    visibleFields.value.length ? 85 : 0,
  );
});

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
  restoreOrLoadFirstPage,
  maybeLoadMoreNearBottom,
} = useBookPaging({
  props,
  limit: () => limit.value,
  scrollContainerRef,
  sentinelRef,
  resetView,
  isNearBottom: () => isNearBottom(listMetrics.value.totalHeight),
  currentAnchor,
  holdAnchor,
  onError: (message) => emit('error', message),
  debugLog,
});

watch(
  () => books.value.length,
  (n) => {
    emit('update:count', n);
  },
  { immediate: true, flush: 'post' },
);

const limit = computed(() => {
  const h = containerSize.value.height;
  const row = props.details
    ? estimatedRowHeightPx.value
    : listRowHeightPx.value;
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
    estimatedRowHeightPx.value,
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
  indexAt: (top) => bookListRowAt(rowOffsets.value, top),
  offsetOf: (index) => rowOffsets.value[index] ?? listMetrics.value.totalHeight,
  loadBooks: restoreOrLoadFirstPage,
});
</script>

<template>
  <!-- This component owns the scroll container so the view selector (outside) does not scroll. -->
  <div
    ref="scrollContainerRef"
    class="flex-1 overflow-auto overflow-x-auto [overflow-anchor:none]"
    @scroll="onScroll"
  >
    <div ref="contentRef" class="pb-4" :class="details ? 'px-4' : ''">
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

        <BooksListHeader
          v-if="!details"
          class="sticky top-0 z-10"
          :fields="userSettingsStore.activeSettings.bookList.fields"
          :row-height-px="listRowHeightPx"
          :layout-min-width="listContentMinWidthPx"
        />

        <div class="relative w-full" :style="listSpacerStyle">
          <div class="w-full" :style="listOffsetStyle">
            <component
              :is="details ? BookDetailsRow : BooksListRow"
              v-for="b in visibleBooks"
              :key="`${measurementGeneration}-${b.id}`"
              :book="b"
              v-bind="
                details
                  ? {}
                  : {
                      rowHeightPx: listRowHeightPx,
                      fields: userSettingsStore.activeSettings.bookList.fields,
                      layoutMinWidth: listContentMinWidthPx,
                    }
              "
              :selectable="props.selectionEnabled && selectionStore.selectMode"
              :selected="selectionStore.isSelected(b.id)"
              @toggle-select="onBookToggleSelect"
              @status-change="
                onBookStatusChanged($event);
                emit('changed');
              "
              @shelves-change="onBookShelvesChanged"
              @deleted="
                onBookDeleted($event);
                emit('changed');
              "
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
