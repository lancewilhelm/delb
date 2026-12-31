import { $fetch } from '~/utils/apiFetch';
import {
  googleThumbnail,
  mapHardcoverResult,
  type GoogleBookItem,
  type HardcoverSearchResponse,
  type MetadataProviderKey,
} from '~/utils/bookMetadata';
import { fetchGoogleBooksItems } from '~/utils/bookMetadataClient';
import { extractFetchErrorMessage } from '~/utils/responseError';

export type MetadataResult = {
  source: MetadataProviderKey;
  id: string;

  // unified fields used by the UI
  title?: string;
  authors?: string[];
  publisher?: string;
  publishedDate?: string;
  description?: string;
  language?: string;
  categories?: string[];
  industryIdentifiers?: Array<{ type: string; identifier: string }>;
  imageUrl?: string;

  // passthrough so existing import flow keeps working
  googleItem?: GoogleBookItem;
};

const providerSearches: Record<
  MetadataProviderKey,
  { name: string; search: (q: string) => Promise<MetadataResult[]> }
> = {
  googleBooks: { name: 'Google Books', search: searchGoogleBooks },
  hardcover: { name: 'Hardcover', search: searchHardcover },
};

async function searchGoogleBooks(q: string): Promise<MetadataResult[]> {
  const items = await fetchGoogleBooksItems(q);
  return items.map((item) => ({
    source: 'googleBooks',
    id: item.id,
    title: item.volumeInfo.title,
    authors: item.volumeInfo.authors,
    publisher: item.volumeInfo.publisher,
    publishedDate: item.volumeInfo.publishedDate,
    description: item.volumeInfo.description,
    language: item.volumeInfo.language,
    categories: item.volumeInfo.categories,
    industryIdentifiers: item.volumeInfo.industryIdentifiers?.map((x) => ({
      type: (x.type ?? '').toString(),
      identifier: (x.identifier ?? '').toString(),
    })),
    imageUrl: googleThumbnail(item),
    googleItem: item,
  }));
}

async function searchHardcover(q: string): Promise<MetadataResult[]> {
  const resp = await $fetch<HardcoverSearchResponse>(
    '/api/books/metadata/hardcover/search',
    {
      method: 'GET',
      params: { q },
    },
  );

  const items = resp?.data?.results ?? [];
  return items
    .filter((x) => x && x.id !== null)
    .map((x) => {
      const googleLike = mapHardcoverResult(x, (value) =>
        typeof value === 'string' ? value.trim().replace(/[\s-]+/g, '') : '',
      );
      return {
        source: 'hardcover',
        id: String(x.id),
        title: x.title,
        authors: x.authors,
        publisher: googleLike.volumeInfo.publisher,
        publishedDate: googleLike.volumeInfo.publishedDate,
        description: x.description,
        imageUrl: x.cover ?? undefined,
        googleItem: googleLike,
      };
    });
}

/** Searches the providers together. One that fails does not hide the others. */
export async function searchMetadata(
  query: string,
  providers: MetadataProviderKey[],
): Promise<{ results: MetadataResult[]; errors: string[] }> {
  const tasks = providers.map((key) => ({
    name: providerSearches[key].name,
    request: providerSearches[key].search(query),
  }));

  const resultsByProvider = await Promise.allSettled(
    tasks.map((task) => task.request),
  );
  const results = resultsByProvider.flatMap((result) =>
    result.status === 'fulfilled' ? result.value : [],
  );
  const errors = tasks.flatMap((task, i) => {
    const result = resultsByProvider[i];
    if (result?.status !== 'rejected') return [];
    const detail = extractFetchErrorMessage(result.reason);
    if (detail) {
      if (detail.toLowerCase().includes(task.name.toLowerCase())) {
        return [detail];
      }
      return [`${task.name}: ${detail}`];
    }
    return [`Search failed for ${task.name}.`];
  });

  return { results, errors };
}
