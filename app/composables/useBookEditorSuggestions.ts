import { onBeforeUnmount, reactive, ref, watch } from 'vue';

export type NameSuggestion = { id: string; name: string };

type NameSearchResponse = {
  success?: boolean;
  message?: string;
  data?: {
    results?: NameSuggestion[];
  };
};

export type NameChip = {
  id?: string; // present when linked to an existing DB row
  name: string;
};

export function normalizeName(name: string): string {
  return (name ?? '').toString().replace(/\s+/g, ' ').trim();
}

export function createSuggestionSearch(
  endpoint: string,
  limit: number,
  selectedChips?: () => NameChip[],
) {
  const suggestions = ref<NameSuggestion[]>([]);
  const open = ref(false);
  const searching = ref(false);
  let timer: ReturnType<typeof setTimeout> | undefined;

  async function search(query: string) {
    searching.value = true;
    try {
      const response = await fetch(
        `${endpoint}?q=${encodeURIComponent(query)}&limit=${encodeURIComponent(String(limit))}`,
        { method: 'GET', headers: { Accept: 'application/json' } },
      );
      const json = response.ok
        ? ((await response.json()) as NameSearchResponse)
        : null;
      const results = (json?.data?.results ?? []).slice(0, limit);
      const chips = selectedChips?.();
      suggestions.value = chips
        ? results.filter((result) => {
            const name = normalizeName(result.name).toLowerCase();
            return !chips.some(
              (chip) =>
                (chip.id && chip.id === result.id) ||
                chip.name.toLowerCase() === name,
            );
          })
        : results;
      open.value = true;
    } finally {
      searching.value = false;
    }
  }

  function schedule(input: string) {
    clearTimeout(timer);
    const query = normalizeName(input);
    if (!query) {
      suggestions.value = [];
      open.value = false;
      return;
    }
    timer = setTimeout(() => void search(query), 250);
  }

  onBeforeUnmount(() => clearTimeout(timer));
  return { suggestions, open, searching, schedule };
}

export function createNameSuggestionField(endpoint: string) {
  const query = ref('');
  const focused = ref(false);
  const search = createSuggestionSearch(endpoint, 5);

  watch(query, (value) => {
    if (focused.value) search.schedule(value);
  });

  function clear() {
    search.suggestions.value = [];
    search.open.value = false;
  }

  return reactive({
    suggestions: search.suggestions,
    open: search.open,
    searching: search.searching,
    setQuery(name: string) {
      query.value = name;
    },
    restore(name: string) {
      query.value = name;
      clear();
    },
    clear,
    focus() {
      focused.value = true;
      search.open.value = !!search.suggestions.value.length;
    },
    blur() {
      focused.value = false;
      search.open.value = false;
    },
    close() {
      search.open.value = false;
    },
  });
}
