<script setup lang="ts">
import { useAuth } from '~/composables/useAuth';
import { useHead } from '~/composables/useHead';
import { useAddedBooksStore } from '~/stores/addedBooks';
import {
  useUserSettingsStore,
  type BaseUserSettings,
} from '~/stores/userSettings';
import { $fetch } from '~/utils/apiFetch';
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  watch,
} from 'vue';
import { RouterLink } from 'vue-router';
import AppHeader from '~/components/AppHeader.vue';
import ViewSelectorDropdown from '~/components/ViewSelectorDropdown.vue';
import DashboardCover from '~/components/Dashboard/DashboardCover.vue';
import DashboardHero from '~/components/Dashboard/DashboardHero.vue';
import DashboardListTile from '~/components/Dashboard/DashboardListTile.vue';
import { primeBookPreviews } from '~/utils/bookPreviewCache';
import type { BookStatusChange } from '~/utils/bookReadingStatus';
import {
  readDashboardCache,
  readShelvesCache,
  writeDashboardCache,
  writeShelvesCache,
  type DashboardShelfSummary,
} from '~/utils/dashboardCache';
import {
  STATUS_LABELS,
  STATUS_ORDER,
  type DashboardView,
  holdPile,
  pileSampleSize,
  resolveCardArt,
  type CardArtStyle,
  type HeldPile,
  type LibraryArtStyle,
} from '~/utils/dashboardArt';
import { relativeDayLabel } from '~/utils/dashboardSummary';
import type {
  DashboardBook,
  DashboardListKey,
  DashboardOverview,
} from '#shared/types/dashboard';
useHead({ title: 'Dashboard' });

const userSettingsStore = useUserSettingsStore();
const addedBooks = useAddedBooksStore();
const { user } = useAuth();

const overview = ref<DashboardOverview | null>(
  readDashboardCache(user.value?.id),
);
const shelves = ref<DashboardShelfSummary[] | null>(
  readShelvesCache(user.value?.id),
);
const loading = ref(!overview.value);
const wallPending = ref(true);
const errorMessage = ref('');
const shelvesFailed = ref(false);
let requestNumber = 0;
let shelfRequest = 0;
let controller: AbortController | undefined;
let disposed = false;

async function loadOverview() {
  if (disposed) return;
  const request = ++requestNumber;
  controller?.abort();
  controller = new AbortController();
  const shownNewest = overview.value?.recent[0]?.id;
  // Paint this user's last overview right away while fresh data loads.
  overview.value = readDashboardCache(user.value?.id);
  loading.value = !overview.value;
  errorMessage.value = '';
  try {
    const response = await $fetch<{ success: true; data: DashboardOverview }>(
      '/api/dashboard/overview',
      {
        query: pileSize.value === 'auto' ? {} : { pile: pileSize.value },
        signal: controller.signal,
      },
    );
    if (request !== requestNumber) return;
    // A new newest book shifts every older page of covers by one.
    if (response.data.recent[0]?.id !== shownNewest) dropOlderRecent();
    overview.value = response.data;
    primeBookPreviews(response.data.lists.reading);
    writeDashboardCache(user.value?.id, response.data);
  } catch {
    if (request !== requestNumber) return;
    errorMessage.value = 'Could not load your dashboard. Please try again.';
  } finally {
    if (request === requestNumber) {
      loading.value = false;
      wallPending.value = false;
    }
  }
}

async function loadShelves() {
  const request = ++shelfRequest;
  shelvesFailed.value = false;
  try {
    const response = await $fetch<{
      data: { shelves: DashboardShelfSummary[] };
    }>('/api/shelves', {
      query: {
        dashboard: 1,
        previews: 25,
        pile: pileSampleSize(pileSize.value, false),
      },
    });
    if (disposed || request !== shelfRequest) return;
    shelves.value = response.data.shelves;
    writeShelvesCache(user.value?.id, response.data.shelves);
  } catch {
    if (!disposed && request === shelfRequest) shelvesFailed.value = true;
  }
}

