<script setup lang="ts">
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import BookCover from '~/components/BookCover.vue';
import BookActionsMenu from '~/components/Books/BookActionsMenu.vue';
import { useLongPressContextMenu } from '~/composables/useLongPressContextMenu';
import type { BookStatusChange } from '~/utils/bookReadingStatus';
import { buildBookCoverUrl } from '~/utils/covers';
import { relativeDay } from '~/utils/dashboardSummary';
import type { DashboardBook } from '#shared/types/dashboard';

/**
 * A book in the Reading view: its cover, title, author, last activity, and
 * progress. The book opens its detail page; Read appears only when the book
 * has a file, because Delb does not assume reading happens in its reader.
 */
const props = defineProps<{
  book: DashboardBook;
  /** A queue position to show instead of progress (Up next books). */
  rank?: number;
}>();
const emit = defineEmits<{
  (e: 'status-change', change: BookStatusChange): void;
  (e: 'shelves-change'): void;
  (e: 'deleted', bookId: string): void;
}>();

const actionsMenuRef = ref<InstanceType<typeof BookActionsMenu> | null>(null);

const contextMenuHandlers = useLongPressContextMenu({
  onOpen: ({ x, y }, focusReturn) =>
    actionsMenuRef.value?.openAt(x, y, focusReturn),
});

const to = computed(() => `/books/${encodeURIComponent(props.book.id)}`);
const coverSrc = computed(() =>
  props.book.coverImagePath
    ? buildBookCoverUrl({
        bookId: props.book.id,
        updatedAt: props.book.updatedAt,
      })
    : null,
);
const progress = computed(() =>
  typeof props.book.progress === 'number'
    ? Math.min(100, Math.max(0, props.book.progress))
    : null,
);
const author = computed(() => props.book.authorNames?.join(', ') ?? '');
const detail = computed(() => {
  if (props.rank) return `#${props.rank} in your queue`;
  if (!props.book.progressAt) return 'Not started';
  return `Last read ${relativeDay(props.book.progressAt)}`;
});
</script>

<template>
  <article class="reading-book">
    <RouterLink
      :to="to"
      class="reading-book-link ui-long-press-target"
      @pointerdown="contextMenuHandlers.onPointerDown"
      @pointermove="contextMenuHandlers.onPointerMove"
      @pointerup="contextMenuHandlers.onPointerUp"
      @pointercancel="contextMenuHandlers.onPointerCancel"
      @click.capture="contextMenuHandlers.onClickCapture"
      @contextmenu="contextMenuHandlers.onContextMenu"
      @keydown="contextMenuHandlers.onKeydown"
    >
      <span class="reading-book-cover">
        <BookCover :src="coverSrc" :title="book.title" alt="" />
      </span>
      <span class="reading-book-title">{{ book.title }}</span>
    </RouterLink>
    <BookActionsMenu
      ref="actionsMenuRef"
      :book-id="book.id"
      :book-title="book.title"
      :book-authors="author"
      :initial-status="rank ? 'to_be_read' : 'reading'"
      @status-change="(change) => emit('status-change', change)"
      @shelves-change="emit('shelves-change')"
      @deleted="(id) => emit('deleted', id)"
    />
    <span v-if="author" class="reading-book-author">{{ author }}</span>
    <span class="reading-book-detail">{{ detail }}</span>
    <span
      v-if="!rank && progress !== null"
      class="reading-book-progress"
      role="progressbar"
      :aria-valuenow="Math.round(progress)"
      aria-valuemin="0"
      aria-valuemax="100"
      :aria-label="`${book.title} progress`"
    >
      <span class="reading-book-track"
        ><span :style="{ width: `${progress}%` }"
      /></span>
      <span class="reading-book-percent">{{ Math.round(progress) }}%</span>
    </span>
    <RouterLink
      v-if="book.hasFile"
      :to="`${to}/read`"
      class="reading-book-read"
      :aria-label="`Read ${book.title}`"
      ><Icon name="lucide:book-open" /> Read</RouterLink
    >
  </article>
</template>

<style scoped>
.reading-book {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.reading-book-link {
  display: flex;
  flex-direction: column;
  min-width: 0;
  color: inherit;
  text-decoration: none;
  border-radius: 8px;
}
.reading-book-cover {
  display: block;
  aspect-ratio: 2 / 3;
  font-size: 12px;
  border-radius: 4px 9px 9px 4px;
  box-shadow:
    0 22px 44px rgb(0 0 0 / 0.36),
    0 2px 6px rgb(0 0 0 / 0.3);
  transition: transform 0.2s cubic-bezier(0.2, 0.8, 0.2, 1);
}
.reading-book-title {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  line-clamp: 2;
  overflow: hidden;
  margin-top: 14px;
  font-size: 15px;
  font-weight: 600;
  line-height: 1.3;
}
.reading-book-author,
.reading-book-detail {
  overflow: hidden;
  margin-top: 2px;
  font-size: 13px;
  color: var(--dash-muted);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.reading-book-progress {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 8px;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  color: var(--dash-muted);
}
.reading-book-track {
  flex: 1;
  height: 4px;
  overflow: hidden;
  border-radius: 9px;
  background: color-mix(in srgb, var(--contrast-text-color) 16%, transparent);
}
.reading-book-track > span {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: var(--contrast-main-color);
}
.reading-book-read {
  display: inline-flex;
  align-items: center;
  align-self: flex-start;
  gap: 6px;
  margin-top: 10px;
  padding: 6px 11px;
  border-radius: 8px;
  font-size: 13px;
  font-weight: 500;
  color: var(--contrast-text-color);
  text-decoration: none;
  background: color-mix(in srgb, var(--contrast-text-color) 10%, transparent);
}
.reading-book-read:hover {
  background: color-mix(in srgb, var(--contrast-text-color) 16%, transparent);
}
.reading-book a:focus-visible {
  outline: 2px solid var(--contrast-main-color);
  outline-offset: 4px;
}
@media (hover: hover) and (prefers-reduced-motion: no-preference) {
  .reading-book-link:hover .reading-book-cover {
    transform: translateY(-3px);
  }
}
</style>
