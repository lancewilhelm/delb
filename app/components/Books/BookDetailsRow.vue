<script setup lang="ts">
import { useResizeObserver } from '@vueuse/core';
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import BookCover from '~/components/BookCover.vue';
import BookActionsMenu from '~/components/Books/BookActionsMenu.vue';
import BooksBookCopyBadges from '~/components/Books/BookCopyBadges.vue';
import BooksBookStatusBadge from '~/components/Books/BookStatusBadge.vue';
import { useBookCardInteractions } from '~/composables/useBookCardInteractions';
import { useLongPressContextMenu } from '~/composables/useLongPressContextMenu';
import type { BookViewBook } from '~/utils/bookFields';
import type { BookStatusChange } from '~/utils/bookReadingStatus';
import { sanitizeDescriptionHtml } from '~/utils/descriptionHtml';

/**
 * A book with its cover, title, authors, and the start of its description.
 * The `lead` slot sits before the cover, and the default slot under the text.
 */
const props = withDefaults(
  defineProps<{
    book: BookViewBook;
    selectable?: boolean;
    selected?: boolean;
  }>(),
  { selectable: false, selected: false },
);

const emit = defineEmits<{
  (e: 'status-change', change: BookStatusChange): void;
  (e: 'shelves-change'): void;
  (e: 'deleted', bookId: string): void;
  (e: 'toggle-select', bookId: string, meta?: { shiftKey?: boolean }): void;
  (e: 'measure', bookId: string, height: number): void;
}>();

const rowRef = ref<HTMLElement | null>(null);
useResizeObserver(rowRef, () => {
  const height = rowRef.value?.getBoundingClientRect().height;
  if (height) emit('measure', props.book.id, height);
});

const actionsMenuRef = ref<InstanceType<typeof BookActionsMenu> | null>(null);
const {
  coverSrc,
  authorSummary,
  onToggleSelect,
  onPrefetchIntent,
  onCancelPrefetchIntent,
} = useBookCardInteractions(props, emit);

const contextMenuHandlers = useLongPressContextMenu({
  disabled: () => props.selectable,
  onOpen: ({ x, y }, focusReturn) =>
    actionsMenuRef.value?.openAt(x, y, focusReturn),
});

const bookPath = computed(() => `/books/${encodeURIComponent(props.book.id)}`);
</script>

<template>
  <div
    ref="rowRef"
    class="relative flex gap-3 sm:gap-4 w-full py-5 border-b border-(--contrast-border-color)/20"
    :class="selected ? 'bg-(--sub-color)/15' : ''"
    @pointerenter="onPrefetchIntent"
    @pointerleave="onCancelPrefetchIntent"
    @focusin="onPrefetchIntent"
    @focusout="onCancelPrefetchIntent"
  >
    <slot name="lead" />
    <div
      class="grid flex-1 min-w-0 grid-cols-[5rem_minmax(0,1fr)] sm:grid-cols-[10rem_minmax(0,1fr)] sm:grid-rows-[auto_1fr] gap-x-3 sm:gap-x-4 gap-y-2"
    >
      <div
        class="relative self-start sm:row-span-2"
        :class="selectable ? '' : 'ui-long-press-target'"
        @pointerdown="contextMenuHandlers.onPointerDown"
        @pointermove="contextMenuHandlers.onPointerMove"
        @pointerup="contextMenuHandlers.onPointerUp"
        @pointercancel="contextMenuHandlers.onPointerCancel"
        @click.capture="contextMenuHandlers.onClickCapture"
        @contextmenu="contextMenuHandlers.onContextMenu"
        @keydown="contextMenuHandlers.onKeydown"
      >
        <RouterLink :to="bookPath" class="block">
          <BookCover
            :src="coverSrc"
            :alt="`Cover for ${book.title}`"
            :title="book.title"
            :fill="false"
            class="aspect-2/3 w-full"
          />
        </RouterLink>
        <BooksBookCopyBadges
          :physical="book.hasPhysicalCopy"
          :audiobook="book.hasAudiobookCopy"
        />
        <BooksBookStatusBadge v-if="!selectable" :status="book.status" />
      </div>
      <div
        class="min-w-0 flex flex-col gap-1"
        @keydown="contextMenuHandlers.onKeydown"
      >
        <RouterLink
          :to="bookPath"
          class="text-xl sm:text-3xl leading-tight font-serif hover:underline wrap-anywhere"
          >{{ book.title }}</RouterLink
        >
        <div class="font-serif opacity-80">
          <template v-for="(author, index) in book.authors" :key="author.id"
            ><span v-if="index">, </span
            ><RouterLink
              :to="`/authors/${encodeURIComponent(author.id)}`"
              class="hover:underline"
              >{{ author.name }}</RouterLink
            ></template
          >
        </div>
        <div
          v-if="book.description"
          class="line-clamp-3 text-sm font-light opacity-90 prose prose-sm max-w-none text-(--contrast-text-color)"
        >
          <!-- eslint-disable-next-line vue/no-v-html -->
          <div v-html="sanitizeDescriptionHtml(book.description)" />
        </div>
      </div>
      <div
        v-if="$slots.default"
        class="col-span-2 sm:col-span-1 sm:col-start-2"
      >
        <slot />
      </div>
    </div>

    <button
      v-if="selectable"
      type="button"
      class="absolute inset-0 hover:bg-(--sub-color)/10"
      :aria-pressed="selected"
      :aria-label="`${selected ? 'Deselect' : 'Select'} ${book.title}`"
      @click="onToggleSelect"
    >
      <span
        class="absolute top-6 right-2 w-6 h-6 rounded-full border flex items-center justify-center"
        :class="
          selected
            ? 'bg-(--main-color) border-(--main-color) text-(--contrast-inverse-color)'
            : 'bg-(--bg-color)/80 border-(--contrast-border-color) text-(--contrast-text-color)'
        "
      >
        <Icon v-if="selected" name="lucide:check" />
      </span>
    </button>
    <BookActionsMenu
      v-else
      ref="actionsMenuRef"
      :book-id="book.id"
      :book-title="book.title"
      :book-authors="authorSummary"
      :initial-status="book.status"
      @status-change="(change) => emit('status-change', change)"
      @shelves-change="emit('shelves-change')"
      @deleted="(id) => emit('deleted', id)"
    />
  </div>
</template>
