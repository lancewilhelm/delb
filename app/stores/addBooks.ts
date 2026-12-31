import { defineStore } from 'pinia';
import { v4 as uuid } from 'uuid';
import { computed, markRaw, reactive, ref } from 'vue';
import { useAddedBooksStore, type AddedBookAction } from '~/stores/addedBooks';
import { useUiStore } from '~/stores/ui';
import {
  isBookFile,
  isDone,
  isPending,
  needsAttention,
  type AddBookRow,
  type DuplicateCandidate,
  type LibraryMatch,
  type ScanResult,
} from '~/utils/addBookRows';
import { $fetch } from '~/utils/apiFetch';
import {
  extractFetchErrorMessage,
  isConflictError,
} from '~/utils/responseError';
import { uploadForm } from '~/utils/uploadForm';

type SavedBook = { id: string; title: string; coverImagePath?: string | null };

type UploadResponse = {
  data?: {
    results?: Array<{
      success: boolean;
      book?: SavedBook;
      error?: string;
      code?: string;
      details?: { candidates?: DuplicateCandidate[] };
    }>;
  };
};

export type ManualBook = {
  title: string;
  authors: string[];
  series: string;
  seriesIndex: number | null;
  isbn: string;
  physical: boolean;
};

function newRow(
  row: Pick<AddBookRow, 'title' | 'status'> & Partial<AddBookRow>,
) {
  return reactive<AddBookRow>({ id: uuid(), physical: false, ...row });
}

/**
 * The books that the Add books window is adding. It lives outside the window,
 * so uploads and lookups finish after the window closes, and scans that still
 * need a decision survive a reload.
 */
