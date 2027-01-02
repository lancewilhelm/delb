<script setup lang="ts">
import {
  computed,
  h,
  nextTick,
  onBeforeUnmount,
  reactive,
  ref,
  watch,
} from 'vue';
import TabletScanner from '~/components/Tablet/TabletScanner.vue';
import type {
  TabletBook,
  TabletBookStatus,
  TabletReader,
  TabletScanCamera,
} from '~/types/tablet';
import { $fetch } from '~/utils/apiFetch';
import { buildBookCoverUrl } from '~/utils/covers';

const props = defineProps<{
  readers: TabletReader[];
  activeReaderId: string;
  loading?: boolean;
  savingBookId?: string | null;
  scanCamera?: TabletScanCamera;
}>();

type BookUpdate = {
  userId: string;
  bookId: string;
  status?: string;
  progressPage?: number | null;
  progressPercent?: number | null;
  rating?: number | null;
};

const emit = defineEmits<{
  selectReader: [userId: string];
  updateBook: [payload: BookUpdate];
  enterIdle: [];
  openSettings: [];
  activity: [];
}>();

const TABS = [
  { id: 'reading', label: 'Reading', icon: 'lucide:book-open' },
  { id: 'books', label: 'Books', icon: 'lucide:library' },
  { id: 'queue', label: 'Queue', icon: 'lucide:list-ordered' },
  { id: 'find', label: 'Find', icon: 'lucide:search' },
] as const;
const STATUSES: { value: TabletBookStatus; label: string }[] = [
  { value: 'to-be-read', label: 'To be read' },
  { value: 'reading', label: 'Reading' },
  { value: 'finished', label: 'Finished' },
];
const STEPS = [-10, -1, 1, 10];
const BOOK_LIMIT = 60;
const PROGRESS_DELAY_MS = 600;
const SEARCH_DELAY_MS = 300;

const tab = ref<(typeof TABS)[number]['id']>('reading');
const main = ref<HTMLElement | null>(null);
const activeReader = computed(() =>
  props.readers.find((reader) => reader.userId === props.activeReaderId),
);
const canUpdate = computed(() => activeReader.value?.canUpdate === true);

// ------------------------------
// The book in the hero
// ------------------------------
// A book that the reader opened or changed. It stays in the hero after a
// status change takes it out of the reading list and the queue.
const opened = ref<TabletBook | null>(null);
const hero = computed(
  () =>
    opened.value ??
    activeReader.value?.reading[0] ??
    activeReader.value?.queue[0] ??
    null,
);
const nextInQueue = computed(() =>
  (activeReader.value?.queue ?? []).filter(
    (book) => book.id !== hero.value?.id,
  ),
);

function listedBook(id: string): TabletBook | undefined {
  const reader = activeReader.value;
  return [...(reader?.reading ?? []), ...(reader?.queue ?? [])].find(
    (book) => book.id === id,
  );
}

const clamp = (value: number, max: number) =>
  Math.min(max, Math.max(0, Math.round(value)));

const pageCount = computed(() => Math.max(0, hero.value?.pageCount ?? 0));
const progressMax = computed(() => pageCount.value || 100);
/** The slider's value: a page when the page count is known, or a percentage. */
const progress = computed(() => {
  const book = hero.value;
  if (!book) return 0;
  if (!pageCount.value) return clamp(book.progressPercent ?? 0, 100);
  return clamp(
    book.progressPage ?? ((book.progressPercent ?? 0) / 100) * pageCount.value,
    pageCount.value,
  );
});
const percent = computed(() => {
  const book = hero.value;
  if (pageCount.value && book?.progressPage != null)
    return clamp((progress.value / pageCount.value) * 100, 100);
  return clamp(book?.progressPercent ?? 0, 100);
});

// ------------------------------
// Updates
// ------------------------------
let pendingProgress: BookUpdate | null = null;
let progressTimer: ReturnType<typeof setTimeout> | undefined;

function takePendingProgress() {
  clearTimeout(progressTimer);
  const pending = pendingProgress;
  pendingProgress = null;
  return pending;
}

function flushProgress() {
  const pending = takePendingProgress();
  if (pending) emit('updateBook', pending);
}

