<script setup lang="ts">
import { useElementSize } from '@vueuse/core';
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import BookshelfSpine from '~/components/Books/BookshelfSpine.vue';
import SegmentedOptions from '~/components/ui/SegmentedOptions.vue';
import { useUserSettingsStore } from '~/stores/userSettings';
import { $fetch } from '~/utils/apiFetch';
import {
  DASHBOARD_VIEW_OPTIONS,
  isReadingGoal,
  MAX_READING_GOAL,
  type DashboardView,
} from '~/utils/dashboardArt';
import {
  layoutYearShelf,
  YEAR_GROUND_PX,
  yearWeeks,
  type YearCell,
} from '~/utils/dashboardYear';
import type { ReadingYear, ReadingYearBook } from '#shared/types/dashboard';

/** The Year view: the year's finished books on a shelf, and the days read. */
const props = defineProps<{ hiddenBooks: ReadonlySet<string> }>();
const emit = defineEmits<{ 'set-view': [view: DashboardView] }>();

const userSettings = useUserSettingsStore();
const data = ref<ReadingYear | null>(null);
const loading = ref(false);
const failed = ref(false);
/** The year asked for; without one, the server chooses the current year. */
const wanted = ref<number | null>(null);
let controller: AbortController | undefined;

async function load() {
  controller?.abort();
  const request = (controller = new AbortController());
  loading.value = true;
  failed.value = false;
  try {
    const response = await $fetch<{ data: ReadingYear }>(
      '/api/dashboard/year',
      {
        query: wanted.value ? { year: wanted.value } : {},
        signal: request.signal,
      },
    );
    if (request.signal.aborted) return;
    data.value = response.data;
  } catch {
    if (!request.signal.aborted) failed.value = true;
  } finally {
    if (!request.signal.aborted) loading.value = false;
  }
}
watch(wanted, load, { immediate: true });
onBeforeUnmount(() => controller?.abort());

const thisYear = computed(() => Number(data.value?.today.slice(0, 4)) || 0);
const isCurrent = computed(() => data.value?.year === thisYear.value);
const goal = computed(
  () => userSettings.settings.readingGoals[String(data.value?.year)] ?? null,
);
const unit = computed(() => {
  if (!data.value) return '';
  const { finished, year } = data.value;
  const books = (goal.value ?? finished) === 1 ? 'book' : 'books';
  return goal.value
    ? `of ${goal.value.toLocaleString()} ${books} in ${year}`
    : `${books} in ${year}`;
});
const facts = computed(() => {
  if (!data.value) return [];
  const { pages, streak, typicalDays } = data.value;
  const lines: { value: string; label: string }[] = [];
  if (pages)
    lines.push({
      value: pages.toLocaleString(),
      label: pages === 1 ? 'page' : 'pages',
    });
  if (streak > 1)
    lines.push({
      value: `${streak} days`,
      label: isCurrent.value ? 'in a row' : 'in a row at most',
    });
  if (typicalDays)
    lines.push({
      value: `${typicalDays} ${typicalDays === 1 ? 'day' : 'days'}`,
      label: 'for a typical book',
    });
  return lines;
});

// ---- Goal --------------------------------------------------------------------
const editingGoal = ref(false);
const goalInput = ref<number | string>('');
const goalField = ref<HTMLInputElement | null>(null);
const goalButton = ref<HTMLButtonElement | null>(null);

async function openGoal() {
  goalInput.value = goal.value ?? '';
  editingGoal.value = true;
  await nextTick();
  goalField.value?.select();
}
async function closeGoal() {
  editingGoal.value = false;
  await nextTick();
  goalButton.value?.focus();
}
function saveGoal(next: number | string | null) {
  if (!data.value || (next !== null && !isReadingGoal(next))) return;
  void userSettings.setReadingGoal(data.value.year, next);
  void closeGoal();
}
watch(wanted, () => (editingGoal.value = false));

// ---- Shelf -------------------------------------------------------------------
const stage = ref<HTMLElement | null>(null);
const { width } = useElementSize(stage);
const shownBooks = computed(() =>
  (data.value?.books ?? []).filter((book) => !props.hiddenBooks.has(book.id)),
);
const shelf = computed(() =>
  width.value > 0
    ? layoutYearShelf(
        shownBooks.value,
        isCurrent.value
          ? Math.max(0, (goal.value ?? 0) - (data.value?.finished ?? 0))
          : 0,
        width.value,
        width.value < 560 ? 250 : 340,
      )
    : null,
);

