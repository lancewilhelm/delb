import type { DuplicateCandidate, LibraryMatch } from '~/utils/addBookRows';
import type { GoogleBookItem, MetadataProviderKey } from '~/utils/bookMetadata';

export type WishForm = 'any' | 'print' | 'ebook';

/** Which forms of one book the library has. */
export type Ownership = {
  book: LibraryMatch;
  hasPrint: boolean;
  hasEbook: boolean;
  /** An entry records the wanted ISBN. */
  sameEdition: boolean;
  /** That entry is a print copy. */
  hasThisPrint: boolean;
  /** An entry with the wanted ISBN has an ebook. */
  hasThisEbook: boolean;
  /** Every print copy is known to be another edition. */
  otherEdition: boolean;
};

/** A book on the reader's own wishlist. */
export type Wish = {
  id: string;
  rank: number;
  form: WishForm;
  thisEdition: boolean;
  title: string;
  authors: string[];
  isbn: string | null;
  note: string;
  provider: MetadataProviderKey | null;
  item: GoogleBookItem | null;
  /** The library book that the reader had in another form when they wished. */
  bookId: string | null;
  owned: Ownership | null;
};

export type NewWish = Pick<Wish, 'form'> & {
  thisEdition?: boolean;
  isbn?: string | null;
  provider?: MetadataProviderKey | null;
  item?: GoogleBookItem | null;
  bookId?: string | null;
};

export type WishChange = Partial<
  Pick<Wish, 'form' | 'thisEdition' | 'note' | 'rank'>
>;

/** What a check found out about a scanned ISBN. */
export type CheckResult = {
  outcome: 'new' | 'owned' | 'maybe' | 'not_found';
  isbn: string;
  provider?: MetadataProviderKey;
  item?: GoogleBookItem;
  owned?: Ownership;
  candidates?: DuplicateCandidate[];
  series?: { name: string; number: number | null; owned: number[] };
  wish?: Wish;
  /** The forms of the reader's other wishes for this book. */
  otherWishForms?: WishForm[];
};
