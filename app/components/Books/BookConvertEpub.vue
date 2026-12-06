<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import UiConfirmDialog from '~/components/ui/UiConfirmDialog.vue';
import { readResponseError } from '~/utils/responseError';

type BookFileItem = {
  id: string;
  format: string;
  relativePath?: string;
  downloadName?: string;
};

type BookFileTask = {
  id: string;
  bookId: string;
  kind: string;
  sourceFileId: string | null;
  targetFormat: string | null;
  replaceExisting: boolean;
  status: 'queued' | 'running' | 'succeeded' | 'failed';
  error: string | null;
  requestedBy: string | null;
  createdAt: string;
  startedAt: string | null;
  finishedAt: string | null;
  updatedAt: string;
};

type FileTasksResponse = {
  success?: boolean;
  data?: {
    latestConversion?: BookFileTask | null;
    tasks?: BookFileTask[];
  };
};

type CreateConversionResponse = {
  success?: boolean;
  data?: {
    task?: BookFileTask;
    code?: string;
  };
  message?: string;
  statusMessage?: string;
};

const POLL_INTERVAL_MS = 1500;
const REPLACE_EPUB_CONFIRM_MESSAGE =
  'Replacing the existing EPUB clears exact saved reading positions for all readers. Reading status and progress history stay intact.';

const props = defineProps<{
  bookId: string;
  files: BookFileItem[];
  canEdit: boolean;
}>();

const emit = defineEmits<{ converted: [] }>();

const latestConversion = ref<BookFileTask | null>(null);
const selectedSourceId = ref('');
const submitting = ref(false);
const requestError = ref('');
const confirmOpen = ref(false);
const pendingSourceId = ref('');

let pollTimer: ReturnType<typeof setTimeout> | null = null;
let loadGeneration = 0;

const convertibleFiles = computed(() =>
  props.files
    .filter((f) => {
      const fmt = f.format.trim().toLowerCase();
      return fmt === 'azw3' || fmt === 'mobi';
    })
    .sort((a, b) => {
      const aFmt = a.format.trim().toLowerCase();
      const bFmt = b.format.trim().toLowerCase();
      if (aFmt !== bFmt) return aFmt === 'azw3' ? -1 : 1;
      return a.id.localeCompare(b.id);
    }),
);

const hasEpub = computed(() =>
  props.files.some((f) => f.format.trim().toLowerCase() === 'epub'),
);

const isActive = computed(() => {
  const status = latestConversion.value?.status;
  return status === 'queued' || status === 'running';
});

const retrySourceId = computed(() => {
  const lastId = latestConversion.value?.sourceFileId;
  if (lastId && convertibleFiles.value.some((f) => f.id === lastId)) {
    return lastId;
  }
  return selectedSourceId.value || convertibleFiles.value[0]?.id || '';
});

const showSection = computed(
  () =>
    (props.canEdit && convertibleFiles.value.length > 0) ||
    latestConversion.value !== null ||
    requestError.value !== '',
);

watch(
  convertibleFiles,
  (list) => {
    if (!list.length) {
      selectedSourceId.value = '';
      return;
    }
    if (!list.some((f) => f.id === selectedSourceId.value)) {
      selectedSourceId.value = list[0]?.id ?? '';
    }
  },
  { immediate: true },
);

function fileOptionLabel(file: BookFileItem): string {
  const fmt = file.format.trim().toUpperCase();
  const name =
    file.downloadName ?? file.relativePath?.split('/').pop() ?? file.id;
  return `${fmt} — ${name}`;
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
    void fetchFileTasks(generation);
  }, POLL_INTERVAL_MS);
}

async function fetchFileTasks(generation = loadGeneration) {
  const currentBookId = props.bookId;
  if (!currentBookId) return;
  try {
    const res = await fetch(
      `/api/books/${encodeURIComponent(currentBookId)}/file-tasks`,
      { cache: 'no-store' },
    );
    if (generation !== loadGeneration || props.bookId !== currentBookId) return;
    if (!res.ok) return;

    const json = (await res
      .json()
      .catch(() => null)) as FileTasksResponse | null;
    if (generation !== loadGeneration || props.bookId !== currentBookId) return;

    const prevStatus = latestConversion.value?.status ?? null;
    const nextTask = json?.data?.latestConversion ?? null;
    latestConversion.value = nextTask;

    if (
      (prevStatus === 'queued' || prevStatus === 'running') &&
      nextTask?.status === 'succeeded'
    ) {
      emit('converted');
    }

    if (nextTask?.status === 'queued' || nextTask?.status === 'running') {
      schedulePoll(generation);
    } else {
      clearPollTimer();
    }
  } catch {
    if (
      generation === loadGeneration &&
      props.bookId === currentBookId &&
      isActive.value
    ) {
      schedulePoll(generation);
    }
  }
}

function requestConvert(sourceId: string) {
  if (!props.canEdit || !sourceId || submitting.value || isActive.value) return;
  requestError.value = '';
  if (hasEpub.value) {
    pendingSourceId.value = sourceId;
    confirmOpen.value = true;
    return;
  }
  void submitConversion(sourceId, false);
}

function cancelReplaceConfirm() {
  if (submitting.value) return;
  confirmOpen.value = false;
  pendingSourceId.value = '';
}

