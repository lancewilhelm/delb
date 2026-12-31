<script setup lang="ts">
import { computed, ref } from 'vue';
import BookCover from '~/components/BookCover.vue';
import { useAddBooksStore } from '~/stores/addBooks';
import type { AddBookRow, LibraryMatch } from '~/utils/addBookRows';
import { buildSavedBookCoverUrl } from '~/utils/covers';

/** Asks whether a new book is one that the library already has. */
const props = defineProps<{ row: AddBookRow }>();
const emit = defineEmits<{ reviewed: []; skip: [] }>();

const store = useAddBooksStore();
const matches = computed(() =>
  (props.row.candidates ?? []).map((candidate) => candidate.book),
);
const chosenId = ref(matches.value[0]?.id ?? '');
const chosen = computed(() =>
  matches.value.find((book) => book.id === chosenId.value),
);

function decide(existing: LibraryMatch | null) {
  emit('reviewed');
  void store.decide(props.row, existing);
}

function skip() {
  emit('reviewed');
  emit('skip');
}
</script>

<template>
  <div class="mb-3 p-3 rounded-lg bg-(--ui-well)">
    <p class="font-semibold">Is this the same book?</p>
    <fieldset class="my-2.5">
      <legend class="mb-1.5 text-[0.8125rem] text-(--ui-muted)">
        In your library
      </legend>
      <label
        v-for="book in matches"
        :key="book.id"
        class="flex items-center gap-3 py-1.5"
        :class="{ 'cursor-pointer': matches.length > 1 }"
      >
        <input
          v-if="matches.length > 1"
          v-model="chosenId"
          type="radio"
          :name="`match-${row.id}`"
          :value="book.id"
          class="size-4.5 shrink-0 accent-(--ui-main)"
        />
        <BookCover
          :src="buildSavedBookCoverUrl(book, 'thumb')"
          :fill="false"
          :show-placeholder="false"
          alt=""
          class="w-9.5 h-14 shrink-0 bg-(--ui-sheet)"
        />
        <span class="min-w-0">
          <span class="block font-semibold wrap-anywhere">{{
            book.title
          }}</span>
          <span class="block text-[0.8125rem] text-(--ui-muted)">
            {{ book.authorNames.join(', ') || 'Unknown author' }}
          </span>
        </span>
      </label>
    </fieldset>
    <div class="flex flex-wrap gap-2">
      <button
        type="button"
        class="ui-btn ui-btn--primary flex-1 max-sm:min-h-11"
        :disabled="!chosen"
        @click="chosen && decide(chosen)"
      >
        {{ row.file ? 'Same book, replace file' : 'Same book' }}
      </button>
      <button
        type="button"
        class="ui-btn ui-btn--secondary flex-1 max-sm:min-h-11"
        @click="decide(null)"
      >
        Different book
      </button>
      <button
        type="button"
        class="ui-btn ui-btn--quiet max-sm:min-h-11"
        @click="skip"
      >
        Skip
      </button>
    </div>
  </div>
</template>
