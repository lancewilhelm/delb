<script setup lang="ts">
import { useDropZone } from '@vueuse/core';
import { useAddedBooksStore, type AddedBookAction } from '~/stores/addedBooks';
import { useUiStore } from '~/stores/ui';
import { $fetch } from '~/utils/apiFetch';
import { extractFetchErrorMessage } from '~/utils/responseError';
import { navigateTo } from '~/utils/navigation';
import { computed, ref, watch } from 'vue';
import BookMetadataSearchModal from '~/components/BookMetadataSearchModal.vue';
import ModalWindow from '~/components/ModalWindow.vue';
import UiCheckbox from '~/components/ui/UiCheckbox.vue';
import { buildBookCoverUrl } from '~/utils/covers';
import BookCover from '~/components/BookCover.vue';
import {
  googleThumbnail,
  type MetadataImportSelection,
  type MetadataProviderKey,
} from '~/utils/bookMetadata';

defineOptions({ name: 'BookAddModal' });

const uiStore = useUiStore();
// Pages refresh and the toast reports each book through this store.
const addedBooks = useAddedBooksStore();

const MODES = {
  upload: {
    label: 'Upload files',
    icon: 'lucide:upload',
    title: 'Add books',
    subtitle:
      'Drop ebook files here or browse (EPUB, PDF, MOBI, AZW3, CBZ, CBR, CB7, CBT). Metadata will be extracted from the file.',
  },
  metadata: {
    label: 'By metadata',
    icon: 'lucide:search',
    title: 'Add book by metadata',
    subtitle:
      'Search using the default metadata provider and add the top result. No file will be downloaded.',
  },
  manual: {
    label: 'Manual entry',
    icon: 'lucide:pen-line',
    title: 'Add book manually',
    subtitle:
      'Create a new book entry from scratch. The record is created when you save.',
  },
} as const;
type Mode = keyof typeof MODES;

const mode = ref<Mode>('upload');

// Modal open/reset behavior
const errorMessage = ref<string | null>(null);
const successMessage = ref<string | null>(null);

// Upload flow state
const dropZoneRef = ref<HTMLElement | null>(null);
const uploadInputRef = ref<HTMLInputElement | null>(null);
const files = ref<File[]>([]);
const uploading = ref(false);

// Metadata flow state
const metadataInputRef = ref<HTMLInputElement | null>(null);
const query = ref('');
const keepOpen = ref(false);
const markPhysicalCopy = ref(false);
const creating = ref(false);
const metadataSearchOpen = ref(false);

type PendingMetadataImport = {
  provider: MetadataProviderKey;
  item: unknown;
  hasPhysicalCopy: boolean;
};
const pendingMetadataImport = ref<PendingMetadataImport | null>(null);

type PossibleDuplicatePayload = {
  code: 'possible_duplicate';
  message?: string;
  metadata?: { provider?: MetadataProviderKey; item?: unknown };
};

// Reads an unknown JSON value as a record so optional fields can be probed.
function asRecord(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object'
    ? (value as Record<string, unknown>)
    : {};
}

function extractPossibleDuplicatePayload(
  err: unknown,
): PossibleDuplicatePayload | null {
  const data = asRecord(asRecord(err).data);
  // error.data is the payload set in `createError({ data: ... })`, or an
  // envelope with `.data` containing it.
  for (const payload of [data, asRecord(data.data)]) {
    if (payload.code === 'possible_duplicate') {
      return payload as PossibleDuplicatePayload;
    }
  }
  return null;
}

function focusMetadataInputSoon() {
  requestAnimationFrame(() => {
    metadataInputRef.value?.focus();
    metadataInputRef.value?.select?.();
  });
}

function resetPerOpen() {
  errorMessage.value = null;
  successMessage.value = null;

  mode.value = 'upload';

  // Upload state
  uploading.value = false;
  clearFiles();

  // Metadata state
  creating.value = false;
  query.value = '';
  keepOpen.value = false;
  markPhysicalCopy.value = false;
  metadataSearchOpen.value = false;
  pendingMetadataImport.value = null;
}

