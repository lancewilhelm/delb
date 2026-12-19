import { computed, nextTick, onBeforeUnmount, ref, watch, type Ref } from 'vue';
import { onBeforeRouteLeave } from 'vue-router';
import type { BookViewAnchor } from '~/components/Books/useBookViewViewport';
import { useBookRangeSelection } from '~/composables/useBookRangeSelection';
import { useBookSelectionStore } from '~/stores/bookSelection';
import type { BooksSortKey } from '~/stores/ui';
import { $fetch } from '~/utils/apiFetch';
import { fetchErrorText } from '~/utils/responseError';
import type { BookViewBook } from '~/utils/bookFields';
import { primeBookPreviews } from '~/utils/bookPreviewCache';
import { historyEntryState } from '~/utils/historyEntryState';
import {
  applyBookStatusChange,
  type BookStatusChange,
} from '~/utils/bookReadingStatus';

/** The books that a list had loaded when the reader left the page. */
export type SavedBookList = {
  endpoint: string;
  sort: BooksSortKey;
  sortDir: 'asc' | 'desc';
  books: BookViewBook[];
  nextCursor: string | null;
  anchor: BookViewAnchor;
};

// The most books that the server returns in one page.
const MAX_PAGE_SIZE = 200;

type BookPagingOptions = {
  props: {
    endpoint: string;
    sort: BooksSortKey;
    sortDir: 'asc' | 'desc';
    rootMargin: string;
    selectionEnabled: boolean;
  };
  limit: () => number;
  scrollContainerRef: Ref<HTMLElement | null>;
  sentinelRef: Ref<HTMLElement | null>;
  resetView: () => void;
  isNearBottom: () => boolean;
  currentAnchor: () => BookViewAnchor;
  holdAnchor: (anchor: BookViewAnchor) => void;
  onError: (message: string) => void;
  debugLog: (message: string, data: Record<string, unknown>) => void;
};

type BooksListResponse = {
  data?: {
    books?: BookViewBook[];
    nextCursor?: string | null;
  };
};

