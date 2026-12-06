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
  let controller: AbortController | undefined;

  async function search(query: string, signal: AbortSignal) {
    try {
      const response = await fetch(
        `${endpoint}?q=${encodeURIComponent(query)}&limit=${encodeURIComponent(String(limit))}`,
        { method: 'GET', headers: { Accept: 'application/json' }, signal },
      );
      const json = response.ok
        ? ((await response.json()) as NameSearchResponse)
        : null;
      if (signal.aborted) return;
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
    } catch {
      if (!signal.aborted) suggestions.value = [];
    } finally {
      if (!signal.aborted) searching.value = false;
    }
  }

  function schedule(input: string) {
    clearTimeout(timer);
    controller?.abort();
    suggestions.value = [];
    const query = normalizeName(input);
    open.value = searching.value = Boolean(query);
    if (!query) return;
    controller = new AbortController();
    const { signal } = controller;
    timer = setTimeout(() => void search(query, signal), 250);
  }

  onBeforeUnmount(() => schedule(''));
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
    search.schedule('');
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