function longDay(value: string, withYear = false) {
  return new Date(`${value}T12:00:00`).toLocaleDateString(undefined, {
    month: 'long',
    day: 'numeric',
    ...(withYear ? { year: 'numeric' } : {}),
  });
}
const spineLabel = (book: ReadingYearBook) =>
  `${book.title}, finished ${longDay(book.finishedDate)}`;

// ---- Days read ---------------------------------------------------------------
const weeks = computed(() =>
  data.value
    ? yearWeeks(data.value.year, data.value.today, data.value.days)
    : [],
);
/** Each month's name goes above the week that holds its first day. */
const months = computed(() =>
  weeks.value.map((week) => {
    const first = week.find((cell) => cell?.date.endsWith('-01'));
    return first
      ? new Date(`${first.date}T12:00:00`).toLocaleDateString(undefined, {
          month: 'short',
        })
      : '';
  }),
);
const dayCount = computed(() => data.value?.days.length ?? 0);
const calendarLabel = computed(
  () =>
    `Read on ${dayCount.value} ${dayCount.value === 1 ? 'day' : 'days'} in ${data.value?.year}`,
);
function cellTitle(cell: YearCell) {
  if (!cell.level) return `${longDay(cell.date)}: no reading recorded`;
  if (cell.pages === null) return `${longDay(cell.date)}: read`;
  return `${longDay(cell.date)}: about ${cell.pages.toLocaleString()} ${cell.pages === 1 ? 'page' : 'pages'}`;
}

// A narrow screen shows the latest weeks first.
const calendar = ref<HTMLElement | null>(null);
watch(
  weeks,
  async () => {
    await nextTick();
    if (calendar.value) calendar.value.scrollLeft = calendar.value.scrollWidth;
  },
  { immediate: true, flush: 'post' },
);
</script>