export function useBookPaging({
  props,
  limit,
  scrollContainerRef,
  sentinelRef,
  resetView,
  isNearBottom,
  currentAnchor,
  holdAnchor,
  onError,
  debugLog,
}: BookPagingOptions) {
  const selectionStore = useBookSelectionStore();
  if (props.selectionEnabled) selectionStore.clearSelection();

  const books = ref<BookViewBook[]>([]);
  const nextCursor = ref<string | null>(null);
  const loading = ref(false);
  const errorMessage = ref<string | null>(null);
  const hasMore = computed(() => Boolean(nextCursor.value));
  const { onBookToggleSelect, resetRangeAnchor } = useBookRangeSelection(
    () => books.value,
    () => props.selectionEnabled,
  );

  let io: IntersectionObserver | null = null;

  function teardownObserver() {
    if (io) {
      io.disconnect();
      io = null;
    }
  }

  function setupObserver() {
    teardownObserver();

    const root = scrollContainerRef.value;
    const sentinel = sentinelRef.value;
    if (!sentinel) return;

    io = new IntersectionObserver(
      (entries) => {
        const entry = entries[0];
        if (!entry) return;

        if (entry.isIntersecting && hasMore.value && !loading.value) {
          void loadNextPage();
        }
      },
      {
        root,
        rootMargin: props.rootMargin,
        threshold: 0,
      },
    );

    io.observe(sentinel);
  }

  let requestGeneration = 0;
  let refreshGeneration: number | null = null;

  // A response that was requested before a change would undo it on screen.
  function cancelRefresh() {
    if (refreshGeneration !== requestGeneration) return;
    requestGeneration += 1;
    loading.value = false;
  }

  function onBookStatusChanged(change: BookStatusChange) {
    cancelRefresh();
    applyBookStatusChange({
      books: books.value,
      change,
      endpoint: props.endpoint,
    });
    if (!books.value.length && hasMore.value) void loadNextPage();
  }

  function onBookDeleted(bookId: string) {
    cancelRefresh();
    const index = books.value.findIndex((book) => book.id === bookId);
    if (index === -1) return;
    books.value.splice(index, 1);
    if (!books.value.length && hasMore.value) void loadNextPage();
  }

  function onBookShelvesChanged() {
    if (
      new URL(props.endpoint, 'http://localhost').searchParams.has('shelfId')
    ) {
      void loadFirstPage();
    }
  }

  function reset() {
    requestGeneration += 1;
    loading.value = false;
    books.value = [];
    nextCursor.value = null;
    errorMessage.value = null;
    resetRangeAnchor();
    resetView();

    if (props.selectionEnabled) selectionStore.clearSelection();
  }

  async function fetchPage(cursor: string | null, count = limit()) {
    if (loading.value) return;

    const generation = requestGeneration;
    loading.value = true;
    errorMessage.value = null;

    try {
      debugLog('fetchPage:start', {
        append: cursor !== null,
        cursor,
        limit: count,
        current: books.value.length,
      });

      const page: BookViewBook[] = [];
      let followingCursor = cursor;
      do {
        const query: Record<string, string | number> = {
          limit: Math.min(MAX_PAGE_SIZE, count - page.length),
        };
        if (props.sort) query.sort = props.sort;
        if (props.sortDir) query.sortDir = props.sortDir;
        if (followingCursor) query.cursor = followingCursor;

        const res = await $fetch<BooksListResponse>(props.endpoint, {
          method: 'GET',
          query,
        });

        if (generation !== requestGeneration) return;
        page.push(...(res?.data?.books ?? []));
        followingCursor = res?.data?.nextCursor ?? null;
      } while (followingCursor && page.length < count);
      primeBookPreviews(page);

      if (cursor !== null) {
        const seen = new Set(books.value.map((b) => b.id));
        for (const b of page) {
          if (!seen.has(b.id)) books.value.push(b);
        }
      } else {
        books.value = page;
      }

      nextCursor.value = followingCursor;

      debugLog('fetchPage:done', {
        received: page.length,
        total: books.value.length,
        nextCursor: followingCursor,
      });
    } catch (err) {
      if (generation !== requestGeneration) return;
      const msg = fetchErrorText(err, 'Failed to load books');
      errorMessage.value = msg;
      onError(msg);
    } finally {
      if (generation === requestGeneration) {
        loading.value = false;
        if (hasMore.value && scrollContainerRef.value) {
          void nextTick().then(() => {
            if (generation === requestGeneration) maybeLoadMoreNearBottom();
          });
        }
      }
    }
  }

  // The history entry that shows this list. Read it on arrival, because the
  // browser has already moved to another entry when a back step leaves.
  let historyEntry = historyEntryState();

  async function loadFirstPage() {
    historyEntry = historyEntryState();
    reset();
    await fetchPage(null);

    await nextTick();
    setupObserver();
  }

  /**
   * Shows the list as the reader left it when they come back to this history
   * entry, then refreshes the same books in case any of them changed.
   */
  async function restoreOrLoadFirstPage() {
    const saved = historyEntry.bookList;
    delete historyEntry.bookList;
    if (
      !saved?.books.length ||
      saved.endpoint !== props.endpoint ||
      saved.sort !== props.sort ||
      saved.sortDir !== props.sortDir
    ) {
      return loadFirstPage();
    }
    books.value = saved.books;
    nextCursor.value = saved.nextCursor;
    holdAnchor(saved.anchor);
    await nextTick();
    setupObserver();
    refreshGeneration = requestGeneration;
    await fetchPage(null, saved.books.length);
    refreshGeneration = null;
  }

  onBeforeRouteLeave(() => {
    historyEntry.bookList = {
      endpoint: props.endpoint,
      sort: props.sort,
      sortDir: props.sortDir,
      books: books.value,
      nextCursor: nextCursor.value,
      anchor: currentAnchor(),
    };
  });

  async function loadNextPage() {
    if (nextCursor.value) await fetchPage(nextCursor.value);
  }

  function maybeLoadMoreNearBottom() {
    if (!hasMore.value || loading.value || !scrollContainerRef.value) return;
    if (isNearBottom()) void loadNextPage();
  }

  watch(
    [() => props.endpoint, () => props.sort, () => props.sortDir],
    async () => {
      await loadFirstPage();
    },
    { flush: 'sync' },
  );

  onBeforeUnmount(() => {
    requestGeneration += 1;
    teardownObserver();
  });

  return {
    books,
    nextCursor,
    loading,
    errorMessage,
    hasMore,
    onBookToggleSelect,
    onBookStatusChanged,
    onBookDeleted,
    onBookShelvesChanged,
    restoreOrLoadFirstPage,
    maybeLoadMoreNearBottom,
  };
}
