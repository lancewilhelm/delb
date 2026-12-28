import { computed, ref } from 'vue';
import { defineStore } from 'pinia';
import {
  bookFiltersQuery,
  emptyBookFilters,
  FIXED_LABELS,
} from '~/utils/bookFilters';

export const useBooksIndexFiltersStore = defineStore(
  'booksIndexFilters',
  () => {
    const filters = ref(emptyBookFilters());
    const isApplied = computed(() => bookFiltersQuery(filters.value) !== '');

    function clearAll() {
      filters.value = emptyBookFilters();
    }

    function setStatusFilterFromQueryParam(raw: string) {
      const tokens = new Set(raw.split(',').map((token) => token.trim()));
      filters.value.status = Object.keys(FIXED_LABELS.status).filter((status) =>
        tokens.has(status),
      );
    }

    return { filters, isApplied, clearAll, setStatusFilterFromQueryParam };
  },
  { persist: true },
);
