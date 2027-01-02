<script setup lang="ts">
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import BookCover from '~/components/BookCover.vue';
import BookshelfSpine from '~/components/Books/BookshelfSpine.vue';
import TbrRankControls from '~/components/Books/TbrRankControls.vue';
import BooksTbrRationaleEditor from '~/components/Books/TbrRationaleEditor.vue';
import type { TbrBook } from '~/types/tbr';
import { bookFieldParts } from '~/utils/bookFields';
import { buildSavedBookCoverUrl } from '~/utils/covers';
import { spineSize } from '~/utils/dashboardShelf';

/** The queue as a pile of books on their sides, with the next one on top. */
const props = defineProps<{ books: TbrBook[]; disabled: boolean }>();
const emit = defineEmits<{
  edit: [bookId: string];
  'rationale-saved': [bookId: string, value: string];
}>();

/** Spines are drawn in bookshelf units, then enlarged. */
const SCALE = 1.4;
/** Every spine loads its artwork at once, so a long pile grows on request. */
const PILE_STEP = 100;

const shown = ref(PILE_STEP);
const spines = computed(() =>
  props.books.slice(0, shown.value).map((book) => {
    const size = spineSize({
      id: book.id,
      title: book.title,
      pages: book.pages,
    });
    return {
      book,
      placement: {
        id: book.id,
        ...size,
        manualWidth: false,
        manualHeight: false,
        sourcePages: book.pages ?? null,
      },
    };
  }),
);
const below = computed(() => props.books.length - spines.value.length);

const selectedId = ref<string | null>(null);
const selected = computed(
  () =>
    props.books.find((book) => book.id === selectedId.value) ?? props.books[0],
);
const authors = computed(() =>
  selected.value ? bookFieldParts(selected.value, 'authors') : [],
);
</script>

<template>
  <div
    v-if="selected"
    class="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-center sm:gap-10"
  >
    <div class="mx-auto sm:mx-0">
      <ol
        class="flex w-88 max-w-full flex-col gap-px list-none p-0"
        aria-label="Your TBR queue"
      >
        <li
          v-for="{ book, placement } in spines"
          :key="book.id"
          class="m-0 flex items-center"
        >
          <span
            class="w-7 shrink-0 text-center text-sm tabular-nums text-(--contrast-sub-color)"
            aria-hidden="true"
            >{{ book.rank }}</span
          >
          <button
            type="button"
            class="relative mx-auto block min-h-0 shrink-0 rounded-sm p-0 hover:brightness-110"
            :class="
              book.id === selected.id
                ? 'z-1 outline-2 outline-offset-1 outline-(--contrast-main-color)'
                : ''
            "
            :style="{
              width: `${placement.height * SCALE}px`,
              height: `${placement.width * SCALE}px`,
            }"
            :aria-label="`${book.rank}. ${book.title}`"
            :aria-pressed="book.id === selected.id"
            @click="selectedId = book.id"
          >
            <span
              class="absolute left-0 top-0 block origin-top-left"
              :style="{
                width: `${placement.height}px`,
                height: `${placement.width}px`,
                transform: `scale(${SCALE})`,
              }"
            >
              <BookshelfSpine :placement="placement" :book="book" horizontal />
            </span>
          </button>
        </li>
      </ol>
      <div class="ml-7 border-t-3 border-(--contrast-sub-color)" />
      <button
        v-if="below"
        type="button"
        class="ui-btn ui-btn--secondary ui-btn--sm mx-auto mt-3"
        @click="shown += PILE_STEP"
      >
        Show {{ Math.min(below, PILE_STEP) }} more of {{ below }} below
      </button>
    </div>

    <section
      class="sticky bottom-0 z-10 -mx-4 flex max-h-[calc(var(--viewport-height)*0.45)] gap-3 overflow-y-auto border-t border-(--contrast-border-color)/40 bg-(--bg-color) px-4 py-3 sm:top-0 sm:bottom-auto sm:mx-0 sm:max-h-none sm:w-80 sm:flex-col sm:overflow-visible sm:border-0 sm:p-0"
      aria-label="Selected book"
    >
      <RouterLink
        :to="`/books/${encodeURIComponent(selected.id)}`"
        class="w-16 shrink-0 self-start sm:w-40"
      >
        <BookCover
          :key="selected.id"
          :src="buildSavedBookCoverUrl(selected, 'thumb')"
          :alt="`Cover for ${selected.title}`"
          :title="selected.title"
          :fill="false"
          class="aspect-2/3 w-full"
        />
      </RouterLink>
      <div class="min-w-0 flex-1">
        <div class="flex items-start gap-2">
          <TbrRankControls
            :book="selected"
            :count="books.length"
            :disabled="disabled"
            @edit="emit('edit', selected.id)"
          />
          <RouterLink
            :to="`/books/${encodeURIComponent(selected.id)}`"
            class="min-w-0 text-xl sm:text-2xl leading-tight font-serif hover:underline wrap-anywhere"
            >{{ selected.title }}</RouterLink
          >
        </div>
        <p class="mt-1 font-serif opacity-80">
          <template v-for="(part, index) in authors" :key="index"
            ><RouterLink v-if="part.to" :to="part.to" class="hover:underline">{{
              part.text
            }}</RouterLink
            ><template v-else>{{ part.text }}</template></template
          ><template v-if="selected.pages"
            ><template v-if="authors.length">, </template
            >{{ selected.pages }} pages</template
          >
        </p>
        <BooksTbrRationaleEditor
          :key="selected.id"
          class="mt-2"
          :book-id="selected.id"
          :rationale="selected.rationale"
          @saved="emit('rationale-saved', selected.id, $event)"
        />
      </div>
    </section>
  </div>
</template>