// ---- Card art ---------------------------------------------------------------
const dashboardSettings = computed(
  () => userSettingsStore.activeSettings.dashboard,
);
const hiddenBooks = computed(
  () =>
    new Set(
      Object.keys(userSettingsStore.settings?.dashboardHiddenBooks ?? {}),
    ),
);
const hiddenBooksKey = computed(() =>
  JSON.stringify([...hiddenBooks.value].sort()),
);
const previewCounts = computed(
  () => overview.value?.previewCounts ?? overview.value?.counts,
);

function shownBooks<T extends { id: string }>(books: T[]): T[] {
  const hidden = hiddenBooks.value;
  return hidden.size ? books.filter((book) => !hidden.has(book.id)) : books;
}

function artFor(listKey: string, kind: DashboardListKey | 'shelf') {
  return resolveCardArt(listKey, kind, dashboardSettings.value.cardArt);
}
function isOverridden(listKey: string) {
  return listKey in dashboardSettings.value.cardArt.overrides;
}
/** `null` clears the tile's override (the store drops null entries). */
function setArt(listKey: string, style: CardArtStyle | null) {
  void userSettingsStore.updateSettings({
    dashboard: { cardArt: { overrides: { [listKey]: style } } },
  } as unknown as Partial<BaseUserSettings>);
}

function setLibraryArt(style: LibraryArtStyle) {
  void userSettingsStore.updateSettingAtPath('dashboard.libraryArt', style);
}

// ---- Library or Reading: the reader's last choice leads --------------------
const view = computed(() => dashboardSettings.value.view);
let viewTransition: ReturnType<typeof document.startViewTransition> | undefined;

function setView(next: DashboardView) {
  if (!viewTransition && next === view.value) return;
  viewTransition?.skipTransition();
  const applyView = () => {
    if (next !== view.value)
      void userSettingsStore.updateSettingAtPath('dashboard.view', next);
  };

  if (
    typeof document === 'undefined' ||
    !document.startViewTransition ||
    document.documentElement.hasAttribute('data-kindle') ||
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  ) {
    viewTransition = undefined;
    applyView();
    return;
  }

  const transition = document.startViewTransition(async () => {
    if (disposed || viewTransition !== transition) return;
    applyView();
    await nextTick();
  });
  viewTransition = transition;
  // A newer selection can skip the animation before the snapshots are ready.
  void transition.ready.catch(() => undefined);
  const clearTransition = () => {
    if (viewTransition === transition) viewTransition = undefined;
  };
  void transition.finished.then(clearTransition, clearTransition);
}

// ---- Piles: a random sample per list, held for the page's lifetime ---------
const pileSize = computed(() => dashboardSettings.value.pileSize);
type PileBook = DashboardShelfSummary['previews'][number] | DashboardBook;
/** Keyed like card art overrides (`all`, `reading`, `shelf:<id>`, …). */
const piles = ref<Record<string, HeldPile<PileBook>>>({});

function shownPile(key: string) {
  const books = piles.value[key]?.books;
  return books && shownBooks(books);
}

/**
 * A pile from a response: its sample when that has the size the reader asked
 * for, and otherwise no books yet, so the pile drops in once when a fitting
 * sample arrives instead of twice.
 */
function pileFrom(
  sample: PileBook[] | undefined,
  count: number,
  library: boolean,
): HeldPile<PileBook> {
  const fits =
    !!sample &&
    sample.length === Math.min(count, pileSampleSize(pileSize.value, library));
  return { count, random: fits, books: fits ? shownBooks(sample) : [] };
}

/** Adopts fresh samples, keeping the books each pile already shows. */
function holdPiles(next: Record<string, HeldPile<PileBook>>) {
  const held = { ...piles.value };
  for (const [key, pile] of Object.entries(next))
    held[key] = holdPile(held[key], pile);
  piles.value = held;
}

