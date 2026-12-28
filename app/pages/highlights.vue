<script setup lang="ts">
import { refDebounced } from '@vueuse/core';
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { RouterLink } from 'vue-router';
import AppHeader from '~/components/AppHeader.vue';
import AppViewBar from '~/components/AppViewBar.vue';
import BookCover from '~/components/BookCover.vue';
import { useHead } from '~/composables/useHead';
import { $fetch } from '~/utils/apiFetch';
import { buildSavedBookCoverUrl } from '~/utils/covers';
import {
  filterQuotedBooks,
  quotedBooksAsMarkdown,
  quotedBooksSummary,
  type QuotedBook,
} from '~/utils/quotedBooks';
import {
  HIGHLIGHT_COLORS,
  readerLink,
  type HighlightColor,
} from '~/utils/readerMarks';
import { fetchErrorText } from '~/utils/responseError';

useHead({ title: 'Highlights' });

const books = ref<QuotedBook[]>([]);
const loading = ref(true);
const error = ref('');
const search = ref('');
// Typing stays smooth in a list of thousands.
const query = refDebounced(search, 150);
const colors = ref<HighlightColor[]>([]);
const copied = ref(false);
const controller = new AbortController();
let copiedTimer = 0;

const shown = computed(() =>
  filterQuotedBooks(books.value, query.value, colors.value),
);
const colorOptions = Object.entries(HIGHLIGHT_COLORS) as [
  HighlightColor,
  (typeof HIGHLIGHT_COLORS)[HighlightColor],
][];

async function load() {
  loading.value = true;
  error.value = '';
  try {
    const response = await $fetch<{ data: QuotedBook[] }>('/api/quotes', {
      signal: controller.signal,
    });
    books.value = response.data;
  } catch (err) {
    if (!controller.signal.aborted)
      error.value = fetchErrorText(err, 'Could not load your highlights.');
  } finally {
    loading.value = false;
  }
}

function toggleColor(color: HighlightColor) {
  colors.value = colors.value.includes(color)
    ? colors.value.filter((c) => c !== color)
    : [...colors.value, color];
}

function clearFilters() {
  search.value = '';
  colors.value = [];
}

async function copy() {
  error.value = '';
  try {
    await navigator.clipboard.writeText(quotedBooksAsMarkdown(shown.value));
    copied.value = true;
    window.clearTimeout(copiedTimer);
    copiedTimer = window.setTimeout(() => (copied.value = false), 2500);
  } catch {
    error.value = 'Your browser did not allow copying.';
  }
}

/** The day, with the year only when it is not this year. */
function savedOn(iso: string) {
  const date = new Date(iso);
  return date.toLocaleDateString(undefined, {
    month: 'short',
    day: 'numeric',
    year:
      date.getFullYear() === new Date().getFullYear() ? undefined : 'numeric',
  });
}

onMounted(load);
onBeforeUnmount(() => {
  controller.abort();
  window.clearTimeout(copiedTimer);
});
</script>

