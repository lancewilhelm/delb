<script setup lang="ts">
import BookMergeModal from '~/components/Books/BookMergeModal.vue';
import UiCheckbox from '~/components/ui/UiCheckbox.vue';
import { $fetch } from '~/utils/apiFetch';
import {
  formatBulkConversionSummary,
  type BulkConversionSummary,
} from '~/utils/bulkConversionSummary';
import { ref } from 'vue';
import SettingsUIGroup from '~/components/Settings/UI/SettingsUIGroup.vue';
// Admin Library Management (Calibre migration)
//
// Assumptions:
// - Calibre library is mounted at Delb's `calibre/` folder
// - Calibre metadata DB exists at `calibre/metadata.db`
// - Server endpoint exists: POST /api/settings/admin/calibre
//
// This UI intentionally stays lightweight and reports the server summary.
defineOptions({ name: 'SettingsAdminLibrary' });

type HealthMode = 'quick' | 'deep';
type HealthStatus = 'ok' | 'warn' | 'error';

type HealthCheckResult = {
  id: string;
  name: string;
  status: HealthStatus;
  message: string;
  howToFix?: string;
  meta?: Record<string, unknown>;
  sample?: Array<Record<string, unknown>>;
};

type HealthReport = {
  mode: HealthMode;
  startedAt: string;
  finishedAt: string;
  overall: HealthStatus;
  results: HealthCheckResult[];
};

type BulkMetadataSyncSummary = {
  scanned: number;
  outOfSync: number;
  queued: number;
  inSync: number;
  unreadable: number;
};

type ImportSummary = {
  action: 'import';
  dryRun: boolean;
  libraryRoot: string;
  calibreDbPath: string;

  scanned: {
    // entity counts
    calibreBooks: number;
    calibreAuthors: number;
    calibreTags: number;
    calibrePublishers: number;
    calibreSeries: number;

    // link counts (join tables)
    calibreBookAuthorLinks: number;
    calibreBookTagLinks: number;
    calibreBookPublisherLinks: number;
    calibreBookSeriesLinks: number;

    // other
    calibreIdentifiers: number;
    calibreFormatFilesFromDb: number;
  };

  results: {
    booksCreated: number;
    booksUpdated: number;
    filesUpserted: number;

    // entity creates/resolution
    authorsCreated: number;
    tagsCreated: number;
    publishersCreated: number;
    seriesCreated: number;

    // per-book links/upserts
    identifiersUpserted: number;
    bookAuthorLinksUpserted: number;
    bookTagLinksUpserted: number;
    bookPublisherLinksUpserted: number;
    bookSeriesLinksUpserted: number;

    coverCandidatesFound: number;
    coverPathsSet: number;
    bookPathsMissingInCalibre: number;
    filesDiscoveredByDirScan: number;
    warnings: string[];
  };
};

type OperationResponse<T> =
  { success: true; data: T } | { success: false; message?: string };

function readOperationResponse<T>(
  response: OperationResponse<T> | null | undefined,
  fallback: string,
): { data: T } | { error: string } {
  if (response?.success === true) return { data: response.data };
  return { error: response?.message || fallback };
}

function operationErrorMessage(error: unknown): string {
  const e = error as {
    data?: { message?: string };
    statusMessage?: string;
    message?: string;
  };
  return (
    e?.data?.message || e?.statusMessage || e?.message || 'Unexpected error'
  );
}

const runBusy = ref(false);
const scannedCalibreRelations = [
  ['authors', 'calibreAuthors', 'calibreBookAuthorLinks'],
  ['tags', 'calibreTags', 'calibreBookTagLinks'],
  ['publishers', 'calibrePublishers', 'calibreBookPublisherLinks'],
  ['series', 'calibreSeries', 'calibreBookSeriesLinks'],
] as const;

const importedCalibreRelations = [
  ['authors', 'authorsCreated', 'bookAuthorLinksUpserted'],
  ['tags', 'tagsCreated', 'bookTagLinksUpserted'],
  ['publishers', 'publishersCreated', 'bookPublisherLinksUpserted'],
  ['series', 'seriesCreated', 'bookSeriesLinksUpserted'],
] as const;

const lastResult = ref<ImportSummary | null>(null);
const errorMessage = ref<string | null>(null);

const importDryRun = ref(false);

