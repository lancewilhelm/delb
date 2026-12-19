import type { ShelfBook } from './bookshelf';

/** The catalog fields that can order or group books on a bookshelf. */
export type OrderedBook = {
  id: string;
  title: string;
  titleSort?: string | null;
  authorSort?: string | null;
  series?: { id: string; name: string } | null;
  seriesIndex?: number | null;
  published?: string | null;
};
export const BOOK_ORDERS = [
  { id: 'author', label: 'Author' },
  { id: 'title', label: 'Title' },
  { id: 'series', label: 'Series' },
  { id: 'published', label: 'Date published' },
  { id: 'height', label: 'Height, tallest first' },
  { id: 'width', label: 'Thickness, thickest first' },
] as const;
export type BookOrder = (typeof BOOK_ORDERS)[number]['id'];

const text = new Intl.Collator(undefined, {
  numeric: true,
  sensitivity: 'base',
});
type Key = string | number | null | undefined;
// Compare keys in turn. Books without a value come last.
function compareKeys(a: Key[], b: Key[]) {
  for (const [i, left] of a.entries()) {
    const right = b[i];
    const missing = Number(left == null) - Number(right == null);
    if (missing) return missing;
    if (left == null || right == null) continue;
    const order =
      typeof left === 'number' && typeof right === 'number'
        ? left - right
        : text.compare(String(left), String(right));
    if (order) return order;
  }
  return 0;
}
export function orderedIds(
  books: OrderedBook[],
  order: BookOrder,
  sizeOf: (id: string) => Pick<ShelfBook, 'width' | 'height'> | undefined,
): string[] {
  const keysOf = (book: OrderedBook): Key[] => {
    const series = book.series?.name;
    const title = book.titleSort || book.title;
    const byAuthor = [book.authorSort, series, book.seriesIndex, title];
    if (order === 'title') return [title];
    if (order === 'series') return [series, book.seriesIndex, ...byAuthor];
    if (order === 'published') return [book.published, ...byAuthor];
    if (order === 'author') return byAuthor;
    return [-(sizeOf(book.id)?.[order] ?? 0), ...byAuthor];
  };
  return books
    .map((book) => ({ id: book.id, keys: [...keysOf(book), book.id] }))
    .sort((a, b) => compareKeys(a.keys, b.keys))
    .map((entry) => entry.id);
}