function setProgress(value: number) {
  const book = hero.value;
  const reader = activeReader.value;
  if (!book || !reader || !canUpdate.value) return;
  const next = clamp(value, progressMax.value);
  const change = pageCount.value
    ? { progressPage: next }
    : { progressPercent: next };
  opened.value = {
    ...book,
    progressPercent: (next / progressMax.value) * 100,
    ...change,
  };
  clearTimeout(progressTimer);
  pendingProgress = { userId: reader.userId, bookId: book.id, ...change };
  progressTimer = setTimeout(flushProgress, PROGRESS_DELAY_MS);
}

function setStatus(status: TabletBookStatus) {
  const book = hero.value;
  const reader = activeReader.value;
  if (!book || !reader || !canUpdate.value || book.status === status) return;
  const pending = takePendingProgress();
  const finished = status === 'finished';
  opened.value = {
    ...book,
    status,
    ...(finished ? { progressPercent: 100, progressPage: book.pageCount } : {}),
  };
  // One request carries both changes, so that they cannot arrive out of
  // order. Finishing the book replaces an unsent page.
  emit('updateBook', {
    ...(finished ? {} : pending),
    userId: reader.userId,
    bookId: book.id,
    status,
  });
}

function rate(star: number) {
  const book = hero.value;
  const reader = activeReader.value;
  if (!book || !reader || !canUpdate.value) return;
  const rating = book.rating === star * 2 ? 0 : star * 2;
  opened.value = { ...book, rating };
  emit('updateBook', { userId: reader.userId, bookId: book.id, rating });
}

function starFill(star: number): 'full' | 'half' | 'empty' {
  const rating = hero.value?.rating ?? 0;
  if (rating >= star * 2) return 'full';
  return rating === star * 2 - 1 ? 'half' : 'empty';
}

// Take the server's values once nothing is waiting to be saved. This also
// undoes a change that the server refused.
watch([() => props.readers, () => props.savingBookId], () => {
  if (!opened.value || pendingProgress) return;
  if (props.savingBookId === opened.value.id) return;
  const listed = listedBook(opened.value.id);
  if (listed) opened.value = listed;
});

// ------------------------------
// Books and Find
// ------------------------------
type BooksResponse = { data?: { items?: TabletBook[]; total?: number } };

const query = ref('');
const scanning = ref(false);
const results = ref<TabletBook[]>([]);
const resultsState = ref<'idle' | 'loading' | 'ready' | 'error'>('idle');
let searchTimer: ReturnType<typeof setTimeout> | undefined;
let request = 0;

async function loadBooks() {
  clearTimeout(searchTimer);
  const current = ++request;
  const q = tab.value === 'find' ? query.value.trim() : '';
  const wanted = tab.value === 'books' || (tab.value === 'find' && q);
  if (!wanted || !activeReader.value) {
    results.value = [];
    resultsState.value = 'idle';
    return;
  }
  resultsState.value = 'loading';
  try {
    const response = await $fetch<BooksResponse>('/api/tablet/books', {
      query: {
        readerId: props.activeReaderId,
        limit: BOOK_LIMIT,
        ...(q ? { q } : {}),
      },
    });
    if (current !== request) return;
    results.value = response.data?.items ?? [];
    resultsState.value = 'ready';
  } catch {
    if (current !== request) return;
    results.value = [];
    resultsState.value = 'error';
  }
}

function onSearchInput(event: Event) {
  query.value = (event.target as HTMLInputElement).value;
  clearTimeout(searchTimer);
  searchTimer = setTimeout(loadBooks, SEARCH_DELAY_MS);
}

function submitSearch(event: Event) {
  // Hides the on-screen keyboard, which covers the results.
  const input = (event.target as HTMLFormElement).querySelector('input');
  input?.blur();
  void loadBooks();
}

const resultsMessage = computed(() => {
  if (resultsState.value === 'loading')
    return results.value.length ? '' : 'Loading books…';
  if (resultsState.value === 'idle')
    return tab.value === 'find' ? 'Type a title or an author.' : '';
  if (resultsState.value === 'ready') {
    if (!results.value.length)
      return tab.value === 'find' ? 'No books match.' : 'No books to show.';
    if (results.value.length >= BOOK_LIMIT)
      return tab.value === 'find'
        ? `Showing the first ${BOOK_LIMIT} matches.`
        : `Showing ${BOOK_LIMIT} books. Use Find for the rest.`;
  }
  return '';
});

// ------------------------------
// Moving around
// ------------------------------
function scrollToTop() {
  void nextTick(() => {
    if (main.value) main.value.scrollTop = 0;
  });
}