export const useAddBooksStore = defineStore(
  'addBooks',
  () => {
    const uiStore = useUiStore();
    const addedBooks = useAddedBooksStore();

    // Newest first, the order in which the window lists them.
    const uploads = ref<AddBookRow[]>([]);
    const scans = ref<AddBookRow[]>([]);
    const manual = ref<AddBookRow[]>([]);
    const lists = [uploads, scans, manual];

    const uploadsToReview = computed(
      () => uploads.value.filter(needsAttention).length,
    );
    const scansToReview = computed(
      () => scans.value.filter(needsAttention).length,
    );

    /** The scan that Search or Manual is filling in, after no book was found. */
    const resolvingScan = ref<string | null>(null);

    function remove(row: AddBookRow) {
      for (const list of lists)
        list.value = list.value.filter((other) => other.id !== row.id);
    }

    /** Puts the first new book in the series number that opened the window. */
    async function fillSeriesSlot(row: AddBookRow, bookId: string) {
      const slot = uiStore.addBookSeriesSlot;
      if (!slot) return;
      uiStore.clearAddBookSeriesSlot();
      try {
        await $fetch(`/api/books/${encodeURIComponent(bookId)}`, {
          method: 'PUT',
          body: { seriesId: slot.seriesId, seriesIndex: slot.number },
        });
      } catch {
        row.note = `Could not make it number ${slot.number} in ${slot.seriesName}. Edit the book to set its series.`;
      }
    }

    async function finish(
      row: AddBookRow,
      book: SavedBook,
      status: 'added' | 'marked' | 'already' | 'replaced' | 'kept',
    ) {
      row.book = {
        authorNames: [],
        hasPhysicalCopy: row.physical,
        ...book,
        coverImagePath: book.coverImagePath ?? null,
      };
      row.title = book.title || row.title;
      row.note = undefined;
      row.candidates = undefined;
      row.record = undefined;
      row.file = undefined;
      if (status === 'added') {
        await fillSeriesSlot(row, book.id);
        if (resolvingScan.value) {
          const scan = scans.value.find((s) => s.id === resolvingScan.value);
          if (scan && scan.id !== row.id) remove(scan);
          resolvingScan.value = null;
        }
      }
      row.status = status;
      if (status === 'already') return;
      const actions = {
        added: 'added',
        replaced: 'replaced',
        marked: 'kept',
        kept: 'kept',
      } satisfies Record<string, AddedBookAction>;
      // The open window already reports the book in its list.
      if (uiStore.addBookModalVisible) addedBooks.refresh();
      else
        addedBooks.notify({ id: book.id, title: row.title }, actions[status]);
    }

    function fail(row: AddBookRow, error: unknown, canRetry = true) {
      row.status = 'failed';
      row.note = extractFetchErrorMessage(error) ?? 'Something went wrong';
      row.canRetry = canRetry;
    }

    // -------------------- Uploads --------------------
    let uploading = false;

    function addFiles(files: File[]) {
      for (const file of files) {
        uploads.value.unshift(
          isBookFile(file)
            ? newRow({
                title: file.name,
                status: 'waiting',
                file: markRaw(file),
              })
            : newRow({
                title: file.name,
                status: 'failed',
                note: 'Not a supported ebook file',
              }),
        );
      }
      void runUploads();
    }

    // One at a time, so that a file can find an earlier one as its duplicate.
    async function runUploads() {
      if (uploading) return;
      uploading = true;
      try {
        let row;
        while ((row = uploads.value.findLast((r) => r.status === 'waiting')))
          await sendFile(row);
      } finally {
        uploading = false;
      }
    }

    async function sendFile(
      row: AddBookRow,
      decision?: { replaceBookId?: string },
    ) {
      if (!row.file) return;
      row.status = 'uploading';
      row.progress = 0;
      const form = new FormData();
      form.append('file', row.file);
      if (decision) form.append('allowDuplicate', '1');
      if (decision?.replaceBookId)
        form.append('replaceBookId', decision.replaceBookId);
      try {
        const response = await uploadForm<UploadResponse>(
          '/api/books/upload',
          form,
          (percent) => (row.progress = percent),
        );
        const result = response.data?.results?.[0];
        if (result?.success && result.book) {
          await finish(
            row,
            result.book,
            decision?.replaceBookId ? 'replaced' : 'added',
          );
        } else if (result?.code === 'possible_duplicate') {
          row.candidates = result.details?.candidates ?? [];
          row.status = 'review';
        } else {
          fail(row, new Error(result?.error || 'Upload failed'));
        }
      } catch (error) {
        fail(row, error);
      }
    }

    // -------------------- Scans --------------------
    let scanning = false;

    /** Queues an ISBN and returns at once, so the next scan never waits. */
    function scan(isbn: string) {
      const value = isbn.trim();
      // A trigger held too long sends the same number again.
      const last = scans.value[0];
      if (!value || (last?.isbn === value && isPending(last))) return;
      scans.value.unshift(
        newRow({
          title: `ISBN ${value}`,
          isbn: value,
          physical: true,
          status: 'waiting',
        }),
      );
      void runScans();
    }

    async function runScans() {
      if (scanning) return;
      scanning = true;
      try {
        let row;
        while ((row = scans.value.findLast((r) => r.status === 'waiting')))
          await lookUp(row);
      } finally {
        scanning = false;
      }
    }

    async function lookUp(row: AddBookRow) {
      row.status = 'looking';
      try {
        const { data } = await $fetch<{ data: ScanResult }>('/api/books/scan', {
          method: 'POST',
          body: { isbn: row.isbn },
        });
        row.isbn = data.isbn;
        if (data.outcome === 'not_found') {
          row.title = `ISBN ${data.isbn}`;
          row.status = 'notFound';
        } else if (data.outcome === 'review') {
          row.title = data.item?.volumeInfo.title || row.title;
          row.candidates = data.candidates ?? [];
          if (data.item && data.provider)
            row.record = { provider: data.provider, item: data.item };
          row.status = 'review';
        } else if (data.book) {
          await finish(row, data.book, data.outcome);
        }
      } catch (error) {
        const status = (error as { statusCode?: number } | null)?.statusCode;
        fail(row, error, status !== 400);
      }
    }

    // A reload stops lookups. Their rows are saved, so they start again here.
    // Finished rows go, because a late Undo could delete a book in use.
    let resumed = false;
    function resume() {
      if (resumed) return;
      resumed = true;
      scans.value = scans.value.filter((row) => !isDone(row));
      for (const row of scans.value)
        if (row.status === 'looking' || row.status === 'adding')
          row.status = row.candidates ? 'review' : 'waiting';
      void runScans();
    }

    // -------------------- Search and manual entry --------------------

    /** Imports a provider record. `decision` answers a duplicate review. */
    async function importRecord(
      row: AddBookRow,
      decision?: { existing: LibraryMatch } | 'different',
    ) {
      if (!row.record) return;
      const existing =
        decision && decision !== 'different' ? decision.existing : null;
      row.status = 'adding';
      try {
        const response = await $fetch<{ data: { book: SavedBook } }>(
          '/api/books/metadata-import/create',
          {
            method: 'POST',
            body: {
              ...row.record,
              hasPhysicalCopy: row.physical,
              ...(existing
                ? {
                    duplicateAction: 'use_existing',
                    existingBookId: existing.id,
                  }
                : decision
                  ? { duplicateAction: 'add_new' }
                  : {}),
            },
          },
        );
        if (!existing) return await finish(row, response.data.book, 'added');
        await finish(
          row,
          existing,
          !row.physical
            ? 'kept'
            : existing.hasPhysicalCopy
              ? 'already'
              : 'marked',
        );
      } catch (error) {
        const candidates = isConflictError(error)
          ? (
              error as {
                data?: { data?: { candidates?: DuplicateCandidate[] } };
              }
            ).data?.data?.candidates
          : undefined;
        if (candidates) {
          row.candidates = candidates;
          row.status = 'review';
        } else {
          fail(row, error);
        }
      }
    }

    async function setPhysicalCopy(bookId: string, physical: boolean) {
      await $fetch('/api/books/bulk/copies', {
        method: 'POST',
        body: { bookIds: [bookId], physical },
      });
    }

    /** Marks a book that a search result matched. */
    async function markExisting(row: AddBookRow, book: LibraryMatch) {
      row.status = 'adding';
      try {
        await setPhysicalCopy(book.id, true);
        await finish(row, book, 'marked');
      } catch (error) {
        fail(row, error);
      }
    }

    /** Creates an entry from typed details. Returns an error to show, if any. */
    async function addManually(book: ManualBook): Promise<string | null> {
      const row = newRow({
        title: book.title,
        status: 'adding',
        physical: book.physical,
      });
      try {
        const response = await $fetch<{ data: { book: SavedBook } }>(
          '/api/books',
          {
            method: 'POST',
            body: {
              title: book.title,
              authors: book.authors,
              seriesName: book.series || null,
              seriesIndex: book.seriesIndex,
              identifiers: book.isbn ? `isbn:${book.isbn}` : null,
              hasPhysicalCopy: book.physical,
            },
          },
        );
        await finish(row, response.data.book, 'added');
        manual.value.unshift(row);
        return null;
      } catch (error) {
        return extractFetchErrorMessage(error) ?? 'Failed to add the book.';
      }
    }

    // -------------------- Decisions --------------------

    /** Answers a review: the chosen library book, or a different book. */
    async function decide(row: AddBookRow, existing: LibraryMatch | null) {
      if (row.file)
        await sendFile(row, existing ? { replaceBookId: existing.id } : {});
      else await importRecord(row, existing ? { existing } : 'different');
    }

    function retry(row: AddBookRow) {
      row.note = undefined;
      if (row.record) {
        void importRecord(row);
        return;
      }
      row.status = 'waiting';
      if (row.file) void runUploads();
      else void runScans();
    }

    /** Takes back what a row did. Returns whether it worked. */
    async function undo(row: AddBookRow): Promise<boolean> {
      if (!row.book || row.busy) return false;
      row.busy = true;
      try {
        if (row.status === 'marked') await setPhysicalCopy(row.book.id, false);
        else
          await $fetch(`/api/books/${encodeURIComponent(row.book.id)}`, {
            method: 'DELETE',
          });
        remove(row);
        addedBooks.forget(row.book.id);
        return true;
      } catch (error) {
        row.note = `Could not undo: ${extractFetchErrorMessage(error) ?? 'try again'}`;
        return false;
      } finally {
        row.busy = false;
      }
    }

    /** Forgets finished rows, and keeps the ones that still need something. */
    function clearFinished() {
      for (const list of lists)
        list.value = list.value.filter((row) => !isDone(row));
      resolvingScan.value = null;
    }

    function $reset() {
      for (const list of lists) list.value = [];
      resolvingScan.value = null;
    }

    return {
      uploads,
      scans,
      manual,
      uploadsToReview,
      scansToReview,
      resolvingScan,
      addFiles,
      scan,
      resume,
      importRecord,
      markExisting,
      addManually,
      decide,
      retry,
      undo,
      remove,
      clearFinished,
      $reset,
    };
  },
  { persist: { pick: ['scans'] } },
);
