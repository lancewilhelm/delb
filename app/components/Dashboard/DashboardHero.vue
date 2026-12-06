<script setup lang="ts">
import { useElementSize } from '@vueuse/core';
import { computed, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import DashboardArtMenu from '~/components/Dashboard/DashboardArtMenu.vue';
import DashboardCover from '~/components/Dashboard/DashboardCover.vue';
import DashboardPile from '~/components/Dashboard/DashboardPile.vue';
import DashboardReadingBook from '~/components/Dashboard/DashboardReadingBook.vue';
import DashboardShelfArt from '~/components/Dashboard/DashboardShelfArt.vue';
import SegmentedOptions from '~/components/ui/SegmentedOptions.vue';
import { useAuth } from '~/composables/useAuth';
import { useWallDrift } from '~/composables/useWallDrift';
import { useBooksIndexFiltersStore } from '~/stores/booksIndexFilters';
import { useUiStore } from '~/stores/ui';
import type { BookStatusChange } from '~/utils/bookReadingStatus';
import {
  heroArtMode,
  wallBookIndex,
  wallDriftPxPerSecond,
  DEFAULT_WALL_DRIFT_SPEED,
  DEFAULT_READING_BACKDROP_OPACITY,
  AUTO_LIBRARY_PILE,
  AUTO_LIBRARY_PILE_NARROW,
  pileCoverHeight,
  type DashboardView,
  type LibraryArtStyle,
  type PileRegion,
  type PileSize,
  type WallMotion,
} from '~/utils/dashboardArt';
import type { SpineBook } from '~/utils/dashboardShelf';
import { libraryFactParts, yearInReadingRuns } from '~/utils/dashboardSummary';
import type {
  DashboardBook,
  DashboardCounts,
  DashboardFacts,
  DashboardYear,
} from '#shared/types/dashboard';

const props = defineProps<{
  /** Which view leads: the library, or the reader's own reading. */
  view: DashboardView;
  counts: DashboardCounts | null;
  /** Library books eligible to appear in dashboard art. */
  previewTotal?: number;
  facts?: DashboardFacts;
  year?: DashboardYear;
  /** Books in progress, most recent first. */
  reading: DashboardBook[];
  /** The ranked To be read queue, for a Reading view with nothing in progress. */
  upNext: DashboardBook[];
  recent: DashboardBook[];
  /** Size of the overview's first page, before older covers are appended. */
  initialCoverCount: number;
  /** Books per pile from the reader's settings; Auto shows fewer when narrow. */
  pileSize?: PileSize;
  /** A random sample for Pile art; without it the pile uses `recent`. */
  pileBooks?: {
    id: string;
    title: string;
    coverImagePath?: string | null;
    updatedAt?: string;
  }[];
  /** Books for Shelf art, in shelf order (all books, or only those with spine art). */
  shelfBooks?: SpineBook[];
  /** True once every book for the shelf has loaded. */
  shelfComplete?: boolean;
  /** Whether the shelf shows only books with spine art. */
  shelfSpinesOnly?: boolean;
  /** Pile, Wall, or Shelf, from the reader's dashboard settings. */
  libraryArt: LibraryArtStyle;
  readingBackdropOpacity?: number;
  /** Wait for the first overview request before drawing Wall art. */
  wallPending?: boolean;
  /** Whether the wall drifts (Appearance → Dashboard). */
  wallMotion: WallMotion;
  /** Drift speed level, 1–10. */
  wallDriftSpeed?: number;
}>();

const emit = defineEmits<{
  (e: 'set-view', view: DashboardView): void;
  (e: 'set-art', style: LibraryArtStyle): void;
  /** A drifting wall is close to the end of the loaded covers, or the shelf has room. */
  (e: 'need-more'): void;
  (e: 'status-change', change: BookStatusChange): void;
  (e: 'shelves-change'): void;
  (e: 'deleted', bookId: string): void;
}>();

const views: { value: DashboardView; label: string }[] = [
  { value: 'library', label: 'Library' },
  { value: 'reading', label: 'Reading' },
];
const artOptions = [
  { value: 'pile', label: 'Pile' },
  { value: 'wall', label: 'Wall' },
  { value: 'shelf', label: 'Shelf' },
] as const;

const booksIndexFiltersStore = useBooksIndexFiltersStore();
const uiStore = useUiStore();
const { canEditCatalog } = useAuth();

const isReading = computed(() => props.view === 'reading');
const total = computed(() => props.counts?.total ?? null);
const previewTotal = computed(() => props.previewTotal ?? total.value ?? 0);
const backdropOpacity = computed(
  () =>
    (props.readingBackdropOpacity ?? DEFAULT_READING_BACKDROP_OPACITY) / 100,
);

// A pile or a shelf looks natural at any size; the wall switches layout for
// small libraries.
const mode = computed(() => {
  if (props.libraryArt === 'wall' && props.wallPending) return 'wall-pending';
  if (!props.counts) return props.libraryArt;
  if (props.libraryArt === 'pile' && props.recent.length) return 'pile';
  if (props.libraryArt === 'shelf' && previewTotal.value) return 'shelf';
  return heroArtMode(props.recent.length);
});

// Wide heroes put the art to the right of the text; narrow ones put it below.
const hero = ref<HTMLElement | null>(null);
const { width: heroWidth } = useElementSize(hero);
const narrow = computed(() => heroWidth.value > 0 && heroWidth.value <= 720);
const pile = computed(() => {
  const auto = narrow.value ? AUTO_LIBRARY_PILE_NARROW : AUTO_LIBRARY_PILE;
  const source = props.pileBooks ?? props.recent;
  const books =
    (props.pileSize ?? 'auto') === 'auto' ? source.slice(0, auto) : source;
  return {
    books,
    coverHeight: pileCoverHeight(narrow.value ? 0.5 : 0.42, books.length, auto),
    region: (narrow.value
      ? { x0: 0, x1: 1, y0: 0.04, y1: 1 }
      : { x0: 0.02, x1: 1, y0: 0.02, y1: 1 }) satisfies PileRegion,
  };
});

// Big libraries: many small covers in reading order. Small ones: fewer, larger
// covers, repeated so a cover never touches a copy of itself.
const isWall = computed(
  () => mode.value === 'wall' || mode.value === 'wall-small',
);
const wallCols = computed(() => (mode.value === 'wall-small' ? 7 : 9));
const wallSeed = Math.random();
const wallStart = computed(() =>
  Math.floor(wallSeed * props.initialCoverCount),
);
const wallEl = ref<HTMLElement | null>(null);
const trackEl = ref<HTMLElement | null>(null);
const drift = useWallDrift({
  wall: wallEl,
  track: trackEl,
  cols: wallCols,
  enabled: computed(() => props.wallMotion === 'up' && isWall.value),
  paused: isReading,
  pxPerSecond: computed(() =>
    wallDriftPxPerSecond(props.wallDriftSpeed ?? DEFAULT_WALL_DRIFT_SPEED),
  ),
});
// A drifting wall renders extra rows so new covers are ready before they show.
const wallRows = computed(() =>
  drift.active.value ? 7 : mode.value === 'wall-small' ? 4 : 5,
);
type WallLayout = {
  cols: number;
  firstRow: number;
  books: DashboardBook[];
  slots: { key: string; index: number; book: DashboardBook }[];
};
const wall = computed<WallLayout>((previous) => {
  const small = mode.value === 'wall-small';
  const cols = wallCols.value;
  const firstRow = drift.active.value ? drift.rowStart.value : 0;
  const books = props.recent;
  const slots: WallLayout['slots'] = [];
  if (!books.length) return { cols, firstRow, books, slots };

  // Keep the same books in mounted rows when a page extends the sequence.
  const retainedSlots =
    !small &&
    previous?.cols === cols &&
    previous.firstRow <= firstRow &&
    (previous.books === books ||
      previous.books.every((book, index) => book.id === books[index]?.id))
      ? previous.slots.slice((firstRow - previous.firstRow) * cols)
      : [];
  let nextIndex = wallBookIndex(
    firstRow,
    0,
    cols,
    books.length,
    small,
    wallStart.value,
  );
  for (let row = firstRow; row < firstRow + wallRows.value; row++) {
    for (let col = 0; col < cols; col++) {
      const index = small
        ? wallBookIndex(row, col, cols, books.length, true, wallStart.value)
        : (retainedSlots[slots.length]?.index ?? nextIndex);
      slots.push({ key: `${row}:${col}`, index, book: books[index]! });
      nextIndex = (index + 1) % books.length;
    }
  }
  return { cols, firstRow, books, slots };
});

// Ask for the next page of covers about three rows before the drift needs it.
watch(
  [
    drift.active,
    drift.rowStart,
    isReading,
    wallStart,
    () => props.recent.length,
  ],
  () => {
    if (isReading.value || !drift.active.value || mode.value !== 'wall') return;
    const needed =
      wallStart.value +
      (drift.rowStart.value + wallRows.value + 3) * wallCols.value;
    if (
      needed >= props.recent.length &&
      props.recent.length < previewTotal.value
    )
      emit('need-more');
  },
  { immediate: true },
);
// Start from the chosen cover again if the newest book changes.
watch(
  () => props.recent[0]?.id,
  () => drift.reset(),
);

/** Where the outlines of an empty library's pile lie (center and angle). */
const ghostPile = [
  { x: 196, y: 186, r: -16 },
  { x: 282, y: 150, r: 7 },
  { x: 370, y: 194, r: -5 },
  { x: 250, y: 222, r: 19 },
  { x: 330, y: 238, r: -24 },
];

const factParts = computed(() => libraryFactParts(props.facts));
const libraryNote = computed(() => {
  if (!props.counts) return '';
  if (props.counts.total && previewTotal.value === 0)
    return 'All books are hidden from the dashboard.';
  if (mode.value === 'empty')
    return canEditCatalog.value
      ? 'Add a book or import a folder to start your library.'
      : 'Ask an Editor or Admin to add some.';
  if (
    mode.value === 'shelf' &&
    props.shelfSpinesOnly &&
    props.shelfComplete &&
    !props.shelfBooks?.length
  )
    return 'No books here have spine art yet. Add it from a book’s Edit spine.';
  return '';
});

// ---- Reading view ------------------------------------------------------------
const readingCount = computed(() => props.counts?.reading ?? null);
/** Up to three books in front: in progress, or the top of the queue. */
const front = computed(() =>
  props.reading.length
    ? props.reading.slice(0, 3).map((book) => ({ book, rank: undefined }))
    : props.upNext.slice(0, 3).map((book, i) => ({ book, rank: i + 1 })),
);
const yearRuns = computed(() => yearInReadingRuns(props.year));
const queueCount = computed(() => props.counts?.to_be_read ?? 0);
const readingNote = computed(() => {
  if (!props.counts || props.reading.length) return '';
  if (props.counts.reading)
    return props.upNext.length
      ? 'Books in progress are hidden. These are next in your queue.'
      : 'Books in progress are hidden from the dashboard.';
  if (!props.upNext.length && queueCount.value)
    return 'Books in your queue are hidden from the dashboard.';
  return props.upNext.length
    ? 'Nothing in progress. These are next in your queue.'
    : 'Nothing in progress. Mark a book Reading or To be read and it shows up here.';
});

function count(value: number | null) {
  return value === null ? '—' : value.toLocaleString();
}
</script>

<template>
  <section
    ref="hero"
    class="hero"
    :class="[`mode-${mode}`, { 'is-reading': isReading, 'is-narrow': narrow }]"
    aria-labelledby="hero-heading"
  >
    <div class="hero-text">
      <SegmentedOptions
        label="Dashboard view"
        :selected="view"
        :options="views"
        @select="emit('set-view', $event)"
      />

      <template v-if="!isReading">
        <h2 v-if="total === 0" id="hero-heading" class="hero-empty-title">
          No books yet
        </h2>
        <h2 v-else id="hero-heading" class="hero-count hero-library-count">
          <span class="hero-number">{{ count(total) }}</span>
          <span class="hero-unit">{{ total === 1 ? 'book' : 'books' }}</span>
        </h2>
        <p v-if="factParts.length" class="hero-facts">
          <template v-for="(part, i) in factParts" :key="part.label"
            ><span v-if="i" aria-hidden="true"> · </span
            ><span class="hero-fact"
              ><b>{{ part.value }}</b> {{ part.label }}</span
            ></template
          >
        </p>
        <p v-if="libraryNote" class="hero-note">{{ libraryNote }}</p>
        <div class="hero-actions">
          <RouterLink
            v-if="total"
            to="/books"
            class="hero-btn"
            @click="booksIndexFiltersStore.clearAll()"
            >Browse all books</RouterLink
          >
          <button
            v-if="counts && canEditCatalog && (total ?? 0) < 4"
            type="button"
            class="hero-btn"
            :class="{ quiet: total }"
            @click="uiStore.setAddBookModalVisible(true)"
          >
            <Icon name="lucide:book-plus" /> Add books
          </button>
        </div>
      </template>

      <template v-else>
        <h2 id="hero-heading" class="hero-count">
          <span class="hero-number">{{ count(readingCount) }}</span>
          <span class="hero-unit"
            >{{ readingCount === 1 ? 'book' : 'books' }} in progress</span
          >
        </h2>
        <p v-if="yearRuns.length || queueCount" class="hero-facts">
          <span v-if="yearRuns.length" class="hero-fact"
            ><template v-for="(run, i) in yearRuns" :key="i"
              ><b v-if="run.strong">{{ run.text }}</b
              ><template v-else>{{ run.text }}</template></template
            ></span
          >
          <br v-if="yearRuns.length && queueCount" />
          <span v-if="queueCount" class="hero-fact"
            ><b>{{ queueCount.toLocaleString() }}</b> in your To be read
            queue</span
          >
        </p>
        <p v-if="readingNote" class="hero-note">{{ readingNote }}</p>
        <div class="hero-actions">
          <RouterLink
            v-if="(readingCount ?? 0) > 3"
            to="/books?status=reading"
            class="hero-btn quiet"
            >All {{ count(readingCount) }} in progress</RouterLink
          >
          <RouterLink
            v-else-if="!reading.length && upNext.length"
            to="/to-be-read"
            class="hero-btn quiet"
            >Open To be read</RouterLink
          >
        </div>
      </template>
    </div>

    <div class="hero-stage">
      <div
        class="hero-art"
        :style="{ '--reading-backdrop-opacity': backdropOpacity }"
        aria-hidden="true"
        :inert="isReading || undefined"
      >
        <template v-if="mode === 'pile'">
          <!-- Wait for the hero's width, so a narrow pile drops only once. -->
          <DashboardPile
            v-if="heroWidth > 0"
            :books="pile.books"
            seed="all-books"
            :cover-height="pile.coverHeight"
            :region="pile.region"
          />
        </template>
        <!-- Two nested fades: one mask layer each, so every edge softens. -->
        <div v-else-if="mode === 'shelf' || isWall" class="hero-fade">
          <div class="hero-fade-inner">
            <div v-if="mode === 'shelf'" class="hero-shelf">
              <DashboardShelfArt
                :books="shelfBooks ?? []"
                :align="narrow ? 'center' : 'end'"
                @room="!shelfComplete && emit('need-more')"
              />
            </div>
            <div v-else ref="wallEl" class="hero-wall">
              <div
                ref="trackEl"
                class="hero-wall-track"
                :style="{ '--cols': wall.cols }"
              >
                <DashboardCover
                  v-for="slot in wall.slots"
                  :key="slot.key"
                  :book="slot.book"
                />
              </div>
            </div>
          </div>
        </div>
        <div v-else-if="mode === 'spotlight'" class="hero-spot">
          <DashboardCover
            v-for="(book, i) in recent"
            :key="book.id"
            :book="book"
            :style="{ '--r': `${[-6, 3, 8][i] ?? 0}deg` }"
          />
        </div>
        <!-- An empty library: faint outlines where the first books will land. -->
        <svg
          v-else-if="mode === 'empty'"
          class="hero-ghost-pile"
          viewBox="0 0 560 340"
          preserveAspectRatio="xMidYMid meet"
        >
          <rect
            v-for="(slot, i) in ghostPile"
            :key="i"
            x="-48"
            y="-72"
            width="96"
            height="144"
            rx="5"
            :transform="`translate(${slot.x} ${slot.y}) rotate(${slot.r})`"
          />
        </svg>
      </div>

      <div v-if="isReading && front.length" class="hero-front">
        <DashboardReadingBook
          v-for="item in front"
          :key="item.book.id"
          :book="item.book"
          :rank="item.rank"
          @status-change="emit('status-change', $event)"
          @shelves-change="emit('shelves-change')"
          @deleted="emit('deleted', $event)"
        />
      </div>

      <DashboardArtMenu
        v-if="total && !isReading"
        label="Library art"
        :options="artOptions"
        :value="libraryArt"
        @choose="(style) => style && emit('set-art', style)"
      />
    </div>
  </section>
</template>

<style scoped>
.hero {
  --hero-art-height: 460px;
  position: relative;
  display: grid;
  grid-template-columns: clamp(14rem, 26%, 20rem) minmax(0, 1fr);
  min-height: var(--hero-art-height);
  container-type: inline-size;
}

/* ---- Text column ------------------------------------------------------- */
.hero-text {
  position: relative;
  z-index: 2;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  padding: 28px 40px 28px 0;
}
.hero-count {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding-top: 28px;
  font-weight: inherit;
}
.hero-library-count {
  flex-flow: row wrap;
  align-items: baseline;
  column-gap: 12px;
  max-width: 100%;
}
.hero-library-count .hero-unit {
  margin-top: 0;
}
.hero-empty-title {
  margin: 0;
  padding-top: 28px;
  font-size: 40px;
  font-weight: 600;
  line-height: 1.1;
  letter-spacing: -0.02em;
}
.hero-number {
  font-size: 96px;
  font-weight: 600;
  line-height: 0.9;
  letter-spacing: -0.04em;
  font-variant-numeric: lining-nums tabular-nums;
}
.hero-unit {
  margin-top: 10px;
  font-size: 22px;
  color: var(--dash-muted);
}
.hero-facts {
  margin: 18px 0 0;
  font-size: 15px;
  line-height: 1.7;
  color: var(--dash-muted);
  font-variant-numeric: lining-nums;
}
.hero-library-count + .hero-facts {
  font-size: 14px;
}
.hero-fact {
  white-space: nowrap;
}
.is-reading .hero-fact {
  white-space: normal;
}
.hero-facts b {
  font-weight: 500;
  color: var(--contrast-text-color);
}
.hero-note {
  max-width: 34ch;
  margin: 14px 0 0;
  font-size: 14px;
  line-height: 1.5;
  color: var(--dash-muted);
}
.hero-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 22px;
}
.hero-actions:empty {
  display: none;
}
.hero-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 9px 16px;
  border-radius: 8px;
  font-size: 14px;
  font-weight: 500;
  text-decoration: none;
  background: var(--contrast-text-color);
  color: var(--bg-color);
}
.hero-btn.quiet {
  background: color-mix(in srgb, var(--contrast-text-color) 10%, transparent);
  color: var(--contrast-text-color);
}
.hero-btn.quiet:hover {
  background: color-mix(in srgb, var(--contrast-text-color) 16%, transparent);
}
.hero a:focus-visible,
.hero button:not(.segmented-options button):focus-visible {
  outline: 2px solid var(--contrast-main-color);
  outline-offset: 3px;
}