function close() {
  uiStore.setAddBookModalVisible(false);
  metadataSearchOpen.value = false;
  pendingMetadataImport.value = null;
  clearDuplicateReview();
}

const isOpen = computed(() => uiStore.addBookModalVisible);

watch(
  () => uiStore.addBookModalVisible,
  (open) => {
    if (open) resetPerOpen();
  },
);

// -------------------- Upload flow --------------------
// Some browsers omit or misreport `type` for these formats; accept by extension.
function toAllowedUploadFiles(list: FileList | File[]): File[] {
  return Array.from(list).filter((f) =>
    /\.(epub|pdf|mobi|azw3|cbz|cbr|cb7|cbt)$/i.test(f.name),
  );
}

function addFiles(newFiles: File[]) {
  if (!newFiles.length) return;
  files.value = [...files.value, ...newFiles];
}

function clearFiles() {
  files.value = [];
  if (uploadInputRef.value) uploadInputRef.value.value = '';
}

function removeFile(file: File) {
  files.value = files.value.filter((f) => f !== file);
}

useDropZone(dropZoneRef, {
  onDrop(dropped: File[] | null) {
    if (!dropped) return;
    addFiles(toAllowedUploadFiles(dropped));
  },
});

/**
 * Puts the first new book in the series number that opened the dialog. Returns
 * false when the book was added but its series could not be saved.
 */
async function fillSeriesSlot(
  book: { id: string; title: string },
  action: AddedBookAction,
): Promise<boolean> {
  const slot = uiStore.addBookSeriesSlot;
  if (!slot || action !== 'added') return true;
  uiStore.clearAddBookSeriesSlot();
  try {
    await $fetch(`/api/books/${encodeURIComponent(book.id)}`, {
      method: 'PUT',
      body: { seriesId: slot.seriesId, seriesIndex: slot.number },
    });
    return true;
  } catch {
    successMessage.value = null;
    errorMessage.value = `Added “${book.title}”, but could not make it number ${slot.number} in ${slot.seriesName}. Edit the book to set its series.`;
    return false;
  }
}

/**
 * Reports an uploaded file; the server returns the book it created. Returns
 * false when the dialog must stay open to show an error.
 */
async function notifyUploaded(
  book: { id: string; title: string } | undefined,
  file: File,
  action: AddedBookAction = 'added',
): Promise<boolean> {
  if (!book?.id) return true;
  const added = { id: book.id, title: book.title || file.name };
  const placed = await fillSeriesSlot(added, action);
  addedBooks.notify(added, action);
  return placed;
}

async function uploadBooks() {
  if (!files.value.length || uploading.value) return;

  uploading.value = true;
  errorMessage.value = null;
  successMessage.value = null;

  try {
    // Upload sequentially so duplicate prompts can be handled one-at-a-time.
    // This avoids the confusing "some uploaded, then a duplicate modal" state.
    while (files.value.length) {
      const file = files.value[0];
      if (!file) break;

      const form = new FormData();
      form.append('file', file);

      const res = await $fetch<{
        success: boolean;
        data?: {
          results?: Array<{
            success: boolean;
            book?: { id: string; title: string };
            filename?: string;
            error?: string;
            code?: string;
            details?: unknown;
          }>;
        };
      }>('/api/books/upload', { method: 'POST', body: form });

      const r = (res?.data?.results ?? [])[0];

      if (r && !r.success && r.code === 'possible_duplicate') {
        duplicateReview.value = {
          kind: 'upload',
          file,
          filename: file.name,
          details: r.details,
        };
        selectedDuplicateBookId.value = defaultSelectedDuplicate(r.details);
        errorMessage.value = 'Possible duplicate detected. Review required.';
        return;
      }

      if (r && !r.success) {
        errorMessage.value = r.error || 'Upload failed';
        return;
      }

      files.value = files.value.filter((f) => f !== file);
      if (!(await notifyUploaded(r?.book, file))) return;
    }

    close();
  } catch (err) {
    errorMessage.value = extractFetchErrorMessage(err) ?? 'Upload failed';
  } finally {
    uploading.value = false;
  }
}

