<script setup lang="ts">
import {
  computed,
  nextTick,
  onMounted,
  reactive,
  ref,
  useId,
  watch,
} from 'vue';
import LibraryDateRange from '~/components/Books/LibraryDateRange.vue';
import UiCheckbox from '~/components/ui/UiCheckbox.vue';
import { $fetch } from '~/utils/apiFetch';
import {
  bookFiltersQuery,
  copyFilterText,
  dateRangeText,
  fetchBookFacets,
  filterValuesText,
  isCatalogFilter,
  LIST_FILTERS,
  parseBookFiltersQuery,
  visibleOptions,
  type BookFilters,
  type FacetOption,
  type FilterLabels,
  type ListFilterKey,
} from '~/utils/bookFilters';
import { extractFetchErrorMessage } from '~/utils/responseError';

// The contents of the Filters panel: the title, the reader's saved filters,
// and one expandable section for each filter.
const props = defineProps<{
  /** Counts cover only this Shelf's books. */
  shelfId?: string;
  /** Names of the selected catalog values, by ID. */
  labels: FilterLabels;
  selecting: boolean;
}>();
const emit = defineEmits<{ clear: [] }>();
const filters = defineModel<BookFilters>('filters', { required: true });
const title = defineModel<string>('title', { required: true });

const query = computed(() => bookFiltersQuery(filters.value, title.value));
const scopedQuery = computed(() =>
  props.shelfId
    ? `${query.value}&shelfId=${encodeURIComponent(props.shelfId)}`
    : query.value,
);

// Sections
type SectionKey = ListFilterKey | 'added' | 'finished' | 'copies';
const openSection = ref<SectionKey | null>(null);
const id = useId();
const copiesText = computed(() =>
  [
    filters.value.physical &&
      `Physical: ${copyFilterText(filters.value.physical)}`,
    filters.value.audiobook &&
      `Audiobook: ${copyFilterText(filters.value.audiobook)}`,
  ]
    .filter(Boolean)
    .join(', '),
);
const knownLabels = reactive<FilterLabels>({});
const allLabels = computed(() => ({ ...props.labels, ...knownLabels }));
const sections = computed(() => {
  const f = filters.value;
  return [
    ...LIST_FILTERS.map(({ key, label }) => ({
      key: key as SectionKey,
      label: label as string,
      text: f[key].length ? filterValuesText(key, f[key], allLabels.value) : '',
    })),
    {
      key: 'added' as const,
      label: 'Added',
      text: dateRangeText(f.addedStart, f.addedEnd),
    },
    {
      key: 'finished' as const,
      label: 'Finished',
      text: dateRangeText(f.finishedStart, f.finishedEnd),
    },
    { key: 'copies' as const, label: 'Copies', text: copiesText.value },
  ];
});
const openList = computed(
  () => LIST_FILTERS.find(({ key }) => key === openSection.value)?.key ?? null,
);

// Options of the open section
const options = ref<FacetOption[]>([]);
const optionSearch = ref('');
const searchable = ref(false);
const optionsState = ref<'loading' | 'ready' | 'error'>('loading');
let latestOptions = 0;
async function loadOptions() {
  const key = openList.value;
  const request = ++latestOptions;
  if (!key) return;
  try {
    const data = await fetchBookFacets(
      scopedQuery.value,
      key,
      optionSearch.value,
    );
    if (request !== latestOptions) return;
    options.value = data.options ?? [];
    for (const { value, label } of options.value)
      if (label) knownLabels[value] = label;
    if (!optionSearch.value.trim())
      searchable.value = isCatalogFilter(key) && options.value.length > 10;
    optionsState.value = 'ready';
  } catch {
    if (request === latestOptions) optionsState.value = 'error';
  }
}
const shownOptions = computed(() =>
  openList.value
    ? visibleOptions(
        openList.value,
        options.value,
        optionSearch.value.trim() ? [] : filters.value[openList.value],
        allLabels.value,
      )
    : [],
);

function toggleSection(key: SectionKey) {
  openSection.value = openSection.value === key ? null : key;
  options.value = [];
  optionSearch.value = '';
  searchable.value = false;
  optionsState.value = 'loading';
  void loadOptions();
}
let searchTimer: ReturnType<typeof setTimeout> | undefined;
watch([scopedQuery, optionSearch], () => {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(loadOptions, 150);
});

function toggleValue(value: string) {
  const key = openList.value;
  if (!key) return;
  const selected = filters.value[key];
  filters.value = {
    ...filters.value,
    [key]: selected.includes(value)
      ? selected.filter((v) => v !== value)
      : [...selected, value],
  };
}