function selectTab(next: (typeof TABS)[number]['id']) {
  scanning.value = false;
  if (next !== tab.value) {
    tab.value = next;
    results.value = [];
    void loadBooks();
  }
  scrollToTop();
}

function openBook(book: TabletBook) {
  flushProgress();
  opened.value = listedBook(book.id) ?? book;
  selectTab('reading');
}

function selectReader(userId: string) {
  flushProgress();
  if (userId !== props.activeReaderId) emit('selectReader', userId);
}

watch(
  () => props.activeReaderId,
  () => {
    flushProgress();
    opened.value = null;
    results.value = [];
    void loadBooks();
    scrollToTop();
  },
);

onBeforeUnmount(() => {
  flushProgress();
  clearTimeout(searchTimer);
  request++;
});

// ------------------------------
// Covers
// ------------------------------
const failedCovers = reactive(new Set<string>());

function DeskCover({ book }: { book: TabletBook }) {
  const src = buildBookCoverUrl({
    bookId: book.id,
    variant: 'thumb',
    updatedAt: book.coverUpdatedAt,
  });
  const showImage = book.hasCover && !failedCovers.has(src);
  return h(
    'span',
    {
      class: 'desk-cover',
      'aria-hidden': 'true',
      style: showImage
        ? undefined
        : {
            background: book.coverColor || undefined,
            color: book.coverTextColor || undefined,
          },
    },
    showImage
      ? h('img', {
          src,
          alt: '',
          draggable: false,
          decoding: 'async',
          onError: () => failedCovers.add(src),
        })
      : h('span', { class: 'desk-cover-type' }, [
          h('strong', book.title),
          h('small', book.authors.join(', ')),
        ]),
  );
}
DeskCover.props = ['book'];

const authorLine = (book: TabletBook) =>
  book.authors.join(', ') || 'Unknown author';
const bookLabel = (book: TabletBook) => `${book.title}, ${authorLine(book)}`;
</script>

