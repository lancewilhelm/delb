<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import BookCover from '~/components/BookCover.vue';
import { useDialogFocus } from '~/composables/useDialogFocus';
import { $fetch } from '~/utils/apiFetch';
import { invalidateBookDetail } from '~/utils/bookPreviewCache';
import { clearDashboardCache } from '~/utils/dashboardCache';
import { buildSavedBookCoverUrl } from '~/utils/covers';
import { navigateTo } from '~/utils/navigation';
import { selectReaderFormat } from '~/utils/readerFile';
import { extractFetchErrorMessage } from '~/utils/responseError';
import {
  fetchSeriesOfBook,
  nextInSeries,
  nextInSeriesNote,
  type NextInSeries,
} from '~/utils/series';

// Offers to finish and rate the book when the reader turns past its end.
const props = defineProps<{
  bookId: string;
  title: string;
  rating: number | null;
  /** Notes, an index, or other pages follow the text. */
  moreAfter: boolean;
}>();
const emit = defineEmits<{
  finished: [];
  /** Close the panel and go on to the pages after the text, if any. */
  continue: [];
  close: [];
  leave: [];
}>();

const panel = ref<HTMLElement | null>(null);
const done = ref(false);
const saving = ref(false);
const error = ref('');
/** Half stars, from 1 to 10. */
const value = ref(props.rating);
const hovered = ref<number | null>(null);
const shown = computed(() => hovered.value ?? value.value ?? 0);
const api = computed(() => `/api/books/${encodeURIComponent(props.bookId)}`);

const next = ref<NextInSeries | null>(null);
const nextFormat = computed(() => selectReaderFormat(next.value?.book.formats));

/** The next book is an extra, so a failed lookup leaves the panel without it. */
async function loadNext() {
  try {
    const series = await fetchSeriesOfBook(props.bookId);
    if (series) next.value = nextInSeries(series, props.bookId);
  } catch {
    next.value = null;
  }
}

function openNext() {
  if (!next.value) return;
  const page = `/books/${encodeURIComponent(next.value.book.id)}`;
  // Replaces this reader, so that going back does not reopen the finished book.
  void navigateTo(nextFormat.value ? `${page}/read` : page, { replace: true });
}

const open = ref(false);
onMounted(() => {
  open.value = true;
  void loadNext();
});
const { onKeydown } = useDialogFocus({
  open,
  container: panel,
  initialFocus: () => panel.value,
  onEscape: () => emit('close'),
  // The reader gives the focus back to the page.
  restoreFocus: false,
});

async function save(action: () => Promise<void>, failure: string) {
  if (saving.value) return;
  saving.value = true;
  error.value = '';
  try {
    await action();
    invalidateBookDetail(props.bookId);
    clearDashboardCache();
  } catch (err) {
    error.value = extractFetchErrorMessage(err) ?? failure;
  } finally {
    saving.value = false;
  }
}

function finish() {
  return save(async () => {
    await $fetch(`${api.value}/status`, {
      method: 'POST',
      body: { status: 'finished' },
    });
    done.value = true;
    emit('finished');
  }, 'Could not mark the book as finished.');
}

function starIcon(star: number) {
  if (shown.value >= star * 2) return 'typcn:star-full-outline';
  if (shown.value === star * 2 - 1) return 'typcn:star-half-outline';
  return 'lucide:star';
}

/** The left half of a star is half a star. A key press gives a whole one. */
function pointed(event: MouseEvent, star: number) {
  const box = (event.currentTarget as HTMLElement).getBoundingClientRect();
  const half = event.detail > 0 || event.type === 'mousemove';
  return half && event.clientX - box.left < box.width / 2
    ? star * 2 - 1
    : star * 2;
}

function rate(event: MouseEvent, star: number) {
  const rating = pointed(event, star);
  return save(async () => {
    const res = await $fetch<{ data: { rating: number | null } }>(
      `${api.value}/rating`,
      { method: 'POST', body: { rating } },
    );
    value.value = res.data.rating;
  }, 'Could not save your rating.');
}
</script>

<template>
  <div class="absolute inset-0 z-40 flex items-center justify-center p-4">
    <div class="reader-scrim absolute inset-0" @pointerdown="emit('close')" />
    <div
      ref="panel"
      role="dialog"
      aria-modal="true"
      aria-labelledby="reader-finish-title"
      tabindex="-1"
      @keydown="onKeydown"
      class="reader-card relative px-6 py-7 text-center"
    >
      <h2 id="reader-finish-title" class="text-lg font-medium text-balance">
        {{ done ? 'Marked as finished' : 'You reached the end' }}
      </h2>
      <p class="mt-1 text-sm text-balance reader-muted">{{ title }}</p>

      <div
        v-if="done"
        class="mt-4 flex justify-center"
        role="group"
        aria-label="Your rating"
        @mouseleave="hovered = null"
      >
        <button
          v-for="star in 5"
          :key="star"
          type="button"
          class="reader-star"
          :aria-label="`Rate ${star} ${star === 1 ? 'star' : 'stars'}`"
          :aria-pressed="value != null && Math.ceil(value / 2) === star"
          :disabled="saving"
          @mousemove="hovered = pointed($event, star)"
          @click="rate($event, star)"
        >
          <Icon :name="starIcon(star)" class="text-2xl" />
        </button>
      </div>
      <p v-if="error" role="alert" class="mt-3 text-sm">{{ error }}</p>

      <div
        v-if="done && next"
        class="reader-finish-next mt-5 flex items-center gap-3 pt-5 text-left"
      >
        <BookCover
          :src="buildSavedBookCoverUrl(next.book, 'thumb')"
          alt=""
          :title="next.book.title"
          :fill="false"
          class="aspect-2/3 w-14 shrink-0 text-[0.5rem]"
        />
        <div class="min-w-0 text-sm">
          <p class="text-xs reader-muted">Next in {{ next.seriesName }}</p>
          <p class="font-medium">{{ next.book.title }}</p>
          <p class="text-xs reader-muted">{{ nextInSeriesNote(next) }}</p>
        </div>
      </div>

      <div class="mt-5 flex flex-wrap justify-center gap-2">
        <button
          v-if="!done"
          type="button"
          class="reader-pill reader-pill--primary"
          :disabled="saving"
          @click="finish"
        >
          {{ saving ? 'Saving…' : 'Mark as finished' }}
        </button>
        <button
          v-if="done && next"
          type="button"
          class="reader-pill reader-pill--primary"
          @click="openNext"
        >
          {{ nextFormat ? 'Read next' : 'Open next book' }}
        </button>
        <button
          v-if="done"
          type="button"
          class="reader-pill"
          :class="{ 'reader-pill--primary': !next }"
          @click="emit('leave')"
        >
          Back to book
        </button>
        <button
          v-if="moreAfter"
          type="button"
          class="reader-pill"
          @click="emit('continue')"
        >
          Continue to the notes
        </button>
        <button v-else type="button" class="reader-pill" @click="emit('close')">
          {{ done ? 'Close' : 'Not yet' }}
        </button>
      </div>
    </div>
  </div>
</template>
