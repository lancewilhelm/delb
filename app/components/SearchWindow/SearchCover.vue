<script setup lang="ts">
import { computed } from 'vue';
import BookCover from '~/components/BookCover.vue';
import { buildSavedBookCoverUrl } from '~/utils/covers';
import type { SearchBook } from '~/utils/searchEntries';

const props = defineProps<{ book: SearchBook }>();
const src = computed(() => buildSavedBookCoverUrl(props.book, 'thumb'));
const initial = computed(() => Array.from(props.book.title.trim())[0] ?? '');
</script>

<template>
  <BookCover :src="src" :title="book.title" alt="" :fill="false">
    <template #placeholder>
      <span class="search-cover-initial" aria-hidden="true">{{ initial }}</span>
    </template>
  </BookCover>
</template>

<style scoped>
.search-cover-initial {
  display: grid;
  place-items: center;
  width: 100%;
  height: 100%;
  font-weight: 700;
  color: var(--contrast-text-color);
  background: var(--sub-alt-color);
}
</style>