<template>
  <div
    class="desk"
    @pointerdown.capture="emit('activity')"
    @keydown.capture="emit('activity')"
    @input.capture="emit('activity')"
    @scroll.capture="emit('activity')"
  >
    <nav class="desk-rail" aria-label="Tablet display">
      <button
        v-for="item in TABS"
        :key="item.id"
        type="button"
        class="desk-rail-btn"
        :aria-pressed="tab === item.id"
        @click="selectTab(item.id)"
      >
        <Icon :name="item.icon" class="desk-icon" aria-hidden="true" />
        {{ item.label }}
      </button>
      <span class="desk-rail-space" />
      <button
        type="button"
        class="desk-rail-btn desk-rail-btn--small"
        @click="emit('enterIdle')"
      >
        <Icon name="lucide:moon" class="desk-icon" aria-hidden="true" />
        Idle
      </button>
      <button
        type="button"
        class="desk-rail-btn desk-rail-btn--small"
        @click="emit('openSettings')"
      >
        <Icon
          name="lucide:sliders-horizontal"
          class="desk-icon"
          aria-hidden="true"
        />
        Display
      </button>
    </nav>

    <div class="desk-body">
      <div
        v-if="readers.length > 1"
        class="desk-readers"
        role="group"
        aria-label="Who's reading?"
      >
        <span class="desk-readers-label" aria-hidden="true"
          >Who’s reading?</span
        >
        <button
          v-for="reader in readers"
          :key="reader.userId"
          type="button"
          class="desk-pill"
          :aria-pressed="reader.userId === activeReaderId"
          :aria-label="
            reader.canUpdate ? reader.name : `${reader.name}, view only`
          "
          @click="selectReader(reader.userId)"
        >
          {{ reader.name }}
          <Icon
            v-if="!reader.canUpdate"
            name="lucide:lock"
            class="desk-pill-lock"
            aria-hidden="true"
          />
        </button>
      </div>

      <main
        ref="main"
        class="desk-main"
        :class="{ 'desk-main--readers': readers.length > 1 }"
      >
        <p v-if="!activeReader" class="desk-empty" role="status">
          {{
            loading
              ? 'Loading…'
              : readers.length
                ? 'Choose a reader.'
                : 'No one is sharing their reading here yet. Each person can turn it on under Settings, General, Tablet display.'
          }}
        </p>

        <template v-else-if="tab === 'reading'">
          <div v-if="hero" class="desk-hero">
            <DeskCover :book="hero" class="desk-hero-cover" />
            <div class="desk-info">
              <h1 class="desk-title desk-title--hero">{{ hero.title }}</h1>
              <p class="desk-authors">{{ authorLine(hero) }}</p>
              <p v-if="!canUpdate" class="desk-notice" role="note">
                <Icon
                  name="lucide:lock"
                  class="desk-notice-icon"
                  aria-hidden="true"
                />
                <span
                  >View only — {{ activeReader.name }} has not enabled updates
                  from the shelf display</span
                >
              </p>
              <div class="desk-row" role="group" aria-label="Reading status">
                <button
                  v-for="status in STATUSES"
                  :key="status.value"
                  type="button"
                  class="desk-btn"
                  :aria-pressed="hero.status === status.value"
                  :disabled="!canUpdate || savingBookId === hero.id"
                  @click="setStatus(status.value)"
                >
                  {{ status.label }}
                </button>
              </div>

              <div v-if="hero.status === 'reading'" class="desk-detail">
                <div class="desk-readout">
                  <span class="desk-percent">{{ percent }}%</span>
                  <span v-if="pageCount" class="desk-sub"
                    >Page {{ progress }} of {{ pageCount }}</span
                  >
                </div>
                <input
                  type="range"
                  class="desk-range"
                  min="0"
                  :max="progressMax"
                  step="1"
                  :value="progress"
                  :aria-label="pageCount ? 'Page reached' : 'Percent read'"
                  :style="{
                    '--desk-fill': `${(progress / progressMax) * 100}%`,
                  }"
                  :disabled="!canUpdate"
                  @input="
                    setProgress(
                      Number(($event.target as HTMLInputElement).value),
                    )
                  "
                />
                <div class="desk-steps">
                  <button
                    v-for="step in STEPS"
                    :key="step"
                    type="button"
                    class="desk-btn"
                    :disabled="!canUpdate"
                    :aria-label="`${step > 0 ? 'Forward' : 'Back'} ${Math.abs(step)} ${pageCount ? 'pages' : 'percent'}`"
                    @click="setProgress(progress + step)"
                  >
                    {{ step > 0 ? `+${step}` : `−${-step}` }}
                  </button>
                </div>
              </div>
              <div v-else-if="hero.status === 'finished'" class="desk-detail">
                <span class="desk-sub">Rating</span>
                <div class="desk-stars" role="group" aria-label="Rating">
                  <button
                    v-for="star in 5"
                    :key="star"
                    type="button"
                    class="desk-star"
                    :class="`desk-star--${starFill(star)}`"
                    :aria-label="star === 1 ? '1 star' : `${star} stars`"
                    :aria-pressed="hero.rating === star * 2"
                    :disabled="!canUpdate"
                    @click="rate(star)"
                  >
                    <span class="desk-star-glyph" aria-hidden="true">★</span>
                  </button>
                </div>
              </div>
              <p v-else-if="hero.status === 'dnf'" class="desk-detail desk-sub">
                Did not finish
              </p>
              <p v-else-if="pageCount" class="desk-detail desk-sub">
                {{ pageCount }} pages
              </p>
            </div>
          </div>
          <p v-else class="desk-empty">
            {{ activeReader.name }} has no book in progress and nothing in the
            queue. Choose a book from Books or Find.
          </p>

          <section v-if="nextInQueue.length" class="desk-next">
            <h2 class="desk-heading">Next in queue</h2>
            <div class="desk-strip">
              <button
                v-for="book in nextInQueue"
                :key="book.id"
                type="button"
                class="desk-book"
                :aria-label="bookLabel(book)"
                @click="openBook(book)"
              >
                <DeskCover :book="book" />
              </button>
            </div>
          </section>
        </template>

        <template v-else-if="tab === 'queue'">
          <h1 class="desk-title">To be read</h1>
          <ol v-if="activeReader.queue.length" class="desk-queue">
            <li v-for="(book, index) in activeReader.queue" :key="book.id">
              <button
                type="button"
                class="desk-queue-btn"
                @click="openBook(book)"
              >
                <b class="desk-rank">{{ book.tbrRank ?? index + 1 }}</b>
                <DeskCover :book="book" />
                <span class="desk-queue-text">
                  <b>{{ book.title }}</b>
                  <span class="desk-sub">{{ authorLine(book) }}</span>
                </span>
              </button>
            </li>
          </ol>
          <p v-else class="desk-empty">The queue is empty.</p>
        </template>

        <template v-else>
          <h1 class="desk-title">
            {{ tab === 'find' ? 'Find a book' : 'Books' }}
          </h1>
          <TabletScanner
            v-if="tab === 'find' && scanning"
            :reader-id="activeReaderId"
            :reader-name="activeReader.name"
            :camera="scanCamera ?? 'user'"
            @open="openBook"
            @close="scanning = false"
            @activity="emit('activity')"
          />
          <form
            v-else-if="tab === 'find'"
            class="desk-search"
            role="search"
            @submit.prevent="submitSearch"
          >
            <input
              type="search"
              class="desk-find"
              placeholder="Title or author"
              aria-label="Title or author"
              autocomplete="off"
              enterkeyhint="search"
              :value="query"
              @input="onSearchInput"
            />
            <button
              type="button"
              class="desk-btn desk-scan"
              @click="scanning = true"
            >
              Scan barcode
            </button>
          </form>
          <template v-if="!scanning">
            <div
              v-if="resultsState === 'error'"
              class="desk-empty"
              role="alert"
            >
              <p>Could not load books.</p>
              <button type="button" class="desk-btn" @click="loadBooks">
                Try again
              </button>
            </div>
            <div v-if="results.length" class="desk-grid">
              <button
                v-for="book in results"
                :key="book.id"
                type="button"
                class="desk-book"
                :aria-label="bookLabel(book)"
                @click="openBook(book)"
              >
                <DeskCover :book="book" />
              </button>
            </div>
            <p class="desk-sub" role="status">{{ resultsMessage }}</p>
          </template>
        </template>
      </main>
    </div>
  </div>
