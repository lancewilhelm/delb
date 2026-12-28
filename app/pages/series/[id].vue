<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import AppHeader from '~/components/AppHeader.vue';
import AppViewBar from '~/components/AppViewBar.vue';
import BrowseEntityActions from '~/components/BrowseEntityActions.vue';
import BookCover from '~/components/BookCover.vue';
import { useAuth } from '~/composables/useAuth';
import { useHead } from '~/composables/useHead';
import { useAddedBooksStore } from '~/stores/addedBooks';
import { useUiStore } from '~/stores/ui';
import { readingStatusDetails } from '~/utils/bookReadingStatus';
import { buildSavedBookCoverUrl } from '~/utils/covers';
import { navigateTo } from '~/utils/navigation';
import { fetchErrorText } from '~/utils/responseError';
import {
  fetchSeries,
  gapLabel,
  missingNumbersText,
  seriesEntries,
  type Series,
  type SeriesBook,
} from '~/utils/series';

const route = useRoute();
const uiStore = useUiStore();
const addedBooks = useAddedBooksStore();
const { canEditCatalog } = useAuth();

const seriesId = computed(() => String(route.params.id || '').trim());
const loading = ref(false);
const errorMessage = ref<string | null>(null);
const data = ref<Series | null>(null);

const entries = computed(() => seriesEntries(data.value?.books ?? []));
const summary = computed(() => {
  const count = data.value?.books.length ?? 0;
  const missing = missingNumbersText(entries.value);
  return `${count} ${count === 1 ? 'book' : 'books'}${missing && ` · ${missing}`}`;
});

let latestLoad = 0;
async function load() {
  if (!seriesId.value) return;
  const request = ++latestLoad;
  loading.value = true;
  errorMessage.value = null;
  try {
    const series = await fetchSeries(seriesId.value);
    if (request !== latestLoad) return;
    data.value = series;
    useHead({ title: `${series.series.name} · Series` });
  } catch (err) {
    if (request !== latestLoad) return;
    data.value = null;
    errorMessage.value = fetchErrorText(err, 'Failed to load series');
  } finally {
    if (request === latestLoad) loading.value = false;
  }
}

function onSeriesChanged(targetId?: string) {
  if (targetId === seriesId.value) void load();
  else void navigateTo(`/series/${encodeURIComponent(targetId ?? '')}`);
}

function statusText(book: SeriesBook) {
  const label = readingStatusDetails(book.status)?.label;
  return label && book.progressPercent != null
    ? `${label}, ${Math.round(book.progressPercent)}%`
    : label;
}

function addMissing(number: number) {
  if (!data.value) return;
  const { id, name } = data.value.series;
  uiStore.setAddBookModalVisible(true, {
    seriesId: id,
    seriesName: name,
    number,
  });
}

watch(
  seriesId,
  () => {
    data.value = null;
    void load();
  },
  { immediate: true },
);
watch(() => addedBooks.revision, load);
</script>

<template>
  <div class="flex h-full w-full flex-col overflow-hidden">
    <AppHeader class="w-full" />

    <AppViewBar />

    <div class="h-full w-full overflow-auto p-4">
      <div class="mb-5 flex items-start gap-2 text-(--contrast-main-color)">
        <button
          v-tooltip="'Go back'"
          type="button"
          aria-label="Go back"
          class="shrink-0 opacity-80 hover:opacity-100"
          @click="$router.back()"
        >
          <Icon name="lucide:arrow-left" class="text-3xl" />
        </button>
        <div v-if="data" class="min-w-0">
          <h1 class="font-serif text-2xl text-balance sm:text-3xl">
            {{ data.series.name }}
          </h1>
          <p class="text-sm text-(--ui-muted)">{{ summary }}</p>
        </div>
        <BrowseEntityActions
          v-if="data"
          kind="series"
          :entity="data.series"
          @changed="onSeriesChanged"
        />
      </div>

      <p v-if="loading && !data" role="status" class="text-sm opacity-80">
        Loading…
      </p>

      <p
        v-else-if="errorMessage"
        role="alert"
        class="contrast-status text-sm [--contrast-status-color:var(--color-red-600)]"
      >
        {{ errorMessage }}
      </p>

      <ol
        v-else
        class="m-0 grid list-none grid-cols-2 gap-x-4 gap-y-6 sm:grid-cols-[repeat(auto-fill,minmax(168px,1fr))] p-0"
      >
        <li v-for="entry in entries" :key="entry.key" class="min-w-0">
          <RouterLink
            v-if="entry.kind === 'book'"
            :to="`/books/${entry.book.id}`"
            class="group block"
          >
            <BookCover
              :src="buildSavedBookCoverUrl(entry.book, 'thumb')"
              alt=""
              :title="entry.book.title"
              :fill="false"
              class="aspect-2/3 w-full"
            />
            <div class="mt-2 flex gap-2 text-sm">
              <span
                v-if="entry.book.seriesIndex != null"
                class="shrink-0 text-(--ui-muted) tabular-nums"
              >
                {{ entry.book.seriesIndex }}
              </span>
              <div class="min-w-0">
                <p class="leading-snug group-hover:underline">
                  {{ entry.book.title }}
                </p>
                <p
                  v-if="statusText(entry.book)"
                  class="mt-0.5 flex items-center gap-1 text-xs text-(--ui-muted)"
                >
                  <Icon
                    :name="readingStatusDetails(entry.book.status)!.icon"
                    aria-hidden="true"
                  />
                  {{ statusText(entry.book) }}
                </p>
              </div>
            </div>
          </RouterLink>

          <template v-else>
            <div
              class="flex aspect-2/3 w-full flex-col items-center justify-center gap-3 rounded-sm border border-dashed border-(--ui-muted)/60"
            >
              <span
                class="font-serif text-3xl text-(--ui-muted) tabular-nums"
                aria-hidden="true"
              >
                {{ gapLabel(entry.gap) }}
              </span>
              <button
                v-if="canEditCatalog && entry.gap.first === entry.gap.last"
                type="button"
                class="ui-btn ui-btn--secondary ui-btn--sm"
                :aria-label="`Add book ${entry.gap.first}`"
                @click="addMissing(entry.gap.first)"
              >
                Add book
              </button>
            </div>
            <p class="mt-2 flex gap-2 text-sm text-(--ui-muted)">
              <span class="shrink-0 tabular-nums">{{
                gapLabel(entry.gap)
              }}</span>
              Not in the library
            </p>
          </template>
        </li>
      </ol>
    </div>
  </div>
</template>
