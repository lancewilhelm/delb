<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { readResponseError } from '~/utils/responseError';

type MetadataFieldDiff = {
  field: string;
  catalog: string;
  embedded: string;
};

type BookFileMetadataSyncStatus = {
  fileId: string;
  format: string;
  relativePath: string;
  status: 'in_sync' | 'out_of_sync' | 'unreadable' | 'unsupported_format';
  message?: string;
  diffs: MetadataFieldDiff[];
};

type BookFileTask = {
  id: string;
  bookId: string;
  kind: string;
  status: 'queued' | 'running' | 'succeeded' | 'failed';
  error: string | null;
  createdAt: string;
  startedAt: string | null;
  finishedAt: string | null;
  updatedAt: string;
};

type BookMetadataSyncStatus = {
  bookId: string;
  overallStatus:
    | 'in_sync'
    | 'out_of_sync'
    | 'pending'
    | 'failed'
    | 'unsupported_only'
    | 'no_files';
  files: BookFileMetadataSyncStatus[];
  latestTask: BookFileTask | null;
};

type MetadataSyncResponse = {
  success?: boolean;
  data?: BookMetadataSyncStatus;
};

type TriggerMetadataSyncResponse = {
  success?: boolean;
  data?: {
    task?: BookFileTask;
  };
};

const POLL_INTERVAL_MS = 1500;

const FIELD_LABELS: Record<string, string> = {
  title: 'Title',
  authors: 'Authors',
  description: 'Description',
  publisher: 'Publisher',
  published: 'Published',
  language: 'Language',
  subjects: 'Subjects',
  series: 'Series',
  isbn: 'ISBN',
};

const props = defineProps<{
  bookId: string;
  revision: number;
}>();

const syncStatus = ref<BookMetadataSyncStatus | null>(null);
const checking = ref(false);
const submitting = ref(false);
const requestError = ref('');

let pollTimer: ReturnType<typeof setTimeout> | null = null;
let loadGeneration = 0;

const supportedFiles = computed(
  () =>
    syncStatus.value?.files.filter((f) => f.status !== 'unsupported_format') ??
    [],
);
const formatLabel = computed(() => metadataFileLabel(supportedFiles.value));
const syncButtonLabel = computed(() =>
  supportedFiles.value.length === 1
    ? 'Sync metadata to file'
    : 'Sync metadata to files',
);

const isTaskActive = computed(() => {
  const st = syncStatus.value?.latestTask?.status;
  return st === 'queued' || st === 'running';
});

const filesWithDiffs = computed(() =>
  supportedFiles.value.filter((file) => file.diffs.length > 0),
);
const diffFormatLabel = computed(() => metadataFileLabel(filesWithDiffs.value));
const differingFieldNames = computed(() => [
  ...new Set(
    filesWithDiffs.value.flatMap((file) =>
      file.diffs.map((diff) => fieldLabel(diff.field).toLowerCase()),
    ),
  ),
]);

const unsupportedFormats = computed(() => {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const f of syncStatus.value?.files ?? []) {
    if (f.status !== 'unsupported_format') continue;
    const fmt = f.format.trim().toUpperCase();
    if (!fmt || seen.has(fmt)) continue;
    seen.add(fmt);
    out.push(fmt);
  }
  return out;
});

const failureMessage = computed(() => {
  const taskErr = syncStatus.value?.latestTask?.error;
  if (taskErr) return taskErr;
  const unreadable = (syncStatus.value?.files ?? []).find(
    (f) => f.status === 'unreadable' && f.message,
  );
  if (unreadable?.message) return unreadable.message;
  return 'Book file metadata update failed.';
});

const showSection = computed(() => {
  if (requestError.value !== '') return true;
  if (!syncStatus.value) return false;
  return syncStatus.value.overallStatus !== 'no_files';
});

function metadataFileLabel(files: BookFileMetadataSyncStatus[]): string {
  const formats = new Set(files.map((f) => f.format.trim().toUpperCase()));
  return formats.size === 1 ? ([...formats][0] ?? 'Book file') : 'Book file';
}

