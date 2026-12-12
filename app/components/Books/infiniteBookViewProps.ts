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

export function clampInt(
  n: number,
  opts: { min: number; max: number; fallback: number },
) {
  if (!Number.isFinite(n)) return opts.fallback;
  return Math.max(opts.min, Math.min(opts.max, Math.trunc(n)));
}

/** Logs paging diagnostics to the console while the `debug` prop is set. */
export function createDebugLog(view: string, props: { debug?: boolean }) {
  return (message: string, data?: Record<string, unknown>) => {
    if (!props.debug) return;
    if (data) console.debug(`[${view}]`, message, data);
    else console.debug(`[${view}]`, message);
  };
}
