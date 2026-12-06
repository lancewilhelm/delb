import { computed, onBeforeUnmount } from 'vue';
import type { BookViewBook } from '~/utils/bookFields';
import {
  cancelBookDetailPrefetch,
  primeBookPreviews,
  scheduleBookDetailPrefetch,
} from '~/utils/bookPreviewCache';
import { buildBookCoverUrl } from '~/utils/covers';
import { navigateTo } from '~/utils/navigation';

export function useBookCardInteractions(
  props: Readonly<{
    book: BookViewBook;
    selectable: boolean;
    measureMetadata?: boolean;
  }>,
  emit: {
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

  const authorSummary = computed(() => {
    if (props.book.authors?.length) {
      return props.book.authors
        .map((author) => author.name)
        .filter(Boolean)
        .join(', ');
    }
    if (props.book.authorNames?.length) {
      return props.book.authorNames.filter(Boolean).join(', ');
    }
    return props.book.author ?? '';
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
    authorSummary,
    onOpenBook,
    onToggleSelect,
    onPrefetchIntent,
    onCancelPrefetchIntent,
  };
}