type DuplicateCandidate = {
  matchType: 'identifier' | 'fuzzy';
  score: number;
  book: {
    id: string;
    title: string;
    coverImagePath: string | null;
    updatedAt?: string | number | Date;
    authorNames: string[];
    identifiers: Array<{ type: string; value: string }>;
  };
};

type DuplicateReview = {
  kind: 'upload' | 'metadata';
  file: File | undefined;
  filename: string;
  details: unknown;
};

const duplicateReview = ref<DuplicateReview | null>(null);

const selectedDuplicateBookId = ref<string>('');

function clearDuplicateReview() {
  duplicateReview.value = null;
  selectedDuplicateBookId.value = '';
}

const duplicateSelected = computed(() =>
  parseDuplicateCandidates(duplicateReview.value?.details).some(
    (candidate) => candidate.book.id === selectedDuplicateBookId.value,
  ),
);

function defaultSelectedDuplicate(details: unknown): string {
  const candidates = parseDuplicateCandidates(details);
  return candidates[0]?.book?.id ?? '';
}

function isGoogleLikeMetadataItem(input: unknown): input is {
  id: string;
  volumeInfo: {
    title?: string;
    authors?: string[];
    industryIdentifiers?: Array<{ type: string; identifier: string }>;
    imageLinks?: { thumbnail?: string; smallThumbnail?: string };
  };
} {
  if (!input || typeof input !== 'object') return false;
  if (!('id' in input) || !('volumeInfo' in input)) return false;
  const id = (input as { id?: unknown }).id;
  const vi = (input as { volumeInfo?: unknown }).volumeInfo;
  return (
    typeof id === 'string' && !!id.trim() && !!vi && typeof vi === 'object'
  );
}

function incomingCoverUrl(): string | null {
  const pending = pendingMetadataImport.value;
  if (!pending) return null;
  if (!isGoogleLikeMetadataItem(pending.item)) return null;
  const url = googleThumbnail(pending.item).trim();
  return url ? url : null;
}

function incomingIdentifiers(): string[] {
  const pending = pendingMetadataImport.value;
  if (pending && isGoogleLikeMetadataItem(pending.item)) {
    const ids = pending.item.volumeInfo.industryIdentifiers ?? [];
    return ids
      .map((x) => `${x.type}:${x.identifier}`.trim())
      .filter(Boolean)
      .slice(0, 6);
  }

  const raw = parseIncoming(duplicateReview.value?.details).identifiers;
  if (!Array.isArray(raw)) return [];

  return raw
    .map((x) => {
      const { type, value } = asRecord(x);
      const out = `${String(type ?? '')}:${String(value ?? '')}`.trim();
      return out === ':' ? '' : out;
    })
    .filter(Boolean)
    .slice(0, 6);
}

function parseDuplicateCandidates(details: unknown): DuplicateCandidate[] {
  const raw = asRecord(details).candidates;
  return Array.isArray(raw) ? (raw as DuplicateCandidate[]) : [];
}

function parseIncoming(details: unknown) {
  const incoming = asRecord(asRecord(details).incoming);
  return {
    title: incoming.title ? String(incoming.title) : '',
    author: incoming.author ? String(incoming.author) : '',
    identifiers: incoming.identifiers,
  };
}

async function uploadReviewedFile(action: 'add' | 'replace') {
  const review = duplicateReview.value;
  if (!review || review.kind !== 'upload') return;
  const file = review.file;
  const replaceBookId =
    action === 'replace' ? selectedDuplicateBookId.value.trim() : undefined;
  if (!file || replaceBookId === '' || uploading.value) return;

  uploading.value = true;
  errorMessage.value = null;
  let continueQueue = false;

  try {
    const form = new FormData();
    form.append('file', file);
    form.append('allowDuplicate', '1');
    if (replaceBookId !== undefined)
      form.append('replaceBookId', replaceBookId);

    const res = await $fetch<{
      success: boolean;
      data?: {
        results?: Array<{
          success: boolean;
          book?: { id: string; title: string };
          error?: string;
          code?: string;
        }>;
      };
    }>('/api/books/upload', { method: 'POST', body: form });

    const results = res?.data?.results ?? [];
    const failed = results.find((r) => !r.success);
    if (failed) {
      errorMessage.value = failed.error || 'Upload failed';
      return;
    }

    files.value = files.value.filter((f) => f !== file);
    clearDuplicateReview();

    const placed = await notifyUploaded(
      results[0]?.book,
      file,
      replaceBookId === undefined ? 'added' : 'replaced',
    );
    if (!placed) return;

    continueQueue = files.value.length > 0;

    if (!continueQueue) {
      close();
    }
  } catch (err) {
    errorMessage.value = extractFetchErrorMessage(err) ?? 'Upload failed';
  } finally {
    uploading.value = false;
  }

  if (continueQueue) {
    await uploadBooks();
  }
}