// Saved filters
type SavedFilter = { id: string; name: string; query: string };
const saved = ref<SavedFilter[]>([]);
const savedError = ref('');
const naming = ref(false);
const name = ref('');
const saving = ref(false);
const deletingId = ref<string | null>(null);
/** A saved query with its values in the same order as the current one. */
function canonical(savedQuery: string) {
  const parsed = parseBookFiltersQuery(savedQuery);
  return bookFiltersQuery(parsed.filters, parsed.title);
}
const current = computed(() =>
  saved.value.find((filter) => canonical(filter.query) === query.value),
);
const replaces = computed(() =>
  saved.value.some((filter) => filter.name === name.value.trim()),
);

async function loadSaved() {
  try {
    const res = await $fetch<{ data: { filters: SavedFilter[] } }>(
      '/api/saved-filters',
    );
    saved.value = res.data.filters;
  } catch {
    savedError.value = 'Could not load your saved filters.';
  }
}
function applySaved(filter: SavedFilter) {
  const parsed = parseBookFiltersQuery(filter.query);
  filters.value = parsed.filters;
  title.value = parsed.title;
}
async function save() {
  if (saving.value || !name.value.trim()) return;
  saving.value = true;
  savedError.value = '';
  try {
    await $fetch('/api/saved-filters', {
      method: 'POST',
      body: { name: name.value, query: query.value },
    });
    naming.value = false;
    name.value = '';
    await loadSaved();
  } catch (error) {
    savedError.value =
      extractFetchErrorMessage(error) ?? 'Could not save these filters.';
  } finally {
    saving.value = false;
  }
}
/** The first press asks, and the second one deletes. */
async function remove(filter: SavedFilter) {
  if (deletingId.value !== filter.id) {
    deletingId.value = filter.id;
    return;
  }
  deletingId.value = null;
  savedError.value = '';
  try {
    await $fetch(`/api/saved-filters/${encodeURIComponent(filter.id)}`, {
      method: 'DELETE',
    });
    saved.value = saved.value.filter((f) => f.id !== filter.id);
  } catch {
    savedError.value = 'Could not delete this saved filter.';
  }
}
const nameInput = ref<HTMLInputElement | null>(null);
async function startNaming() {
  naming.value = true;
  await nextTick();
  nameInput.value?.focus();
}