watch(
  overview,
  (data) => {
    if (!data) return;
    const counts = data.previewCounts ?? data.counts;
    const next: Record<string, HeldPile<PileBook>> = {
      all: pileFrom(data.piles?.all, counts.total, true),
    };
    for (const key of STATUS_ORDER)
      next[key] = pileFrom(data.piles?.[key], counts[key], false);
    holdPiles(next);
  },
  { immediate: true },
);

watch(
  shelves,
  (list) => {
    if (!list) return;
    holdPiles(
      Object.fromEntries(
        list.map((shelf) => [
          `shelf:${shelf.id}`,
          pileFrom(shelf.pile ?? [], shelf.previewCount ?? shelf.count, false),
        ]),
      ),
    );
  },
  { immediate: true },
);

// A new pile size needs new samples.
watch(pileSize, () => {
  piles.value = {};
  void loadOverview();
  void loadShelves();
});

// ---- Drifting wall: older covers beyond the overview's first page ----------
const moreRecent = ref<DashboardBook[]>([]);
const recentPages = computed(() => [
  ...(overview.value?.recent ?? []),
  ...moreRecent.value,
]);
const wallBooks = computed(() => shownBooks(recentPages.value));
let moreRequest = 0;
let loadingMore = false;

function dropOlderRecent() {
  ++moreRequest;
  loadingMore = false;
  moreRecent.value = [];
}

async function loadMoreRecent() {
  if (shelfUsesSpines.value) return loadMoreSpines();
  const total = previewCounts.value?.total ?? 0;
  const offset = recentPages.value.length;
  if (
    loadingMore ||
    disposed ||
    userSettingsStore.dashboardHiddenBooksSaving ||
    offset >= total
  )
    return;
  loadingMore = true;
  const request = ++moreRequest;
  try {
    const response = await $fetch<{
      data: { books: DashboardBook[]; nextOffset: number | null };
    }>('/api/dashboard/recent', {
      query: { offset },
    });
    if (request !== moreRequest) return;
    moreRecent.value = [...moreRecent.value, ...response.data.books];
  } catch {
    // The wall keeps looping the covers it has; the next row asks again.
  } finally {
    if (request === moreRequest) loadingMore = false;
  }
}

// ---- Shelf: every book, or only books with spine art ----------------------
const shelfUsesSpines = computed(
  () =>
    dashboardSettings.value.libraryArt === 'shelf' &&
    dashboardSettings.value.shelfSpinesOnly,
);
const spineBooks = ref<DashboardBook[]>([]);
const spinesComplete = ref(false);
let spineRequest = 0;
let loadingSpines = false;

async function loadMoreSpines() {
  if (
    loadingSpines ||
    disposed ||
    spinesComplete.value ||
    userSettingsStore.dashboardHiddenBooksSaving
  )
    return;
  loadingSpines = true;
  const request = ++spineRequest;
  try {
    const response = await $fetch<{
      data: { books: DashboardBook[]; nextOffset: number | null };
    }>('/api/dashboard/recent', {
      query: {
        offset: spineBooks.value.length,
        spines: 1,
      },
    });
    if (request !== spineRequest) return;
    spineBooks.value = [...spineBooks.value, ...response.data.books];
    spinesComplete.value = response.data.nextOffset === null;
  } catch {
    // The shelf keeps the spines it has; the next request tries again.
  } finally {
    if (request === spineRequest) loadingSpines = false;
  }
}

const shelfBooks = computed(() =>
  shelfUsesSpines.value ? shownBooks(spineBooks.value) : wallBooks.value,
);
const shelfComplete = computed(() =>
  shelfUsesSpines.value
    ? spinesComplete.value
    : recentPages.value.length >= (previewCounts.value?.total ?? 0),
);
watch(
  [hiddenBooksKey, () => userSettingsStore.dashboardHiddenBooksSaving],
  () => {
    ++requestNumber;
    ++shelfRequest;
    ++spineRequest;
    controller?.abort();
    dropOlderRecent();
    loadingSpines = false;
    spineBooks.value = [];
    spinesComplete.value = false;
    piles.value = {};
    if (userSettingsStore.dashboardHiddenBooksSaving) return;
    void loadOverview();
    void loadShelves();
    if (shelfUsesSpines.value) void loadMoreSpines();
  },
);
// A book from the Add book dialog leads Recently added and the hero art.
watch(
  () => addedBooks.revision,
  () => {
    // The watch above reloads the overview once the hidden books are saved.
    if (!userSettingsStore.dashboardHiddenBooksSaving) void loadOverview();
  },
);
watch(
  shelfUsesSpines,
  (on) => {
    if (on && !spineBooks.value.length) void loadMoreSpines();
  },
  { immediate: true },
);

