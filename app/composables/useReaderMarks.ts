import { computed, onBeforeUnmount, ref, shallowRef } from 'vue';
import { $fetch } from '~/utils/apiFetch';
import type { ViewBox } from '~/utils/epub/view';
import type {
  Bookmark,
  Highlight,
  HighlightColor,
  Selected,
} from '~/utils/readerMarks';
import { extractFetchErrorMessage } from '~/utils/responseError';

const NOTICE_MS = 6000;

/**
 * The highlights and bookmarks of the open book, and the cards for the
 * selected words and for a highlight. A temporary link has no account, so it
 * passes null: nothing is loaded and no card opens.
 */
export function useReaderMarks(
  bookId: string | null,
  reader: {
    /** Where a highlight is, in words, such as "Chapter 3 · 12%". */
    describe(place: NonNullable<Selected['place']>): string;
    clearSelection(): void;
  },
) {
  const base = `/api/books/${encodeURIComponent(bookId ?? '')}`;
  const highlights = shallowRef<Highlight[]>([]);
  const bookmarks = shallowRef<Bookmark[]>([]);
  const loadFailed = ref(false);
  /** A short message, with a way to undo a deletion. */
  const notice = shallowRef<{ text: string; undo?: () => void } | null>(null);
  let timer: ReturnType<typeof setTimeout> | undefined;

  function show(text: string, undo?: () => void) {
    clearTimeout(timer);
    notice.value = { text, undo };
    timer = setTimeout(() => (notice.value = null), NOTICE_MS);
  }
  onBeforeUnmount(() => clearTimeout(timer));

  const inOrder = <T extends { progress: number | null }>(list: T[]) =>
    [...list].sort((a, b) => (a.progress ?? 101) - (b.progress ?? 101));

  async function load() {
    if (bookId == null) return;
    loadFailed.value = false;
    try {
      const [quotes, saved] = await Promise.all([
        $fetch<{ data: Highlight[] }>(`${base}/quotes`),
        $fetch<{ data: Bookmark[] }>(`${base}/bookmarks`),
      ]);
      highlights.value = quotes.data.filter((quote) => quote.anchor);
      bookmarks.value = saved.data;
    } catch {
      loadFailed.value = true;
    }
  }

  async function attempt<T>(
    failure: string,
    task: () => Promise<T>,
  ): Promise<T | null> {
    try {
      return await task();
    } catch (err) {
      show(extractFetchErrorMessage(err) ?? failure);
      return null;
    }
  }

  function addHighlight(body: Omit<Highlight, 'id' | 'createdAt'>) {
    return attempt('Could not save the highlight.', async () => {
      const { data } = await $fetch<{ data: Highlight }>(`${base}/quotes`, {
        method: 'POST',
        body,
      });
      highlights.value = inOrder([...highlights.value, data]);
      return data;
    });
  }

  function updateHighlight(
    highlight: Highlight,
    change: Partial<Pick<Highlight, 'color' | 'note'>>,
  ) {
    return attempt('Could not save the highlight.', async () => {
      const { data } = await $fetch<{ data: Highlight }>(
        `${base}/quotes/${encodeURIComponent(highlight.id)}`,
        {
          method: 'PUT',
          body: {
            text: highlight.text,
            location: highlight.location,
            ...change,
          },
        },
      );
      highlights.value = highlights.value.map((item) =>
        item.id === data.id ? data : item,
      );
      return data;
    });
  }

  function removeHighlight(highlight: Highlight) {
    return attempt('Could not delete the highlight.', async () => {
      await $fetch(`${base}/quotes/${encodeURIComponent(highlight.id)}`, {
        method: 'DELETE',
      });
      highlights.value = highlights.value.filter(
        (item) => item.id !== highlight.id,
      );
      show('Highlight deleted.', () => {
        notice.value = null;
        const { id: _id, createdAt: _createdAt, ...body } = highlight;
        void addHighlight(body);
      });
    });
  }

  function addBookmark(body: Omit<Bookmark, 'id' | 'createdAt'>) {
    return attempt('Could not save the bookmark.', async () => {
      const { data } = await $fetch<{ data: Bookmark }>(`${base}/bookmarks`, {
        method: 'POST',
        body,
      });
      bookmarks.value = inOrder([...bookmarks.value, data]);
      return data;
    });
  }

  function removeBookmark(bookmark: Bookmark) {
    return attempt('Could not delete the bookmark.', async () => {
      await $fetch(`${base}/bookmarks/${encodeURIComponent(bookmark.id)}`, {
        method: 'DELETE',
      });
      bookmarks.value = bookmarks.value.filter(
        (item) => item.id !== bookmark.id,
      );
    });
  }

  // The card for the selected words.
  const selection = shallowRef<(Selected & { box: ViewBox }) | null>(null);
  // The card of a highlight that is in the book. It stays open when the page is
  // laid out again, because the keyboard of a phone resizes the page while the
  // reader writes a note.
  const opened = shallowRef<{
    id: string;
    box: ViewBox;
    writing: boolean;
  } | null>(null);
  const openedHighlight = computed(() =>
    highlights.value.find((item) => item.id === opened.value?.id),
  );

  function select(selected: (Selected & { box: ViewBox }) | null) {
    selection.value = bookId == null ? null : selected;
  }

  function closeSelection() {
    if (!selection.value) return;
    selection.value = null;
    reader.clearSelection();
  }

  async function highlightSelection(color: HighlightColor, writing = false) {
    const selected = selection.value;
    if (!selected?.place) return;
    closeSelection();
    const saved = await addHighlight({
      text: selected.text,
      location: reader.describe(selected.place).slice(0, 100),
      anchor: selected.place.anchor,
      progress: selected.place.progress,
      color,
      note: '',
    });
    if (saved && writing) {
      opened.value = { id: saved.id, box: selected.box, writing };
    }
  }

  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      show('Copied.');
    } catch {
      show('Your browser did not allow copying.');
    }
  }

  return {
    selection,
    opened,
    openedHighlight,
    select,
    closeSelection,
    highlightSelection,
    copy,
    highlights,
    bookmarks,
    loadFailed,
    notice,
    load,
    updateHighlight,
    removeHighlight,
    addBookmark,
    removeBookmark,
  };
}
