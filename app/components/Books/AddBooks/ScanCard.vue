<script setup lang="ts">
import { computed } from 'vue';
import AddBookReview from './AddBookReview.vue';
import BookCover from '~/components/BookCover.vue';
import WishFormChoices from '~/components/Books/WishFormChoices.vue';
import { useAddBooksStore } from '~/stores/addBooks';
import {
  canUndo,
  isPending,
  rowCover,
  type AddBookRow,
} from '~/utils/addBookRows';
import { googleThumbnail } from '~/utils/bookMetadata';
import { buildSavedBookCoverUrl } from '~/utils/covers';
import { canBuy, scanVerdict, wantOptions } from '~/utils/scanVerdict';

/** The answer to one scan: what Delb found, and what the person can do. */
const props = defineProps<{ row: AddBookRow; canEdit: boolean }>();
const emit = defineEmits<{ continueIn: [tab: 'search' | 'manual'] }>();

const store = useAddBooksStore();
const verdict = computed(() => scanVerdict(props.row));
const options = computed(() => wantOptions(props.row));
const buyable = computed(() => props.canEdit && canBuy(props.row));
const spinning = computed(
  () => isPending(props.row) && props.row.status !== 'offline',
);
const cover = computed(() => rowCover(props.row));

const TONES = {
  good: 'bg-(--ui-main) text-(--ui-on-main)',
  some: 'bg-amber-600/15 [--contrast-status-color:var(--color-amber-700)] dark:[--contrast-status-color:var(--color-amber-400)] contrast-status',
  quiet: 'bg-(--ui-well)',
  bad: 'bg-(--ui-error-tint) text-(--ui-error-ink)',
};

const authors = computed(
  () =>
    (
      props.row.record?.item.volumeInfo.authors ??
      (props.row.book ?? props.row.check?.owned?.book)?.authorNames
    )?.join(', ') || '',
);

/** The scanned book and the library's, when the person has to compare them. */
const pair = computed(() => {
  const { row } = props;
  const comparing =
    row.status === 'review' && row.candidates?.length === 1
      ? row.candidates[0]!.book
      : row.status === 'checked' && !row.wish && row.check?.owned?.otherEdition
        ? row.check.owned.book
        : null;
  if (!comparing) return null;
  const item = row.record?.item;
  return [
    {
      label: 'You scanned',
      title: item?.volumeInfo.title ?? row.title,
      cover: (item && googleThumbnail(item)) || null,
      detail: item?.volumeInfo.authors?.join(', ') ?? '',
    },
    {
      label: 'In your library',
      title: comparing.title,
      cover: buildSavedBookCoverUrl(comparing, 'thumb'),
      detail: [
        comparing.authorNames.join(', '),
        comparing.hasPhysicalCopy && 'Print',
        comparing.hasEbook && 'Ebook',
      ]
        .filter(Boolean)
        .join(' · '),
    },
  ];
});
</script>