// ---- Lists -----------------------------------------------------------------
function readDate(value: string) {
  return new Intl.DateTimeFormat(undefined, {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
    timeZone: 'UTC',
  }).format(new Date(`${value}T12:00:00Z`));
}

/** The status cards below the hero. DNF and No status live in Books. */
const CARD_STATUSES = ['reading', 'to_be_read', 'finished'] as const;
type CardStatus = (typeof CARD_STATUSES)[number];

function statusLine(key: CardStatus, books: DashboardBook[], count: number) {
  const first = books[0];
  if (!first && count) return 'Hidden from dashboard';
  switch (key) {
    case 'reading':
      return first ? `Now: ${first.title}` : 'Nothing in progress';
    case 'to_be_read':
      return first ? `Next: ${first.title}` : 'Queue is empty';
    case 'finished':
      if (!first) return 'None yet';
      return first.finishedDate
        ? `Latest: ${readDate(first.finishedDate)}`
        : `Latest: ${first.title}`;
  }
}

const statusTiles = computed(() =>
  CARD_STATUSES
    // The Reading view's hero already shows the books in progress.
    .filter((key) => !(key === 'reading' && view.value === 'reading'))
    .map((key) => {
      const books = shownBooks(overview.value?.lists[key] ?? []);
      const count = overview.value?.counts[key] ?? 0;
      return {
        key,
        title: STATUS_LABELS[key],
        count,
        books,
        line: overview.value ? statusLine(key, books, count) : '',
        pileBooks: shownPile(key),
        to: key === 'to_be_read' ? '/to-be-read' : `/books?status=${key}`,
        tone: `var(--dash-s-${key})`,
      };
    }),
);

/** One row of shelves; the rest are a click away. */
const SHELF_ROW = 3;
const shelfTiles = computed(() =>
  (shelves.value ?? []).slice(0, SHELF_ROW).map((shelf) => ({
    key: `shelf:${shelf.id}`,
    title: shelf.name,
    count: shelf.count,
    // Shelf previews don't say whether a cover exists; the cover falls back on error.
    books: shownBooks(shelf.previews),
    pileBooks: shownPile(`shelf:${shelf.id}`),
    to: `/shelves/${encodeURIComponent(shelf.id)}`,
  })),
);
const shelfCount = computed(() => shelves.value?.length ?? 0);

const readingBooks = computed(() =>
  shownBooks(overview.value?.lists.reading ?? []),
);
const upNext = computed(() =>
  shownBooks(overview.value?.lists.to_be_read ?? []),
);
const recentlyAdded = computed(() =>
  shownBooks(overview.value?.recent ?? []).slice(0, 8),
);

/** A status change from a book in progress moves the book between lists. */
function onStatusChange(change: BookStatusChange) {
  const current = overview.value?.lists.reading.find(
    (book) => book.id === change.bookId,
  );
  if (current && change.status === 'reading') return;
  void loadOverview();
}

function onBookDeleted() {
  void loadOverview();
  void loadShelves();
}

function onBookShelvesChanged() {
  void loadShelves();
}

onMounted(() => {
  void loadOverview();
  void loadShelves();
});
onBeforeUnmount(() => {
  disposed = true;
  viewTransition?.skipTransition();
  ++requestNumber;
  controller?.abort();
});
</script>

