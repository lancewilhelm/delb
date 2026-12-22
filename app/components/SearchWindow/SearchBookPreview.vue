<script setup lang="ts">
import { computed, onMounted, onScopeDispose, ref, watch } from 'vue';
import SearchCover from '~/components/SearchWindow/SearchCover.vue';
import { $fetch } from '~/utils/apiFetch';
import type {
  CachedBookAuthor,
  CachedBookDetail,
} from '~/utils/bookPreviewCache';
import { readingStatusDetails } from '~/utils/bookReadingStatus';
import { sanitizeDescriptionHtml } from '~/utils/descriptionHtml';
import type { SearchBook } from '~/utils/searchEntries';

const props = defineProps<{ book: SearchBook }>();
const emit = defineEmits<{
  open: [];
  back: [];
  /** Show the next or the previous book. */
  move: [step: 1 | -1];
  /** The reader started typing. */
  type: [];
  /** A link in the preview was followed. */
  leave: [];
}>();

const details = ref<CachedBookDetail | null>(null);
type Shelf = { id: string; name: string; containsBook: boolean };
const shelves = ref<Shelf[]>([]);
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
      $fetch<{ data: { book: CachedBookDetail; authors: CachedBookAuthor[] } }>(
        route,
        options,
      ),
      $fetch<{ data: { shelves: Shelf[] } }>(`${route}/shelves`, options),
    ]);
    if (controller !== current) return;
    details.value = { ...book.data.book, authors: book.data.authors };
    shelves.value = onShelves.data.shelves.filter(
      ({ containsBook }) => containsBook,
    );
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
const authors = computed(() =>
  (details.value?.authors ?? []).map(({ id, name }) => ({
    name,
    to: `/authors/${encodeURIComponent(id)}`,
  })),
);

type Fact = { label: string; values: { name: string | number; to?: string }[] };
const facts = computed(() => {
  const book = details.value;
  if (!book) return [];
  const list: Fact[] = [];
  const status = readingStatusDetails(book.userStatus)?.label;
  if (status)
    list.push({
      label: 'Status',
      values: [
        {
          name:
            progress.value !== null
              ? `${status}, ${Math.round(progress.value)}%`
              : status,
          to:
            book.userStatus === 'to_be_read'
              ? '/to-be-read'
              : `/books?status=${book.userStatus}`,
        },
      ],
    });
  const { series } = book;
  if (series)
    list.push({
      label: 'Series',
      values: [
        {
          name:
            series.index != null
              ? `${series.name} #${series.index}`
              : series.name,
          to: `/series/${encodeURIComponent(series.id)}`,
        },
      ],
    });
  if (shelves.value.length)
    list.push({
      label: 'Shelves',
      values: shelves.value.map(({ id, name }) => ({
        name,
        to: `/shelves/${encodeURIComponent(id)}`,
      })),
    });
  if (book.published)
    list.push({ label: 'Published', values: [{ name: book.published }] });
  if (book.pages) list.push({ label: 'Pages', values: [{ name: book.pages }] });
  return list;
});

// --- Keyboard
const root = ref<HTMLElement | null>(null);
const body = ref<HTMLElement | null>(null);
const LINE = 48;

function focus() {
  root.value?.focus({ preventScroll: true });
}
defineExpose({ focus });
onMounted(focus);
// The links of the previous book are gone, and the focus with them.
watch(
  () => props.book.id,
  () => {
    if (root.value?.contains(document.activeElement)) focus();
    if (body.value) body.value.scrollTop = 0;
  },
);

/** Steps through the links, and scrolls where there is no link to step to. */
function step(direction: 1 | -1) {
  const scroller = body.value;
  if (!scroller) return;
  const links = [
    ...scroller.querySelectorAll<HTMLElement>('.search-preview-link'),
  ];
  const at = links.indexOf(document.activeElement as HTMLElement);
  const view = scroller.getBoundingClientRect();
  const hidden =
    at >= 0 && links[at]!.getBoundingClientRect().bottom <= view.top;
  const next = links[at + direction];
  if (direction === 1 && next) next.focus();
  else if (direction === 1 || hidden) scroller.scrollTop += direction * LINE;
  else if (next) next.focus();
  else {
    scroller.scrollTop = 0;
    focus();
  }
}

function onKeydown(event: KeyboardEvent) {
  if (event.isComposing || event.metaKey || event.ctrlKey || event.altKey)
    return;
  const { key } = event;
  if (key === 'ArrowDown' || key === 'ArrowUp') {
    event.preventDefault();
    step(key === 'ArrowDown' ? 1 : -1);
  } else if (key === 'ArrowRight' || key === 'ArrowLeft') {
    event.preventDefault();
    emit('move', key === 'ArrowRight' ? 1 : -1);
  } else if (key === 'Enter' && event.target === root.value) {
    event.preventDefault();
    if (!event.repeat) emit('open');
  } else if ((key.length === 1 && key !== ' ') || key === 'Backspace') {
    // The field takes the focus before the key acts, so the key edits the query.
    emit('type');
  }
}

/** A click that opens a new tab leaves the window open. */
function onLinkClick(event: MouseEvent) {
  if (!event.metaKey && !event.ctrlKey && !event.shiftKey) emit('leave');
}
</script>

<template>
  <section
    ref="root"
    class="search-preview"
    aria-label="Book preview"
    tabindex="0"
    @keydown="onKeydown"
  >
    <div ref="body" class="search-preview-body">
      <button type="button" class="search-preview-back" @click="$emit('back')">
        <Icon name="lucide:arrow-left" />
        Back to results
      </button>
      <div class="search-preview-head">
        <SearchCover :book="book" class="search-preview-cover" />
        <div class="min-w-0">
          <h2>{{ book.title }}</h2>
          <p v-if="authors.length">
            <template v-for="(author, index) in authors" :key="author.to"
              ><template v-if="index">, </template
              ><RouterLink
                :to="author.to"
                class="search-preview-link"
                @click="onLinkClick"
                >{{ author.name }}</RouterLink
              ></template
            >
          </p>
          <p v-else-if="book.authors">{{ book.authors }}</p>
        </div>
      </div>
      <p v-if="failed" role="alert">Could not load the details.</p>
      <dl v-if="facts.length">
        <template v-for="fact in facts" :key="fact.label">
          <dt>{{ fact.label }}</dt>
          <dd>
            <template v-for="(value, index) in fact.values" :key="index"
              ><template v-if="index">, </template
              ><RouterLink
                v-if="value.to"
                :to="value.to"
                class="search-preview-link"
                @click="onLinkClick"
                >{{ value.name }}</RouterLink
              ><template v-else>{{ value.name }}</template></template
            >
          </dd>
        </template>
      </dl>
      <!-- eslint-disable vue/no-v-html -- sanitized above -->
      <div
        v-if="description"
        class="search-preview-description"
        v-html="description"
      />
      <!-- eslint-enable vue/no-v-html -->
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
  font-size: 0.875rem;
  line-height: 1.5;
}
.search-preview:focus-visible {
  outline-offset: -2px;
}
.search-preview-link {
  text-decoration: underline;
  text-decoration-color: var(--contrast-border-color);
  text-underline-offset: 0.2em;
}
.search-preview-link:hover {
  text-decoration-color: currentcolor;
}
dl {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 0.25rem 0.875rem;
  margin-bottom: 0.875rem;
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
