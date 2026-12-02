import { computed, onBeforeUnmount } from 'vue';
import { useBookCardContextMenu } from '~/composables/useBookCardContextMenu';
import type { BookViewBook } from '~/utils/bookFields';
import {
  cancelBookDetailPrefetch,
  primeBookPreviews,
  scheduleBookDetailPrefetch,
} from '~/utils/bookPreviewCache';
import type { BookStatusChange } from '~/utils/bookReadingStatus';
import { buildBookCoverUrl } from '~/utils/covers';
import { navigateTo } from '~/utils/navigation';

export function useBookCardInteractions(
  props: Readonly<{
    book: BookViewBook;
    selectable: boolean;
    measureMetadata?: boolean;
  }>,
  emit: {
    (e: 'status-change', change: BookStatusChange): void;
    (e: 'toggle-select', bookId: string, meta: { shiftKey?: boolean }): void;
  },
) {
  const coverSrc = computed(() => {
    if (!props.book.id || !props.book.coverImagePath) return null;
    return buildBookCoverUrl({
      bookId: props.book.id,
      variant: 'thumb',
      updatedAt: props.book.updatedAt,
    });
  });

  const getContextMenuItems = useBookCardContextMenu({
    bookId: () => props.book.id,
    bookTitle: () => props.book.title,
    onChanged: (change) => emit('status-change', change),
  });

  function onToggleSelect(event?: MouseEvent) {
    emit('toggle-select', props.book.id, { shiftKey: event?.shiftKey });
  }

  function onOpenBook(event?: MouseEvent) {
    if (props.selectable) {
      onToggleSelect(event);
      return;
    }
    primeBookPreviews([props.book]);
    navigateTo(`/books/${props.book.id}`);
  }

  function onPrefetchIntent() {
    if (props.selectable || props.measureMetadata || !props.book.id) return;
    primeBookPreviews([props.book]);
    scheduleBookDetailPrefetch(props.book.id);
  }

  function onCancelPrefetchIntent() {
    if (!props.book.id) return;
    cancelBookDetailPrefetch(props.book.id);
  }

  onBeforeUnmount(onCancelPrefetchIntent);

  return {
    coverSrc,
    getContextMenuItems,
    onOpenBook,
    onToggleSelect,
    onPrefetchIntent,
    onCancelPrefetchIntent,
  };
}
