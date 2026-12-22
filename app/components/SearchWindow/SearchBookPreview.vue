<script setup lang="ts">
import { computed, onScopeDispose, ref, watch } from 'vue';
import SearchCover from '~/components/SearchWindow/SearchCover.vue';
import { $fetch } from '~/utils/apiFetch';
import type { CachedBookDetail } from '~/utils/bookPreviewCache';
import { readingStatusDetails } from '~/utils/bookReadingStatus';
import { sanitizeDescriptionHtml } from '~/utils/descriptionHtml';
import type { SearchBook } from '~/utils/searchEntries';

const props = defineProps<{ book: SearchBook }>();
defineEmits<{ open: []; back: [] }>();

const details = ref<CachedBookDetail | null>(null);
const shelves = ref<string[]>([]);
const progress = ref<number | null>(null);
const failed = ref(false);
let controller: AbortController | undefined;
let timer: ReturnType<typeof setTimeout> | undefined;

async function load(id: string) {
  const current = new AbortController();
  controller = current;
  const options = { signal: current.signal };
  const route = `/api/books/${encodeURIComponent(id)}`;
  try {
    const [book, onShelves] = await Promise.all([
      $fetch<{ data: { book: CachedBookDetail } }>(route, options),
      $fetch<{ data: { shelves: { name: string; containsBook: boolean }[] } }>(
        `${route}/shelves`,
        options,
      ),
    ]);
    if (controller !== current) return;
    details.value = book.data.book;
    shelves.value = onShelves.data.shelves
      .filter(({ containsBook }) => containsBook)
      .map(({ name }) => name);
    if (details.value.userStatus !== 'reading') return;
    const reading = await $fetch<{
      data: { latest: { progressPercent: number } | null };
    }>(`${route}/progress`, options);
    if (controller === current)
      progress.value = reading.data.latest?.progressPercent ?? null;
  } catch {
    if (controller === current && !details.value) failed.value = true;
  }
}

function cancel() {
  clearTimeout(timer);
  controller?.abort();
  controller = undefined;
}

watch(
  () => props.book.id,
  (id, previous) => {
    cancel();
    details.value = null;
    shelves.value = [];
    progress.value = null;
    failed.value = false;
    // Moving through the list with the arrow keys passes over most books.
    timer = setTimeout(() => void load(id), previous ? 120 : 0);
  },
  { immediate: true },
);
onScopeDispose(cancel);

const description = computed(() =>
  sanitizeDescriptionHtml(details.value?.description ?? ''),
);
const facts = computed(() => {
  const book = details.value;
  if (!book) return [];
  const status = readingStatusDetails(book.userStatus)?.label;
  const series = book.series;
  return [
    {
      label: 'Status',
      value:
        status && progress.value !== null
          ? `${status}, ${Math.round(progress.value)}%`
          : status,
    },
    {
      label: 'Series',
      value:
        series &&
        (series.index != null
          ? `${series.name} #${series.index}`
          : series.name),
    },
    { label: 'Shelves', value: shelves.value.join(', ') },
    { label: 'Published', value: book.published },
    { label: 'Pages', value: book.pages },
  ].filter(({ value }) => value);
});
</script>

<template>
  <section class="search-preview" aria-label="Book preview">
    <div class="search-preview-body">
      <button type="button" class="search-preview-back" @click="$emit('back')">
        <Icon name="lucide:arrow-left" />
        Back to results
      </button>
      <div class="search-preview-head">
        <SearchCover :book="book" class="search-preview-cover" />
        <div class="min-w-0">
          <h2>{{ book.title }}</h2>
          <p v-if="book.authors">{{ book.authors }}</p>
        </div>
      </div>
      <p v-if="failed" role="alert">Could not load the details.</p>
      <!-- eslint-disable vue/no-v-html -- sanitized above -->
      <div
        v-if="description"
        class="search-preview-description"
        v-html="description"
      />
      <!-- eslint-enable vue/no-v-html -->
      <dl v-if="facts.length">
        <template v-for="fact in facts" :key="fact.label">
          <dt>{{ fact.label }}</dt>
          <dd>{{ fact.value }}</dd>
        </template>
      </dl>
    </div>
    <button type="button" class="search-preview-open" @click="$emit('open')">
      Open book
    </button>
  </section>
</template>

<style scoped>
.search-preview {
  display: flex;
  flex: 0 0 min(19rem, 46%);
  flex-direction: column;
  min-width: 0;
  border-left: 1px solid var(--contrast-border-color);
  background: var(--sub-alt-color);
}
.search-preview-body {
  flex: 1;
  min-height: 0;
  padding: 1rem;
  overflow-y: auto;
  overflow-wrap: anywhere;
}
.search-preview-head {
  display: flex;
  gap: 0.875rem;
  align-items: flex-end;
  margin-bottom: 0.875rem;
}
.search-preview-cover {
  flex: none;
  width: 5.75rem;
  aspect-ratio: 2 / 3;
  font-size: 2rem;
}
h2 {
  font-size: 1.0625rem;
  font-weight: 700;
  line-height: 1.25;
}
.search-preview-head p {
  margin-top: 0.1875rem;
  font-size: 0.875rem;
  opacity: 0.75;
}
.search-preview-description {
  display: -webkit-box;
  margin-bottom: 0.875rem;
  overflow: hidden;
  font-size: 0.875rem;
  line-height: 1.5;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 8;
  line-clamp: 8;
}
dl {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 0.25rem 0.875rem;
  font-size: 0.8125rem;
}
dt {
  opacity: 0.75;
}
.search-preview-open {
  flex: none;
  margin: 0 1rem 1rem;
  padding: 0.5rem;
  font-size: 0.875rem;
  font-weight: 700;
  color: var(--contrast-inverse-color);
  background: var(--main-color);
}
.search-preview-open:hover,
.search-preview-open:active {
  background: var(--main-color);
  opacity: 0.88;
}
.search-preview-back {
  display: none;
  gap: 0.375rem;
  margin: -0.25rem 0 0.75rem -0.375rem;
  padding: 0.5rem 0.375rem;
  font-size: 0.875rem;
}
@media (max-width: 639px) {
  .search-preview {
    flex: 1;
    border-left: 0;
  }
  .search-preview-back {
    display: inline-flex;
  }
}
</style>
