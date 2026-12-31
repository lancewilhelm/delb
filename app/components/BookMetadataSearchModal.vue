<script setup lang="ts">
import { useMetadataProviders } from '~/composables/useMetadataProviders';
import {
  createMetadataImportFields,
  googleThumbnail,
  type GoogleBookItem,
  type MetadataImportFields,
  type MetadataImportSelection,
} from '~/utils/bookMetadata';
import { searchMetadata, type MetadataResult } from '~/utils/metadataSearch';
import { ref, watch } from 'vue';
import BookCover from '~/components/BookCover.vue';
import MetadataFieldChoice from '~/components/MetadataFieldChoice.vue';
import ModalWindow from '~/components/ModalWindow.vue';
const props = defineProps<{
  open: boolean;
  initialQuery?: string;
}>();

const emit = defineEmits<{
  close: [];
  select: [selection: MetadataImportSelection];
}>();

const providers = useMetadataProviders();

const searchQuery = ref(props.initialQuery || '');
const searching = ref(false);
const errorMessage = ref('');
const searchNonce = ref(0);

const // unified results for display (could be from multiple providers)
  searchResults = ref<MetadataResult[]>([]);

const selectedFields = ref<Record<string, MetadataImportFields>>({});

function resetSearchState() {
  // Invalidate any in-flight searches so their results can't repopulate state after close.
  searchNonce.value += 1;
  searching.value = false;
  errorMessage.value = '';
  searchResults.value = [];
  selectedFields.value = {};
}

watch(
  () => props.open,
  async (isOpen) => {
    if (!isOpen) {
      // Clear stored search state so the next open can auto-fetch for the new query.
      resetSearchState();
      return;
    }

    await providers.load();

    // Keep the input in sync when opening via a parent-provided query.
    if (typeof props.initialQuery === 'string') {
      searchQuery.value = props.initialQuery;
    }

    // Auto-search when modal opens with an initial query.
    if (props.initialQuery?.trim()) {
      performSearch();
    }
  },
);

// Update search query when initialQuery prop changes
watch(
  () => props.initialQuery,
  (newQuery) => {
    if (newQuery) {
      searchQuery.value = newQuery;
    }
  },
);

async function performSearch() {
  const nonce = (searchNonce.value += 1);
  const isActive = () => props.open && nonce === searchNonce.value;

  if (!searchQuery.value.trim()) {
    if (isActive()) errorMessage.value = 'Please enter a search term';
    return;
  }

  if (isActive()) {
    searching.value = true;
    errorMessage.value = '';
    searchResults.value = [];
  }

  try {
    const { results: merged, errors: failedMessages } = await searchMetadata(
      searchQuery.value,
      providers.active.value,
    );

    if (!isActive()) return;

    if (failedMessages.length) {
      errorMessage.value = failedMessages.join(' ');
    }
    if (merged.length > 0) {
      searchResults.value = merged;

      // Initialize fields for each result (now supports both Google and Hardcover)
      merged.forEach((r) => {
        if (r.googleItem) {
          selectedFields.value[resultKey(r)] = availableFields(r.googleItem);
        }
      });
    } else {
      if (!failedMessages.length) errorMessage.value = 'No results found';
    }
  } catch (error) {
    console.error('Search error:', error);
    if (isActive()) errorMessage.value = 'Failed to search. Please try again.';
  } finally {
    if (isActive()) searching.value = false;
  }
}

function resultKey(item: MetadataResult): string {
  // stable key for field selection + rendering
  return `${item.source}:${item.id}`;
}

function availableFields(item: GoogleBookItem): MetadataImportFields {
  return {
    title: !!item.volumeInfo.title,
    authors: !!item.volumeInfo.authors?.length,
    description: !!item.volumeInfo.description,
    publisher: !!item.volumeInfo.publisher,
    published: !!item.volumeInfo.publishedDate,
    language: !!item.volumeInfo.language,
    genres: !!item.volumeInfo.categories?.length,
    cover: !!googleThumbnail(item),

    identifiers: !!item.volumeInfo.industryIdentifiers?.length,
    series: !!item.volumeInfo.series,
    seriesIndex: typeof item.volumeInfo.seriesIndex === 'number',
    pages: typeof item.volumeInfo.pageCount === 'number',
  };
}

