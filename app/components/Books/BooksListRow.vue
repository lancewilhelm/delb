<script setup lang="ts">
import { useResizeObserver } from '@vueuse/core';
import { useBookCardContextMenu } from '~/composables/useBookCardContextMenu';
import { navigateTo } from '~/utils/navigation';
import { computed, onBeforeUnmount, ref } from 'vue';
import BookCover from '~/components/BookCover.vue';
import BooksBookCopyBadges from '~/components/Books/BookCopyBadges.vue';
import BooksBookStatusBadge from '~/components/Books/BookStatusBadge.vue';
import BooksMetadataField from '~/components/Books/BooksMetadataField.vue';
import {
  cancelBookDetailPrefetch,
  primeBookPreviews,
  scheduleBookDetailPrefetch,
} from '~/utils/bookPreviewCache';
import type { BookStatusChange } from '~/utils/bookReadingStatus';
import { buildBookCoverUrl } from '~/utils/covers';
import {
  bookColumnStyle,
  type BookFieldPreference,
  type BookViewBook,
} from '~/utils/bookFields';
defineOptions({ name: 'BooksListRow' });

const props = withDefaults(
  defineProps<{
    book: BookViewBook;
    fields: BookFieldPreference[];
    rowHeightPx: number;
    layoutMinWidth?: number;
    selectable?: boolean;
    selected?: boolean;
  }>(),
  {
    selectable: false,
    selected: false,
    layoutMinWidth: 0,
  },
);

const emit = defineEmits<{
  (e: 'status-change', change: BookStatusChange): void;
  (e: 'toggle-select', bookId: string, meta?: { shiftKey?: boolean }): void;
  (e: 'measure', bookId: string, height: number): void;
}>();

const rowPaddingY = 6;
const rowPaddingX = 10;

const safeRowHeightPx = computed(() => {
  const raw = Number(props.rowHeightPx);
  if (!Number.isFinite(raw)) return 72;
  return Math.max(40, Math.round(raw));
});

const rowStyle = computed<Record<string, string>>(() => ({
  minHeight: `${safeRowHeightPx.value}px`,
  minWidth: props.layoutMinWidth ? `${props.layoutMinWidth}px` : 'auto',
  padding: `${rowPaddingY}px ${rowPaddingX}px`,
}));

const coverHeightPx = computed(() =>
  Math.max(24, safeRowHeightPx.value - rowPaddingY * 2),
);

const coverWidthPx = computed(() =>
  Math.max(16, Math.round(coverHeightPx.value * (2 / 3))),
);

const coverStyle = computed<Record<string, string>>(() => ({
  width: `${coverWidthPx.value}px`,
  height: `${coverHeightPx.value}px`,
}));

const rowRef = ref<HTMLElement | null>(null);
useResizeObserver(rowRef, () => {
  const height = rowRef.value?.getBoundingClientRect().height;
  if (height) emit('measure', props.book.id, height);
});
const visibleFields = computed(() =>
  props.fields.filter((field) => field.visible),
);

const coverCacheKey = computed(() => {
  const raw = props.book.updatedAt;
  if (!raw) return null;
  const ts = new Date(raw).getTime();
  if (Number.isNaN(ts)) return null;
  return String(ts);
});

function withCoverCacheKey(url: string): string {
  const key = coverCacheKey.value;
  if (!key) return url;
  return `${url}${url.includes('?') ? '&' : '?'}v=${encodeURIComponent(key)}`;
}

const coverSrc = computed(() => {
  if (!props.book.id || !props.book.coverImagePath) return null;
  return withCoverCacheKey(
    buildBookCoverUrl({
      bookId: props.book.id,
      variant: 'thumb',
    }),
  );
});

const getContextMenuItems = useBookCardContextMenu({
  bookId: () => props.book.id,
  bookTitle: () => props.book.title,
  onChanged: (change) => emit('status-change', change),
});

function onRowClick(e?: MouseEvent) {
  if (props.selectable) {
    emit('toggle-select', props.book.id, { shiftKey: e?.shiftKey });
    return;
  }
  primeBookPreviews([props.book]);
  navigateTo(`/books/${props.book.id}`);
}

function onPrefetchIntent() {
  if (props.selectable || !props.book.id) return;
  primeBookPreviews([props.book]);
  scheduleBookDetailPrefetch(props.book.id);
}

function onCancelPrefetchIntent() {
  if (!props.book.id) return;
  cancelBookDetailPrefetch(props.book.id);
}

onBeforeUnmount(() => {
  onCancelPrefetchIntent();
});
</script>

<template>
  <div
    ref="rowRef"
    class="w-full border-b border-(--contrast-border-color)/50 transition"
    :class="[
      props.selectable ? 'cursor-pointer hover:bg-(--sub-color)/10' : '',
      props.selected ? 'bg-(--sub-color)/15' : '',
    ]"
    :style="rowStyle"
    @pointerenter="onPrefetchIntent"
    @pointerleave="onCancelPrefetchIntent"
    @focusin="onPrefetchIntent"
    @focusout="onCancelPrefetchIntent"
  >
    <div class="flex items-center gap-4 w-full min-w-0">
      <div class="shrink-0 relative" :style="coverStyle">
        <BookCover
          :src="coverSrc"
          :alt="`Cover for ${props.book.title}`"
          :title="props.book.title"
          class="cursor-pointer h-full w-full"
          :context-menu-items="props.selectable ? [] : getContextMenuItems"
          @click.stop="onRowClick"
        />
        <BooksBookCopyBadges
          :physical="props.book.hasPhysicalCopy"
          :audiobook="props.book.hasAudiobookCopy"
        />
        <BooksBookStatusBadge
          v-if="!props.selectable"
          :status="props.book.status"
        />

        <div
          v-if="props.selectable"
          class="absolute top-1 right-1 w-5 h-5 rounded-full border flex items-center justify-center text-xs"
          :class="
            props.selected
              ? 'bg-(--main-color) border-(--main-color) text-(--contrast-inverse-color)'
              : 'bg-(--bg-color)/80 border-(--contrast-border-color) text-(--contrast-text-color)'
          "
        >
          <Icon :name="props.selected ? 'lucide:check' : ''" />
        </div>
      </div>

      <div
        v-for="field in visibleFields"
        :key="field.id"
        :style="bookColumnStyle(field.id)"
        class="min-w-0"
      >
        <BooksMetadataField
          :book="book"
          :field="field.id"
          mode="list"
          :selectable="selectable"
          @open="onRowClick"
        />
      </div>
    </div>
  </div>
</template>