function fieldLabel(field: string): string {
  return FIELD_LABELS[field] ?? field;
}

function clearPollTimer() {
  if (pollTimer !== null) {
    clearTimeout(pollTimer);
    pollTimer = null;
  }
}

function schedulePoll(generation: number) {
  clearPollTimer();
  pollTimer = setTimeout(() => {
    pollTimer = null;
    void fetchMetadataSync(generation, true);
  }, POLL_INTERVAL_MS);
}

async function fetchMetadataSync(
  generation = loadGeneration,
  fromPoll = false,
) {
  const currentBookId = props.bookId;
  if (!currentBookId) return;
  if (!fromPoll) {
    checking.value = true;
  }
  try {
    const res = await fetch(
      `/api/books/${encodeURIComponent(currentBookId)}/metadata-sync`,
      { cache: 'no-store' },
    );
    if (generation !== loadGeneration || props.bookId !== currentBookId) return;
    if (!res.ok) return;

    const json = (await res
      .json()
      .catch(() => null)) as MetadataSyncResponse | null;
    if (generation !== loadGeneration || props.bookId !== currentBookId) return;

    const next = json?.data ?? null;
    syncStatus.value = next;

    const taskStatus = next?.latestTask?.status;
    if (taskStatus === 'queued' || taskStatus === 'running') {
      schedulePoll(generation);
    } else {
      clearPollTimer();
    }
  } catch {
    if (
      generation === loadGeneration &&
      props.bookId === currentBookId &&
      isTaskActive.value
    ) {
      schedulePoll(generation);
    }
  } finally {
    if (!fromPoll && generation === loadGeneration) {
      checking.value = false;
    }
  }
}

async function triggerSync() {
  const currentBookId = props.bookId;
  if (
    !currentBookId ||
    supportedFiles.value.length === 0 ||
    submitting.value ||
    isTaskActive.value
  ) {
    return;
  }

  submitting.value = true;
  requestError.value = '';
  const generation = loadGeneration;
  try {
    const res = await fetch(
      `/api/books/${encodeURIComponent(currentBookId)}/metadata-sync`,
      { method: 'POST' },
    );
    if (generation !== loadGeneration || props.bookId !== currentBookId) return;

    if (!res.ok) {
      throw new Error(
        await readResponseError(res, 'Could not start file metadata sync.'),
      );
    }

    const json = (await res
      .json()
      .catch(() => null)) as TriggerMetadataSyncResponse | null;
    if (generation !== loadGeneration || props.bookId !== currentBookId) return;

    if (json?.data?.task && syncStatus.value) {
      syncStatus.value = {
        ...syncStatus.value,
        overallStatus: 'pending',
        latestTask: json.data.task,
      };
    }
    schedulePoll(generation);
  } catch (e) {
    requestError.value =
      e instanceof Error ? e.message : 'Could not start file metadata sync.';
  } finally {
    submitting.value = false;
  }
}

watch(
  () => [props.bookId, props.revision],
  ([nextBookId], [prevBookId]) => {
    clearPollTimer();
    loadGeneration += 1;
    if (nextBookId !== prevBookId) {
      syncStatus.value = null;
      requestError.value = '';
    }
    void fetchMetadataSync(loadGeneration);
  },
);

onMounted(() => {
  void fetchMetadataSync(loadGeneration);
});

onBeforeUnmount(() => {
  clearPollTimer();
  loadGeneration += 1;
});
</script>

