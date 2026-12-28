export type ReaderFile = { id: string; format: string | null };

/** The formats that Delb can show, in the order that it prefers them. */
export const READER_FORMATS = ['epub', 'pdf', 'cbz'] as const;
export type ReaderFormat = (typeof READER_FORMATS)[number];

export function selectReaderFile<T extends ReaderFile>(
  files: T[],
  requestedFormat?: unknown,
): T | null {
  const formats =
    READER_FORMATS.find((format) => format === requestedFormat) != null
      ? [requestedFormat]
      : READER_FORMATS;
  for (const format of formats) {
    const file = files.find(
      (file) => file.format?.trim().toLowerCase() === format,
    );
    if (file) return file;
  }
  return null;
}

/** The format that the reader opens for a book with these file formats. */
export function selectReaderFormat(
  formats: string[] | undefined,
): ReaderFormat | null {
  return READER_FORMATS.find((format) => formats?.includes(format)) ?? null;
}

/** Formats whose saved position is a page number. */
type PagedFormat = 'pdf' | 'cbz';

export function pageLocation(
  format: PagedFormat,
  fileId: string,
  page: number,
): string {
  return `${format}:${encodeURIComponent(fileId)}:${page}`;
}

/** The page of a location saved for this file, or page 1. */
export function savedPage(
  format: PagedFormat,
  location: string | null | undefined,
  fileId: string,
  pageCount: number,
): number {
  const prefix = `${format}:${encodeURIComponent(fileId)}:`;
  if (!location?.startsWith(prefix)) return 1;
  const raw = location.slice(prefix.length);
  if (!/^[1-9]\d*$/.test(raw)) return 1;
  const page = Number(raw);
  return Number.isSafeInteger(page) ? Math.min(page, pageCount) : 1;
}

/** Where the reader gets a book: the signed-in library or a temporary link. */
export type ReaderSource =
  { kind: 'book'; bookId: string } | { kind: 'shared'; token: string };

export type ReaderEndpoints = {
  /** Book metadata and its files. */
  book: string;
  /** One book file, chosen with `?format=` and `?fileId=`. */
  download: string;
  /** The page that the reader's back button opens. */
  back: string;
  /** The signed-in reader's saved position and progress history. A temporary link has none. */
  tracking: { position: string; progressLogs: string } | null;
};

export function readerEndpoints(source: ReaderSource): ReaderEndpoints {
  if (source.kind === 'shared') {
    const token = encodeURIComponent(source.token);
    const api = `/api/shared/${token}`;
    return {
      book: api,
      download: `${api}/download`,
      back: `/s/${token}`,
      tracking: null,
    };
  }
  const id = encodeURIComponent(source.bookId);
  const api = `/api/books/${id}`;
  return {
    book: api,
    download: `${api}/download`,
    back: `/books/${id}`,
    tracking: {
      position: `${api}/reading-position`,
      progressLogs: `${api}/progress-logs`,
    },
  };
}
