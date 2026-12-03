import { $fetch } from '~/utils/apiFetch';
import type { GoogleBooksSearchResponse } from '~/utils/bookMetadata';

export async function fetchGoogleBooksItems(q: string) {
  const response = await $fetch<GoogleBooksSearchResponse>(
    '/api/books/metadata/search',
    {
      method: 'GET',
      params: { q },
    },
  );
  return response.items ?? [];
}
