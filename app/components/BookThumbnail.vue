<script setup lang="ts">
import { useBookCardContextMenu } from '~/composables/useBookCardContextMenu';
import { navigateTo } from '~/utils/navigation';
import { computed, onBeforeUnmount } from 'vue';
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
  defaultBookFields,
  type BookFieldPreference,
  type BookViewBook,
} from '~/utils/bookFields';
defineOptions({ name: 'BookThumbnail' });

const props = withDefaults(
  defineProps<{
    book: BookViewBook;
    fields?: BookFieldPreference[];
    measureMetadata?: boolean;
    /** Show the author line (if present in `book`). Default: true */
    showAuthor?: boolean;
    /** Show the series line (if present in `book`). Default: true */
    showSeries?: boolean;
    /** Additional classes for the outer wrapper */
    class?: string;
    /** Lock the aspect ratio to 3:2 */
    lockAspectRatio?: boolean;

    /**
     * Selection mode (Phase 3):
     * - When true, clicks toggle selection instead of navigating.
     */
    selectable?: boolean;

    /** Whether this book is currently selected (only relevant when selectable=true). */
    selected?: boolean;
  }>(),
  {
    fields: () => defaultBookFields(),
    measureMetadata: false,
    showAuthor: true,
    showSeries: true,
    class: '',
    lockAspectRatio: false,
    selectable: false,
    selected: false,
  },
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

const emit = defineEmits<{
  (e: 'status-change', change: BookStatusChange): void;
  /** Fired when in selection mode and the user toggles selection for this book. */
  (e: 'toggle-select', bookId: string, meta?: { shiftKey?: boolean }): void;
}>();

const getContextMenuItems = useBookCardContextMenu({
  bookId: () => props.book.id,
  bookTitle: () => props.book.title,
  onChanged: (change) => emit('status-change', change),
});

function onOpenBook(e?: MouseEvent) {
  if (props.selectable) {
    emit('toggle-select', props.book.id, { shiftKey: e?.shiftKey });
    return;
  }

  primeBookPreviews([props.book]);
  navigateTo(`/books/${props.book.id}`);
}

function onPrefetchIntent() {
  if (props.selectable || props.measureMetadata || !props.book.id) return;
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

function onToggleSelect(e: MouseEvent) {
  emit('toggle-select', props.book.id, { shiftKey: e.shiftKey });
}

const visibleFields = computed(() =>
  props.fields.filter((field) => field.visible),
);
</script>

<template>
  <div
    :class="['w-full', props.class]"
    @pointerenter="onPrefetchIntent"
    @pointerleave="onCancelPrefetchIntent"
    @focusin="onPrefetchIntent"
    @focusout="onCancelPrefetchIntent"
  >
    <div class="flex flex-col gap-1">
      <div class="relative">
        <BookCover
          :src="coverSrc"
          :alt="`Cover for ${props.book.title}`"
          :title="props.book.title"
          class="cursor-pointer"
          :class="lockAspectRatio ? 'aspect-2/3' : ''"
          :context-menu-items="props.selectable ? [] : getContextMenuItems"
          @click="onOpenBook"
        />
        <BooksBookCopyBadges
          :physical="props.book.hasPhysicalCopy"
          :audiobook="props.book.hasAudiobookCopy"
        />
        <BooksBookStatusBadge
          v-if="!props.selectable"
          :status="props.book.status"
        />

        <!-- Selection overlay -->
        <div
          v-if="props.selectable"
          class="absolute inset-0 rounded-md pointer-events-none"
          :class="props.selected ? 'bg-(--sub-color)/25' : ''"
        />

        <!-- Selection toggle target -->
        <button
          v-if="props.selectable"
          type="button"
          class="absolute inset-0 rounded-md border border-transparent hover:border-(--contrast-border-color)"
          :aria-pressed="props.selected ? 'true' : 'false'"
          :aria-label="props.selected ? 'Deselect book' : 'Select book'"
          @click.stop="onToggleSelect"
        >
          <span
            class="absolute top-2 right-2 w-6 h-6 rounded-full border flex items-center justify-center"
            :class="
              props.selected
                ? 'bg-(--main-color) border-(--main-color) text-(--contrast-inverse-color)'
                : 'bg-(--bg-color)/80 border-(--contrast-border-color) text-(--contrast-text-color)'
            "
          >
            <Icon :name="props.selected ? 'lucide:check' : ''" />
          </span>
        </button>
      </div>

      <div v-if="visibleFields.length" class="flex flex-col min-w-0">
        <BooksMetadataField
          v-for="field in visibleFields"
          :key="field.id"
          :book="book"
          :field="field.id"
          mode="grid"
          :measurement="measureMetadata"
          :selectable="selectable"
          @open="onOpenBook"
        />
      </div>
    </div>
  </div>
</template>