<template>
  <li
    data-scan-card
    class="flex flex-col gap-2.5 p-2.5 mb-1 rounded-xl border border-(--ui-edge)"
  >
    <div
      class="flex items-center gap-2.5 min-h-11 pl-3 pr-1 py-1 rounded-lg text-lg font-semibold"
      :class="TONES[verdict.tone]"
    >
      <Icon
        :name="verdict.icon"
        class="shrink-0"
        :class="{ 'motion-safe:animate-spin': spinning }"
      />
      <span class="flex-1 min-w-0 leading-tight">{{ verdict.title }}</span>
      <button
        v-if="canUndo(row)"
        type="button"
        class="scan-card-bar-button"
        :disabled="row.busy"
        :aria-label="`Undo ${row.title}`"
        @click="store.undo(row)"
      >
        <Icon name="lucide:undo-2" />
        Undo
      </button>
      <button
        v-else-if="row.status === 'checked' && row.wish"
        type="button"
        class="scan-card-bar-button"
        :disabled="row.busy"
        :aria-label="`Remove ${row.title} from your wishlist`"
        @click="store.removeWish(row)"
      >
        Remove
      </button>
    </div>

    <div v-if="pair" class="grid grid-cols-2 gap-3">
      <div v-for="side in pair" :key="side.label" class="min-w-0">
        <div class="mb-1 text-[0.8125rem] text-(--ui-muted)">
          {{ side.label }}
        </div>
        <div class="flex gap-2.5">
          <BookCover
            :src="side.cover"
            :fill="false"
            :title="side.title"
            alt=""
            class="w-11 h-16.5 shrink-0"
          />
          <div class="min-w-0 text-sm">
            <div class="font-semibold leading-tight line-clamp-3">
              {{ side.title }}
            </div>
            <div class="text-[0.8125rem] text-(--ui-muted) line-clamp-2">
              {{ side.detail }}
            </div>
          </div>
        </div>
      </div>
    </div>
    <div v-else class="flex gap-3.5">
      <BookCover
        v-if="cover"
        :src="cover"
        :fill="false"
        :title="row.title"
        alt=""
        class="w-14 h-21 shrink-0"
      />
      <div
        v-else
        class="w-14 h-21 shrink-0 grid place-items-center rounded-sm border border-dashed border-(--ui-sub) text-xl text-(--ui-muted)"
        aria-hidden="true"
      >
        <Icon name="lucide:book" />
      </div>
      <div class="flex-1 min-w-0">
        <div class="text-lg font-semibold leading-tight line-clamp-3">
          {{ row.title }}
        </div>
        <div v-if="authors" class="text-(--ui-muted) truncate">
          {{ authors }}
        </div>
        <p v-if="verdict.detail" class="mt-1.5 text-sm font-semibold">
          {{ verdict.detail }}
        </p>
      </div>
    </div>
    <p v-if="pair && verdict.detail" class="text-sm font-semibold">
      {{ verdict.detail }}
    </p>
    <p
      v-if="row.note && row.status !== 'failed'"
      role="alert"
      class="text-sm text-(--ui-error-ink)"
    >
      {{ row.note }}
    </p>

    <WishFormChoices
      v-if="row.wish && (row.status === 'checked' || row.status === 'wished')"
      :wish="row.wish"
      :disabled="row.busy"
      @change="store.changeWish(row, $event)"
    />

    <AddBookReview
      v-if="row.status === 'review' && !pair"
      :key="row.id"
      :row="row"
      @skip="store.remove(row)"
    />
    <div v-else-if="row.status === 'review'" class="scan-card-actions">
      <button
        type="button"
        class="ui-btn ui-btn--primary"
        @click="store.decide(row, row.candidates![0]!.book)"
      >
        Same book
      </button>
      <button
        type="button"
        class="ui-btn ui-btn--secondary"
        @click="store.decide(row, null)"
      >
        Different book
      </button>
      <button
        type="button"
        class="ui-btn ui-btn--quiet"
        @click="store.remove(row)"
      >
        Skip
      </button>
    </div>
    <div v-else-if="row.status === 'notFound'" class="scan-card-actions">
      <template v-if="canEdit">
        <button
          type="button"
          class="ui-btn ui-btn--primary"
          @click="emit('continueIn', 'search')"
        >
          Search by title
        </button>
        <button
          type="button"
          class="ui-btn ui-btn--secondary"
          @click="emit('continueIn', 'manual')"
        >
          Enter details
        </button>
      </template>
      <button
        type="button"
        class="ui-btn ui-btn--quiet"
        @click="store.remove(row)"
      >
        Skip
      </button>
    </div>
    <div v-else-if="row.status === 'failed'" class="scan-card-actions">
      <button
        v-if="row.canRetry"
        type="button"
        class="ui-btn ui-btn--primary"
        :aria-label="`Retry ${row.title}`"
        @click="store.retry(row)"
      >
        Retry
      </button>
      <button
        type="button"
        class="ui-btn ui-btn--secondary"
        :aria-label="`Remove ${row.title}`"
        @click="store.remove(row)"
      >
        Remove
      </button>
    </div>
    <div v-else-if="row.status === 'offline'" class="scan-card-actions">
      <button
        v-if="row.checking"
        type="button"
        class="ui-btn"
        :class="row.wantLater ? 'ui-btn--primary' : 'ui-btn--secondary'"
        :aria-pressed="!!row.wantLater"
        @click="store.want(row, 'any', false)"
      >
        <Icon :name="row.wantLater ? 'lucide:check' : 'lucide:bookmark-plus'" />
        Want it
      </button>
      <button
        type="button"
        class="ui-btn ui-btn--quiet"
        :aria-label="`Remove ${row.title}`"
        @click="store.remove(row)"
      >
        Remove
      </button>
    </div>
    <div v-else-if="options.length || buyable" class="scan-card-actions">
      <button
        v-for="option in options"
        :key="option.label"
        type="button"
        class="ui-btn"
        :class="option.primary ? 'ui-btn--primary' : 'ui-btn--secondary'"
        :disabled="row.busy"
        @click="store.want(row, option.form, option.thisEdition)"
      >
        <Icon name="lucide:bookmark-plus" />
        {{ option.label }}
      </button>
      <button
        v-if="buyable"
        type="button"
        class="ui-btn ui-btn--secondary"
        :disabled="row.busy"
        @click="store.buy(row)"
      >
        Buying it now
      </button>
    </div>
  </li>
</template>

<style scoped>
.scan-card-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.scan-card-actions .ui-btn {
  flex: 1 1 auto;
  min-height: 44px;
}
.scan-card-actions .ui-btn--quiet {
  flex: none;
}
.scan-card-bar-button {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 6px;
  min-height: 40px;
  padding: 0 12px;
  border-radius: 7px;
  color: inherit;
  font-size: 0.875rem;
  cursor: pointer;
}
.scan-card-bar-button:hover {
  background: color-mix(in srgb, currentColor 14%, transparent);
}
</style>