</template>

<!-- Plain CSS only: older tablet WebViews ignore the layered utility classes,
     `inset`, `aspect-ratio`, and `gap` in flex rows. -->
<style scoped>
.desk {
  --desk-on: var(--contrast-main-color, var(--main-color));
  --desk-on-text: var(--contrast-inverse-color, var(--bg-color));
  --desk-text: var(--contrast-text-color, var(--text-color));
  --desk-dim: var(--contrast-sub-color, var(--sub-color));
  --desk-line: var(--contrast-border-color, var(--sub-color));
  --desk-hero-width: 280px;
  display: flex;
  width: 100%;
  height: var(--viewport-height);
  overflow: hidden;
  background: var(--bg-color);
  color: var(--desk-text);
  font-size: 22px;
  line-height: 1.3;
  user-select: none;
  -webkit-user-select: none;
  -webkit-tap-highlight-color: transparent;
}
.desk *,
.desk :deep(*) {
  box-sizing: border-box;
}
.desk h1,
.desk h2,
.desk p,
.desk ol {
  margin: 0;
  padding: 0;
}
.desk button {
  margin: 0;
  padding: 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-align: inherit;
  cursor: pointer;
  touch-action: manipulation;
}
.desk button:focus-visible,
.desk input:focus-visible {
  outline: 3px solid var(--desk-on);
  outline-offset: 3px;
}
.desk button:disabled,
.desk input:disabled {
  cursor: default;
  opacity: 0.55;
}

.desk .desk-rail {
  display: flex;
  flex: none;
  flex-direction: column;
  width: 128px;
  padding: 12px;
  overflow-y: auto;
  border-right: 1px solid var(--desk-line);
  background: var(--sub-alt-color);
}
.desk .desk-rail-btn {
  display: flex;
  flex: 0 1 104px;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: 64px;
  margin-bottom: 8px;
  border-radius: 12px;
  font-size: 18px;
}
.desk .desk-rail-btn--small {
  flex-basis: 84px;
}
.desk .desk-rail-btn[aria-pressed='true'] {
  background: var(--desk-on);
  color: var(--desk-on-text);
}
.desk-rail-space {
  flex: 1 0 0;
}
.desk-icon {
  width: 34px;
  height: 34px;
  margin-bottom: 4px;
}