const healthBusy = ref(false);
const healthReport = ref<HealthReport | null>(null);
const healthErrorMessage = ref<string | null>(null);

const mergeBookIds = ref<string[]>([]);
const mergedBookIds = ref(new Set<string>());

function duplicateTitle(value: unknown, fallback: string) {
  if (
    typeof value === 'object' &&
    value !== null &&
    'title' in value &&
    typeof value.title === 'string' &&
    value.title.trim()
  ) {
    return value.title;
  }
  return fallback;
}

function duplicateGroups(check: HealthCheckResult) {
  if (
    check.id !== 'identifiers.duplicates' &&
    check.id !== 'duplicates.fuzzy-title-author'
  )
    return [];
  return (check.sample ?? []).flatMap((sample) => {
    if (!Array.isArray(sample.bookIds)) return [];
    const ids = [
      ...new Set(
        sample.bookIds.filter(
          (id): id is string => typeof id === 'string' && Boolean(id.trim()),
        ),
      ),
    ];
    if (ids.length < 2 || ids.some((id) => mergedBookIds.value.has(id)))
      return [];
    const label =
      check.id === 'identifiers.duplicates'
        ? [sample.type, sample.value]
            .filter((part) => typeof part === 'string')
            .join(' ')
        : [
            duplicateTitle(sample.a, 'First book'),
            duplicateTitle(sample.b, 'Second book'),
          ].join(' / ');
    return [{ ids, label }];
  });
}

function finishMerge(payload: { mergedBookIds: string[] }) {
  mergeBookIds.value = [];
  for (const id of payload.mergedBookIds) mergedBookIds.value.add(id);
  if (healthReport.value) void runHealthChecks(healthReport.value.mode);
}

const metadataSyncBusy = ref(false);
const metadataSyncMessage = ref<string | null>(null);
const metadataSyncError = ref<string | null>(null);

const conversionBusy = ref(false);
const conversionMessage = ref('');
const conversionError = ref('');

async function runBulkConversion() {
  if (conversionBusy.value) return;
  conversionBusy.value = true;
  conversionMessage.value = '';
  conversionError.value = '';
  try {
    const res = await $fetch<OperationResponse<BulkConversionSummary>>(
      '/api/settings/admin/convert-epub',
      { method: 'POST', body: {} },
    );
    const result = readOperationResponse(
      res,
      'Failed to queue EPUB conversions',
    );
    if ('error' in result) {
      conversionError.value = result.error;
      return;
    }
    conversionMessage.value = formatBulkConversionSummary(result.data);
  } catch (err) {
    conversionError.value = operationErrorMessage(err);
  } finally {
    conversionBusy.value = false;
  }
}

function metadataOutOfSyncCount(check: HealthCheckResult): number {
  if (check.id !== 'epub.metadata-out-of-sync') return 0;
  const raw = check.meta?.outOfSync;
  return typeof raw === 'number' && Number.isFinite(raw) ? raw : 0;
}

function formatNumber(n: unknown): string {
  return typeof n === 'number' ? n.toLocaleString() : '—';
}

function statusClass(status: HealthStatus): string {
  return status === 'error'
    ? 'text-(--contrast-error-color)'
    : status === 'warn'
      ? '[--contrast-status-color:var(--color-yellow-600)] dark:[--contrast-status-color:var(--color-yellow-400)] contrast-status'
      : '[--contrast-status-color:var(--color-green-600)] dark:[--contrast-status-color:var(--color-green-400)] contrast-status';
}

async function runHealthChecks(mode: HealthMode) {
  if (healthBusy.value) return;

  healthBusy.value = true;
  healthErrorMessage.value = null;
  metadataSyncMessage.value = null;
  metadataSyncError.value = null;

  try {
    const res = await $fetch<OperationResponse<HealthReport>>(
      '/api/settings/admin/health',
      {
        method: 'POST',
        body: { mode },
      },
    );

    const result = readOperationResponse(res, 'Failed to run health checks');
    if ('error' in result) {
      healthErrorMessage.value = result.error;
      return;
    }

    healthReport.value = result.data;
    mergedBookIds.value.clear();
  } catch (err) {
    healthErrorMessage.value = operationErrorMessage(err);
  } finally {
    healthBusy.value = false;
  }
}