/* ---- Art stage ---------------------------------------------------------- */
.hero-stage {
  position: relative;
  min-width: 0;
}
.hero-art {
  position: absolute;
  /* The art spills a little past the content edge on wide screens. */
  inset: 0 -40px 0 0;
  height: var(--hero-art-height);
  z-index: 0;
}
.is-reading .hero-art {
  opacity: var(--reading-backdrop-opacity);
  filter: saturate(0.6) blur(1px);
  pointer-events: none;
}
/* The wall and the shelf bleed past the stage and fade out gradually on
   every edge instead of ending at a line. Each fade eases in over several
   stops, so no edge reads as a hard band. */
.hero-fade,
.hero-fade-inner {
  position: absolute;
  overflow: hidden;
}
.hero-fade {
  inset: -12px 0 -32px -72px;
  mask-image: linear-gradient(
    90deg,
    transparent 0%,
    rgb(0 0 0 / 0.08) 8%,
    rgb(0 0 0 / 0.35) 18%,
    rgb(0 0 0 / 0.75) 28%,
    #000 38%,
    #000 72%,
    rgb(0 0 0 / 0.7) 84%,
    rgb(0 0 0 / 0.25) 93%,
    transparent 100%
  );
}
.hero-fade-inner {
  inset: 0;
  mask-image: linear-gradient(
    180deg,
    transparent 0%,
    rgb(0 0 0 / 0.3) 9%,
    rgb(0 0 0 / 0.75) 18%,
    #000 28%,
    #000 72%,
    rgb(0 0 0 / 0.75) 82%,
    rgb(0 0 0 / 0.3) 91%,
    transparent 100%
  );
}
/* The tilted grid must be larger than the art area on every side, or its
   corners show through. At 12° the area (about 1000 × 560 with the bleed)
   needs a grid of at least about 1024 × 731: 9 columns of 112px covers and
   5 rows give 1120 × 896, and 7 columns of 136px give 1060 × 870. */
