import { ref, shallowRef } from 'vue';
import type { LibraryKind, SearchEntry } from '~/utils/searchEntries';

type Named = { id: string; name: string };
type SearchBuckets = {
  books: {
    id: string;
    title: string;
    subtitle?: string | null;
    identifiers?: { type: string; value: string }[];
    coverImagePath?: string | null;
    updatedAt?: string;
  }[];
  authors: Named[];
  series: Named[];
  shelves: Named[];
  publishers: Named[];
  genres: Named[];
  tags: Named[];
};
export type SearchResponse = { data: { buckets: SearchBuckets } };

const NAMED_BUCKETS = [
  { bucket: 'authors', kind: 'author', icon: 'lucide:user' },
  { bucket: 'series', kind: 'series', icon: 'lucide:layers' },
  { bucket: 'shelves', kind: 'shelf', icon: 'lucide:library' },
  { bucket: 'publishers', kind: 'publisher', icon: 'lucide:building-2' },
  { bucket: 'genres', kind: 'genre', icon: 'lucide:shapes' },
  { bucket: 'tags', kind: 'tag', icon: 'lucide:tag' },
] as const satisfies readonly {
  bucket: keyof SearchBuckets;
  kind: LibraryKind;
  icon: string;
}[];

function toEntries(buckets: SearchBuckets): SearchEntry[] {
  return [
    ...buckets.books.map((book): SearchEntry => {
      const authors = book.subtitle ?? '';
      return {
        id: `book:${book.id}`,
        kind: 'book',
        name: book.title,
        detail: authors,
        control: { type: 'link', to: `/books/${book.id}` },
        book: { ...book, authors },
        identifiers: book.identifiers?.map(({ value }) => value),
        matched: true,
      };
    }),
    // Each bucket name is also the route prefix.
    ...NAMED_BUCKETS.flatMap(({ bucket, kind, icon }) =>
      buckets[bucket].map(({ id, name }): SearchEntry => ({
        id: `${kind}:${id}`,
        kind,
        name,
        icon,
        control: { type: 'link', to: `/${bucket}/${id}` },
        matched: true,
      })),
    ),
  ];
}

/**
 * Library results for a query that changes as the reader types. The last
 * results stay in `entries` until the next ones arrive.
 */
export function useLibrarySearch(
  request: (
    query: { q: string; limit: number },
    signal: AbortSignal,
  ) => Promise<SearchResponse>,
  delay = 150,
) {
  const entries = shallowRef<SearchEntry[]>([]);
  const pending = ref(false);
  const failed = ref(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let start: (() => void) | undefined;
  let controller: AbortController | undefined;

  function cancel() {
    clearTimeout(timer);
    start = undefined;
    controller?.abort();
    controller = undefined;
  }

  async function load(q: string, limit: number) {
    start = undefined;
    const current = new AbortController();
    controller = current;
    try {
      const response = await request({ q, limit }, current.signal);
      if (controller !== current) return;
      entries.value = toEntries(response.data.buckets);
    } catch {
      if (controller !== current) return;
      entries.value = [];
      failed.value = true;
    }
    pending.value = false;
  }

  function search(q: string, limit: number) {
    cancel();
    failed.value = false;
    pending.value = q !== '';
    if (!q) {
      entries.value = [];
      return;
    }
    start = () => void load(q, limit);
    timer = setTimeout(start, delay);
  }

  /** Sends a waiting search now instead of after the typing delay. */
  function flush() {
    clearTimeout(timer);
    start?.();
  }

  return { entries, pending, failed, search, flush };
}