async function runBulkMetadataSync() {
  if (metadataSyncBusy.value) return;

  metadataSyncBusy.value = true;
  metadataSyncMessage.value = null;
  metadataSyncError.value = null;

  try {
    const res = await $fetch<OperationResponse<BulkMetadataSyncSummary>>(
      '/api/settings/admin/metadata-sync',
      {
        method: 'POST',
        body: {},
      },
    );

    const result = readOperationResponse(
      res,
      'Failed to queue file metadata sync',
    );
    if ('error' in result) {
      metadataSyncError.value = result.error;
      return;
    }

    const { queued, unreadable } = result.data;
    if (queued === 0) {
      metadataSyncMessage.value =
        unreadable > 0
          ? `No book files were queued (${unreadable} unreadable).`
          : 'All scanned book files are already in sync.';
    } else {
      const noun = queued === 1 ? 'book' : 'books';
      metadataSyncMessage.value = `Queued ${queued} ${noun} for background file metadata sync.`;
    }
  } catch (err) {
    metadataSyncError.value = operationErrorMessage(err);
  } finally {
    metadataSyncBusy.value = false;
  }
}

async function runCalibreImport(opts?: { dryRun?: boolean }) {
  if (runBusy.value) return;

  runBusy.value = true;
  errorMessage.value = null;
  lastResult.value = null;

  try {
    const body: Record<string, unknown> = {
      action: 'import',
      dryRun: !!opts?.dryRun,
    };

    const res = await $fetch<OperationResponse<ImportSummary>>(
      '/api/settings/admin/calibre',
      {
        method: 'POST',
        body,
      },
    );

    const result = readOperationResponse(res, 'Failed to run Calibre action');
    if ('error' in result) {
      errorMessage.value = result.error;
      return;
    }

    lastResult.value = result.data;
  } catch (err) {
    errorMessage.value = operationErrorMessage(err);
  } finally {
    runBusy.value = false;
  }
}
</script>

