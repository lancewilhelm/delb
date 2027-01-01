import { defineStore } from 'pinia';
import { v4 as uuid } from 'uuid';
import { computed, markRaw, reactive, ref } from 'vue';
import { useAddedBooksStore, type AddedBookAction } from '~/stores/addedBooks';
import { useUiStore } from '~/stores/ui';
import { useWishlistStore } from '~/stores/wishlist';
import type { CheckResult, Wish, WishForm } from '~/types/wishlist';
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
import { ownershipOf } from '~/utils/wishes';

type SavedBook = { id: string; title: string; coverImagePath?: string | null };
type SavedBookResponse = {
  data: { book: SavedBook; takenWishes?: Wish[] | null };
};

type UploadResponse = {
  data?: {
    results?: Array<{
      success: boolean;
      book?: SavedBook;
      error?: string;
      code?: string;
      details?: { candidates?: DuplicateCandidate[] };
      takenWishes?: Wish[];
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

/** A lookup that takes longer than this counts as having no signal. */
const LOOKUP_TIMEOUT_MS = 25_000;
const OFFLINE_RETRY_MS = 10_000;

/** Whether a request got no answer at all, rather than an error. */
function isOffline(error: unknown) {
  const { name, statusCode } = (error ?? {}) as {
    name?: string;
    statusCode?: number;
  };
  return name === 'FetchError' && !statusCode;
}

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
    const wishlist = useWishlistStore();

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

    /** Whether a scan asks "Do we have it?" instead of adding the book. */
    const checking = ref(false);
    /** The last lookup got no answer. */
    const offline = ref(false);
    const scansOffline = computed(
      () => scans.value.filter((row) => row.status === 'offline').length,
    );

    /** The scan that Search or Manual is filling in, after no book was found. */
    const resolvingScan = ref<string | null>(null);
    function resolveScan(row?: AddBookRow) {
      if (!resolvingScan.value) return;
      const scan = scans.value.find((s) => s.id === resolvingScan.value);
      if (scan && scan.id !== row?.id) remove(scan);
      resolvingScan.value = null;
    }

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
      takenWishes?: Wish[] | null,
    ) {
      row.takenWishes = takenWishes ?? undefined;
      row.buying = undefined;
      row.book = {
        authorNames: [],
        hasPhysicalCopy: row.physical,
        ...book,
        coverImagePath: book.coverImagePath ?? null,
      };
      row.title = book.title || row.title;
      row.note = undefined;
      row.candidates = undefined;
      // Undo returns a checked scan to its answer, which needs the record.
      if (!row.checking) row.record = undefined;
      row.file = undefined;
      if (status === 'added') {
        await fillSeriesSlot(row, book.id);
        resolveScan(row);
      }
      row.status = status;
      wishlist.refresh();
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
            result.takenWishes,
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
    let retryTimer: ReturnType<typeof setTimeout> | undefined;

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
          checking: checking.value,
          status: offline.value ? 'offline' : 'waiting',
        }),
      );
      void runScans();
    }

    async function runScans() {
      if (scanning) return;
      scanning = true;
      try {
        let row;
        while (
          (row = scans.value.findLast(
            (r) => r.status === 'waiting' || r.status === 'offline',
          )) &&
          (await lookUp(row))
        );
      } finally {
        scanning = false;
      }
      // The browser's own online event misses a weak signal.
      clearTimeout(retryTimer);
      if (scansOffline.value)
        retryTimer = setTimeout(() => void runScans(), OFFLINE_RETRY_MS);
    }

    function goOffline() {
      offline.value = true;
      for (const row of scans.value)
        if (row.status === 'waiting' || row.status === 'looking')
          row.status = 'offline';
    }

    function goOnline() {
      if (!offline.value) return;
      offline.value = false;
      for (const row of scans.value)
        if (row.status === 'offline') row.status = 'waiting';
    }

    /** Shows what a check found. Nothing is saved, except a wish made offline. */
    async function showCheck(row: AddBookRow, data: CheckResult) {
      row.check = data;
      row.wish = data.wish;
      row.title =
        data.item?.volumeInfo.title ||
        data.owned?.book.title ||
        `ISBN ${data.isbn}`;
      if (data.item && data.provider)
        row.record = { provider: data.provider, item: data.item };
      row.candidates = data.candidates;
      const wantLater = row.wantLater;
      row.wantLater = undefined;
      if (data.outcome === 'not_found') row.status = 'notFound';
      else if (data.outcome === 'maybe') row.status = 'review';
      else {
        row.status = 'checked';
        if (wantLater && data.outcome === 'new' && !row.wish)
          await want(row, 'any', false);
      }
    }

    /** Looks up one scan. Returns false when there is no signal. */
    async function lookUp(row: AddBookRow): Promise<boolean> {
      // A probe while offline leaves the row as it is.
      if (!offline.value) row.status = 'looking';
      try {
        if (row.checking) {
          const { data } = await $fetch<{ data: CheckResult }>(
            '/api/wishlist/check',
            { query: { isbn: row.isbn }, timeout: LOOKUP_TIMEOUT_MS },
          );
          goOnline();
          row.isbn = data.isbn;
          await showCheck(row, data);
          return true;
        }
        const { data } = await $fetch<{ data: ScanResult }>('/api/books/scan', {
          method: 'POST',
          body: { isbn: row.isbn },
          timeout: LOOKUP_TIMEOUT_MS,
        });
        goOnline();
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
          await finish(row, data.book, data.outcome, data.takenWishes);
        }
      } catch (error) {
        if (isOffline(error)) {
          goOffline();
          return false;
        }
        goOnline();
        const status = (error as { statusCode?: number } | null)?.statusCode;
        fail(row, error, status !== 400);
      }
      return true;
    }

    // A reload stops lookups. Their rows are saved, so they start again here.
    // Finished rows go, because a late Undo could delete a book in use.
    let resumed = false;
    function resume() {
      if (resumed) return;
      resumed = true;
      scans.value = scans.value.filter((row) => !isDone(row));
      for (const row of scans.value) {
        row.busy = undefined;
        row.buying = undefined;
        if (row.status === 'looking' || row.status === 'adding')
          row.status = row.candidates ? 'review' : 'waiting';
      }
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
        const { data } = await $fetch<SavedBookResponse>(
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
        if (!existing)
          return await finish(row, data.book, 'added', data.takenWishes);
        await finish(
          row,
          existing,
          !row.physical
            ? 'kept'
            : existing.hasPhysicalCopy
              ? 'already'
              : 'marked',
          data.takenWishes,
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
      const { data } = await $fetch<{ data?: { takenWishes?: Wish[] } }>(
        '/api/books/bulk/copies',
        { method: 'POST', body: { bookIds: [bookId], physical } },
      );
      return data?.takenWishes;
    }

    /** Marks a book that a search result matched. */
    async function markExisting(row: AddBookRow, book: LibraryMatch) {
      row.status = 'adding';
      try {
        const takenWishes = await setPhysicalCopy(book.id, true);
        await finish(row, book, 'marked', takenWishes);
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
        const { data } = await $fetch<SavedBookResponse>('/api/books', {
          method: 'POST',
          body: {
            title: book.title,
            authors: book.authors,
            seriesName: book.series || null,
            seriesIndex: book.seriesIndex,
            identifiers: book.isbn ? `isbn:${book.isbn}` : null,
            hasPhysicalCopy: book.physical,
          },
        });
        await finish(row, data.book, 'added', data.takenWishes);
        manual.value.unshift(row);
        return null;
      } catch (error) {
        return extractFetchErrorMessage(error) ?? 'Failed to add the book.';
      }
    }

    // -------------------- Wishes and buying --------------------

    /** Runs one change to a row, and shows the reason when it fails. */
    async function change(row: AddBookRow, run: () => Promise<void>) {
      if (row.busy) return;
      row.busy = true;
      row.note = undefined;
      try {
        await run();
      } catch (error) {
        row.note = isOffline(error)
          ? 'No signal. Try again.'
          : (extractFetchErrorMessage(error) ?? 'Something went wrong');
      } finally {
        row.busy = false;
      }
    }

    async function want(row: AddBookRow, form: WishForm, thisEdition: boolean) {
      if (row.status === 'offline') {
        row.wantLater = !row.wantLater;
        return;
      }
      await change(row, async () => {
        const { wish, created } = await wishlist.add({
          form,
          thisEdition,
          isbn: row.isbn,
          ...row.record,
          bookId: row.check?.owned?.book.id,
        });
        row.wish = wish;
        if (created) row.status = 'wished';
      });
    }

    async function changeWish(
      row: AddBookRow,
      choice: { form: WishForm; thisEdition: boolean },
    ) {
      const wish = row.wish;
      if (!wish) return;
      await change(row, async () => {
        row.wish = { ...wish, ...choice };
        try {
          row.wish = await wishlist.update(wish.id, choice);
        } catch (error) {
          row.wish = wish;
          throw error;
        }
      });
    }

    async function removeWish(row: AddBookRow) {
      const wish = row.wish;
      if (!wish) return;
      await change(row, async () => {
        await wishlist.remove(wish.id);
        row.wish = undefined;
        row.status = 'checked';
      });
    }

    /** Adds a print copy of a checked book, and takes it off the wishlist. */
    async function buy(row: AddBookRow) {
      const owned = row.check?.owned;
      row.buying = true;
      row.physical = true;
      if (owned && !owned.hasPrint) await markExisting(row, owned.book);
      // Delb records only whether a print copy exists, so another edition
      // becomes its own entry.
      else if (row.record)
        await importRecord(
          row,
          owned || row.check?.outcome === 'maybe' ? 'different' : undefined,
        );
      else await createFromWish(row);
      if (!row.book || (row.status !== 'added' && row.status !== 'marked'))
        return;
      const wish = row.wish;
      if (!wish || wish.form === 'ebook') return;
      if (!row.takenWishes?.some(({ id }) => id === wish.id)) {
        try {
          await wishlist.remove(wish.id);
          row.takenWishes = [...(row.takenWishes ?? []), wish];
        } catch {
          row.note = 'It is still on your wishlist. Remove it there.';
        }
      }
      row.wish = undefined;
    }

    /** Creates a wished book whose provider record was never known. */
    async function createFromWish(row: AddBookRow) {
      row.status = 'adding';
      try {
        const { data } = await $fetch<SavedBookResponse>('/api/books', {
          method: 'POST',
          body: {
            title: row.wish?.title ?? row.title,
            authors: row.wish?.authors.length
              ? row.wish.authors
              : ['Unknown Author'],
            identifiers: row.isbn ? `isbn:${row.isbn}` : null,
            hasPhysicalCopy: true,
          },
        });
        await finish(row, data.book, 'added', data.takenWishes);
      } catch (error) {
        fail(row, error);
      }
    }

    // -------------------- Decisions --------------------

    /** Answers a review: the chosen library book, or a different book. */
    async function decide(row: AddBookRow, existing: LibraryMatch | null) {
      if (row.checking && row.check) {
        row.check = {
          ...row.check,
          outcome: existing ? 'owned' : 'maybe',
          owned: existing ? ownershipOf(existing) : undefined,
        };
        row.candidates = undefined;
        row.status = 'checked';
        if (row.buying && !row.check.owned?.hasPrint) await buy(row);
        else row.buying = undefined;
      } else if (row.file)
        await sendFile(row, existing ? { replaceBookId: existing.id } : {});
      else await importRecord(row, existing ? { existing } : 'different');
    }

    function retry(row: AddBookRow) {
      row.note = undefined;
      if (row.buying) {
        void buy(row);
        return;
      }
      if (row.record && !row.checking) {
        void importRecord(row);
        return;
      }
      row.status = 'waiting';
      if (row.file) void runUploads();
      else void runScans();
    }

    /** Takes back what a row did. Returns whether it worked. */
    async function undo(row: AddBookRow): Promise<boolean> {
      if (row.status === 'wished') {
        await removeWish(row);
        return !row.wish;
      }
      if (!row.book || row.busy) return false;
      row.busy = true;
      try {
        if (row.status === 'marked') await setPhysicalCopy(row.book.id, false);
        else
          await $fetch(`/api/books/${encodeURIComponent(row.book.id)}`, {
            method: 'DELETE',
          });
        addedBooks.forget(row.book.id);
        const taken = row.takenWishes ?? [];
        row.takenWishes = undefined;
        const restored: Wish[] = [];
        for (const wish of taken) {
          try {
            restored.push(await wishlist.restore(wish));
          } catch {
            row.note = 'The book could not go back on your wishlist.';
          }
        }
        wishlist.refresh();
        if (row.checking) {
          row.book = undefined;
          row.wish = restored[0];
          row.status = 'checked';
        } else remove(row);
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
      checking.value = false;
      offline.value = false;
      clearTimeout(retryTimer);
    }

    return {
      uploads,
      scans,
      manual,
      uploadsToReview,
      scansToReview,
      checking,
      offline,
      scansOffline,
      resolvingScan,
      resolveScan,
      addFiles,
      scan,
      runScans,
      resume,
      importRecord,
      markExisting,
      want,
      changeWish,
      removeWish,
      buy,
      addManually,
      decide,
      retry,
      undo,
      remove,
      clearFinished,
      $reset,
    };
  },
  { persist: { pick: ['scans', 'checking'] } },
);
