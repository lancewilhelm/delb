<script setup lang="ts">
import BooksInfiniteGrid from '~/components/Books/BooksInfiniteGrid.vue';
import BooksInfiniteList from '~/components/Books/BooksInfiniteList.vue';
import type { BooksSortKey, BooksViewMode, SortDirection } from '~/stores/ui';

defineProps<{
  mode: BooksViewMode;
  scopeKey: number;
  endpoint: string;
  sort: BooksSortKey;
  sortDir: SortDirection;
}>();

const emit = defineEmits<{
  error: [message: string];
  'update:count': [count: number];
}>();
</script>

<template>
  <component
    :is="mode === 'grid' ? BooksInfiniteGrid : BooksInfiniteList"
    :key="`${scopeKey}-${mode}`"
    :endpoint="endpoint"
    :sort="sort"
    :sort-dir="sortDir"
    class="flex-1 min-h-0"
    @error="emit('error', $event)"
    @update:count="emit('update:count', $event)"
  />
</template>
