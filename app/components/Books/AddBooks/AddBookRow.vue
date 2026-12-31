<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue';
import AddBookReview from './AddBookReview.vue';
import BookCover from '~/components/BookCover.vue';
import { useAddBooksStore } from '~/stores/addBooks';
import {
  canUndo,
  isPending,
  needsAttention,
  rowCover,
  statusText,
  type AddBookRow,
  type AddBookStatus,
} from '~/utils/addBookRows';
import { scanVerdict } from '~/utils/scanVerdict';

/** One book in an Add books list: its cover, what happened, and what to do. */
const props = defineProps<{ row: AddBookRow; reviewing?: boolean }>();
const emit = defineEmits<{
  review: [];
  reviewed: [];
  undo: [];
  remove: [];
}>();

const store = useAddBooksStore();
const root = ref<HTMLElement | null>(null);

// The choices open below the row, which can be the last one in view.
watch(
  () => props.reviewing,
  async (reviewing) => {
    if (!reviewing) return;
    await nextTick();
    root.value?.scrollIntoView({ block: 'nearest' });
  },
);

const ICONS: Record<AddBookStatus, string> = {
  waiting: 'lucide:clock',
  uploading: 'lucide:loader-circle',
  looking: 'lucide:loader-circle',
  adding: 'lucide:loader-circle',
  added: 'lucide:book-plus',
  marked: 'lucide:check',
  already: 'lucide:check',
  replaced: 'lucide:check',
  kept: 'lucide:check',
  review: 'lucide:copy',
  notFound: 'lucide:search-x',
  failed: 'lucide:circle-alert',
  checked: 'lucide:check',
  wished: 'lucide:bookmark-plus',
  offline: 'lucide:cloud-off',
};
const icon = computed(() =>
  props.row.status === 'checked'
    ? scanVerdict(props.row).icon
    : ICONS[props.row.status],
);
const spinning = computed(
  () =>
    isPending(props.row) && !['waiting', 'offline'].includes(props.row.status),
);
const cover = computed(() => rowCover(props.row));
const tone = computed(() => {
  if (['added', 'marked', 'replaced', 'wished'].includes(props.row.status))
    return 'text-(--contrast-main-color)';
  if (props.row.status === 'review')
    return '[--contrast-status-color:var(--color-amber-700)] dark:[--contrast-status-color:var(--color-amber-400)] contrast-status';
  if (needsAttention(props.row)) return 'text-(--ui-error-ink)';
  return 'text-(--ui-muted)';
});
</script>

<template>
  <li ref="root" class="border-b border-(--ui-rule) last:border-b-0">
    <div class="flex items-center gap-3 sm:gap-4 min-h-18 py-2">
      <BookCover
        v-if="cover"
        :src="cover"
        :fill="false"
        :title="row.title"
        alt=""
        class="w-9.5 h-14 shrink-0"
      />
      <div
        v-else
        class="w-9.5 h-14 shrink-0 grid place-items-center rounded-sm border border-dashed border-(--ui-sub) text-(--ui-muted)"
        aria-hidden="true"
      >
        <Icon name="lucide:book" />
      </div>

      <div class="flex-1 min-w-0">
        <div class="font-semibold truncate">{{ row.title }}</div>
        <div class="flex items-start gap-1.5 text-[0.8125rem]" :class="tone">
          <Icon
            :name="icon"
            class="mt-0.5 shrink-0"
            :class="{ 'motion-safe:animate-spin': spinning }"
          />
          <span class="min-w-0 wrap-anywhere">{{ statusText(row) }}</span>
        </div>
        <div
          v-if="row.note && row.status !== 'failed'"
          class="text-[0.8125rem] text-(--ui-error-ink)"
        >
          {{ row.note }}
        </div>
        <div
          v-if="row.status === 'uploading'"
          class="h-1 mt-1.5 rounded-full bg-(--ui-rule) overflow-hidden"
          role="progressbar"
          :aria-label="`Uploading ${row.title}`"
          aria-valuemin="0"
          aria-valuemax="100"
          :aria-valuenow="row.progress ?? 0"
        >
          <div
            class="h-full bg-(--ui-main) transition-[width]"
            :style="{ width: `${row.progress ?? 0}%` }"
          />
        </div>
      </div>

      <div v-if="!reviewing" class="shrink-0 flex items-center">
        <button
          v-if="canUndo(row)"
          type="button"
          class="ui-btn ui-btn--quiet max-sm:min-h-11"
          :disabled="row.busy"
          :aria-label="`Undo ${row.title}`"
          @click="emit('undo')"
        >
          <Icon name="lucide:undo-2" />
          Undo
        </button>
        <button
          v-else-if="row.status === 'checked'"
          type="button"
          class="ui-btn ui-btn--quiet max-sm:min-h-11"
          :aria-label="`Show ${row.title}`"
          @click="emit('review')"
        >
          Show
        </button>
        <button
          v-else-if="row.status === 'review' || row.status === 'notFound'"
          type="button"
          class="ui-btn ui-btn--secondary max-sm:min-h-11"
          :aria-label="`Review ${row.title}`"
          @click="emit('review')"
        >
          Review
        </button>
        <template
          v-else-if="['failed', 'waiting', 'offline'].includes(row.status)"
        >
          <button
            v-if="row.canRetry && row.status === 'failed'"
            type="button"
            class="ui-btn ui-btn--secondary max-sm:min-h-11"
            :aria-label="`Retry ${row.title}`"
            @click="store.retry(row)"
          >
            Retry
          </button>
          <button
            type="button"
            class="ui-btn ui-btn--quiet max-sm:min-h-11 max-sm:min-w-11"
            :aria-label="`Remove ${row.title}`"
            @click="emit('remove')"
          >
            <Icon name="lucide:x" />
          </button>
        </template>
      </div>
    </div>

    <template v-if="reviewing">
      <AddBookReview
        v-if="row.status === 'review'"
        :row="row"
        @reviewed="emit('reviewed')"
        @skip="emit('remove')"
      />
      <slot v-else name="review" />
    </template>
  </li>
</template>
