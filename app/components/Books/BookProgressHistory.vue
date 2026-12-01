<script setup lang="ts">
import { $fetch } from '~/utils/apiFetch';
import { clearDashboardCache } from '~/utils/dashboardCache';
import { computed, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue';

type Progress = {
  progressPercent: number;
  pageNumber: number | null;
  source: string;
  occurredDate: string;
};
type ProgressView = {
  latest: Progress | null;
  history: (Progress & { id: string })[];
  hasMore: boolean;
};
const props = defineProps<{
  bookId: string;
  refreshKey: number;
  pages?: number | null;
  started?: string;
  statusLabel?: string;
}>();
const emit = defineEmits<{ latest: [value: Progress | null] }>();
const progress = ref<ProgressView | null>(null);
const loading = ref(true);
const error = ref(false);
const showAll = ref(false);
const clearDialog = ref<HTMLDialogElement | null>(null);
const clearTitleId = useId();
const clearDescriptionId = useId();
const clearing = ref(false);
const clearError = ref(false);
const SHORT_HISTORY = 6;
let sequence = 0;
let controller: AbortController | undefined;

async function refresh() {
  const request = ++sequence;
  controller?.abort();
  controller = new AbortController();
  loading.value = true;
  error.value = false;
  try {
    const result = await $fetch<{ data: ProgressView }>(
      `/api/books/${encodeURIComponent(props.bookId)}/progress`,
      { signal: controller.signal },
    );
    if (request === sequence) {
      progress.value = result.data;
      emit('latest', result.data.latest);
    }
  } catch {
    if (request === sequence) error.value = true;
  } finally {
    if (request === sequence) loading.value = false;
  }
}

function confirmClear() {
  clearError.value = false;
  clearDialog.value?.showModal();
}

async function clearProgress() {
  if (clearing.value) return;
  clearing.value = true;
  clearError.value = false;
  try {
    await $fetch(`/api/books/${encodeURIComponent(props.bookId)}/progress`, {
      method: 'DELETE',
    });
    clearDashboardCache();
    if (!clearDialog.value) return;
    clearDialog.value.close();
    showAll.value = false;
    progress.value = null;
    emit('latest', null);
    await refresh();
  } catch {
    clearError.value = true;
  } finally {
    clearing.value = false;
  }
}

function day(value: string, withYear = false) {
  const date = new Date(value.slice(0, 10) + 'T12:00:00');
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleDateString(undefined, {
    month: 'short',
    day: 'numeric',
    ...(withYear ? { year: 'numeric' } : {}),
  });
}
const percentLabel = (value: number) => String(Number(value.toFixed(1)));

const pace = computed(() => {
  const latest = progress.value?.latest;
  if (!latest || !props.started || !props.pages || latest.progressPercent <= 0)
    return null;
  const elapsed =
    Math.round(
      (Date.parse(latest.occurredDate) - Date.parse(props.started)) / 86400000,
    ) + 1;
  const page =
    latest.pageNumber ??
    Math.round((props.pages * latest.progressPercent) / 100);
  if (
    !Number.isFinite(elapsed) ||
    elapsed < 1 ||
    page <= 0 ||
    page > props.pages
  )
    return null;
  const rate = page / elapsed;
  const remaining = Math.ceil((props.pages - page) / rate);
  const finish = new Date(latest.occurredDate + 'T12:00:00');
  finish.setDate(finish.getDate() + remaining);
  return {
    rate: Number(rate.toPrecision(2)),
    elapsed,
    finish: remaining > 0 ? day(formatIso(finish)) : null,
  };
});
function formatIso(date: Date) {
  const m = String(date.getMonth() + 1).padStart(2, '0');
  const d = String(date.getDate()).padStart(2, '0');
  return `${date.getFullYear()}-${m}-${d}`;
}

// Each row shows how far that entry moved past the one before it.
const rows = computed(() => {
  const history = progress.value?.history ?? [];
  return history.map((entry, index) => {
    const previous = history[index + 1];
    let delta = 'started';
    if (previous) {
      delta =
        entry.pageNumber != null && previous.pageNumber != null
          ? signed(entry.pageNumber - previous.pageNumber)
          : signed(
              Number(
                (entry.progressPercent - previous.progressPercent).toFixed(1),
              ),
            ) + '%';
    } else if (progress.value?.hasMore) delta = '';
    return {
      id: entry.id,
      date: day(entry.occurredDate),
      where:
        entry.pageNumber != null
          ? `Page ${entry.pageNumber}`
          : `${percentLabel(entry.progressPercent)}%`,
      delta,
      source:
        entry.source === 'reader'
          ? 'Reader'
          : entry.source === 'status-finished'
            ? 'Marked finished'
            : entry.source === 'manual'
              ? 'Manually logged'
              : '',
    };
  });
});
const visibleRows = computed(() =>
  showAll.value ? rows.value : rows.value.slice(0, SHORT_HISTORY),
);
function signed(value: number) {
  return (value > 0 ? '+' : value < 0 ? '−' : '±') + Math.abs(value);
}

onMounted(() => {
  void refresh();
  window.addEventListener('focus', refresh);
});
watch(
  () => [props.bookId, props.refreshKey],
  () => {
    progress.value = null;
    void refresh();
  },
);
onBeforeUnmount(() => {
  sequence++;
  controller?.abort();
  window.removeEventListener('focus', refresh);
});
</script>

<template>
  <div class="progress-panel">
    <p v-if="loading && !progress" role="status" class="sub">
      Loading progress…
    </p>
    <p v-else-if="error" role="alert" class="error">
      Could not load progress.
      <button type="button" class="retry" @click="refresh">Retry</button>
    </p>
    <template v-else-if="progress">
      <div v-if="progress.latest" class="bigp">
        <span class="sr-only">Latest progress:</span>
        <div class="big">
          {{ percentLabel(progress.latest.progressPercent) }}<small>%</small>
        </div>
        <div>
          <p>
            <template v-if="progress.latest.pageNumber != null"
              >Page <b>{{ progress.latest.pageNumber }}</b
              ><template v-if="pages"> of {{ pages }}</template></template
            ><template v-else
              >Logged {{ day(progress.latest.occurredDate) }}</template
            >
          </p>
          <p v-if="statusLabel" class="sub">
            {{ statusLabel
            }}<template v-if="started"> since {{ day(started) }}</template>
          </p>
        </div>
      </div>
      <slot v-else name="empty"><p class="sub">No pages logged yet.</p></slot>
      <p v-if="pace" class="pace">
        About
        <b>{{ pace.rate }} {{ pace.rate === 1 ? 'page' : 'pages' }} a day</b>
        over {{ pace.elapsed }}
        {{ pace.elapsed === 1 ? 'day' : 'days' }}.<template v-if="pace.finish">
          At that pace you’d finish around <b>{{ pace.finish }}</b
          >.</template
        >
      </p>
    </template>
    <slot name="log" />
    <template v-if="progress && !error">
      <template v-if="rows.length">
        <ol class="hist" aria-label="Progress history">
          <li v-for="row in visibleRows" :key="row.id">
            <span class="d">{{ row.date }}</span>
            <span
              >{{ row.where
              }}<span v-if="row.source" class="src">
                · {{ row.source }}</span
              ></span
            >
            <span class="delta">{{ row.delta }}</span>
          </li>
        </ol>
        <button
          v-if="rows.length > SHORT_HISTORY"
          type="button"
          class="more"
          :aria-expanded="showAll"
          @click="showAll = !showAll"
        >
          {{
            showAll
              ? 'Show fewer entries'
              : progress.hasMore
                ? `Show latest ${rows.length} entries`
                : `Show all ${rows.length} entries`
          }}
        </button>
      </template>
      <div v-if="progress.latest" class="flex flex-wrap gap-x-4">
        <button class="more" type="button" :disabled="loading" @click="refresh">
          Refresh progress
        </button>
        <button class="more" type="button" @click="confirmClear">
          Clear progress
        </button>
      </div>
    </template>
    <dialog
      ref="clearDialog"
      class="m-auto w-[min(28rem,90vw)] rounded-lg border border-(--contrast-border-color) bg-(--bg-color) p-6 text-(--contrast-text-color) backdrop:bg-black/50"
      :aria-labelledby="clearTitleId"
      :aria-describedby="clearDescriptionId"
      @cancel="clearing && $event.preventDefault()"
    >
      <h2 :id="clearTitleId" class="mb-3 text-lg font-semibold">
        Clear reading progress?
      </h2>
      <p :id="clearDescriptionId" class="text-sm">
        This deletes your progress history for this book. You can still resume
        at your saved location.
      </p>
      <p v-if="clearError" role="alert" class="error mt-3 text-sm">
        Could not clear progress. Try again.
      </p>
      <div class="mt-4 flex flex-wrap justify-end gap-2">
        <button
          type="button"
          class="rounded-md px-3 py-2"
          autofocus
          :disabled="clearing"
          @click="clearDialog?.close()"
        >
          Cancel
        </button>
        <button
          type="button"
          class="rounded-md border border-(--contrast-border-color) px-3 py-2 text-(--contrast-error-color)"
          :disabled="clearing"
          @click="clearProgress"
        >
          {{ clearing ? 'Clearing…' : 'Clear progress' }}
        </button>
      </div>
    </dialog>
  </div>
</template>

<style scoped>
.progress-panel {
  display: grid;
  min-width: 0;
}
.sub {
  color: var(--bd-sub, var(--contrast-sub-color));
}
.error {
  color: var(--contrast-error-color);
}
.retry,
.more {
  display: inline;
  padding: 0;
  text-decoration: underline;
  text-underline-offset: 0.2em;
  background: none;
}
.more {
  justify-self: start;
  margin-top: 10px;
  font-size: 0.86rem;
  color: var(--bd-sub, var(--contrast-sub-color));
}
.retry:hover,
.more:hover {
  background: none;
  color: var(--contrast-text-color);
}
.bigp {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 4px 22px;
  align-items: end;
}
.big {
  font-size: clamp(3rem, 6vw, 4.2rem);
  line-height: 0.95;
  letter-spacing: -0.04em;
  font-weight: 680;
  font-variant-numeric: tabular-nums;
}
.big small {
  font-size: 0.42em;
  letter-spacing: -0.02em;
  margin-left: 2px;
  color: var(--bd-sub, var(--contrast-sub-color));
  font-weight: 600;
}
.bigp b,
.pace b {
  font-weight: 650;
  font-variant-numeric: tabular-nums;
}
.pace {
  margin-top: 14px;
  color: var(--bd-sub, var(--contrast-sub-color));
}
.pace b {
  color: var(--contrast-text-color);
}
.hist {
  margin: 22px 0 0;
  padding: 0;
  list-style: none;
  display: grid;
  grid-template-columns: auto auto 1fr;
  gap: 0 18px;
  font-size: 0.92rem;
  max-width: 30rem;
  font-variant-numeric: tabular-nums;
}
.hist li {
  display: contents;
}
.hist li > * {
  padding: 7px 0;
  border-bottom: 1px solid
    color-mix(in srgb, var(--bd-line, var(--sub-alt-color)) 60%, transparent);
}
.hist .d,
.hist .delta,
.hist .src {
  color: var(--bd-sub, var(--contrast-sub-color));
}
.hist .delta {
  text-align: right;
}
@media (max-width: 560px) {
  .bigp {
    grid-template-columns: 1fr;
  }
}
</style>