<template>
  <section class="year" aria-labelledby="year-heading" :aria-busy="loading">
    <div class="year-top" :class="{ 'is-loading': loading && data }">
      <div class="year-text">
        <SegmentedOptions
          label="Dashboard view"
          selected="year"
          :options="DASHBOARD_VIEW_OPTIONS"
          @select="emit('set-view', $event)"
        />
        <template v-if="data">
          <h2 id="year-heading" class="year-count">
            <span class="year-number">{{
              data.finished.toLocaleString()
            }}</span>
            <span class="year-unit">{{ unit }}</span>
          </h2>
          <p v-if="facts.length" class="year-facts">
            <span v-for="fact in facts" :key="fact.label"
              ><b>{{ fact.value }}</b> {{ fact.label }}</span
            >
          </p>
          <form
            v-if="editingGoal"
            class="year-goal"
            @submit.prevent="saveGoal(goalInput)"
            @keydown.esc.prevent="closeGoal"
          >
            <label for="year-goal">Books to finish in {{ data.year }}</label>
            <div>
              <input
                id="year-goal"
                ref="goalField"
                v-model.number="goalInput"
                class="ui-input"
                type="number"
                min="1"
                :max="MAX_READING_GOAL"
                step="1"
                required
              />
              <button type="submit" class="ui-btn ui-btn--primary">Save</button>
              <button
                v-if="goal"
                type="button"
                class="ui-btn ui-btn--quiet"
                @click="saveGoal(null)"
              >
                Remove goal
              </button>
              <button
                v-else
                type="button"
                class="ui-btn ui-btn--quiet"
                @click="closeGoal"
              >
                Cancel
              </button>
            </div>
          </form>
          <button
            v-else-if="isCurrent"
            ref="goalButton"
            type="button"
            class="ui-btn ui-btn--secondary year-goal-button"
            @click="openGoal"
          >
            {{ goal ? 'Change goal' : 'Set a goal' }}
          </button>
          <nav
            v-if="data.firstYear < thisYear"
            class="year-nav"
            aria-label="Other years"
          >
            <button
              v-if="data.year > data.firstYear"
              type="button"
              class="ui-btn ui-btn--quiet ui-btn--sm"
              :aria-label="`Show ${data.year - 1}`"
              @click="wanted = data.year - 1"
            >
              <Icon name="lucide:chevron-left" />{{ data.year - 1 }}
            </button>
            <button
              v-if="!isCurrent"
              type="button"
              class="ui-btn ui-btn--quiet ui-btn--sm"
              :aria-label="`Show ${data.year + 1}`"
              @click="wanted = data.year + 1"
            >
              {{ data.year + 1 }}<Icon name="lucide:chevron-right" />
            </button>
          </nav>
        </template>
        <h2 v-else id="year-heading" class="sr-only">Your year</h2>
        <p v-if="failed" class="year-error" role="alert">
          Could not load your year.
          <button type="button" class="ui-btn ui-btn--quiet" @click="load">
            Retry
          </button>
        </p>
        <p v-else-if="!data" class="year-facts" role="status">Loading…</p>
      </div>

      <div ref="stage" class="year-stage">
        <p v-if="data && !shownBooks.length" class="year-empty">
          {{
            data.finished
              ? 'The books that you finished are hidden from the dashboard.'
              : `Books stand here when you finish them${isCurrent ? '' : '. You finished none in ' + data.year}.`
          }}
        </p>
        <template v-if="data && shelf">
          <ol
            v-for="(row, index) in shelf.rows"
            :key="index"
            class="year-row"
            :style="{
              height: `${shelf.rowHeight + YEAR_GROUND_PX}px`,
              '--ground': `${YEAR_GROUND_PX}px`,
              '--scale': shelf.scale,
            }"
          >
            <li
              v-for="item in row"
              :key="item.number"
              :aria-hidden="!item.book || undefined"
              :style="{
                left: `${item.x * shelf.scale + 8}px`,
                width: `${item.width * shelf.scale}px`,
                height: `${item.height * shelf.scale}px`,
              }"
            >
              <RouterLink
                v-if="item.book"
                class="year-spine"
                :to="`/books/${encodeURIComponent(item.book.id)}`"
                :aria-label="spineLabel(item.book)"
                :title="spineLabel(item.book)"
                :style="{
                  width: `${item.width}px`,
                  height: `${item.height}px`,
                }"
              >
                <BookshelfSpine
                  :placement="{
                    id: item.book.id,
                    width: item.width,
                    height: item.height,
                    manualWidth: false,
                    manualHeight: false,
                    sourcePages: item.book.pages,
                  }"
                  :book="item.book"
                  :horizontal="false"
                />
              </RouterLink>
              <span v-else class="year-open">{{
                (
                  data.finished -
                  shownBooks.length +
                  item.number
                ).toLocaleString()
              }}</span>
            </li>
          </ol>
        </template>
      </div>
    </div>

    <template v-if="data">
      <div class="year-days-head">
        <h2>Days you read</h2>
        <span>{{ dayCount.toLocaleString() }}</span>
      </div>
      <div
        ref="calendar"
        class="year-days"
        role="img"
        :aria-label="calendarLabel"
      >
        <div v-for="(week, index) in weeks" :key="index" class="year-week">
          <span class="year-month">{{ months[index] }}</span>
          <template v-for="(cell, day) in week" :key="day">
            <i
              v-if="cell"
              :class="`level-${cell.level}`"
              :title="cellTitle(cell)"
            ></i>
            <i v-else class="is-outside"></i>
          </template>
        </div>
      </div>
      <p v-if="!dayCount" class="year-hint">
        Reading in Delb and logging progress fill in the days.
      </p>
    </template>
  </section>
</template>

