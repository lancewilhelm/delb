import { $fetch } from '~/utils/apiFetch';
import type { UserBookStatusValue } from '#shared/reading-status';

/** A book from `GET /api/series/{id}/books`, which lists them in series order. */
export type SeriesBook = {
  id: string;
  title: string;
  coverImagePath: string | null;
  updatedAt?: string;
  seriesIndex: number | null;
  status: UserBookStatusValue | null;
  /** The reader's latest progress, for a book that they are reading. */
  progressPercent: number | null;
  formats: string[];
};

export type Series = {
  series: { id: string; name: string };
  books: SeriesBook[];
};

/** Whole numbers with no book, from `first` to `last`. */
export type SeriesGap = { first: number; last: number };

export type SeriesEntry =
  | { kind: 'book'; key: string; book: SeriesBook }
  | { kind: 'gap'; key: string; gap: SeriesGap };

/** A longer run of missing numbers takes one place instead of one per number. */
const LONGEST_SEPARATE_GAP = 3;

/** The whole numbers strictly between two series numbers. */
function numbersBetween(before: number, after: number): SeriesGap | null {
  const first = Math.floor(before) + 1;
  const last = Math.ceil(after) - 1;
  return first <= last ? { first, last } : null;
}

/**
 * The series as the page shows it: its books in order, with the missing whole
 * numbers between them. Delb does not know how long a series is, so nothing is
 * missing before the first book or after the last one.
 */
export function seriesEntries(books: SeriesBook[]): SeriesEntry[] {
  const entries: SeriesEntry[] = [];
  let previous: number | null = null;
  for (const book of books) {
    if (book.seriesIndex != null) {
      const gap =
        previous == null ? null : numbersBetween(previous, book.seriesIndex);
      if (gap) entries.push(...gapEntries(gap));
      previous = book.seriesIndex;
    }
    entries.push({ kind: 'book', key: book.id, book });
  }
  return entries;
}

function gapEntries({ first, last }: SeriesGap): SeriesEntry[] {
  const count = last - first + 1;
  const gaps =
    count > LONGEST_SEPARATE_GAP
      ? [{ first, last }]
      : Array.from({ length: count }, (_, i) => ({
          first: first + i,
          last: first + i,
        }));
  return gaps.map((gap) => ({ kind: 'gap', key: `gap-${gap.first}`, gap }));
}

export function gapLabel({ first, last }: SeriesGap): string {
  return first === last ? String(first) : `${first}–${last}`;
}

/** "3 and 5 are missing", or an empty string when no number is missing. */
export function missingNumbersText(entries: SeriesEntry[]): string {
  const gaps = entries.flatMap((entry) =>
    entry.kind === 'gap' ? [entry.gap] : [],
  );
  if (!gaps.length) return '';
  if (gaps.length > 5) {
    const count = gaps.reduce((sum, g) => sum + g.last - g.first + 1, 0);
    return `${count} numbers are missing`;
  }
  const labels = gaps.map(gapLabel);
  const single = gaps.length === 1 && gaps[0]!.first === gaps[0]!.last;
  const list = new Intl.ListFormat('en').format(labels);
  return `${list} ${single ? 'is' : 'are'} missing`;
}

export type NextInSeries = {
  seriesName: string;
  book: SeriesBook;
  number: number;
  /** Whole numbers between the two books that have no book. */
  skipped: SeriesGap | null;
};

/** The book with the next higher number, or null after the last one. */
export function nextInSeries(
  { series, books }: Series,
  bookId: string,
): NextInSeries | null {
  const current = books.find((book) => book.id === bookId)?.seriesIndex;
  if (current == null) return null;
  const book = books.find(
    ({ seriesIndex }) => seriesIndex != null && seriesIndex > current,
  );
  if (book?.seriesIndex == null) return null;
  return {
    seriesName: series.name,
    book,
    number: book.seriesIndex,
    skipped: numbersBetween(current, book.seriesIndex),
  };
}

/** "Book 4. Book 3 is not in the library." */
export function nextInSeriesNote({ number, skipped }: NextInSeries): string {
  if (!skipped) return `Book ${number}.`;
  return skipped.first === skipped.last
    ? `Book ${number}. Book ${skipped.first} is not in the library.`
    : `Book ${number}. Books ${gapLabel(skipped)} are not in the library.`;
}

export async function fetchSeries(seriesId: string): Promise<Series> {
  const res = await $fetch<{ data: Series }>(
    `/api/series/${encodeURIComponent(seriesId)}/books`,
  );
  return res.data;
}

/** The series that a book belongs to, or null when it has none. */
export async function fetchSeriesOfBook(
  bookId: string,
): Promise<Series | null> {
  const res = await $fetch<{
    data: { book: { series?: { id: string } | null } };
  }>(`/api/books/${encodeURIComponent(bookId)}`);
  const seriesId = res.data.book.series?.id;
  return seriesId ? fetchSeries(seriesId) : null;
}
