import { onScopeDispose, ref } from 'vue';
import type { TbrBook } from '~/types/tbr';
import { $fetch } from '~/utils/apiFetch';
import { primeBookPreviews } from '~/utils/bookPreviewCache';

/** The reader's TBR queue, in rank order, and the changes they can make to it. */
export function useTbrQueue() {
  const books = ref<TbrBook[]>([]);
  const loading = ref(true);
  const busy = ref(false);
  const error = ref('');
  const announcement = ref('');
  let controller: AbortController | null = null;
  let rationaleSequence = 0;
  const rationaleSaves = new Map<string, { value: string; sequence: number }>();

  function rationaleSaved(bookId: string, value: string) {
    rationaleSaves.set(bookId, { value, sequence: ++rationaleSequence });
    const book = books.value.find((item) => item.id === bookId);
    if (book) book.rationale = value;
  }

  async function refresh() {
    const startedAt = rationaleSequence;
    controller = new AbortController();
    const response = await $fetch<{
      data: { books: TbrBook[]; count: number };
    }>('/api/tbr', { signal: controller.signal });
    books.value = response.data.books.map((book) => {
      const saved = rationaleSaves.get(book.id);
      // A rationale can save while this queue request is in flight.
      return saved && saved.sequence > startedAt
        ? { ...book, rationale: saved.value }
        : book;
    });
    primeBookPreviews(books.value);
  }

  async function load() {
    loading.value = true;
    error.value = '';
    try {
      await refresh();
    } catch {
      if (!controller?.signal.aborted)
        error.value = 'Could not load your TBR queue. Try again.';
    } finally {
      loading.value = false;
    }
  }

  async function move(bookId: string, rank: number) {
    if (busy.value) return;
    const book = books.value.find((item) => item.id === bookId);
    if (!book || rank < 1 || rank > books.value.length || book.rank === rank)
      return;
    busy.value = true;
    error.value = '';
    let saved = false;
    controller = new AbortController();
    try {
      await $fetch(`/api/books/${encodeURIComponent(bookId)}/status`, {
        method: 'POST',
        body: { tbrRank: rank },
        signal: controller.signal,
      });
      saved = true;
      await refresh();
      announcement.value = `${book.title} moved to position ${books.value.find((item) => item.id === bookId)?.rank ?? rank}.`;
    } catch {
      if (!controller?.signal.aborted)
        error.value = saved
          ? 'Order saved, but the queue could not refresh. Reload the queue to continue.'
          : 'Could not save the order. Your previous order is kept. Reload the queue and try again.';
    } finally {
      busy.value = false;
    }
  }

  /** Takes a book off the page after it left the queue, then renumbers. */
  async function removed(bookId: string) {
    books.value = books.value
      .filter((book) => book.id !== bookId)
      .map((book, index) => ({ ...book, rank: index + 1 }));
    // The next move must start from the ranks that the server now has.
    busy.value = true;
    try {
      await refresh();
    } catch {
      if (!controller?.signal.aborted)
        error.value =
          'The queue changed, but it could not refresh. Reload the queue to continue.';
    } finally {
      busy.value = false;
    }
  }

  onScopeDispose(() => controller?.abort());

  return {
    books,
    loading,
    busy,
    error,
    announcement,
    load,
    move,
    removed,
    rationaleSaved,
  };
}
