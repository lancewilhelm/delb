<script setup lang="ts">
import { formatLocalYmd } from '~/utils/dateInput';
import { $fetch } from '~/utils/apiFetch';
import { clearDashboardCache } from '~/utils/dashboardCache';
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  useId,
  watch,
} from 'vue';
import BookProgressLog from './BookProgressLog.vue';

type Progress = {
  progressPercent: number;
  pageNumber: number | null;
  source: string;
  occurredDate: string;
};
type HistoryEntry = Progress & { id: string };
type ProgressView = {
  latest: Progress | null;
  history: HistoryEntry[];
  hasMore: boolean;
};
type HistoryAction =
  | { kind: 'edit'; entry: HistoryEntry }
  | { kind: 'delete'; entry: HistoryEntry };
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
const historyAction = ref<HistoryAction | null>(null);
const historyList = ref<HTMLOListElement | null>(null);
const deleting = ref(false);
const deleteError = ref(false);
let actionTrigger: HTMLButtonElement | undefined;
const SHORT_HISTORY = 6;
const SOURCE_LABELS = new Map([
  ['kosync', 'KOReader'],
  ['reader', 'Reader'],
  ['status-finished', 'Marked finished'],
  ['status-finished-before', 'Marked finished'],
  ['status-started', 'Started again'],
  ['manual', 'Manually logged'],
]);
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
      if (
        historyAction.value &&
        !visibleRows.value.some(
          ({ entry }) => entry.id === historyAction.value?.entry.id,
        )
      )
        historyAction.value = null;
    }
  } catch {
    if (request === sequence) error.value = true;
  } finally {
    if (request === sequence) loading.value = false;
  }
}

function openHistoryAction(action: HistoryAction, event: MouseEvent) {
  actionTrigger =
    event.currentTarget instanceof HTMLButtonElement
      ? event.currentTarget
      : undefined;
  historyAction.value = action;
  deleteError.value = false;
  if (action.kind === 'delete')
    void nextTick(() =>
      historyList.value
        ?.querySelector<HTMLButtonElement>('[data-cancel-delete]')
        ?.focus(),
    );
}

async function closeHistoryAction() {
  historyAction.value = null;
  await nextTick();
  actionTrigger?.focus();
}

async function historyChanged() {
  clearDashboardCache();
  historyAction.value = null;
  await refresh();
  if (actionTrigger?.isConnected) actionTrigger.focus();
  else historyList.value?.focus();
}

