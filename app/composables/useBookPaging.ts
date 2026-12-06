import { computed, nextTick, onBeforeUnmount, ref, watch, type Ref } from 'vue';
import { useBookRangeSelection } from '~/composables/useBookRangeSelection';
import { useBookSelectionStore } from '~/stores/bookSelection';
import type { BooksSortKey } from '~/stores/ui';
import { $fetch } from '~/utils/apiFetch';
import type { BookViewBook } from '~/utils/bookFields';
import { primeBookPreviews } from '~/utils/bookPreviewCache';
import {
  applyBookStatusChange,
  type BookStatusChange,
} from '~/utils/bookReadingStatus';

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
  onError: (message: string) => void;
  debugLog: (message: string, data: Record<string, unknown>) => void;
};

type FetchErrorLike = {
  data?: { message?: string };
  statusMessage?: string;
  message?: string;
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
  onError,
  debugLog,
}: BookPagingOptions) {
  const selectionStore = useBookSelectionStore();
  if (props.selectionEnabled) selectionStore.resetForScope({ kind: 'all' });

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

  function onBookStatusChanged(change: BookStatusChange) {
    applyBookStatusChange({
      books: books.value,
      change,
      endpoint: props.endpoint,
    });
    if (props.selectionEnabled) {
      selectionStore.setKnownBookIdsInScope(books.value.map((book) => book.id));
    }
    if (!books.value.length && hasMore.value) void loadNextPage();
  }

  function onBookDeleted(bookId: string) {
    const index = books.value.findIndex((book) => book.id === bookId);
    if (index === -1) return;
    books.value.splice(index, 1);
    if (props.selectionEnabled) {
      selectionStore.setKnownBookIdsInScope(books.value.map((book) => book.id));
    }
    if (!books.value.length && hasMore.value) void loadNextPage();
  }

  function onBookShelvesChanged() {
    if (
      new URL(props.endpoint, 'http://localhost').searchParams.has('shelfId')
    ) {
      void loadFirstPage();
    }
  }

  let requestGeneration = 0;

  function reset(preserveSelection: boolean) {
    requestGeneration += 1;
    loading.value = false;
    books.value = [];
    nextCursor.value = null;
    errorMessage.value = null;
    resetRangeAnchor();
    resetView();

    if (props.selectionEnabled) {
      if (!preserveSelection) selectionStore.clearSelection();
      selectionStore.setKnownBookIdsInScope([]);
    }
  }

  async function fetchPage(cursor: string | null) {
    if (loading.value) return;

    const generation = requestGeneration;
    loading.value = true;
    errorMessage.value = null;

    try {
      const pageLimit = limit();
      debugLog('fetchPage:start', {
        append: cursor !== null,
        cursor,
        limit: pageLimit,
        current: books.value.length,
      });

      const query: Record<string, string | number> = {
        limit: pageLimit,
      };
      if (props.sort) query.sort = props.sort;
      if (props.sortDir) query.sortDir = props.sortDir;
      if (cursor) query.cursor = cursor;

      const res = await $fetch<BooksListResponse>(props.endpoint, {
        method: 'GET',
        query,
      });

      if (generation !== requestGeneration) return;
      const page = res?.data?.books ?? [];
      const followingCursor = res?.data?.nextCursor ?? null;
      primeBookPreviews(page);

      if (cursor !== null) {
        const seen = new Set(books.value.map((b) => b.id));
        for (const b of page) {
          if (!seen.has(b.id)) books.value.push(b);
        }
      } else {
        books.value = page;
      }

      if (props.selectionEnabled) {
        selectionStore.addKnownBookIdsInScope(page.map((b) => b.id));
      }

      nextCursor.value = followingCursor;

      debugLog('fetchPage:done', {
        received: page.length,
        total: books.value.length,
        nextCursor: followingCursor,
      });
    } catch (err) {
      if (generation !== requestGeneration) return;
      const e = err as FetchErrorLike;
      const msg =
        e?.data?.message ||
        e?.statusMessage ||
        e?.message ||
        'Failed to load books';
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

  async function loadFirstPage(preserveSelection = false) {
    reset(preserveSelection);
    await fetchPage(null);

    await nextTick();
    setupObserver();
  }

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
    loadFirstPage,
    maybeLoadMoreNearBottom,
  };
}