function cancelDuplicate() {
  const review = duplicateReview.value;
  if (!review) return;

  clearDuplicateReview();
  if (review.kind === 'metadata') {
    pendingMetadataImport.value = null;
    return;
  }

  // "Skip upload": drop this file and continue with remaining queue.
  if (review.file) files.value = files.value.filter((f) => f !== review.file);
  // Keep the modal's errors scoped; allow the next upload to proceed.
  errorMessage.value = null;
  successMessage.value = null;
  if (!files.value.length) {
    close();
  } else {
    void uploadBooks();
  }
}

// -------------------- Metadata flow --------------------
async function finishMetadataAdd(
  book: { id: string; title: string },
  action: AddedBookAction = 'added',
) {
  const placed = await fillSeriesSlot(book, action);
  addedBooks.notify(book, action);
  if (!placed) return;

  if (keepOpen.value) {
    query.value = '';
    focusMetadataInputSoon();
  } else {
    close();
  }
}

function showMetadataDuplicateReview(details: PossibleDuplicatePayload) {
  duplicateReview.value = {
    kind: 'metadata',
    file: undefined,
    filename: '',
    details,
  };
  selectedDuplicateBookId.value = defaultSelectedDuplicate(details);
  errorMessage.value = 'Possible duplicate detected. Review required.';
  successMessage.value = null;
}

async function resolveMetadataDuplicate(
  action: 'add_new' | 'use_existing' | 'replace_existing',
) {
  if (creating.value) return;

  const pending = pendingMetadataImport.value;
  if (!pending) return;

  creating.value = true;
  errorMessage.value = null;
  successMessage.value = null;

  try {
    const res = await $fetch<{
      success: boolean;
      data?: {
        book?: { id: string; title: string };
      };
      message?: string;
    }>('/api/books/metadata-import/create', {
      method: 'POST',
      body: {
        provider: pending.provider,
        item: pending.item,
        hasPhysicalCopy: pending.hasPhysicalCopy,
        duplicateAction: action,
        existingBookId: selectedDuplicateBookId.value || undefined,
      },
    });

    const bookId = res?.data?.book?.id ?? '';
    const title = res?.data?.book?.title ?? '';
    if (!bookId) {
      throw new Error(res?.message || 'Failed to resolve duplicate.');
    }

    if (action === 'use_existing') {
      successMessage.value = title
        ? `Using existing “${title}”.`
        : 'Using existing book entry.';
    } else if (action === 'replace_existing') {
      successMessage.value = title
        ? `Replaced existing entry with “${title}”.`
        : 'Replaced existing book entry.';
    } else {
      successMessage.value = title ? `Added “${title}”.` : 'Book added.';
    }

    clearDuplicateReview();
    pendingMetadataImport.value = null;

    await finishMetadataAdd(
      { id: bookId, title },
      action === 'use_existing'
        ? 'kept'
        : action === 'replace_existing'
          ? 'replaced'
          : 'added',
    );
  } catch (err) {
    errorMessage.value =
      extractFetchErrorMessage(err) ?? 'Failed to resolve duplicate.';
    successMessage.value = null;
  } finally {
    creating.value = false;
  }
}

