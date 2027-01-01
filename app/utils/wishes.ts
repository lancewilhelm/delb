import type { Ownership, Wish, WishForm } from '~/types/wishlist';
import type { LibraryMatch } from '~/utils/addBookRows';

export const WISH_FORMS = [
  { value: 'any', label: 'Either' },
  { value: 'print', label: 'Print' },
  { value: 'ebook', label: 'Ebook' },
] as const satisfies readonly { value: WishForm; label: string }[];

export function wishLabel(wish: Pick<Wish, 'form' | 'thisEdition'>): string {
  const label = WISH_FORMS.find((form) => form.value === wish.form)!.label;
  return wish.thisEdition ? `${label} · This edition` : label;
}

/**
 * Whether the library now has what the reader wants. A reader who wants either
 * form of a book they had already wants the form that was missing.
 */
export function wishFulfilled(
  wish: Pick<Wish, 'form' | 'thisEdition' | 'bookId'>,
  owned: Ownership | null | undefined,
): boolean {
  if (!owned) return false;
  const print = wish.thisEdition ? owned.hasThisPrint : owned.hasPrint;
  const ebook = wish.thisEdition ? owned.hasThisEbook : owned.hasEbook;
  if (wish.form === 'ebook') return ebook;
  if (wish.form === 'print') return print;
  // With one edition, the book they had counts only if it is that edition.
  const had = wish.thisEdition ? wish.bookId === owned.book.id : !!wish.bookId;
  return had ? print && ebook : print || ebook;
}

/** What the library has of a wished book, or '' when it has nothing. */
export function wishNote(wish: Wish): string {
  const owned = wish.owned;
  if (!owned) return '';
  if (wishFulfilled(wish, owned)) return 'Now in the library';
  if (
    wish.thisEdition &&
    (wish.form === 'print'
      ? owned.hasPrint
      : wish.form === 'ebook'
        ? owned.hasEbook
        : !owned.sameEdition && (owned.hasPrint || owned.hasEbook))
  )
    return 'You have another edition';
  if (owned.hasEbook)
    return wish.bookId ? 'You have the ebook' : 'Ebook now in the library';
  if (owned.hasPrint)
    return wish.bookId
      ? 'You have this in print'
      : 'Print copy now in the library';
  return '';
}

/** What the library has, after the reader says that a match is the same book. */
export function ownershipOf(book: LibraryMatch): Ownership {
  const hasEbook = !!book.hasEbook;
  return {
    book,
    hasPrint: book.hasPhysicalCopy,
    hasEbook,
    sameEdition: false,
    hasThisPrint: false,
    hasThisEbook: false,
    // The ISBN of a book with both forms can belong to the ebook.
    otherEdition:
      book.hasPhysicalCopy &&
      !hasEbook &&
      !!book.identifiers?.some(({ type }) => /^isbn/i.test(type)),
  };
}
