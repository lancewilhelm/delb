import type { BooksSortKey } from '~/stores/ui';

export type InfiniteBookViewProps = {
  endpoint?: string;
  emptyMessage?: string;
  sort?: BooksSortKey;
  sortDir?: 'asc' | 'desc';
  rootMargin?: string;
  bufferRows?: number;
  debug?: boolean;
  selectionEnabled?: boolean;
};

export const infiniteBookViewDefaults = {
  endpoint: '/api/books',
  emptyMessage: 'No books yet. Use Upload in the header to add one.',
  sort: 'dateAdded',
  sortDir: 'desc',
  rootMargin: '1000px',
  debug: false,
  selectionEnabled: true,
} satisfies Required<Omit<InfiniteBookViewProps, 'bufferRows'>>;