<template>
  <div class="flex flex-col w-full h-full overflow-hidden">
    <AppHeader class="w-full" />
    <div class="px-4 shrink-0 border-b border-(--contrast-border-color)">
      <div class="flex items-center justify-center">
        <ViewSelectorDropdown class="justify-center" />
      </div>
    </div>
    <div
      class="dashboard-scroll flex-1 min-h-0 overflow-y-auto overflow-x-hidden"
    >
      <main class="dashboard" :aria-busy="loading">
        <h1 class="sr-only">Dashboard</h1>

        <DashboardHero
          :view="view"
          :counts="overview?.counts ?? null"
          :preview-total="previewCounts?.total"
          :facts="overview?.facts"
          :year="overview?.year"
          :reading="readingBooks"
          :up-next="upNext"
          :recent="wallBooks"
          :initial-cover-count="overview?.recent.length ?? 0"
          :pile-books="shownPile('all') ?? []"
          :pile-size="dashboardSettings.pileSize"
          :shelf-books="shelfBooks"
          :shelf-complete="shelfComplete"
          :shelf-spines-only="dashboardSettings.shelfSpinesOnly"
          :library-art="dashboardSettings.libraryArt"
          :reading-backdrop-opacity="dashboardSettings.readingBackdropOpacity"
          :wall-pending="wallPending"
          :wall-motion="dashboardSettings.wallMotion"
          :wall-drift-speed="dashboardSettings.wallDriftSpeed"
          @set-view="setView"
          @set-art="setLibraryArt"
          @need-more="loadMoreRecent"
          @status-change="onStatusChange"
          @shelves-change="onBookShelvesChanged"
          @deleted="onBookDeleted"
        />

        <p v-if="loading" class="dashboard-message" role="status">Loading…</p>
        <div v-if="errorMessage" class="dashboard-error" role="alert">
          {{ errorMessage }}
          <button type="button" @click="loadOverview()">Retry</button>
        </div>

        <template v-if="overview && overview.counts.total > 0">
          <section
            v-if="view === 'library' && recentlyAdded.length"
            aria-labelledby="dash-recent"
          >
            <div class="dashboard-section-head">
              <h2 id="dash-recent">Recently added</h2>
              <RouterLink to="/books">View all</RouterLink>
            </div>
            <ol class="dashboard-recent">
              <li v-for="book in recentlyAdded" :key="book.id">
                <RouterLink :to="`/books/${encodeURIComponent(book.id)}`">
                  <DashboardCover :book="book" />
                  <span class="dashboard-book-title">{{ book.title }}</span>
                  <span v-if="book.addedAt" class="dashboard-book-meta">{{
                    relativeDayLabel(book.addedAt)
                  }}</span>
                </RouterLink>
              </li>
            </ol>
          </section>

          <section
            v-if="view === 'reading' && upNext.length"
            aria-labelledby="dash-next"
          >
            <div class="dashboard-section-head">
              <h2 id="dash-next">Up next</h2>
              <RouterLink to="/to-be-read">Open queue</RouterLink>
            </div>
            <ol class="dashboard-next">
              <li v-for="(book, i) in upNext.slice(0, 5)" :key="book.id">
                <RouterLink :to="`/books/${encodeURIComponent(book.id)}`">
                  <span class="dashboard-next-rank">{{ i + 1 }}</span>
                  <DashboardCover :book="book" />
                  <span class="dashboard-next-text">
                    <span class="dashboard-book-title">{{ book.title }}</span>
                    <span
                      v-if="book.authorNames?.length"
                      class="dashboard-book-meta"
                      >{{ book.authorNames.join(', ') }}</span
                    >
                  </span>
                </RouterLink>
              </li>
            </ol>
          </section>

          <section aria-labelledby="dash-status">
            <div class="dashboard-section-head">
              <h2 id="dash-status">Your reading</h2>
            </div>
            <div
              class="dashboard-tiles is-status"
              :style="{ '--status-cols': statusTiles.length }"
            >
              <DashboardListTile
                v-for="tile in statusTiles"
                :key="tile.key"
                :list-key="tile.key"
                :title="tile.title"
                :count="tile.count"
                :line="tile.line"
                :books="tile.books"
                :pile-books="tile.pileBooks"
                :to="tile.to"
                :tone="tile.tone"
                :art-style="artFor(tile.key, tile.key)"
                :overridden="isOverridden(tile.key)"
                show-art-menu
                @set-art="setArt(tile.key, $event)"
              />
            </div>
          </section>
        </template>

        <section v-if="shelves || shelvesFailed" aria-labelledby="dash-shelves">
          <div class="dashboard-section-head">
            <h2 id="dash-shelves">Your shelves</h2>
            <RouterLink to="/shelves">{{
              shelfCount > SHELF_ROW
                ? `Show all ${shelfCount} shelves`
                : 'Manage shelves'
            }}</RouterLink>
          </div>
          <div
            v-if="shelvesFailed && !shelves"
            class="dashboard-error"
            role="alert"
          >
            Could not load your shelves.
            <button type="button" @click="loadShelves()">Retry</button>
          </div>
          <div class="dashboard-tiles">
            <DashboardListTile
              v-for="tile in shelfTiles"
              :key="tile.key"
              :list-key="tile.key"
              :title="tile.title"
              :count="tile.count"
              :books="tile.books"
              :pile-books="tile.pileBooks"
              :to="tile.to"
              tone="var(--dash-s-shelf)"
              :art-style="artFor(tile.key, 'shelf')"
              :overridden="isOverridden(tile.key)"
              show-art-menu
              @set-art="setArt(tile.key, $event)"
            />
            <RouterLink to="/shelves" class="dashboard-new-shelf">
              <span class="dashboard-new-shelf-window" aria-hidden="true"
                ><Icon name="lucide:plus"
              /></span>
              <span class="dashboard-new-shelf-name">New shelf</span>
            </RouterLink>
          </div>
        </section>
      </main>
    </div>
  </div>
