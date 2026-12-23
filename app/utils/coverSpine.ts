import { buildBookCoverUrl } from './covers';

/** Text color that stays readable on a cover spine. */
export type SpineInk = 'light' | 'dark';

/**
 * The spine that the server draws from a book's cover, or null without a cover.
 * Bookshelf catalogs send `coverVersion`; dashboard books carry the cover path
 * and the update time instead.
 */
export function coverSpineSrc(book: {
  id: string;
  coverVersion?: number | null;
  coverImagePath?: string | null;
  updatedAt?: string | number | Date | null;
}): string | null {
  if (book.coverVersion == null && !book.coverImagePath) return null;
  return buildBookCoverUrl({
    bookId: book.id,
    variant: 'spine',
    updatedAt:
      book.coverVersion == null ? book.updatedAt : book.coverVersion * 1000,
  });
}

/**
 * The server draws dark spines 96 pixels wide and pale ones 97, because an
 * image's size is readable even where the browser blocks its pixels
 * (`internal/books/cover_spine.go`).
 */
export function coverSpineInk(image: { naturalWidth: number }): SpineInk {
  return image.naturalWidth % 2 === 1 ? 'dark' : 'light';
}
