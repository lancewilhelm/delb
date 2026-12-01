import { useBookSelectionStore } from '~/stores/bookSelection';
import { watch } from 'vue';

export function useBookRangeSelection(
  loadedBooks: () => readonly { id: string }[],
  selectionEnabled: () => boolean,
) {
  const selectionStore = useBookSelectionStore();
  let anchorId: string | null = null;

  function resetRangeAnchor() {
    anchorId = null;
  }

  watch(
    () => selectionStore.selectMode,
    (enabled) => {
      if (!enabled) resetRangeAnchor();
    },
  );

  function onBookToggleSelect(bookId: string, meta?: { shiftKey?: boolean }) {
    if (!selectionEnabled()) return;

    if (meta?.shiftKey && anchorId) {
      const books = loadedBooks();
      const anchorIndex = books.findIndex((book) => book.id === anchorId);
      const targetIndex = books.findIndex((book) => book.id === bookId);
      if (anchorIndex >= 0 && targetIndex >= 0) {
        const start = Math.min(anchorIndex, targetIndex);
        const end = Math.max(anchorIndex, targetIndex);
        const ids = books.slice(start, end + 1).map((book) => book.id);
        selectionStore.applySelectionRange(
          ids,
          !selectionStore.isSelected(bookId),
        );
        anchorId = bookId;
        return;
      }
    }

    selectionStore.toggle(bookId);
    anchorId = bookId;
  }

  return { onBookToggleSelect, resetRangeAnchor };
}