.hero-wall {
  --cw: 112px;
  --gap: 14px;
  position: absolute;
  left: 50%;
  top: 50%;
  transform: translate(-50%, -50%) rotate(-12deg);
}
.hero-wall-track {
  display: grid;
  grid-template-columns: repeat(var(--cols), var(--cw));
  gap: var(--gap);
  will-change: transform;
}
.mode-wall-small .hero-wall {
  --cw: 136px;
  --gap: 18px;
}
.hero-shelf {
  position: absolute;
  inset: 0;
}
.hero-spot {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 28px;
}
.hero-spot > .dash-cover {
  width: 150px;
  flex: none;
  transform: rotate(var(--r));
}
.hero-ghost-pile {
  position: absolute;
  inset: 4% 0;
  width: 100%;
  height: 92%;
}
.hero-ghost-pile rect {
  fill: color-mix(in srgb, var(--contrast-text-color) 3%, var(--bg-color));
  stroke: color-mix(in srgb, var(--contrast-text-color) 26%, transparent);
  stroke-width: 1.5;
  stroke-dasharray: 6 6;
  vector-effect: non-scaling-stroke;
}

/* ---- Reading view: books in progress in front of the dimmed art --------- */
.hero-front {
  position: relative;
  z-index: 1;
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 200px));
  justify-content: center;
  align-items: start;
  gap: 36px;
  padding: 40px 0 24px;
}
.hero-front > :nth-child(1) :deep(.reading-book-cover) {
  transform: rotate(-2deg);
}
.hero-front > :nth-child(3) :deep(.reading-book-cover) {
  transform: rotate(2deg);
}

