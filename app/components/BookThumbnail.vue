<script setup lang="ts">
import { useBookCardInteractions } from '~/composables/useBookCardInteractions';
import { useLongPressContextMenu } from '~/composables/useLongPressContextMenu';
import { computed, ref } from 'vue';
import BookCover from '~/components/BookCover.vue';
import BookActionsMenu from '~/components/Books/BookActionsMenu.vue';
import BooksBookCopyBadges from '~/components/Books/BookCopyBadges.vue';
import BooksBookStatusBadge from '~/components/Books/BookStatusBadge.vue';
import BooksMetadataField from '~/components/Books/BooksMetadataField.vue';
import type { BookStatusChange } from '~/utils/bookReadingStatus';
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

const emit = defineEmits<{
  (e: 'status-change', change: BookStatusChange): void;
  (e: 'shelves-change'): void;
  (e: 'deleted', bookId: string): void;
  /** Fired when in selection mode and the user toggles selection for this book. */
  (e: 'toggle-select', bookId: string, meta?: { shiftKey?: boolean }): void;
}>();

const actionsMenuRef = ref<InstanceType<typeof BookActionsMenu> | null>(null);

const {
  coverSrc,
  authorSummary,
  onOpenBook,
  onPrefetchIntent,
  onCancelPrefetchIntent,
  onToggleSelect,
} = useBookCardInteractions(props, emit);

const actionsEnabled = computed(
  () => !props.selectable && !props.measureMetadata && Boolean(props.book.id),
);

const contextMenuHandlers = useLongPressContextMenu({
  disabled: () => !actionsEnabled.value,
  onOpen: ({ x, y }, focusReturn) =>
    actionsMenuRef.value?.openAt(x, y, focusReturn),
});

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
    @keydown="contextMenuHandlers.onKeydown"
  >
    <div class="flex flex-col gap-1">
      <div
        class="relative"
        :class="actionsEnabled ? 'ui-long-press-target' : ''"
        @pointerdown="contextMenuHandlers.onPointerDown"
        @pointermove="contextMenuHandlers.onPointerMove"
        @pointerup="contextMenuHandlers.onPointerUp"
        @pointercancel="contextMenuHandlers.onPointerCancel"
        @click.capture="contextMenuHandlers.onClickCapture"
        @contextmenu="contextMenuHandlers.onContextMenu"
      >
        <BookCover
          :src="coverSrc"
          :alt="`Cover for ${props.book.title}`"
          :title="props.book.title"
          class="cursor-pointer"
          :class="lockAspectRatio ? 'aspect-2/3' : ''"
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
        <BookActionsMenu
          v-if="actionsEnabled"
          ref="actionsMenuRef"
          :book-id="props.book.id"
          :book-title="props.book.title"
          :book-authors="authorSummary"
          :initial-status="props.book.status"
          @status-change="(change) => emit('status-change', change)"
          @shelves-change="emit('shelves-change')"
          @deleted="(id) => emit('deleted', id)"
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