</template>

<style scoped>
.dashboard-scroll {
  scrollbar-gutter: stable;
  view-transition-name: dashboard-pane;
}
:global(::view-transition-group(dashboard-pane)) {
  animation-duration: 220ms;
}

.dashboard {
  /* Status colors come only from the active theme, so every preset and custom theme works. */
  --dash-s-reading: var(--contrast-main-color);
  --dash-s-to_be_read: color-mix(
    in srgb,
    var(--contrast-main-color) 58%,
    var(--bg-color)
  );
  --dash-s-finished: color-mix(
    in srgb,
    var(--contrast-main-color) 30%,
    var(--contrast-sub-color)
  );
  --dash-s-shelf: var(--contrast-main-color);
  --dash-tile-bg: color-mix(in srgb, var(--sub-alt-color) 70%, var(--bg-color));
  /* Secondary text: a mix toward the text color keeps it readable in every
     theme, where the theme's sub color alone can fall far below 4.5:1. */
  --dash-muted: color-mix(
    in srgb,
    var(--contrast-text-color) 70%,
    var(--bg-color)
  );
  box-sizing: border-box;
  width: min(100%, 1200px);
  margin: auto;
  padding: 24px 32px 64px;
  color: var(--contrast-text-color);
}
.dashboard-section-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  margin: 44px 0 14px;
}
.dashboard-section-head h2 {
  margin: 0;
  font-size: 18px;
  font-weight: 600;
  letter-spacing: -0.01em;
}
.dashboard-section-head a {
  font-size: 14px;
  color: var(--dash-muted);
  text-decoration: none;
}
.dashboard-section-head a:hover {
  color: var(--contrast-text-color);
  text-decoration: underline;
  text-underline-offset: 3px;
}