<style scoped>
.year-top {
  display: grid;
  grid-template-columns: clamp(14rem, 26%, 20rem) minmax(0, 1fr);
  min-height: 420px;
  transition: opacity 0.15s;
}
.year-top.is-loading {
  opacity: 0.6;
}
.year-text {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  padding: 28px 32px 0 0;
}
.year-count {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding-top: 28px;
  font-weight: inherit;
}
.year-number {
  font-size: 96px;
  font-weight: 600;
  line-height: 0.9;
  letter-spacing: -0.04em;
  font-variant-numeric: lining-nums tabular-nums;
}
.year-unit {
  margin-top: 10px;
  font-size: 22px;
  color: var(--dash-muted);
}
.year-facts {
  display: grid;
  margin: 18px 0 0;
  font-size: 15px;
  line-height: 1.7;
  color: var(--dash-muted);
  font-variant-numeric: lining-nums;
}
.year-facts b {
  font-weight: 500;
  color: var(--contrast-text-color);
}
.year-goal-button {
  margin-top: 20px;
}
.year-goal {
  margin-top: 20px;
  font-size: 14px;
}
.year-goal > div {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 6px;
}
.year-goal input {
  width: 5.5rem;
}
.year-nav {
  display: flex;
  gap: 4px;
  margin: 14px 0 0 -8px;
}
.year-error {
  margin: 28px 0 0;
  font-size: 14px;
  color: var(--ui-error-ink);
}

.year-stage {
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
  gap: 14px;
  min-width: 0;
  padding-top: 28px;
}
.year-row {
  position: relative;
  margin: 0;
  padding: 0;
  list-style: none;
}
/* The same ledge as the dashboard's other shelves, from the theme's colors. */
.year-row::after {
  content: '';
  position: absolute;
  inset: auto 0 0;
  height: var(--ground);
  background: color-mix(in srgb, var(--sub-color) 40%, var(--sub-alt-color));
  box-shadow: 0 -1px 0 color-mix(in srgb, var(--sub-color) 60%, transparent);
}
.year-row li {
  position: absolute;
  bottom: var(--ground);
  margin: 0;
}
.year-spine {
  display: block;
  transform: scale(var(--scale));
  transform-origin: top left;
}
.year-open {
  display: grid;
  place-items: center;
  height: 100%;
  border: 1.5px dashed
    color-mix(in srgb, var(--contrast-text-color) 32%, transparent);
  border-bottom: 0;
  font-size: 13px;
  font-variant-numeric: lining-nums tabular-nums;
  color: var(--dash-muted);
}
.year-empty {
  margin: 0 0 auto;
  font-size: 14px;
  color: var(--dash-muted);
}

.year-days-head {
  display: flex;
  align-items: baseline;
  gap: 8px;
  margin: 44px 0 10px;
}
.year-days-head h2 {
  margin: 0;
  font-size: 18px;
  font-weight: 600;
  letter-spacing: -0.01em;
}
.year-days-head span,
.year-hint {
  font-size: 14px;
  color: var(--dash-muted);
}
.year-hint {
  margin: 10px 0 0;
}
.year-days {
  display: flex;
  gap: 4px;
  overflow-x: auto;
  scrollbar-width: none;
}
.year-week {
  display: grid;
  flex: none;
  grid-template-rows: 18px;
  grid-auto-rows: 16px;
  gap: 4px;
  width: 16px;
}
/* Month names are wider than a week, so they run over the next ones. */
.year-month {
  width: 0;
  font-size: 12px;
  white-space: nowrap;
  color: var(--dash-muted);
}
.year-week i {
  border-radius: 3px;
  background: color-mix(
    in srgb,
    var(--contrast-text-color) 7%,
    var(--bg-color)
  );
}
.year-week .is-outside {
  background: none;
}
.year-week .level-1 {
  background: color-mix(
    in srgb,
    var(--contrast-main-color) 32%,
    var(--bg-color)
  );
}
.year-week .level-2 {
  background: color-mix(
    in srgb,
    var(--contrast-main-color) 60%,
    var(--bg-color)
  );
}
.year-week .level-3 {
  background: var(--contrast-main-color);
}

@media (hover: hover) and (prefers-reduced-motion: no-preference) {
  .year-row li {
    transition: transform 0.2s cubic-bezier(0.2, 0.8, 0.2, 1);
  }
  .year-row li:has(a:hover) {
    transform: translateY(-5px);
  }
}
@media (max-width: 760px) {
  .year-top {
    grid-template-columns: minmax(0, 1fr);
    min-height: 0;
  }
  .year-text {
    padding: 4px 0 0;
  }
  .year-count {
    padding-top: 22px;
  }
  .year-number {
    font-size: 64px;
  }
  .year-unit {
    font-size: 19px;
  }
  .year-days-head {
    margin-top: 32px;
  }
}
</style>
