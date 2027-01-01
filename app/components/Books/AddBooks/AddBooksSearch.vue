<script setup lang="ts">
import { ref } from 'vue';
import { RouterLink } from 'vue-router';
import AddBookRow from './AddBookRow.vue';
import BookCover from '~/components/BookCover.vue';
import UiCheckbox from '~/components/ui/UiCheckbox.vue';
import { useMetadataProviders } from '~/composables/useMetadataProviders';
import { useWishlistStore } from '~/stores/wishlist';
import type { Wish } from '~/types/wishlist';
import { extractFetchErrorMessage } from '~/utils/responseError';
import { useAddBooksStore } from '~/stores/addBooks';
import type { AddBookRow as Row, LibraryMatch } from '~/utils/addBookRows';
import { $fetch } from '~/utils/apiFetch';
import { googleThumbnail } from '~/utils/bookMetadata';
import { searchMetadata, type MetadataResult } from '~/utils/metadataSearch';

type Result = {
  key: string;
  details: string;
  /** The library book that this record describes, if there is one. */
  owned: LibraryMatch | null;
  row: Row;
  /** Whether the row reports an import instead of offering one. */
  started: boolean;
  /** The reader's wish for this book, once they made one here. */
  wish: Wish | null;
  wishing: boolean;
};

const emit = defineEmits<{ close: [] }>();

const store = useAddBooksStore();
const wishlist = useWishlistStore();
const providers = useMetadataProviders();
const input = ref<HTMLInputElement | null>(null);
const query = ref('');
const physical = ref(false);
const searching = ref(false);
const searched = ref(false);
const error = ref('');
const results = ref<Result[]>([]);
const reviewingId = ref<string | null>(null);
let latest = 0;

function toResult(result: MetadataResult): Result[] {
  const item = result.googleItem;
  if (!item) return [];
  const info = item.volumeInfo;
  return [
    {
      key: `${result.source}:${result.id}`,
      details: [
        info.authors?.join(', ') || 'Unknown author',
        info.publishedDate?.slice(0, 4),
        info.publisher,
      ]
        .filter(Boolean)
        .join(' · '),
      owned: null,
      started: false,
      wish: null,
      wishing: false,
      row: {
        id: `${result.source}:${result.id}`,
        title: info.title || 'Untitled',
        status: 'waiting',
        physical: false,
        record: { provider: result.source, item },
      },
    },
  ];
}

async function search() {
  const text = query.value.trim();
  if (!text) return;
  const current = (latest += 1);
  searching.value = true;
  error.value = '';
  results.value = [];
  reviewingId.value = null;
  try {
    await providers.load();
    const found = await searchMetadata(text, providers.active.value);
    if (current !== latest) return;
    error.value = found.errors.join(' ');
    results.value = found.results.flatMap(toResult);
    searched.value = true;
    void findOwned(current);
  } catch {
    if (current === latest) error.value = 'Failed to search. Try again.';
  } finally {
    if (current === latest) searching.value = false;
  }
}

/** The most items that one request for matches can hold. */
const MATCH_BATCH = 100;

// The results are useful without this, so a failure is not reported.
async function findOwned(current: number) {
  try {
    for (let start = 0; start < results.value.length; start += MATCH_BATCH) {
      const { data } = await $fetch<{
        data: { matches: Array<LibraryMatch | null> };
      }>('/api/books/metadata/matches', {
        method: 'POST',
        body: {
          items: results.value
            .slice(start, start + MATCH_BATCH)
            .map(({ row }) => row.record?.item.volumeInfo),
        },
      });
      if (current !== latest) return;
      data.matches.forEach((book, i) => {
        const result = results.value[start + i];
        if (result) result.owned = book;
      });
    }
  } catch {
    return;
  }
}

async function add(result: Result) {
  result.row.physical = physical.value;
  result.started = true;
  if (result.owned) await store.markExisting(result.row, result.owned);
  else await store.importRecord(result.row);
}

/** Puts a result on the reader's wishlist, or takes it off again. */
async function toggleWish(result: Result) {
  if (result.wishing) return;
  result.wishing = true;
  error.value = '';
  try {
    if (result.wish) {
      await wishlist.remove(result.wish.id);
      result.wish = null;
    } else {
      const { wish } = await wishlist.add({
        form: result.owned ? 'print' : 'any',
        ...result.row.record,
        bookId: result.owned?.id,
      });
      result.wish = wish;
      store.resolveScan();
    }
  } catch (failure) {
    error.value =
      extractFetchErrorMessage(failure) ?? 'Could not change your wishlist.';
  } finally {
    result.wishing = false;
  }
}

// These rows belong to this tab, so an undone one goes back to its result.
async function undo(result: Result) {
  const record = result.row.record;
  if (!(await store.undo(result.row))) return;
  result.row = { ...result.row, status: 'waiting', book: undefined, record };
  result.started = false;
}

function reset() {
  latest += 1;
  query.value = '';
  physical.value = false;
  searching.value = false;
  searched.value = false;
  error.value = '';
  results.value = [];
}

function focus() {
  input.value?.focus();
}

/** Starts a search for a physical book that a scan could not find. */
function startPhysical() {
  reset();
  physical.value = true;
}
defineExpose({ focus, reset, startPhysical, results });
</script>

