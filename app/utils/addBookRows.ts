import type { GoogleBookItem, MetadataProviderKey } from '~/utils/bookMetadata';

/** A library book in a scan result, a search match, or a duplicate review. */
export type LibraryMatch = {
  id: string;
  title: string;
  coverImagePath: string | null;
  updatedAt?: string | null;
  authorNames: string[];
  hasPhysicalCopy: boolean;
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
  | 'failed';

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
};

export type ScanResult = {
  outcome: 'added' | 'marked' | 'already' | 'review' | 'not_found';
  isbn: string;
  book?: LibraryMatch;
  provider?: MetadataProviderKey;
  item?: GoogleBookItem;
  candidates?: DuplicateCandidate[];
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
  return ['waiting', 'uploading', 'looking', 'adding'].includes(row.status);
}

export function isDone(row: AddBookRow) {
  return !needsAttention(row) && !isPending(row);
}

/** A replaced file is gone, so only new entries and new marks can be undone. */
export function canUndo(row: AddBookRow) {
  return !!row.book && (row.status === 'added' || row.status === 'marked');
}

export function statusText(row: AddBookRow): string {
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
      return row.physical ? 'Added as a physical copy' : 'Added to the library';
    case 'marked':
      return 'Physical copy marked';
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
    case 'failed':
      return row.note || 'Something went wrong';
  }
}