function getFields(itemKey: string): MetadataImportFields {
  if (!selectedFields.value[itemKey]) {
    selectedFields.value[itemKey] = createMetadataImportFields(false);
  }
  return selectedFields.value[itemKey];
}

function hasAnyFieldSelected(itemKey: string): boolean {
  return Object.values(getFields(itemKey)).some(Boolean);
}

function importMetadata(result: MetadataResult) {
  if (!result.googleItem) {
    errorMessage.value = 'No importable data available for this result.';
    return;
  }

  emit('select', {
    source: result.source,
    item: result.googleItem,
    fields: getFields(resultKey(result)),
  });
}

function selectAllFields(itemKey: string, item: GoogleBookItem) {
  Object.assign(getFields(itemKey), availableFields(item));
}

function clearAllFields(itemKey: string) {
  Object.assign(getFields(itemKey), createMetadataImportFields(false));
}
</script>

<template>
  <ModalWindow :open="open" :width-full="true" @close="emit('close')">
    <div class="flex flex-col gap-4 w-full!">
      <!-- Header -->
      <div
        class="flex items-center justify-between border-b border-(--contrast-border-color) pb-2"
      >
        <div class="text-xl font-semibold">Search Book Metadata</div>
        <Icon
          name="lucide:x"
          class="text-xl cursor-pointer"
          @click="emit('close')"
        />
      </div>

      <!-- Search Input -->
      <div class="flex gap-2">
        <input
          v-model="searchQuery"
          type="text"
          placeholder="Search by title, author, ISBN..."
          class="ui-input flex-1"
          @keydown.enter="performSearch"
        />
        <button
          type="button"
          class="ui-btn ui-btn--primary"
          :disabled="searching"
          @click="performSearch"
        >
          <span v-if="searching">Searching...</span>
          <span v-else>Search</span>
        </button>
      </div>

      <!-- Provider Toggles -->
      <div class="flex flex-wrap gap-2 -mt-2 items-center">
        <span class="text-sm opacity-70 ml-1">Selected Providers:</span>
        <div
          type="button"
          class="px-3 py-1.5 rounded-md border border-(--contrast-border-color) text-xs transition cursor-pointer"
          :class="
            providers.state.googleBooks
              ? 'bg-(--main-color)/50'
              : 'hover:bg-(--main-color)/40'
          "
          @click="providers.toggle('googleBooks')"
        >
          <span class="font-semibold">Google Books</span>
        </div>

        <div
          type="button"
          class="px-3 py-1.5 rounded-md border border-(--contrast-border-color) text-xs transition cursor-pointer disabled:opacity-40 disabled:cursor-not-allowed"
          :class="
            providers.state.hardcover
              ? 'bg-(--main-color)/50'
              : 'hover:bg-(--main-color)/40'
          "
          :disabled="!providers.hardcoverAvailable.value"
          @click="providers.toggle('hardcover')"
        >
          <span class="font-semibold">Hardcover</span>
          <span v-if="!providers.hardcoverAvailable.value" class="opacity-70">
            (not configured)
          </span>
        </div>
      </div>

      <!-- Error Message -->
      <div v-if="errorMessage" class="text-sm text-(--contrast-error-color)">
        {{ errorMessage }}
      </div>

      <!-- Results -->
      <div class="flex-1 overflow-y-auto min-h-50 max-h-125">
        <div v-if="searching" class="flex items-center justify-center py-12">
          <div class="text-sm opacity-70">
            Searching {{ providers.active.value.join(' + ') }}...
          </div>
        </div>

        <div
          v-else-if="searchResults.length === 0 && !errorMessage"
          class="flex items-center justify-center py-12"
        >
          <div class="text-sm opacity-70">
            Enter a search term to find books
          </div>
        </div>

        <div v-else class="flex flex-col gap-4">
          <div
            v-for="result in searchResults"
            :key="resultKey(result)"
            class="border border-(--contrast-border-color) rounded-lg p-3"
          >
            <div class="flex gap-3">
              <!-- Thumbnail with Cover Checkbox -->
              <div class="shrink-0 flex flex-col gap-2 items-center">
                <div
                  class="w-40 bg-(--sub-color)/20 rounded flex items-center justify-center overflow-hidden"
                >
                  <BookCover
                    :src="result.imageUrl || null"
                    :show-resolution="true"
                    :title="result.title"
                  />
                </div>

                <!-- Cover Checkbox -->
                <MetadataFieldChoice
                  v-if="result.googleItem && googleThumbnail(result.googleItem)"
                  v-model="getFields(resultKey(result)).cover"
                  class="items-center text-xs"
                >
                  <span class="opacity-70">Import cover</span>
                </MetadataFieldChoice>

                <div class="text-[10px] opacity-60">
                  Source: {{ result.source }}
                </div>
              </div>

              <!-- Details with Inline Checkboxes -->
              <div class="flex-1 min-w-0 space-y-2">
                <!-- Title -->
                <MetadataFieldChoice
                  v-if="result.googleItem?.volumeInfo.title"
                  v-model="getFields(resultKey(result)).title"
                  class="items-center"
                  offset-indicator
                >
                  <div class="flex-1 min-w-0">
                    <div class="text-lg font-semibold truncate">
                      <span class="text-xs opacity-70">Title:</span>
                      {{ result.googleItem.volumeInfo.title }}
                    </div>
                  </div>
                </MetadataFieldChoice>

                <div
                  v-else-if="result.title"
                  class="text-lg font-semibold truncate"
                >
                  {{ result.title }}
                </div>

                <!-- Authors -->
                <MetadataFieldChoice
                  v-if="result.googleItem?.volumeInfo.authors?.length"
                  v-model="getFields(resultKey(result)).authors"
                  class="items-center"
                  offset-indicator
                >
                  <div class="flex-1 min-w-0">
                    <div class="text-sm truncate">
                      <span class="text-xs opacity-60">Authors:</span>
                      {{ result.googleItem.volumeInfo.authors.join(', ') }}
                    </div>
                  </div>
                </MetadataFieldChoice>

                <!-- Publisher -->
                <MetadataFieldChoice
                  v-if="result.googleItem?.volumeInfo.publisher"
                  v-model="getFields(resultKey(result)).publisher"
                  class="items-center text-xs"
                >
                  <div>
                    <span class="opacity-60">Publisher:</span>
                    {{ result.googleItem.volumeInfo.publisher }}
                  </div>
                </MetadataFieldChoice>

                <!-- Published Date -->
                <MetadataFieldChoice
                  v-if="result.googleItem?.volumeInfo.publishedDate"
                  v-model="getFields(resultKey(result)).published"
                  class="items-center text-xs"
                >
                  <div>
                    <span class="opacity-60">Published:</span>
                    {{ result.googleItem.volumeInfo.publishedDate }}
                  </div>
                </MetadataFieldChoice>

                <div
                  v-else-if="result.authors?.length"
                  class="text-sm opacity-70 truncate"
                >
                  {{ result.authors.join(', ') }}
                </div>

                <!-- Language -->
                <MetadataFieldChoice
                  v-if="result.googleItem?.volumeInfo.language"
                  v-model="getFields(resultKey(result)).language"
                  class="items-center text-xs"
                >
                  <div>
                    <span class="opacity-60">Language:</span>
                    {{ result.googleItem.volumeInfo.language }}
                  </div>
                </MetadataFieldChoice>

                <!-- Series & Series Index -->
                <div class="flex gap-2">
                  <!-- Series -->
                  <MetadataFieldChoice
                    v-if="result.googleItem?.volumeInfo.series"
                    v-model="getFields(resultKey(result)).series"
                    class="items-center text-xs"
                  >
                    <div>
                      <span class="opacity-60">Series:</span>
                      {{ result.googleItem.volumeInfo.series }}
                    </div>
                  </MetadataFieldChoice>

                  <!-- Series Index-->
                  <MetadataFieldChoice
                    v-if="
                      typeof result.googleItem?.volumeInfo.seriesIndex ===
                      'number'
                    "
                    v-model="getFields(resultKey(result)).seriesIndex"
                    class="items-center text-xs"
                  >
                    <div>
                      <span class="opacity-60">Index:</span> #{{
                        result.googleItem.volumeInfo.seriesIndex
                      }}
                    </div>
                  </MetadataFieldChoice>
                </div>

                <!-- Identifiers (industryIdentifiers[]) -->
                <MetadataFieldChoice
                  v-if="
                    result.googleItem?.volumeInfo.industryIdentifiers?.length
                  "
                  v-model="getFields(resultKey(result)).identifiers"
                  class="items-center text-xs"
                  offset-indicator
                >
                  <span class="flex flex-wrap items-center gap-2">
                    <span class="opacity-60"> Identfiers: </span>
                    <span class="flex flex-wrap gap-2">
                      <span
                        v-for="id in result.googleItem.volumeInfo
                          .industryIdentifiers"
                        :key="id.identifier"
                        class="border px-2 py-1 rounded-md"
                      >
                        <span class="border-r pr-1">{{ id.type }}</span>
                        <span class="pl-1">{{ id.identifier }}</span>
                      </span>
                    </span>
                  </span>
                </MetadataFieldChoice>
                <span v-else class="opacity-60 text-xs">
                  Identifiers: N/A
                </span>

                <!-- Pages (pageCount) -->
                <MetadataFieldChoice
                  v-if="
                    typeof result.googleItem?.volumeInfo.pageCount === 'number'
                  "
                  v-model="getFields(resultKey(result)).pages"
                  class="items-center text-xs"
                  offset-indicator
                >
                  <div>
                    <span class="opacity-60"> Pages:</span>
                    {{ result.googleItem.volumeInfo.pageCount }}
                  </div>
                </MetadataFieldChoice>
                <span v-else class="opacity-60 text-xs"> Pages: N/A </span>

                <!-- Genres -->
                <MetadataFieldChoice
                  v-if="result.googleItem?.volumeInfo.categories?.length"
                  v-model="getFields(resultKey(result)).genres"
                  class="items-center text-xs"
                  offset-indicator
                >
                  <div class="flex-1 min-w-0">
                    <div class="text-xs flex items-center gap-2">
                      <span class="opacity-60"> Genres: </span>
                      <span class="flex flex-wrap gap-2">
                        <span
                          v-for="(genre, index) in result.googleItem.volumeInfo
                            .categories"
                          :key="index"
                          class="border rounded p-1"
                          >{{ genre }}</span
                        >
                      </span>
                    </div>
                  </div>
                </MetadataFieldChoice>

                <!-- Description -->
                <MetadataFieldChoice
                  v-if="result.googleItem?.volumeInfo.description"
                  v-model="getFields(resultKey(result)).description"
                  class="items-start text-xs"
                  offset-indicator
                >
                  <div class="flex-1 min-w-0">
                    <div class="flex gap-2">
                      <span class="opacity-60">Description:</span>
                      {{ result.googleItem.volumeInfo.description }}
                    </div>
                  </div>
                </MetadataFieldChoice>

                <div v-else-if="result.description" class="text-xs opacity-70">
                  {{ result.description }}
                </div>

                <!-- Action Buttons -->
                <div class="flex gap-2 mt-3 ml-6">
                  <template v-if="result.googleItem">
                    <button
                      type="button"
                      class="flex-1 px-3 py-2 rounded-md border border-(--contrast-border-color) hover:bg-(--sub-color)/10 text-xs transition"
                      @click="
                        selectAllFields(resultKey(result), result.googleItem)
                      "
                    >
                      Select All
                    </button>
                    <button
                      type="button"
                      class="flex-1 px-3 py-2 rounded-md border border-(--contrast-border-color) hover:bg-(--sub-color)/10 text-xs transition"
                      @click="clearAllFields(resultKey(result))"
                    >
                      Clear
                    </button>
                    <button
                      type="button"
                      class="flex-4 px-4 py-2 rounded-md bg-(--main-color) text-(--contrast-inverse-color) hover:opacity-90 text-sm disabled:opacity-40 disabled:cursor-not-allowed transition"
                      :disabled="!hasAnyFieldSelected(resultKey(result))"
                      @click="importMetadata(result)"
                    >
                      Import Selected Fields
                    </button>
                  </template>

                  <template v-else>
                    <button
                      type="button"
                      class="flex-1 px-3 py-2 rounded-md border border-(--contrast-border-color) text-xs opacity-60 cursor-not-allowed"
                      disabled
                    >
                      Import not available
                    </button>
                  </template>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Footer -->
      <div
        class="text-xs opacity-60 text-center pt-2 border-t border-(--contrast-border-color)"
      >
        Select one or more providers above to search.
      </div>
    </div>
  </ModalWindow>
</template>