.desk-body {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}
.desk-readers {
  display: flex;
  flex: none;
  align-items: center;
  padding: 12px 48px 10px;
  overflow-x: auto;
  border-bottom: 1px solid var(--desk-line);
}
.desk-readers-label {
  flex: none;
  margin-right: 18px;
  color: var(--desk-dim);
}
.desk .desk-pill {
  display: inline-flex;
  flex: none;
  align-items: center;
  height: 56px;
  margin-right: 10px;
  padding: 0 24px;
  border: 2px solid var(--desk-line);
  border-radius: 28px;
  white-space: nowrap;
}
.desk .desk-pill[aria-pressed='true'] {
  border-color: var(--desk-on);
  background: var(--desk-on);
  color: var(--desk-on-text);
}
.desk-pill-lock {
  width: 18px;
  height: 18px;
  margin-left: 10px;
  opacity: 0.75;
}
.desk-main {
  flex: 1;
  min-height: 0;
  padding: 44px 48px 32px;
  overflow-y: auto;
  -webkit-overflow-scrolling: touch;
}
.desk-main--readers {
  --desk-hero-width: 240px;
  padding-top: 24px;
}

.desk .desk-title {
  margin-bottom: 26px;
  font-size: 50px;
  font-weight: 600;
  line-height: 1.08;
}
.desk .desk-title--hero {
  display: -webkit-box;
  margin-bottom: 8px;
  padding-bottom: 0.08em;
  overflow: hidden;
  overflow-wrap: break-word;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}
.desk .desk-heading {
  margin-bottom: 16px;
  font-size: 25px;
  font-weight: 600;
}
.desk-sub,
.desk-authors {
  color: var(--desk-dim);
}
.desk .desk-authors {
  margin-bottom: 24px;
}
.desk-empty {
  max-width: 32em;
  color: var(--desk-dim);
}
.desk-empty .desk-btn {
  margin-top: 16px;
  color: var(--desk-text);
}

.desk-hero {
  display: flex;
}
.desk .desk-hero-cover {
  flex: none;
  align-self: flex-start;
  width: var(--desk-hero-width);
  margin-right: 48px;
  font-size: 28px;
}
.desk-info {
  flex: 1;
  min-width: 0;
}
.desk .desk-notice {
  display: flex;
  align-items: center;
  margin-bottom: 20px;
  padding: 12px 16px;
  border-radius: 10px;
  background: var(--sub-alt-color);
  font-size: 19px;
}
.desk-notice-icon {
  flex: none;
  width: 22px;
  height: 22px;
  margin-right: 12px;
}
.desk-row {
  display: flex;
  flex-wrap: wrap;
  margin-bottom: -12px;
}
.desk .desk-btn {
  height: 64px;
  min-width: 64px;
  padding: 0 22px;
  border: 2px solid var(--desk-line);
  border-radius: 10px;
  text-align: center;
  white-space: nowrap;
}
.desk-row .desk-btn {
  margin: 0 12px 12px 0;
}
.desk .desk-btn[aria-pressed='true'] {
  border-color: var(--desk-on);
  background: var(--desk-on);
  color: var(--desk-on-text);
}
.desk .desk-detail {
  margin-top: 24px;
}
.desk-readout {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.desk-percent {
  font-size: 30px;
  font-weight: 600;
}
.desk-steps {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  grid-gap: 12px;
}

.desk-range {
  display: block;
  width: 100%;
  height: 56px;
  margin: 0;
  background: none;
  cursor: pointer;
  -webkit-appearance: none;
  appearance: none;
  /* A sideways drag moves the slider; an up or down drag scrolls the page. */
  touch-action: pan-y;
}
.desk-range::-webkit-slider-runnable-track {
  height: 12px;
  border-radius: 6px;
  background: linear-gradient(
    to right,
    var(--desk-on) var(--desk-fill),
    var(--sub-alt-color) var(--desk-fill)
  );
  box-shadow: inset 0 0 0 1px var(--desk-line);
}
.desk-range::-webkit-slider-thumb {
  width: 44px;
  height: 44px;
  margin-top: -16px;
  border: 5px solid var(--bg-color);
  border-radius: 50%;
  background: var(--desk-on);
  -webkit-appearance: none;
}
.desk-range::-moz-range-track {
  height: 12px;
  border-radius: 6px;
  background: linear-gradient(
    to right,
    var(--desk-on) var(--desk-fill),
    var(--sub-alt-color) var(--desk-fill)
  );
  box-shadow: inset 0 0 0 1px var(--desk-line);
}
.desk-range::-moz-range-thumb {
  width: 36px;
  height: 36px;
  border: 5px solid var(--bg-color);
  border-radius: 50%;
  background: var(--desk-on);
}

.desk-stars {
  display: flex;
  margin-left: -8px;
}
.desk .desk-star {
  width: 68px;
  height: 68px;
  color: var(--desk-line);
  font-size: 52px;
  line-height: 68px;
  text-align: center;
}
.desk .desk-star--empty {
  opacity: 0.45;
}
.desk .desk-star--full {
  color: var(--desk-on);
}
.desk-star--half .desk-star-glyph {
  background: linear-gradient(
    to right,
    var(--desk-on) 50%,
    rgba(128, 128, 128, 0.45) 50%
  );
  -webkit-background-clip: text;
  background-clip: text;
  -webkit-text-fill-color: transparent;
}

.desk-next {
  margin-top: 40px;
}
.desk-strip {
  display: flex;
  margin: 0 -48px;
  padding: 4px 26px 12px 48px;
  overflow-x: auto;
  -webkit-overflow-scrolling: touch;
}
.desk-strip .desk-book {
  flex: none;
  width: 118px;
  margin-right: 22px;
}
.desk-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(126px, 1fr));
  grid-gap: 26px 20px;
  margin-bottom: 24px;
  padding: 4px;
}
.desk .desk-book {
  display: block;
  font-size: 12px;
}