/* Recently added: a row of covers, newest first. */
.dashboard-recent,
.dashboard-next {
  margin: 0;
  padding: 0;
  list-style: none;
}
.dashboard-recent {
  display: grid;
  grid-template-columns: repeat(8, minmax(0, 1fr));
  gap: 18px;
}
.dashboard-recent a,
.dashboard-next a {
  display: flex;
  min-width: 0;
  color: inherit;
  text-decoration: none;
  border-radius: 6px;
}
.dashboard-recent a {
  flex-direction: column;
}
.dashboard-recent :deep(.dash-cover) {
  font-size: 11px;
  transition: transform 0.2s cubic-bezier(0.2, 0.8, 0.2, 1);
}
.dashboard-book-title {
  overflow: hidden;
  margin-top: 8px;
  font-size: 14px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.dashboard-book-meta {
  overflow: hidden;
  margin-top: 1px;
  font-size: 13px;
  color: var(--dash-muted);
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* Up next: the top of the ranked queue. */
.dashboard-next {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 20px;
}
.dashboard-next a {
  align-items: center;
  gap: 12px;
}
.dashboard-next-rank {
  flex: none;
  width: 1.2em;
  font-size: 15px;
  font-variant-numeric: lining-nums tabular-nums;
  color: var(--dash-muted);
}
.dashboard-next :deep(.dash-cover) {
  flex: none;
  width: 64px;
  font-size: 7px;
}
.dashboard-next-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.dashboard-next .dashboard-book-title {
  margin-top: 0;
  white-space: normal;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  line-clamp: 2;
}

.dashboard-tiles {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 26px 20px;
}
/* The status cards share the row between them, in wider windows. Both card
   rows use one window height there, so the rows line up. */
.dashboard-tiles.is-status {
  grid-template-columns: repeat(var(--status-cols), minmax(0, 1fr));
}
@media (min-width: 701px) {
  .dashboard-tiles :deep(.dash-tile-window),
  .dashboard-new-shelf .dashboard-new-shelf-window {
    aspect-ratio: auto;
    height: 220px;
  }
}
.dashboard-new-shelf {
  display: block;
  color: inherit;
  text-decoration: none;
  border-radius: 14px;
}
.dashboard-new-shelf-window {
  display: grid;
  place-items: center;
  aspect-ratio: 1 / 1;
  border-radius: 14px;
  border: 1.5px dashed
    color-mix(in srgb, var(--contrast-text-color) 22%, transparent);
  color: var(--dash-muted);
  font-size: 26px;
}
.dashboard-new-shelf:hover .dashboard-new-shelf-window {
  border-color: var(--dash-muted);
  color: var(--contrast-text-color);
}
.dashboard-new-shelf-name {
  display: block;
  margin-top: 10px;
  font-size: 14px;
  font-weight: 600;
}

.dashboard-message {
  font-size: 14px;
  color: var(--dash-muted);
  margin: 20px 0 0;
}
.dashboard-error {
  color: var(--contrast-error-color);
  font-size: 14px;
  margin-top: 16px;
}
.dashboard-error button {
  display: inline-flex;
  color: var(--contrast-text-color);
  text-decoration: underline;
  padding: 4px;
  margin-left: 4px;
}
.dashboard a:focus-visible,
.dashboard button:focus-visible {
  outline: 2px solid var(--contrast-main-color);
  outline-offset: 4px;
}
@media (hover: hover) and (prefers-reduced-motion: no-preference) {
  .dashboard-recent a:hover :deep(.dash-cover) {
    transform: translateY(-3px);
  }
}
@media (max-width: 900px) {
  .dashboard-next {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 14px 20px;
  }
}
@media (max-width: 700px) {
  .dashboard {
    padding: 16px 16px 48px;
  }
  .dashboard-section-head {
    margin-top: 26px;
  }
  /* Recently added scrolls sideways on phones rather than shrinking covers. */
  .dashboard-recent {
    grid-template-columns: none;
    grid-auto-flow: column;
    grid-auto-columns: 112px;
    gap: 14px;
    overflow-x: auto;
    margin: 0 -16px;
    padding: 0 16px 4px;
    scrollbar-width: none;
  }
  .dashboard-next {
    grid-template-columns: minmax(0, 1fr);
    gap: 10px;
  }
  .dashboard-next :deep(.dash-cover) {
    width: 48px;
  }

  .dashboard-tiles,
  .dashboard-tiles.is-status {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 20px 14px;
  }
}
</style>