<template>
  <div class="w-full">
    <SettingsUIGroup
      title="Library Management"
      icon="lucide:library"
      description="migrate an existing Calibre library mounted at ./calibre into Delb’s library"
    >
      <div class="mt-2 space-y-3">
        <div class="text-sm opacity-80">
          <div class="flex items-center gap-2">
            <span class="font-semibold">Calibre mount:</span>
            <code class="px-2 py-1 rounded bg-(--sub-color)/15">calibre/</code>
          </div>
          <div class="flex items-center gap-2 mt-1">
            <span class="font-semibold">Calibre DB:</span>
            <code class="px-2 py-1 rounded bg-(--sub-color)/15"
              >calibre/metadata.db</code
            >
          </div>
          <div class="mt-2 text-xs opacity-70">
            Delb will create/update records in
            <code>data/delb.db</code> and will copy files into
            <code>library/</code>.
          </div>
        </div>

        <div class="text-xs opacity-70">
          New entries go into the shared library. Existing Calibre entries are
          updated in place.
        </div>
      </div>
    </SettingsUIGroup>

    <SettingsUIGroup
      title="Import From Calibre"
      icon="lucide:download"
      description="one-time import of metadata + file pointers (idempotent via calibre book id)"
    >
      <div class="mt-4 space-y-3">
        <UiCheckbox
          v-model="importDryRun"
          :disabled="runBusy"
          label="dry run (preview only; no changes)"
        />

        <div class="flex gap-2">
          <button
            class="px-3 py-2 bg-(--sub-color)/15 disabled:opacity-50"
            :disabled="runBusy"
            @click="runCalibreImport({ dryRun: importDryRun })"
          >
            {{ runBusy ? 'Running...' : 'Import from Calibre' }}
          </button>
        </div>
      </div>
    </SettingsUIGroup>

    <SettingsUIGroup
      title="Health Checks"
      icon="lucide:heart-pulse"
      description="find common library/database issues that affect the user experience"
    >
      <div class="mt-4 space-y-3">
        <div class="flex flex-wrap gap-2">
          <button
            class="px-3 py-2 bg-(--sub-color)/15 disabled:opacity-50"
            :disabled="healthBusy"
            @click="runHealthChecks('quick')"
          >
            {{ healthBusy ? 'Running...' : 'Run quick checks' }}
          </button>

          <button
            class="px-3 py-2 bg-(--sub-color)/15 disabled:opacity-50"
            :disabled="healthBusy"
            @click="runHealthChecks('deep')"
          >
            {{ healthBusy ? 'Running...' : 'Run deep checks' }}
          </button>
        </div>

        <div
          v-if="healthErrorMessage"
          class="text-sm text-(--contrast-error-color)"
        >
          {{ healthErrorMessage }}
        </div>

        <div v-if="healthReport" class="space-y-3">
          <div class="flex flex-wrap items-center gap-2 text-sm">
            <span class="font-semibold">overall:</span>
            <span
              class="font-mono"
              :class="statusClass(healthReport.overall)"
              >{{ healthReport.overall }}</span
            >
            <span class="opacity-70">
              ({{ healthReport.mode }}, {{ healthReport.startedAt }} →
              {{ healthReport.finishedAt }})
            </span>
          </div>

          <div class="space-y-2">
            <div
              v-for="r in healthReport.results"
              :key="r.id"
              class="p-3 rounded border border-(--contrast-border-color)/30"
            >
              <div class="flex items-center justify-between gap-3">
                <div class="font-semibold text-sm">{{ r.name }}</div>
                <div class="font-mono text-sm" :class="statusClass(r.status)">
                  {{ r.status }}
                </div>
              </div>
              <div class="text-sm opacity-90 mt-1">{{ r.message }}</div>
              <div v-if="r.howToFix" class="text-xs opacity-70 mt-2">
                {{ r.howToFix }}
              </div>

              <div
                v-if="
                  r.id === 'epub.metadata-out-of-sync' &&
                  metadataOutOfSyncCount(r) > 0
                "
                class="mt-3 flex flex-wrap items-center gap-3"
              >
                <button
                  type="button"
                  class="px-3 py-1.5 text-sm bg-(--sub-color)/15 disabled:opacity-50"
                  :disabled="metadataSyncBusy"
                  @click="runBulkMetadataSync()"
                >
                  {{
                    metadataSyncBusy
                      ? 'Queueing sync…'
                      : 'Sync out-of-sync book files'
                  }}
                </button>
                <span
                  v-if="metadataSyncMessage"
                  class="text-xs opacity-90"
                  role="status"
                  aria-live="polite"
                >
                  {{ metadataSyncMessage }}
                </span>
                <span
                  v-if="metadataSyncError"
                  class="text-xs text-(--contrast-error-color)"
                  role="alert"
                >
                  {{ metadataSyncError }}
                </span>
              </div>

              <div
                v-if="
                  r.id === 'books.convertible-without-epub' &&
                  (r.status === 'warn' || conversionMessage || conversionError)
                "
                class="mt-3 flex flex-wrap items-center gap-3"
              >
                <button
                  v-if="r.status === 'warn'"
                  type="button"
                  class="px-3 py-1.5 text-sm bg-(--sub-color)/15 disabled:opacity-50"
                  :disabled="conversionBusy"
                  @click="runBulkConversion"
                >
                  {{
                    conversionBusy
                      ? 'Queueing conversions…'
                      : 'Convert MOBI/AZW3 to EPUB'
                  }}
                </button>
                <span
                  v-if="conversionMessage"
                  class="text-xs opacity-90"
                  role="status"
                >
                  {{ conversionMessage }}
                </span>
                <span
                  v-if="conversionError"
                  class="text-xs text-(--contrast-error-color)"
                  role="alert"
                >
                  {{ conversionError }}
                </span>
              </div>

              <ul
                v-if="duplicateGroups(r).length"
                class="mt-3 divide-y divide-(--ui-rule) rounded-md border border-(--ui-rule)"
              >
                <li
                  v-for="group in duplicateGroups(r)"
                  :key="JSON.stringify([group.label, group.ids])"
                  class="flex flex-wrap items-center justify-between gap-2 px-3 py-2"
                >
                  <span class="min-w-0 break-words text-sm">
                    <span class="font-medium">{{ group.label }}</span>
                    <span class="ml-2 text-xs text-(--ui-muted)"
                      >{{ group.ids.length }} books</span
                    >
                  </span>
                  <button
                    type="button"
                    class="ui-btn ui-btn--secondary ui-btn--sm shrink-0"
                    :disabled="healthBusy"
                    @click="mergeBookIds = group.ids"
                  >
                    Review &amp; Merge
                  </button>
                </li>
              </ul>

              <details
                v-if="(r.sample && r.sample.length) || r.meta"
                class="mt-2 text-xs opacity-80"
              >
                <summary class="cursor-pointer select-none">details</summary>
                <div v-if="r.meta" class="mt-2">
                  <pre class="whitespace-pre-wrap">{{
                    JSON.stringify(r.meta, null, 2)
                  }}</pre>
                </div>
                <div v-if="r.sample && r.sample.length" class="mt-2">
                  <pre class="whitespace-pre-wrap">{{
                    JSON.stringify(r.sample, null, 2)
                  }}</pre>
                </div>
              </details>
            </div>
          </div>
        </div>
      </div>
    </SettingsUIGroup>

    <BookMergeModal
      :open="mergeBookIds.length >= 2"
      :book-ids="mergeBookIds"
      @close="mergeBookIds = []"
      @merged="finishMerge"
    />

    <SettingsUIGroup
      v-if="lastResult"
      title="Last Run Summary"
      icon="lucide:clipboard-list"
      description="results from the most recent import"
    >
      <div class="mt-4 space-y-3 text-sm">
        <div class="flex flex-wrap gap-2 items-center">
          <span class="font-semibold">action:</span>
          <code class="px-2 py-1 rounded bg-(--sub-color)/15">{{
            lastResult.action
          }}</code>

          <span class="font-semibold">dry run:</span>
          <code class="px-2 py-1 rounded bg-(--sub-color)/15">{{
            lastResult.dryRun
          }}</code>
        </div>

        <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
          <div class="p-3 rounded border border-(--contrast-border-color)/30">
            <div class="font-semibold mb-2">scanned (calibre)</div>
            <div>
              books:
              {{ formatNumber(lastResult.scanned.calibreBooks) }}
            </div>

            <div
              v-for="[name, count, links] in scannedCalibreRelations"
              :key="name"
            >
              {{ name }}:
              {{ formatNumber(lastResult.scanned[count]) }}
              <span class="opacity-70">
                (links: {{ formatNumber(lastResult.scanned[links]) }})
              </span>
            </div>

            <div>
              identifiers:
              {{ formatNumber(lastResult.scanned.calibreIdentifiers) }}
            </div>
            <div>
              format files (from DB):
              {{ formatNumber(lastResult.scanned.calibreFormatFilesFromDb) }}
            </div>
          </div>

          <div class="p-3 rounded border border-(--contrast-border-color)/30">
            <div class="font-semibold mb-2">delb changes</div>
            <div>
              books created:
              {{ formatNumber(lastResult.results.booksCreated) }}
            </div>
            <div>
              books updated:
              {{ formatNumber(lastResult.results.booksUpdated) }}
            </div>
            <div>
              files linked:
              {{ formatNumber(lastResult.results.filesUpserted) }}
            </div>

            <div
              v-for="[name, count, links] in importedCalibreRelations"
              :key="name"
            >
              {{ name }} created:
              {{ formatNumber(lastResult.results[count]) }}
              <span class="opacity-70">
                (links: {{ formatNumber(lastResult.results[links]) }})
              </span>
            </div>

            <div>
              identifiers upserted:
              {{ formatNumber(lastResult.results.identifiersUpserted) }}
            </div>
          </div>
        </div>

        <div class="p-3 rounded border border-(--contrast-border-color)/30">
          <div class="font-semibold mb-2">notes</div>
          <div>
            cover candidates checked:
            {{ formatNumber(lastResult.results.coverCandidatesFound) }}
          </div>
          <div>
            covers set:
            {{ formatNumber(lastResult.results.coverPathsSet) }}
          </div>
          <div>
            books missing Calibre path:
            {{ formatNumber(lastResult.results.bookPathsMissingInCalibre) }}
          </div>
          <div>
            files discovered by directory scan:
            {{ formatNumber(lastResult.results.filesDiscoveredByDirScan) }}
          </div>

          <div v-if="lastResult.results.warnings?.length" class="mt-2">
            <div class="font-semibold text-(--contrast-error-color)">
              warnings
            </div>
            <ul class="list-disc ml-5">
              <li
                v-for="(w, i) in lastResult.results.warnings"
                :key="`${i}-${w}`"
              >
                {{ w }}
              </li>
            </ul>
          </div>
        </div>
      </div>
    </SettingsUIGroup>

    <div v-if="errorMessage" class="mt-3 text-sm text-(--contrast-error-color)">
      {{ errorMessage }}
    </div>
  </div>
</template>