async function importFromMetadata(
  source: { query: string } | { provider: MetadataProviderKey; item: unknown },
  messages: { addedUntitled: string; missingBook: string },
) {
  if (creating.value) return;

  creating.value = true;
  errorMessage.value = null;
  successMessage.value = null;
  const hasPhysicalCopy = markPhysicalCopy.value;

  try {
    const res = await $fetch<{
      success: boolean;
      data?: { book?: { id: string; title: string } };
      message?: string;
    }>('/api/books/metadata-import/create', {
      method: 'POST',
      body: { ...source, hasPhysicalCopy },
    });

    const bookId = res?.data?.book?.id ?? '';
    const title = res?.data?.book?.title ?? '';
    if (!bookId) {
      throw new Error(res?.message || messages.missingBook);
    }

    successMessage.value = title ? `Added “${title}”.` : messages.addedUntitled;

    await finishMetadataAdd({ id: bookId, title });
  } catch (err) {
    const dup = extractPossibleDuplicatePayload(err);
    if (dup) {
      // A query import can only resolve the duplicate with the server's item.
      const picked = 'item' in source ? source : undefined;
      const item = dup.metadata?.item ?? picked?.item;
      pendingMetadataImport.value = item
        ? {
            provider:
              dup.metadata?.provider ?? picked?.provider ?? 'googleBooks',
            item,
            hasPhysicalCopy,
          }
        : null;
      showMetadataDuplicateReview(dup);
      return;
    }

    errorMessage.value =
      extractFetchErrorMessage(err) ?? 'Failed to add book from metadata.';
    successMessage.value = null;
    if ('query' in source) focusMetadataInputSoon();
  } finally {
    creating.value = false;
  }
}

function createFromMetadata() {
  const q = query.value.trim();
  if (!q) {
    errorMessage.value = 'Please enter a search query.';
    successMessage.value = null;
    focusMetadataInputSoon();
    return;
  }
  return importFromMetadata(
    { query: q },
    {
      addedUntitled: 'Book added successfully.',
      missingBook: 'Failed to create book from metadata.',
    },
  );
}

watch(mode, (next) => {
  // switch UX nicety
  errorMessage.value = null;
  successMessage.value = null;

  if (next === 'metadata') {
    focusMetadataInputSoon();
  }
});

const actionDisabled = computed(() => {
  if (mode.value === 'upload') {
    return uploading.value || !files.value.length;
  }

  return creating.value || !query.value.trim();
});

const busy = computed(() => uploading.value || creating.value);

function handleMetadataSearchSelect(
  selection: Pick<MetadataImportSelection, 'source' | 'item'>,
) {
  metadataSearchOpen.value = false;
  const sourceLabel = selection.source === 'hardcover' ? 'Hardcover' : 'Google';
  importFromMetadata(
    { provider: selection.source, item: selection.item },
    {
      addedUntitled: `Added book from ${sourceLabel}.`,
      missingBook: 'Failed to add book from metadata.',
    },
  );
}

function startManualEntry() {
  const slot = uiStore.addBookSeriesSlot;
  close();
  navigateTo(
    slot
      ? `/books/new?series=${encodeURIComponent(slot.seriesName)}&number=${slot.number}`
      : '/books/new',
  );
}
</script>

