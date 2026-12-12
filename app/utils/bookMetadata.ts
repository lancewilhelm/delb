export type MetadataProviderKey = 'googleBooks' | 'hardcover';

export function createMetadataImportFields(selected: boolean) {
  return {
    title: selected,
    authors: selected,
    description: selected,
    publisher: selected,
    published: selected,
    language: selected,
    genres: selected,
    cover: selected,
    identifiers: selected,
    series: selected,
    seriesIndex: selected,
    pages: selected,
  };
}

export type MetadataImportFields = ReturnType<
  typeof createMetadataImportFields
>;

export interface MetadataImportSelection {
  source: MetadataProviderKey;
  item: GoogleBookItem;
  fields: MetadataImportFields;
}

export interface GoogleBookItem {
  id: string;
  volumeInfo: {
    title?: string;
    authors?: string[];
    publisher?: string;
    publishedDate?: string;
    description?: string;
    industryIdentifiers?: Array<{ type: string; identifier: string }>;
    pageCount?: number;
    categories?: string[];
    series?: string;
    seriesIndex?: number;
    imageLinks?: { smallThumbnail?: string; thumbnail?: string };
    language?: string;
  };
}

/** The item's cover thumbnail URL without Google's page-curl effect, or ''. */
export function googleThumbnail(item: Pick<GoogleBookItem, 'volumeInfo'>) {
  const links = item.volumeInfo.imageLinks;
  return (links?.thumbnail || links?.smallThumbnail || '').replace(
    '&edge=curl',
    '',
  );
}

export interface GoogleBooksSearchResponse {
  kind: string;
  totalItems: number;
  items?: GoogleBookItem[];
}

interface HardcoverResult {
  id: number | string | null;
  title: string;
  authors: string[];
  cover: string | null;
  description: string;
  hardcover_slug: string;
  genres?: string[];
  identifiers?: Array<{ type: 'hardcover'; value: string }>;
  published?: string | null;
  pages?: number | null;
  series?: string | null;
  seriesIndex?: number | null;
  publisher?: string | null;
  language?: string | null;
}

export interface HardcoverSearchResponse {
  success: boolean;
  data?: {
    query: string;
    results: HardcoverResult[];
  };
  message?: string;
}

function trimOptionalText(
  value: string | null | undefined,
): string | undefined {
  return typeof value === 'string' ? value.trim() || undefined : undefined;
}

export function mapHardcoverResult(
  result: HardcoverResult,
  normalizeIdentifier: (value: string) => string,
): GoogleBookItem {
  const industryIdentifiers = Array.isArray(result.identifiers)
    ? result.identifiers.flatMap((entry) => {
        if (entry?.type !== 'hardcover') return [];
        const identifier = normalizeIdentifier(entry.value);
        return identifier ? [{ type: 'HARDCOVER', identifier }] : [];
      })
    : [];

  return {
    id: String(result.id ?? ''),
    volumeInfo: {
      title: result.title || undefined,
      authors: Array.isArray(result.authors) ? result.authors : undefined,
      publisher: trimOptionalText(result.publisher),
      publishedDate: trimOptionalText(result.published),
      description: result.description || undefined,
      industryIdentifiers: industryIdentifiers.length
        ? industryIdentifiers
        : undefined,
      categories:
        Array.isArray(result.genres) && result.genres.length
          ? result.genres
          : undefined,
      series: trimOptionalText(result.series),
      seriesIndex:
        typeof result.seriesIndex === 'number' &&
        !Number.isNaN(result.seriesIndex)
          ? result.seriesIndex
          : undefined,
      pageCount:
        typeof result.pages === 'number' && !Number.isNaN(result.pages)
          ? result.pages
          : undefined,
      imageLinks: result.cover ? { thumbnail: result.cover } : undefined,
      language: trimOptionalText(result.language),
    },
  };
}
