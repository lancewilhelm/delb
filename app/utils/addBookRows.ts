import type { CheckResult, Wish } from '~/types/wishlist';
import type { GoogleBookItem, MetadataProviderKey } from '~/utils/bookMetadata';
import { googleThumbnail } from '~/utils/bookMetadata';
import { buildSavedBookCoverUrl } from '~/utils/covers';
import { scanVerdict } from '~/utils/scanVerdict';
import { wishLabel } from '~/utils/wishes';

/** A library book in a scan result, a search match, or a duplicate review. */
export type LibraryMatch = {
  id: string;
  title: string;
  coverImagePath: string | null;
  updatedAt?: string | null;
  authorNames: string[];
  identifiers?: Array<{ type: string; value: string }>;
  hasPhysicalCopy: boolean;
  hasEbook?: boolean;
};

export type DuplicateCandidate = { book: LibraryMatch };

/** Where one book stands in the Add books window. */
export type AddBookStatus =
  | 'waiting'
  | 'uploading'
  | 'looking'
  | 'adding'
  | 'added'
  | 'marked'
  | 'already'
  | 'replaced'
  | 'kept'
  | 'review'
  | 'notFound'
  | 'failed'
  /** A check has an answer. Nothing was saved. */
  | 'checked'
  /** The person put the book on their wishlist here. */
  | 'wished'
  /** There was no signal, so the scan waits for it. */
  | 'offline';

export type AddBookRow = {
  id: string;
  status: AddBookStatus;
  title: string;
  /** Explains a failure, or what could not be finished after a success. */
  note?: string;
  /** A failed row that a second try can fix. */
  canRetry?: boolean;
  progress?: number;
  physical: boolean;
  isbn?: string;
  book?: LibraryMatch;
  /** An Undo or a review decision is being saved. */
  busy?: boolean;
  file?: File;
  /** The provider record to import, once a search or a scan has one. */
  record?: { provider: MetadataProviderKey; item: GoogleBookItem };
  candidates?: DuplicateCandidate[];
  /** This scan asks whether the library has the book, and adds nothing. */
  checking?: boolean;
  check?: CheckResult;
  /** The book's place on the reader's wishlist. */
  wish?: Wish;
  /** Put the book on the wishlist once a check finds that it is missing. */
  wantLater?: boolean;
  /** The person chose to add the book, which a review interrupted. */
  buying?: boolean;
  /** Wishes that adding the book fulfilled. Undo puts them back. */
  takenWishes?: Wish[];
};

export type ScanResult = {
  outcome: 'added' | 'marked' | 'already' | 'review' | 'not_found';
  isbn: string;
  book?: LibraryMatch;
  provider?: MetadataProviderKey;
  item?: GoogleBookItem;
  candidates?: DuplicateCandidate[];
  takenWishes?: Wish[];
};

const BOOK_FILE = /\.(epub|pdf|mobi|azw3|cbz|cbr|cb7|cbt)$/i;

export const BOOK_FILE_ACCEPT =
  '.epub,.pdf,.mobi,.azw3,.cbz,.cbr,.cb7,.cbt,application/epub+zip,application/pdf';

/** Some browsers misreport the type of these formats, so the name decides. */
export function isBookFile(file: Pick<File, 'name'>) {
  return BOOK_FILE.test(file.name);
}

/** Rows that wait for the person to decide something. */
export function needsAttention(row: AddBookRow) {
  return ['review', 'notFound', 'failed'].includes(row.status);
}

/** Rows that Delb still has work to do for. */
export function isPending(row: AddBookRow) {
  return ['waiting', 'offline', 'uploading', 'looking', 'adding'].includes(
    row.status,
  );
}

export function isDone(row: AddBookRow) {
  return !needsAttention(row) && !isPending(row);
}

/** The cover of the scanned edition, or of the library's book. */
export function rowCover(row: AddBookRow): string | null {
  if (row.book && !row.checking)
    return buildSavedBookCoverUrl(row.book, 'thumb');
  const item = row.record?.item;
  return (
    (item && googleThumbnail(item)) ||
    buildSavedBookCoverUrl(row.book ?? row.check?.owned?.book ?? null, 'thumb')
  );
}

/** A replaced file is gone, so only new entries and new marks can be undone. */
export function canUndo(row: AddBookRow) {
  if (row.status === 'wished') return true;
  return !!row.book && (row.status === 'added' || row.status === 'marked');
}

/** What happened to a book, in one line. A list row shows it under the title. */
export function statusText(row: AddBookRow): string {
  const taken = row.takenWishes?.length ? '. Taken off your wishlist' : '';
  switch (row.status) {
    case 'waiting':
      return 'Waiting';
    case 'uploading':
      return (row.progress ?? 0) < 100
        ? `Uploading ${row.progress ?? 0}%`
        : 'Reading the file';
    case 'looking':
      return 'Looking it up';
    case 'adding':
      return 'Adding';
    case 'added':
      return `${row.physical ? 'Added as a physical copy' : 'Added to the library'}${taken}`;
    case 'marked':
      return `Physical copy marked${taken}`;
    case 'already':
      return 'Already marked as physical';
    case 'replaced':
      return 'File replaced';
    case 'kept':
      return 'Already in the library';
    case 'review':
      return 'May match a book you have';
    case 'notFound':
      return 'No book found';
    case 'offline':
      return row.wantLater
        ? 'Waiting for signal, then wishlist'
        : 'Waiting for signal';
    case 'checked':
      return scanVerdict(row).title;
    case 'wished':
      return row.wish
        ? `On your wishlist · ${wishLabel(row.wish)}`
        : 'On your wishlist';
    case 'failed':
      return row.note || 'Something went wrong';
  }
}