/* The ⋯ menu shows on hover/focus; touch screens always show it. */
.hero :deep(.art-menu) {
  top: 8px;
  right: 0;
}
@media (hover: hover) {
  .hero :deep(.art-menu-trigger) {
    opacity: 0;
  }
  .hero:hover :deep(.art-menu-trigger),
  .hero:focus-within :deep(.art-menu-trigger),
  .hero :deep(.art-menu.is-open .art-menu-trigger) {
    opacity: 1;
  }
}

/* ---- Narrow: text first, then the art or the books in progress ---------- */
/* A container query can't restyle its own container, so the measured width
   sets the hero's single column. */
.hero.is-narrow {
  grid-template-columns: minmax(0, 1fr);
  min-height: 0;
}
.hero.is-narrow .hero-art {
  right: 0;
  height: auto;
}
.hero.is-narrow .hero-fade {
  inset: -16px 0;
}
@container (max-width: 720px) {
  .hero-text {
    padding: 4px 0 0;
  }
  .hero-count {
    padding-top: 22px;
  }
  .hero-number {
    font-size: 64px;
  }
  .hero-unit {
    font-size: 19px;
  }
  .hero-stage {
    min-height: 270px;
    margin-top: 8px;
  }
  .is-reading .hero-stage {
    min-height: 0;
  }
  .is-reading .hero-art {
    display: none;
  }
  .hero-wall {
    --cw: 66px;
    --gap: 10px;
  }
  .mode-wall-small .hero-wall {
    --cw: 84px;
    --gap: 12px;
  }
  .hero-spot > .dash-cover {
    width: 92px;
  }
  .hero-front {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 14px;
    padding: 22px 0 0;
  }
  .hero-front :deep(.reading-book-title) {
    font-size: 14px;
  }
}
</style>