<template>
  <div v-if="showSection" class="metadata-sync">
    <p
      v-if="isTaskActive"
      class="bd-sub sync-status"
      role="status"
      aria-live="polite"
    >
      {{
        syncStatus?.latestTask?.status === 'queued'
          ? 'Queued to sync file metadata…'
          : 'Syncing file metadata…'
      }}
    </p>

    <div
      v-else-if="syncStatus?.overallStatus === 'in_sync'"
      class="bd-row sync-row"
    >
      <p class="bd-sub sync-status" role="status" aria-live="polite">
        {{ formatLabel }} metadata matches the catalog.
      </p>
      <button
        type="button"
        class="bd-btn quiet small"
        :disabled="checking"
        @click="fetchMetadataSync()"
      >
        <Icon name="lucide:refresh-cw" aria-hidden="true" />
        {{ checking ? 'Checking…' : 'Check metadata' }}
      </button>
    </div>

    <div
      v-else-if="syncStatus?.overallStatus === 'out_of_sync'"
      class="sync-block"
    >
      <div class="bd-row sync-row">
        <p class="bd-sub sync-status" role="status" aria-live="polite">
          {{ diffFormatLabel }} metadata differs from the catalog<template
            v-if="differingFieldNames.length"
          >
            ({{ differingFieldNames.join(', ') }})</template
          >.
        </p>
        <button
          v-if="supportedFiles.length"
          type="button"
          class="bd-btn line small"
          :disabled="submitting"
          @click="triggerSync"
        >
          <Icon name="lucide:refresh-cw" aria-hidden="true" />
          {{ submitting ? 'Starting…' : syncButtonLabel }}
        </button>
      </div>
    </div>

    <div
      v-else-if="syncStatus?.overallStatus === 'failed'"
      class="bd-row sync-row"
    >
      <p role="alert" class="bd-error">
        {{ failureMessage }}
      </p>
      <button
        v-if="supportedFiles.length"
        type="button"
        class="bd-btn quiet small"
        :disabled="submitting"
        @click="triggerSync"
      >
        <Icon name="lucide:rotate-cw" aria-hidden="true" />
        Retry
      </button>
    </div>

    <details
      v-if="!isTaskActive && filesWithDiffs.length > 0"
      class="sync-details"
    >
      <summary class="bd-sub sync-summary">Catalog vs. File</summary>
      <div
        v-for="file in filesWithDiffs"
        :key="file.fileId"
        class="sync-file-diffs"
      >
        <p v-if="supportedFiles.length > 1" class="bd-sub">
          {{ file.format.toUpperCase() }}
        </p>
        <dl class="sync-diff-list">
          <div
            v-for="diff in file.diffs"
            :key="diff.field"
            class="sync-diff-item"
          >
            <dt class="sync-diff-field">{{ fieldLabel(diff.field) }}</dt>
            <dd class="sync-diff-values">
              <div>
                <span class="sync-diff-label">Catalog:</span>
                <span>{{ diff.catalog || '(empty)' }}</span>
              </div>
              <div>
                <span class="sync-diff-label">File:</span>
                <span>{{ diff.embedded || '(empty)' }}</span>
              </div>
            </dd>
          </div>
        </dl>
      </div>
    </details>

    <p v-if="unsupportedFormats.length > 0" class="bd-sub sync-unsupported">
      Automatic metadata writing is unavailable for
      {{ unsupportedFormats.join(', ') }}.
    </p>

    <p v-if="requestError" role="alert" class="bd-error">{{ requestError }}</p>
  </div>
</template>

<style scoped>
.metadata-sync {
  display: grid;
  gap: 6px;
}
.sync-block {
  display: grid;
  gap: 6px;
}
.sync-row {
  align-items: center;
}
.sync-status {
  font-size: 0.875rem;
}
.sync-unsupported {
  font-size: 0.8125rem;
  opacity: 0.8;
}
.sync-details {
  font-size: 0.8125rem;
}
.sync-summary {
  cursor: pointer;
  user-select: none;
}
.sync-file-diffs {
  margin-top: 6px;
}
.sync-diff-list {
  display: grid;
  gap: 6px;
  margin-top: 6px;
  padding-left: 10px;
  border-left: 2px solid var(--contrast-border-color);
}
.sync-diff-item {
  display: grid;
  gap: 2px;
}
.sync-diff-field {
  font-weight: 600;
}
.sync-diff-values {
  margin: 0;
  display: grid;
  gap: 2px;
  overflow-wrap: anywhere;
}
.sync-diff-label {
  opacity: 0.7;
  margin-right: 4px;
}
</style>
