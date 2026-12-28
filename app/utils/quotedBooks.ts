import { foldForSearch } from './epub/search';
import {
  highlightsAsMarkdown,
  type Highlight,
  type HighlightColor,
} from './readerMarks';

/** A book with the passages that the reader saved from it. */
export type QuotedBook = {
  id: string;
  title: string;
  authors: string[];
  coverImagePath: string | null;
  updatedAt: string;
  quotes: Highlight[];
};

/**
 * The passages that have one of the colors and contain the search text, in
 * their words, note, or location. A search that matches the title or an author
 * keeps every passage of the book. No colors means any color.
 */
export function filterQuotedBooks(
  books: QuotedBook[],
  search: string,
  colors: HighlightColor[],
): QuotedBook[] {
  const needle = foldForSearch(search.trim());
  const matches = (text: string) => foldForSearch(text).includes(needle);
  return books
    .map((book) => {
      const wholeBook = !needle || [book.title, ...book.authors].some(matches);
      return {
        ...book,
        quotes: book.quotes.filter(
          (quote) =>
            (!colors.length ||
              (quote.color !== '' && colors.includes(quote.color))) &&
            (wholeBook ||
              [quote.text, quote.note, quote.location].some(matches)),
        ),
      };
    })
    .filter((book) => book.quotes.length > 0);
}

export function quotedBooksSummary(books: QuotedBook[]): string {
  const quotes = books.reduce((sum, book) => sum + book.quotes.length, 0);
  return `${quotes} from ${books.length} ${books.length === 1 ? 'book' : 'books'}`;
}

export function quotedBooksAsMarkdown(books: QuotedBook[]): string {
  return books
    .map((book) => highlightsAsMarkdown(book.title, book.quotes))
    .join('\n');
}