async function confirmReplace() {
  const sourceId = pendingSourceId.value;
  if (!sourceId) return;
  await submitConversion(sourceId, true);
}

async function submitConversion(
  sourceFileId: string,
  replaceExisting: boolean,
) {
  const currentBookId = props.bookId;
  if (!currentBookId || submitting.value) return;

  submitting.value = true;
  requestError.value = '';
  const generation = loadGeneration;
  try {
    const res = await fetch(
      `/api/books/${encodeURIComponent(currentBookId)}/conversions`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ sourceFileId, replaceExisting }),
      },
    );
    if (generation !== loadGeneration || props.bookId !== currentBookId) return;

    if (res.status === 409) {
      const body = (await res
        .json()
        .catch(() => null)) as CreateConversionResponse | null;
      const code = body?.data?.code;
      if (code === 'epub_exists' && !replaceExisting) {
        pendingSourceId.value = sourceFileId;
        confirmOpen.value = true;
        return;
      }
      if (code === 'conversion_in_progress') {
        confirmOpen.value = false;
        pendingSourceId.value = '';
        await fetchFileTasks(generation);
        return;
      }
      throw new Error(
        body?.message ||
          body?.statusMessage ||
          'Could not start EPUB conversion.',
      );
    }

    if (!res.ok) {
      throw new Error(
        await readResponseError(res, 'Could not start EPUB conversion.'),
      );
    }

    const json = (await res
      .json()
      .catch(() => null)) as CreateConversionResponse | null;
    if (generation !== loadGeneration || props.bookId !== currentBookId) return;

    confirmOpen.value = false;
    pendingSourceId.value = '';
    if (json?.data?.task) {
      latestConversion.value = json.data.task;
    }
    schedulePoll(generation);
  } catch (e) {
    confirmOpen.value = false;
    pendingSourceId.value = '';
    requestError.value =
      e instanceof Error ? e.message : 'Could not start EPUB conversion.';
  } finally {
    submitting.value = false;
  }
}

watch(
  () => props.bookId,
  () => {
    clearPollTimer();
    loadGeneration += 1;
    latestConversion.value = null;
    requestError.value = '';
    confirmOpen.value = false;
    pendingSourceId.value = '';
    void fetchFileTasks(loadGeneration);
  },
);

onMounted(() => {
  void fetchFileTasks(loadGeneration);
});

onBeforeUnmount(() => {
  clearPollTimer();
  loadGeneration += 1;
});
</script>

<template>
  <div v-if="showSection" class="convert-epub">
    <div
      v-if="
        canEdit &&
        convertibleFiles.length > 0 &&
        !isActive &&
        (latestConversion?.status !== 'failed' || convertibleFiles.length > 1)
      "
      class="bd-row"
    >
      <select
        v-if="convertibleFiles.length > 1"
        v-model="selectedSourceId"
        class="bd-select convert-select"
        aria-label="Source file to convert to EPUB"
        :disabled="submitting"
      >
        <option
          v-for="file in convertibleFiles"
          :key="file.id"
          :value="file.id"
        >
          {{ fileOptionLabel(file) }}
        </option>
      </select>
      <button
        type="button"
        class="bd-btn line small"
        :disabled="submitting || !selectedSourceId"
        @click="requestConvert(selectedSourceId)"
      >
        <Icon name="lucide:refresh-cw" aria-hidden="true" />
        {{ submitting ? 'Starting…' : 'Convert to EPUB' }}
      </button>
    </div>

    <p
      v-if="latestConversion?.status === 'queued'"
      class="bd-sub convert-status"
      role="status"
      aria-live="polite"
    >
      Queued for EPUB conversion…
    </p>

    <p
      v-else-if="latestConversion?.status === 'running'"
      class="bd-sub convert-status"
      role="status"
      aria-live="polite"
    >
      Converting to EPUB…
    </p>

    <p
      v-else-if="latestConversion?.status === 'succeeded'"
      class="bd-sub convert-status"
      role="status"
      aria-live="polite"
    >
      EPUB ready.
    </p>

    <div
      v-else-if="latestConversion?.status === 'failed'"
      class="bd-row convert-failed"
    >
      <p role="alert" class="bd-error">
        {{ latestConversion.error || 'EPUB conversion failed.' }}
      </p>
      <button
        v-if="canEdit && retrySourceId"
        type="button"
        class="bd-btn quiet small"
        :disabled="submitting"
        @click="requestConvert(retrySourceId)"
      >
        <Icon name="lucide:rotate-cw" aria-hidden="true" />
        Retry
      </button>
    </div>

    <p v-if="requestError" role="alert" class="bd-error">{{ requestError }}</p>

    <UiConfirmDialog
      :open="confirmOpen"
      title="Replace existing EPUB?"
      :message="REPLACE_EPUB_CONFIRM_MESSAGE"
      confirm-label="Replace EPUB"
      tone="danger"
      :busy="submitting"
      @confirm="confirmReplace"
      @cancel="cancelReplaceConfirm"
    />
  </div>
</template>

<style scoped>
.convert-epub {
  display: grid;
  gap: 8px;
}
.convert-select {
  font-size: 0.84375rem;
  min-height: 34px;
  padding: 5px 10px;
}
.convert-status {
  font-size: 0.875rem;
}
.convert-failed {
  align-items: center;
}
</style>