<template>
  <div class="flex flex-col gap-1 min-h-0">
    <form class="shrink-0 flex gap-2" @submit.prevent="search">
      <div class="relative flex-1 min-w-0">
        <Icon
          name="lucide:search"
          class="absolute left-3.5 top-1/2 -translate-y-1/2 text-xl text-(--ui-muted) pointer-events-none"
        />
        <input
          ref="input"
          v-model="query"
          type="text"
          enterkeyhint="search"
          autocomplete="off"
          aria-label="Search for a book"
          placeholder="Title, author, or ISBN"
          class="ui-input min-h-13! pl-11! text-base!"
        />
      </div>
      <button
        type="submit"
        class="ui-btn ui-btn--secondary min-h-13!"
        :disabled="searching || !query.trim()"
      >
        Search
      </button>
    </form>

    <div class="shrink-0 flex flex-wrap items-center gap-x-4">
      <UiCheckbox
        v-model="physical"
        label="I have a physical copy"
        class="min-h-11"
      />
      <div
        v-if="providers.hardcoverAvailable.value"
        class="flex items-center gap-1 ml-auto"
        role="group"
        aria-label="Search in"
      >
        <button
          v-for="[key, name] in [
            ['googleBooks', 'Google Books'],
            ['hardcover', 'Hardcover'],
          ] as const"
          :key="key"
          type="button"
          class="ui-btn ui-btn--sm max-sm:min-h-11"
          :class="
            providers.state[key]
              ? 'ui-btn--secondary'
              : 'ui-btn--quiet opacity-70'
          "
          :aria-pressed="providers.state[key]"
          @click="providers.toggle(key)"
        >
          <Icon v-if="providers.state[key]" name="lucide:check" />
          {{ name }}
        </button>
      </div>
    </div>

    <p v-if="error" role="alert" class="shrink-0 text-sm text-(--ui-error-ink)">
      {{ error }}
    </p>
    <ul
      v-if="results.length"
      aria-label="Search results"
      class="m-0 list-none p-0 flex-1 min-h-0 overflow-y-auto overscroll-contain"
    >
      <template v-for="result in results" :key="result.key">
        <AddBookRow
          v-if="result.started"
          :row="result.row"
          :reviewing="reviewingId === result.key"
          @review="reviewingId = result.key"
          @reviewed="reviewingId = null"
          @undo="undo(result)"
          @remove="result.started = false"
        />
        <li
          v-else
          class="flex items-center gap-3 sm:gap-4 min-h-18 py-2 border-b border-(--ui-rule) last:border-b-0"
        >
          <BookCover
            :src="
              (result.row.record && googleThumbnail(result.row.record.item)) ||
              null
            "
            :fill="false"
            :show-placeholder="false"
            alt=""
            class="w-9.5 h-14 shrink-0 bg-(--ui-well)"
          />
          <div class="flex-1 min-w-0">
            <div class="font-semibold truncate">{{ result.row.title }}</div>
            <div class="text-[0.8125rem] text-(--ui-muted) truncate">
              {{ result.details }}
            </div>
            <div v-if="result.owned" class="text-[0.8125rem]">
              {{
                result.owned.hasPhysicalCopy
                  ? 'In your library, with a physical copy'
                  : 'In your library'
              }}
            </div>
            <div
              v-if="result.wish"
              class="text-[0.8125rem] text-(--contrast-main-color)"
              role="status"
            >
              On your wishlist
            </div>
          </div>
          <button
            v-if="!result.owned?.hasPhysicalCopy"
            v-tooltip="result.wish ? 'Remove from your wishlist' : 'Want it'"
            type="button"
            class="ui-btn ui-btn--quiet max-sm:min-h-11 max-sm:min-w-11"
            :aria-label="`Want ${result.row.title}`"
            :aria-pressed="!!result.wish"
            :disabled="result.wishing"
            @click="toggleWish(result)"
          >
            <Icon
              :name="
                result.wish ? 'lucide:bookmark-check' : 'lucide:bookmark-plus'
              "
              class="text-lg"
            />
          </button>
          <RouterLink
            v-if="result.owned && (!physical || result.owned.hasPhysicalCopy)"
            :to="`/books/${encodeURIComponent(result.owned.id)}`"
            class="ui-btn ui-btn--quiet max-sm:min-h-11"
            :aria-label="`View ${result.owned.title}`"
            @click="emit('close')"
          >
            View
          </RouterLink>
          <button
            v-else
            type="button"
            class="ui-btn ui-btn--secondary max-sm:min-h-11"
            :aria-label="`${result.owned ? 'Mark physical' : 'Add'} ${result.row.title}`"
            @click="add(result)"
          >
            {{ result.owned ? 'Mark physical' : 'Add' }}
          </button>
        </li>
      </template>
    </ul>
    <p
      v-else-if="!error"
      class="mx-auto mt-10 max-w-72 text-center text-(--ui-muted)"
      role="status"
    >
      {{
        searching
          ? 'Searching…'
          : searched
            ? 'No results found.'
            : 'Find a book to add its details and cover. No file is downloaded.'
      }}
    </p>
  </div>
</template>