async function deleteHistoryEntry(entry: HistoryEntry) {
  if (deleting.value) return;
  deleting.value = true;
  deleteError.value = false;
  try {
    await $fetch(
      `/api/books/${encodeURIComponent(props.bookId)}/progress-logs/${encodeURIComponent(entry.id)}`,
      { method: 'DELETE' },
    );
    await historyChanged();
  } catch {
    deleteError.value = true;
  } finally {
    deleting.value = false;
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
    finish: remaining > 0 ? day(formatLocalYmd(finish)) : null,
  };
});
// Each row shows how far that entry moved past the one before it.
const rows = computed(() => {
  const history = progress.value?.history ?? [];
  return history.map((entry, index) => {
    const previous = history[index + 1];
    let delta = 'started';
    if (entry.source === 'status-started') delta = '';
    else if (previous) {
      delta =
        entry.pageNumber != null && previous.pageNumber != null
          ? signed(entry.pageNumber - previous.pageNumber)
          : signed(
              Number(
                (entry.progressPercent - previous.progressPercent).toFixed(1),
              ),
            ) + '%';
    } else if (progress.value?.hasMore) delta = '';
    const action =
      historyAction.value?.entry.id === entry.id
        ? historyAction.value.kind
        : null;
    return {
      entry,
      editing: action === 'edit',
      confirmingDelete: action === 'delete',
      date: day(
        entry.occurredDate,
        !entry.occurredDate.startsWith(`${new Date().getFullYear()}-`),
      ),
      where:
        entry.pageNumber != null
          ? `Page ${entry.pageNumber}`
          : `${percentLabel(entry.progressPercent)}%`,
      delta,
      source: SOURCE_LABELS.get(entry.source) ?? '',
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
      <div v-if="progress.latest" class="history-header">
        <h2>Progress history</h2>
        <div class="history-tools">
          <button
            class="history-action"
            type="button"
            aria-label="Refresh progress"
            title="Refresh progress"
            :disabled="loading || historyAction !== null"
            @click="refresh"
          >
            <Icon name="lucide:refresh-cw" aria-hidden="true" />
          </button>
          <button
            class="history-clear"
            type="button"
            :disabled="historyAction !== null"
            @click="confirmClear"
          >
            Clear progress
          </button>
        </div>
      </div>
      <template v-if="rows.length">
        <ol
          ref="historyList"
          class="hist"
          aria-label="Progress history"
          tabindex="-1"
        >
          <li
            v-for="row in visibleRows"
            :key="row.entry.id"
            class="history-row"
          >
            <div v-show="!row.editing" class="history-summary">
              <time class="d" :datetime="row.entry.occurredDate">{{
                row.date
              }}</time>
              <span
                >{{ row.where
                }}<span v-if="row.source" class="src">{{
                  row.source
                }}</span></span
              >
              <div
                class="history-actions"
                :role="row.confirmingDelete ? 'group' : undefined"
                :aria-label="
                  row.confirmingDelete
                    ? 'Delete this progress entry?'
                    : undefined
                "
                :aria-busy="row.confirmingDelete && deleting ? true : undefined"
                @keydown.esc="
                  row.confirmingDelete && !deleting && closeHistoryAction()
                "
              >
                <button
                  type="button"
                  class="history-action"
                  :title="
                    row.confirmingDelete ? 'Cancel deletion' : 'Edit entry'
                  "
                  :aria-label="
                    row.confirmingDelete
                      ? 'Cancel deletion'
                      : `Edit progress entry for ${row.where} on ${row.date}`
                  "
                  :data-cancel-delete="row.confirmingDelete ? '' : undefined"
                  :disabled="
                    row.confirmingDelete ? deleting : historyAction !== null
                  "
                  @click="
                    row.confirmingDelete
                      ? closeHistoryAction()
                      : openHistoryAction(
                          { kind: 'edit', entry: row.entry },
                          $event,
                        )
                  "
                >
                  <Icon
                    :name="row.confirmingDelete ? 'lucide:x' : 'lucide:pencil'"
                    aria-hidden="true"
                  />
                </button>
                <button
                  type="button"
                  class="history-action"
                  :class="{ 'confirm-delete': row.confirmingDelete }"
                  :title="
                    row.confirmingDelete ? 'Confirm deletion' : 'Delete entry'
                  "
                  :aria-label="
                    row.confirmingDelete
                      ? 'Confirm deletion'
                      : `Delete progress entry for ${row.where} on ${row.date}`
                  "
                  :disabled="
                    row.confirmingDelete ? deleting : historyAction !== null
                  "
                  @click="
                    row.confirmingDelete
                      ? deleteHistoryEntry(row.entry)
                      : openHistoryAction(
                          { kind: 'delete', entry: row.entry },
                          $event,
                        )
                  "
                >
                  <Icon
                    v-if="row.confirmingDelete && deleting"
                    name="lucide:loader-circle"
                    class="animate-spin"
                    aria-hidden="true"
                  />
                  <Icon
                    v-else
                    :name="
                      row.confirmingDelete ? 'lucide:check' : 'lucide:trash-2'
                    "
                    aria-hidden="true"
                  />
                </button>
              </div>
              <span class="delta">{{ row.delta }}</span>
            </div>
            <BookProgressLog
              v-if="row.editing"
              :book-id="bookId"
              :pages="pages"
              :entry="row.entry"
              @logged="historyChanged"
              @cancel="closeHistoryAction"
            />
            <p
              v-if="row.confirmingDelete && deleteError"
              role="alert"
              class="error pb-2"
            >
              Could not delete progress. Try again.
            </p>
          </li>
        </ol>
        <button
          v-if="rows.length > SHORT_HISTORY"
          type="button"
          class="more"
          :aria-expanded="showAll"
          :disabled="historyAction !== null"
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
.history-clear,
.more {
  display: inline;
  padding: 0;
  text-decoration: underline;
  text-underline-offset: 0.2em;
  background: none;
}
.more,
.history-clear {
  font-size: 0.86rem;
  color: var(--contrast-text-color);
}
.more {
  justify-self: start;
  margin-top: 10px;
}
.retry:hover,
.history-clear:hover,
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
.history-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 4px 12px;
  margin-top: 18px;
  border-bottom: 1px solid var(--bd-line, var(--contrast-border-color));
}
.history-header h2 {
  font-size: 0.95rem;
  font-weight: 650;
}
.history-tools {
  display: flex;
  align-items: center;
  gap: 6px;
}
.history-clear {
  min-block-size: 36px;
}
.hist {
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: 0.92rem;
  font-variant-numeric: tabular-nums;
}
.history-row {
  border-bottom: 1px solid
    color-mix(in srgb, var(--bd-line, var(--sub-alt-color)) 60%, transparent);
}
.history-summary {
  display: grid;
  grid-template-columns: 3.7rem minmax(0, 1fr) auto minmax(3.5rem, max-content);
  align-items: center;
  gap: 0 12px;
  min-height: 42px;
}
.history-actions {
  display: flex;
  gap: 6px;
}
:deep(.history-action) {
  display: grid;
  place-items: center;
  inline-size: 36px;
  min-block-size: 36px;
  padding: 0;
  border-radius: 6px;
  background: none;
  color: var(--contrast-text-color);
  font-size: 1.125rem;
}
:deep(.history-action:hover:not(:disabled)) {
  background: var(--bd-raised, var(--sub-alt-color));
}
.history-action.confirm-delete {
  background: color-mix(
    in srgb,
    var(--contrast-error-color) 24%,
    var(--bd-raised, var(--bg-color))
  );
}
.history-action.confirm-delete:hover:not(:disabled) {
  background: color-mix(
    in srgb,
    var(--contrast-error-color) 36%,
    var(--bd-raised, var(--bg-color))
  );
}
@media (hover: hover) and (pointer: fine) {
  .history-row:not(:hover):not(:focus-within)
    .history-actions:not([role='group'])
    .history-action {
    opacity: 0;
  }
}
.hist .d,
.hist .delta,
.hist .src {
  color: var(--bd-sub, var(--contrast-sub-color));
}
.hist .delta {
  text-align: right;
}
.hist .src::before {
  content: ' · ';
  white-space: pre;
}
@media (max-width: 560px) {
  .bigp {
    grid-template-columns: 1fr;
  }
}
@media (max-width: 430px) {
  .history-summary {
    grid-template-columns: 3.3rem minmax(0, 1fr) auto minmax(
        3.5rem,
        max-content
      );
    column-gap: 8px;
  }
  .hist .src {
    display: block;
    font-size: 0.8rem;
  }
  .hist .src::before {
    content: none;
  }
}
</style>
