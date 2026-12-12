import type { BooksSortKey, SortDirection } from '../stores/ui';
import { $fetch } from './apiFetch';

type Page = {
  success: boolean;
  message?: string;
  data?: { books: { id: string }[]; nextCursor?: string | null };
};

export async function fetchBookIds(
  endpoint: string,
  sort: BooksSortKey = 'dateAdded',
  sortDir: SortDirection = 'asc',
) {
  const ids: string[] = [];
  const seen = new Set<string>();
  let cursor: string | undefined;
  do {
    const page: Page = await $fetch<Page>(endpoint, {
      query: { idsOnly: '1', limit: 20000, sort, sortDir, cursor },
    });
    if (!page.success || !Array.isArray(page.data?.books))
      throw new Error(page.message || 'Could not load your books.');
    for (const book of page.data.books) ids.push(book.id);
    cursor = page.data.nextCursor ?? undefined;
    if (cursor && seen.has(cursor))
      throw new Error('Could not finish loading your books.');
    if (cursor) seen.add(cursor);
  } while (cursor);
  return ids;
}