.desk-queue {
  display: grid;
  grid-template-columns: 1fr 1fr;
  grid-gap: 22px 28px;
  list-style: none;
}
.desk .desk-queue-btn {
  display: flex;
  align-items: center;
  width: 100%;
}
.desk-queue :deep(.desk-cover) {
  flex: none;
  width: 98px;
  margin-right: 20px;
  font-size: 9.8px;
}
.desk-rank {
  flex: none;
  min-width: 46px;
  padding-right: 10px;
  font-size: 28px;
}
.desk-queue-text {
  flex: 1;
  min-width: 0;
  overflow-wrap: break-word;
}
.desk-queue-text .desk-sub {
  display: block;
}

.desk-search {
  display: flex;
}
.desk .desk-scan {
  flex: none;
  height: 68px;
  margin-left: 12px;
}
.desk-find {
  flex: 1;
  width: 100%;
  min-width: 0;
  height: 68px;
  margin-bottom: 24px;
  padding: 0 22px;
  border: 2px solid var(--desk-line);
  border-radius: 10px;
  background: none;
  color: inherit;
  font: inherit;
  user-select: text;
  -webkit-user-select: text;
  -webkit-appearance: none;
  appearance: none;
}
.desk-find::placeholder {
  color: var(--desk-dim);
  opacity: 1;
}

.desk :deep(.desk-cover) {
  position: relative;
  display: block;
  overflow: hidden;
  border-radius: 4px;
  background: var(--sub-alt-color);
  color: var(--desk-text);
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.35);
}
.desk :deep(.desk-cover::before) {
  display: block;
  padding-top: 150%;
  content: '';
}
.desk :deep(.desk-cover img),
.desk :deep(.desk-cover-type) {
  position: absolute;
  top: 0;
  left: 0;
  width: 100%;
  height: 100%;
}
.desk :deep(.desk-cover img) {
  max-width: none;
  object-fit: cover;
}
.desk :deep(.desk-cover-type) {
  display: flex;
  flex-direction: column;
  justify-content: center;
  padding: 0.7em;
  font-family: Georgia, serif;
  text-align: center;
  overflow-wrap: break-word;
}
.desk :deep(.desk-cover-type strong) {
  display: -webkit-box;
  overflow: hidden;
  font-size: 1.2em;
  font-weight: 400;
  line-height: 1.15;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 6;
}
.desk :deep(.desk-cover-type small) {
  margin-top: 0.9em;
  font-size: 0.75em;
}

@media (max-width: 1000px) {
  .desk {
    --desk-hero-width: 200px;
    font-size: 20px;
  }
  .desk .desk-rail {
    width: 104px;
    padding: 8px;
  }
  .desk-main,
  .desk-main--readers {
    --desk-hero-width: 200px;
    padding: 28px;
  }
  .desk-readers {
    padding: 12px 28px 10px;
  }
  .desk .desk-hero-cover {
    margin-right: 28px;
    font-size: 20px;
  }
  .desk .desk-title {
    font-size: 36px;
  }
  .desk-strip {
    margin: 0 -28px;
    padding: 4px 6px 12px 28px;
  }
  .desk .desk-btn {
    padding: 0 16px;
  }
}
@media (max-width: 700px) {
  .desk-hero {
    display: block;
  }
  .desk .desk-hero-cover {
    margin: 0 0 20px;
  }
  .desk-queue {
    grid-template-columns: 1fr;
  }
}
</style>