onMounted(loadSaved);
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col text-sm">
    <div class="min-h-0 flex-1 overflow-y-auto">
      <div class="p-3">
        <input
          id="books-title-filter"
          v-model="title"
          type="search"
          aria-label="Title"
          placeholder="Filter by title"
          class="ui-input w-full"
        />
        <p
          v-if="selecting && title.trim()"
          class="mt-2 text-xs text-(--ui-muted)"
        >
          Select books individually while filtering by title.
        </p>
      </div>

      <div
        v-if="saved.length || savedError"
        class="border-t border-(--ui-border) p-3"
      >
        <h3 class="mb-1 text-xs text-(--ui-muted)">Saved</h3>
        <ul class="m-0 list-none p-0">
          <li
            v-for="filter in saved"
            :key="filter.id"
            class="m-0 flex items-center"
          >
            <button
              type="button"
              class="ui-menu-item min-w-0 flex-1"
              :class="{ 'is-active font-semibold': filter === current }"
              :aria-pressed="filter === current"
              @click="applySaved(filter)"
            >
              <Icon name="lucide:bookmark" aria-hidden="true" />
              <span class="truncate">{{ filter.name }}</span>
            </button>
            <button
              type="button"
              class="ui-btn ui-btn--quiet ui-btn--sm shrink-0"
              :aria-label="
                deletingId === filter.id
                  ? `Confirm deleting ${filter.name}`
                  : `Delete ${filter.name}`
              "
              @click="remove(filter)"
              @blur="deletingId = null"
            >
              <span
                v-if="deletingId === filter.id"
                class="text-(--ui-error-ink)"
                >Delete?</span
              >
              <Icon v-else name="lucide:trash-2" />
            </button>
          </li>
        </ul>
        <p v-if="savedError" role="alert" class="mt-1 text-(--ui-error-ink)">
          {{ savedError }}
        </p>
      </div>

      <div class="border-t border-(--ui-border) px-3 py-1.5">
        <section v-for="section in sections" :key="section.key">
          <button
            type="button"
            class="-mx-2 flex w-[calc(100%+1rem)] items-center gap-2 rounded-md px-2 py-2 text-left"
            :aria-expanded="openSection === section.key"
            :aria-controls="`${id}-${section.key}`"
            @click="toggleSection(section.key)"
          >
            <span class="font-semibold">{{ section.label }}</span>
            <span class="ml-auto min-w-0 truncate text-(--ui-muted)">
              {{ section.text || 'Any' }}
            </span>
            <Icon
              :name="
                openSection === section.key
                  ? 'lucide:chevron-up'
                  : 'lucide:chevron-down'
              "
              class="shrink-0"
              aria-hidden="true"
            />
          </button>

          <div
            v-if="openSection === section.key"
            :id="`${id}-${section.key}`"
            class="pb-3"
          >
            <template v-if="openList">
              <input
                v-if="searchable"
                v-model="optionSearch"
                type="search"
                :aria-label="`Search ${section.label.toLowerCase()} options`"
                placeholder="Search"
                class="ui-input mb-2 w-full"
              />
              <p v-if="optionsState === 'error'" role="alert">
                Could not load these options.
              </p>
              <p
                v-else-if="optionsState === 'loading'"
                role="status"
                class="text-(--ui-muted)"
              >
                Loading…
              </p>
              <p v-else-if="!shownOptions.length" class="text-(--ui-muted)">
                Nothing matches.
              </p>
              <div v-else class="flex flex-col gap-2 pt-0.5 pl-1">
                <div
                  v-for="option in shownOptions"
                  :key="option.value"
                  class="flex items-center gap-2"
                >
                  <UiCheckbox
                    :model-value="filters[openList].includes(option.value)"
                    :label="option.label"
                    class="flex-1"
                    @update:model-value="toggleValue(option.value)"
                  />
                  <span class="text-(--ui-muted) tabular-nums">{{
                    option.count
                  }}</span>
                </div>
              </div>
            </template>
            <LibraryDateRange
              v-else-if="section.key === 'added'"
              v-model:start="filters.addedStart"
              v-model:end="filters.addedEnd"
              label="Added"
            />
            <template v-else-if="section.key === 'finished'">
              <p class="mb-2 text-xs text-(--ui-muted)">
                Your finished books with a finish date in this range
              </p>
              <LibraryDateRange
                v-model:start="filters.finishedStart"
                v-model:end="filters.finishedEnd"
                label="Finished"
              />
            </template>
            <div v-else class="flex flex-col gap-2">
              <label
                v-for="item in [
                  { label: 'Physical', key: 'physical' },
                  { label: 'Audiobook', key: 'audiobook' },
                ] as const"
                :key="item.key"
                class="flex items-center justify-between gap-2"
              >
                {{ item.label }}
                <select v-model="filters[item.key]" class="ui-select w-auto!">
                  <option value="">Any</option>
                  <option value="marked">Marked</option>
                  <option value="unmarked">Not marked</option>
                </select>
              </label>
            </div>
          </div>
        </section>
      </div>
    </div>

    <form
      v-if="naming"
      class="shrink-0 border-t border-(--ui-border) p-3"
      @submit.prevent="save"
    >
      <input
        ref="nameInput"
        v-model="name"
        type="text"
        maxlength="80"
        aria-label="Name of the saved filters"
        placeholder="Name"
        class="ui-input w-full"
      />
      <p v-if="replaces" class="mt-1.5 text-xs text-(--ui-muted)">
        This replaces your saved filters with the same name.
      </p>
      <div class="mt-2 flex justify-end gap-2">
        <button
          type="button"
          class="ui-btn ui-btn--quiet ui-btn--sm"
          @click="naming = false"
        >
          Cancel
        </button>
        <button
          type="submit"
          class="ui-btn ui-btn--primary ui-btn--sm"
          :disabled="saving || !name.trim() || !query"
        >
          {{ saving ? 'Saving…' : 'Save' }}
        </button>
      </div>
    </form>
    <div
      v-else
      class="flex shrink-0 items-center justify-between border-t border-(--ui-border) p-3"
    >
      <button
        type="button"
        class="ui-btn ui-btn--quiet ui-btn--sm"
        :disabled="!query"
        @click="emit('clear')"
      >
        Clear all
      </button>
      <button
        type="button"
        class="ui-btn ui-btn--primary ui-btn--sm"
        :disabled="!query || Boolean(current)"
        @click="startNaming"
      >
        Save filters
      </button>
    </div>
  </div>
</template>