<template>
  <div class="flex h-full w-full flex-col overflow-hidden">
    <AppHeader class="w-full" />
    <AppViewBar />

    <main class="min-h-0 w-full flex-1 overflow-auto" :aria-busy="loading">
      <div class="mx-auto max-w-[60rem] px-4 pt-6 pb-16">
        <h1
          class="font-serif text-2xl text-(--contrast-main-color) sm:text-3xl"
        >
          Highlights
        </h1>
        <p v-if="loading" role="status" class="mt-1 text-sm text-(--ui-muted)">
          Loading…
        </p>
        <p
          v-else-if="books.length"
          role="status"
          class="mt-1 text-sm text-(--ui-muted)"
        >
          {{ quotedBooksSummary(shown) }}
        </p>

        <div
          v-if="books.length"
          class="mt-4 flex flex-wrap items-center gap-x-3 gap-y-2.5"
        >
          <input
            v-model="search"
            type="search"
            class="ui-input w-full sm:w-72"
            placeholder="Search highlights and notes"
            aria-label="Search highlights and notes"
          />
          <div role="group" aria-label="Colors" class="flex items-center gap-1">
            <button
              v-for="[color, { label, rgb }] in colorOptions"
              :key="color"
              v-tooltip="label"
              type="button"
              class="swatch"
              :style="{ '--swatch': `rgb(${rgb})` }"
              :aria-label="label"
              :aria-pressed="colors.includes(color)"
              @click="toggleColor(color)"
            >
              <Icon
                v-if="colors.includes(color)"
                name="lucide:check"
                aria-hidden="true"
              />
            </button>
          </div>
          <button
            type="button"
            class="ui-btn ui-btn--secondary ui-btn--sm ml-auto"
            :disabled="!shown.length"
            @click="copy"
          >
            <Icon
              :name="copied ? 'lucide:check' : 'lucide:copy'"
              aria-hidden="true"
            />
            {{ copied ? 'Copied' : 'Copy as Markdown' }}
          </button>
        </div>

        <div
          v-if="error"
          role="alert"
          class="mt-4 text-sm text-(--ui-error-ink)"
        >
          {{ error }}
          <button
            v-if="!books.length"
            type="button"
            class="ui-btn ui-btn--secondary ui-btn--sm ml-2"
            @click="load"
          >
            Retry
          </button>
        </div>

        <div
          v-else-if="!loading && !books.length"
          class="mt-6 max-w-prose text-(--ui-muted)"
        >
          <p>
            Select text while you read to highlight it, or add a quote on a
            book's page. Everything you save appears here. Only you can see it.
          </p>
          <RouterLink to="/books" class="mt-3 inline-block underline"
            >Browse books</RouterLink
          >
        </div>
        <p v-else-if="!loading && !shown.length" class="mt-6 text-(--ui-muted)">
          No highlights match.
          <button
            type="button"
            class="ui-btn ui-btn--quiet ui-btn--sm"
            @click="clearFilters"
          >
            Clear
          </button>
        </p>

        <section
          v-for="book in shown"
          :key="book.id"
          class="book"
          :aria-label="book.title"
        >
          <RouterLink
            :to="`/books/${book.id}`"
            class="self-start"
            tabindex="-1"
            aria-hidden="true"
          >
            <BookCover
              :src="buildSavedBookCoverUrl(book, 'thumb')"
              :title="book.title"
              alt=""
              class="w-full!"
            />
          </RouterLink>
          <div class="min-w-0">
            <h2 class="text-lg leading-snug font-semibold wrap-anywhere">
              <RouterLink :to="`/books/${book.id}`" class="hover:underline">{{
                book.title
              }}</RouterLink>
            </h2>
            <p class="text-sm text-(--ui-muted)">
              {{ book.authors.join(', ') }}
            </p>
            <ul class="m-0 mt-3 list-none p-0">
              <li v-for="quote in book.quotes" :key="quote.id" class="passage">
                <blockquote class="m-0">
                  <component
                    :is="quote.anchor ? RouterLink : 'span'"
                    v-bind="
                      quote.anchor
                        ? {
                            to: readerLink(book.id, quote),
                            title: 'Open in reader',
                          }
                        : {}
                    "
                    class="words"
                    :style="
                      quote.color
                        ? {
                            '--mark': `rgb(${HIGHLIGHT_COLORS[quote.color].rgb} / 0.38)`,
                          }
                        : undefined
                    "
                    >{{ quote.text }}</component
                  >
                </blockquote>
                <p v-if="quote.note" class="note">
                  <Icon
                    name="lucide:pencil"
                    class="mt-1 shrink-0"
                    aria-hidden="true"
                  />
                  <span class="sr-only">Note: </span>
                  <span class="min-w-0 whitespace-pre-wrap wrap-anywhere">{{
                    quote.note
                  }}</span>
                </p>
                <p class="mt-1.5 text-xs text-(--ui-muted)">
                  <template v-if="quote.location"
                    >{{ quote.location }} · </template
                  ><time :datetime="quote.createdAt">{{
                    savedOn(quote.createdAt)
                  }}</time>
                </p>
              </li>
            </ul>
          </div>
        </section>
      </div>
    </main>
  </div>
</template>

<style scoped>
.swatch {
  display: grid;
  place-items: center;
  width: 2rem;
  height: 2rem;
  padding: 0;
  font-size: 0.875rem;
  color: #1b1b1b;
  background: radial-gradient(
    circle,
    var(--swatch) 0.71rem,
    transparent 0.75rem
  );
}
.swatch[aria-pressed='true'] {
  background: radial-gradient(
    circle,
    var(--swatch) 0.71rem,
    transparent 0.75rem 0.84rem,
    var(--contrast-main-color) 0.88rem 0.95rem,
    transparent 1rem
  );
}
.swatch:focus-visible {
  outline: 2px solid var(--contrast-main-color);
}
.book {
  display: grid;
  grid-template-columns: 7.5rem minmax(0, 1fr);
  gap: 1.75rem;
  margin-top: 2.5rem;
  /* A reader can have thousands of highlights; only those in view are laid out. */
  content-visibility: auto;
  contain-intrinsic-size: auto 20rem;
}
.passage {
  margin: 0;
  padding: 0.9rem 0;
  border-top: 1px solid color-mix(in srgb, var(--ui-border) 40%, transparent);
}
.words {
  padding: 0.15em 0.2em;
  margin-left: -0.2em;
  line-height: 1.75;
  color: inherit;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  background: var(--mark, transparent);
  border-radius: 3px;
  -webkit-box-decoration-break: clone;
  box-decoration-break: clone;
}
a.words:hover {
  text-decoration: underline;
}
.note {
  display: flex;
  gap: 0.5rem;
  margin-top: 0.5rem;
  font-size: 0.9rem;
  color: var(--ui-muted);
}
@media (max-width: 40rem) {
  .book {
    grid-template-columns: 4rem minmax(0, 1fr);
    gap: 1rem;
  }
}
</style>