<template>
  <ModalWindow :open="isOpen" @close="close">
    <div class="flex flex-col gap-3 sm:w-95">
      <div class="flex items-start justify-between gap-4">
        <div>
          <div class="text-lg font-semibold">{{ MODES[mode].title }}</div>
          <div class="text-sm opacity-80">
            {{ MODES[mode].subtitle }}
          </div>
          <p v-if="uiStore.addBookSeriesSlot" class="mt-2 text-sm">
            The next book you add becomes number
            {{ uiStore.addBookSeriesSlot.number }} in
            {{ uiStore.addBookSeriesSlot.seriesName }}.
          </p>
        </div>

        <Icon
          name="lucide-x"
          class="shrink-0 text-xl cursor-pointer opacity-80 hover:opacity-100"
          @click.stop="close"
        />
      </div>

      <!-- Mode toggle -->
      <div class="flex gap-2">
        <button
          v-for="(option, key) in MODES"
          :key="key"
          type="button"
          class="flex-1 border border-(--contrast-border-color) p-2 rounded-md transition"
          :class="
            mode === key ? 'bg-(--main-color)/20' : 'hover:bg-(--main-color)/10'
          "
          :disabled="busy"
          @click="mode = key"
        >
          <span class="flex items-center justify-center gap-2">
            <Icon :name="option.icon" />
            <span>{{ option.label }}</span>
          </span>
        </button>
      </div>

      <!-- Duplicate review modal -->
      <ModalWindow
        :open="duplicateReview !== null"
        :width-full="true"
        @close="cancelDuplicate"
      >
        <div class="flex flex-col gap-3 w-full">
          <div class="flex items-start justify-between gap-4">
            <div>
              <div class="text-lg font-semibold">Possible duplicate</div>
              <div class="text-sm opacity-80">
                Review the existing match(es) and decide what to do.
              </div>
            </div>

            <Icon
              name="lucide-x"
              class="shrink-0 text-xl cursor-pointer opacity-80 hover:opacity-100"
              @click.stop="cancelDuplicate"
            />
          </div>

          <div v-if="duplicateReview" class="space-y-2">
            <div class="text-sm font-semibold">Incoming</div>

            <div
              class="flex gap-3 p-3 rounded border border-(--contrast-border-color)/30"
            >
              <div class="shrink-0">
                <BookCover
                  v-if="incomingCoverUrl()"
                  :src="incomingCoverUrl()"
                  :fill="false"
                  class="w-16 h-24 rounded border border-(--contrast-border-color)/30"
                  alt=""
                />
                <div
                  v-else
                  class="w-16 h-24 rounded border border-(--contrast-border-color)/30 flex items-center justify-center text-xs opacity-60"
                >
                  no cover
                </div>
              </div>

              <div class="flex-1 min-w-0">
                <div class="flex items-center justify-between gap-2">
                  <div class="font-semibold truncate">
                    {{
                      parseIncoming(duplicateReview.details).title || 'Untitled'
                    }}
                  </div>
                  <div class="text-xs opacity-70 font-mono">
                    <span v-if="duplicateReview.kind === 'metadata'">
                      {{ pendingMetadataImport?.provider || 'metadata' }}
                    </span>
                    <span v-else>{{ duplicateReview.filename }}</span>
                  </div>
                </div>

                <div class="text-sm opacity-80 truncate">
                  {{
                    parseIncoming(duplicateReview.details).author ||
                    'Unknown Author'
                  }}
                </div>

                <div
                  v-if="incomingIdentifiers().length"
                  class="text-xs opacity-70 mt-2 font-mono break-words"
                >
                  {{ incomingIdentifiers().join(', ') }}
                </div>
              </div>
            </div>
          </div>

          <div class="space-y-2">
            <div class="text-sm font-semibold">Existing candidates</div>

            <label
              v-for="c in parseDuplicateCandidates(duplicateReview?.details)"
              :key="c.book.id"
              class="flex gap-3 p-3 rounded border cursor-pointer transition"
              :class="
                selectedDuplicateBookId === c.book.id
                  ? 'border-(--main-color)/60 bg-(--main-color)/5'
                  : 'border-(--contrast-border-color)/30 hover:bg-(--sub-color)/10'
              "
            >
              <input
                v-model="selectedDuplicateBookId"
                type="radio"
                :value="c.book.id"
                class="peer sr-only"
                :disabled="busy"
              />
              <span
                class="mt-1 h-5 w-5 shrink-0 rounded-full border border-(--contrast-border-color) relative transition"
                :class="busy ? 'opacity-60 cursor-not-allowed' : ''"
                :aria-hidden="true"
              >
                <span
                  class="absolute inset-1.5 rounded-full transition"
                  :class="
                    selectedDuplicateBookId === c.book.id
                      ? 'bg-(--main-color)'
                      : 'bg-transparent'
                  "
                ></span>
              </span>

              <div class="shrink-0">
                <BookCover
                  v-if="c.book.coverImagePath"
                  :src="
                    buildBookCoverUrl({
                      bookId: c.book.id,
                      updatedAt: c.book.updatedAt,
                    })
                  "
                  :fill="false"
                  class="w-16 h-24 rounded border border-(--contrast-border-color)/30"
                  alt=""
                />
                <div
                  v-else
                  class="w-16 h-24 rounded border border-(--contrast-border-color)/30 flex items-center justify-center text-xs opacity-60"
                >
                  no cover
                </div>
              </div>

              <div class="flex-1 min-w-0">
                <div class="flex items-center justify-between gap-2">
                  <div class="font-semibold truncate">{{ c.book.title }}</div>
                  <div class="text-xs opacity-70 font-mono">
                    {{ c.matchType }} {{ Math.round(c.score * 100) }}%
                  </div>
                </div>
                <div class="text-sm opacity-80 truncate">
                  {{
                    (c.book.authorNames || []).join(', ') || 'Unknown Author'
                  }}
                </div>
                <div class="flex flex-wrap gap-2 mt-2">
                  <button
                    type="button"
                    class="px-3 py-2 bg-(--sub-color)/15 disabled:opacity-50"
                    :disabled="busy"
                    @click="navigateTo(`/books/${c.book.id}`)"
                  >
                    View book
                  </button>
                </div>
              </div>
            </label>

            <div
              v-if="
                duplicateReview &&
                !parseDuplicateCandidates(duplicateReview.details).length
              "
              class="text-sm opacity-70"
            >
              No candidates returned.
            </div>
          </div>

          <div class="flex flex-wrap gap-2 justify-end">
            <button
              type="button"
              class="px-3 py-2 bg-(--sub-color)/15 disabled:opacity-50"
              :disabled="busy"
              @click="cancelDuplicate"
            >
              {{
                duplicateReview?.kind === 'upload' ? 'Skip upload' : 'Cancel'
              }}
            </button>

            <button
              v-if="duplicateReview?.kind === 'metadata' && duplicateSelected"
              type="button"
              class="px-3 py-2 bg-(--sub-color)/15 disabled:opacity-50"
              :disabled="busy || !pendingMetadataImport"
              @click="resolveMetadataDuplicate('use_existing')"
            >
              Use existing entry
            </button>

            <button
              v-if="duplicateReview?.kind === 'metadata' && duplicateSelected"
              type="button"
              class="px-3 py-2 bg-(--sub-color)/15 disabled:opacity-50"
              :disabled="busy || !pendingMetadataImport"
              @click="resolveMetadataDuplicate('replace_existing')"
            >
              Replace selected
            </button>

            <button
              v-if="duplicateReview?.kind === 'metadata'"
              type="button"
              class="px-3 py-2 bg-(--sub-color)/15 disabled:opacity-50"
              :disabled="busy || !pendingMetadataImport"
              @click="resolveMetadataDuplicate('add_new')"
            >
              Add new entry
            </button>

            <button
              v-else
              type="button"
              class="px-3 py-2 bg-(--sub-color)/15 disabled:opacity-50"
              :disabled="busy"
              @click="uploadReviewedFile('add')"
            >
              Upload anyway
            </button>

            <button
              v-if="duplicateReview?.kind === 'upload' && duplicateSelected"
              type="button"
              class="px-3 py-2 bg-(--sub-color)/15 disabled:opacity-50"
              :disabled="busy || !selectedDuplicateBookId"
              @click="uploadReviewedFile('replace')"
            >
              Replace selected
            </button>
          </div>
        </div>
      </ModalWindow>

      <!-- Upload mode -->
      <div v-if="mode === 'upload'" class="space-y-3">
        <div
          ref="dropZoneRef"
          class="border border-dashed rounded-md p-6 flex flex-col items-center justify-center gap-3 cursor-pointer"
          @click="uploadInputRef?.click()"
        >
          <div class="text-md opacity-80 text-center">
            Drag & drop ebook files here
          </div>
          <Icon name="lucide:book" class="scale-200 opacity-80" />
          <div class="text-md opacity-80 text-center">Or click to browse</div>

          <input
            ref="uploadInputRef"
            type="file"
            class="hidden"
            multiple
            accept=".epub,.pdf,.mobi,.azw3,.cbz,.cbr,.cb7,.cbt,application/epub+zip,application/pdf"
            @change="
              addFiles(
                toAllowedUploadFiles(
                  ($event.target as HTMLInputElement).files ?? [],
                ),
              )
            "
          />
        </div>

        <div v-if="files.length" class="space-y-2">
          <div class="text-sm font-semibold">
            Pending uploads:
            <span class="font-normal opacity-80">{{ files.length }}</span>
          </div>

          <div class="text-sm opacity-80">
            <div
              v-for="f in files"
              :key="`${f.name}-${f.size}-${f.lastModified}`"
              class="flex items-center justify-between"
            >
              <div class="truncate">{{ f.name }}</div>
              <Icon
                v-tooltip="'Remove file'"
                name="lucide-x"
                class="scale-100 opacity-80 text-(--contrast-error-color) cursor-pointer shrink-0"
                @click="removeFile(f)"
              />
            </div>
          </div>

          <div class="flex gap-2 w-full justify-center">
            <button
              v-tooltip="'Remove all pending uploads'"
              class="px-3 py-2 w-full disabled:opacity-50 hover:bg-(--error-color) bg-(--sub-color)/15"
              :disabled="uploading"
              @click="clearFiles"
            >
              Clear
            </button>

            <button
              v-tooltip="'Upload selected books'"
              class="px-3 py-2 w-full disabled:opacity-50 bg-(--sub-color)/15"
              :disabled="actionDisabled"
              @click="uploadBooks"
            >
              {{ uploading ? 'Uploading...' : 'Upload' }}
            </button>
          </div>
        </div>

        <div v-else class="text-xs opacity-70">
          Tip: you can select multiple files and upload them in one go.
        </div>
      </div>

      <!-- Metadata mode -->
      <div v-else-if="mode === 'metadata'" class="space-y-2">
        <div class="space-y-1">
          <div class="text-sm font-semibold">Search query</div>
          <input
            ref="metadataInputRef"
            v-model="query"
            type="text"
            class="w-full p-2 border border-(--contrast-border-color) rounded-lg"
            placeholder="e.g. Dungeon Crawler Carl, 9780593820247"
            :disabled="creating"
            @keydown.enter.prevent="createFromMetadata()"
          />
          <div class="text-xs opacity-70">
            This will auto-fetch the top result from the default provider and
            create a new book record.
          </div>
        </div>

        <UiCheckbox
          v-model="keepOpen"
          :disabled="creating"
          label="Keep open and refocus after each add"
        />

        <UiCheckbox
          v-model="markPhysicalCopy"
          :disabled="creating"
          label="Mark as a physical copy"
        />

        <div class="flex gap-2">
          <button
            type="button"
            class="ui-btn ui-btn--primary flex-1"
            :disabled="actionDisabled"
            @click="createFromMetadata"
          >
            <span v-if="creating">Adding…</span>
            <span v-else>Add top result</span>
          </button>

          <button
            type="button"
            class="ui-btn ui-btn--secondary flex-1"
            :disabled="busy"
            @click="metadataSearchOpen = true"
          >
            Search results
          </button>
        </div>
      </div>

      <!-- Manual mode -->
      <div v-else class="space-y-2">
        <div class="text-sm opacity-80">
          You’ll be taken to a blank edit page. The book is created when you
          click Save.
        </div>

        <button
          type="button"
          class="w-full border border-(--contrast-border-color) p-2 rounded-md bg-(--sub-color)/15 hover:bg-(--sub-color)/25 transition"
          :disabled="busy"
          @click="startManualEntry"
        >
          Start manual entry
        </button>
      </div>

      <div v-if="errorMessage" class="text-sm text-(--contrast-error-color)">
        {{ errorMessage }}
      </div>
      <div
        v-else-if="successMessage"
        class="text-sm [--contrast-status-color:var(--color-green-400)] contrast-status"
      >
        {{ successMessage }}
      </div>
    </div>
  </ModalWindow>

  <BookMetadataSearchModal
    :open="metadataSearchOpen"
    :initial-query="query.trim()"
    mode="full"
    @close="metadataSearchOpen = false"
    @select="handleMetadataSearchSelect"
  />
</template>
