import { readingStatusOptions } from '~/utils/bookReadingStatus';
import { $fetch } from '~/utils/apiFetch';

/** Filters with a list of values. A book matches any value of one filter. */
export const LIST_FILTERS = [
  { key: 'status', label: 'Status' },
  { key: 'genres', label: 'Genre' },
  { key: 'tags', label: 'Tag' },
  { key: 'authors', label: 'Author' },
  { key: 'series', label: 'Series' },
  { key: 'lengths', label: 'Length' },
  { key: 'files', label: 'File' },
] as const;
export type ListFilterKey = (typeof LIST_FILTERS)[number]['key'];

/** List filters whose values are catalog IDs, which the server names. */
const CATALOG_FILTERS: readonly ListFilterKey[] = [
  'genres',
  'tags',
  'authors',
  'series',
];
export const isCatalogFilter = (key: ListFilterKey) =>
  CATALOG_FILTERS.includes(key);

const TEXT_FILTERS = [
  'addedStart',
  'addedEnd',
  'finishedStart',
  'finishedEnd',
  'physical',
  'audiobook',
] as const;

/** Every filter except the title, which belongs to the history entry. */
export type BookFilters = Record<ListFilterKey, string[]> &
  Record<(typeof TEXT_FILTERS)[number], string>;

export function emptyBookFilters(): BookFilters {
  return {
    status: [],
    genres: [],
    tags: [],
    authors: [],
    series: [],
    lengths: [],
    files: [],
    addedStart: '',
    addedEnd: '',
    finishedStart: '',
    finishedEnd: '',
    physical: '',
    audiobook: '',
  };
}

/** Labels of the values that Delb defines, in the order that it offers them. */
export const FIXED_LABELS: Record<ListFilterKey, Record<string, string>> = {
  status: {
    ...Object.fromEntries(readingStatusOptions.map((o) => [o.value, o.label])),
    none: 'No status',
  },
  genres: { none: 'No genre' },
  tags: { none: 'No tag' },
  authors: { none: 'No author' },
  series: { none: 'Not in a series' },
  lengths: {
    short: 'Under 250 pages',
    medium: '250 to 399 pages',
    long: '400 pages or more',
    none: 'Unknown length',
  },
  files: {
    has: 'Any file',
    epub: 'EPUB',
    pdf: 'PDF',
    mobi: 'MOBI',
    azw3: 'AZW3',
    cbz: 'CBZ',
    none: 'No files',
  },
};

/**
 * The filters as the query of `GET /api/books`. Values are sorted, so equal
 * filters give equal queries.
 */
export function bookFiltersQuery(filters: BookFilters, title = ''): string {
  const params = new URLSearchParams();
  if (title.trim()) params.set('title', title.trim());
  for (const { key } of LIST_FILTERS) {
    if (filters[key].length)
      params.set(key, [...new Set(filters[key])].sort().join(','));
  }
  for (const key of TEXT_FILTERS) {
    if (filters[key]) params.set(key, filters[key]);
  }
  return params.toString();
}

export function parseBookFiltersQuery(query: string): {
  filters: BookFilters;
  title: string;
} {
  const params = new URLSearchParams(query);
  const filters = emptyBookFilters();
  for (const { key } of LIST_FILTERS) {
    const values = (params.get(key) ?? '').split(',').filter(Boolean);
    filters[key] = [...new Set(values)];
  }
  for (const key of TEXT_FILTERS) filters[key] = params.get(key) ?? '';
  return { filters, title: params.get('title') ?? '' };
}

export type FilterLabels = Record<string, string>;

/** "Fantasy or Horror" */
export function filterValuesText(
  key: ListFilterKey,
  values: string[],
  labels: FilterLabels,
): string {
  // Defined values keep their own order, and catalog names are alphabetical, so
  // the text does not depend on the order of the clicks.
  const fixed = Object.keys(FIXED_LABELS[key]);
  const names = [
    ...values
      .filter((value) => !fixed.includes(value))
      .map((value) => labels[value] ?? 'Unavailable')
      .sort((a, b) => a.localeCompare(b)),
    ...fixed
      .filter((value) => values.includes(value))
      .map((value) => FIXED_LABELS[key][value]!),
  ];
  return new Intl.ListFormat('en', { type: 'disjunction' }).format(names);
}

/** "from 2026-01-01", "to 2026-02-01", or both. */
export function dateRangeText(start: string, end: string): string {
  return [start && `from ${start}`, end && `to ${end}`]
    .filter(Boolean)
    .join(' ');
}

const COPY_LABELS: Record<string, string> = {
  marked: 'Marked',
  unmarked: 'Not marked',
};
export const copyFilterText = (value: string) => COPY_LABELS[value] ?? '';

export type FilterChip = {
  label: string;
  text: string;
  /** The filters that removing the chip empties. */
  keys: (keyof BookFilters | 'title')[];
};

/** One chip for each filter that is set. */
export function filterChips(
  filters: BookFilters,
  title: string,
  labels: FilterLabels,
): FilterChip[] {
  const chips: FilterChip[] = [
    { label: 'Title', text: title.trim(), keys: ['title'] },
    ...LIST_FILTERS.map(({ key, label }) => ({
      label,
      text: filters[key].length
        ? filterValuesText(key, filters[key], labels)
        : '',
      keys: [key],
    })),
    {
      label: 'Added',
      text: dateRangeText(filters.addedStart, filters.addedEnd),
      keys: ['addedStart', 'addedEnd'],
    },
    {
      label: 'Finished',
      text: dateRangeText(filters.finishedStart, filters.finishedEnd),
      keys: ['finishedStart', 'finishedEnd'],
    },
    {
      label: 'Physical copy',
      text: copyFilterText(filters.physical),
      keys: ['physical'],
    },
    {
      label: 'Audiobook',
      text: copyFilterText(filters.audiobook),
      keys: ['audiobook'],
    },
  ];
  return chips.filter((chip) => chip.text);
}

export type FacetOption = { value: string; label?: string; count: number };
export type BookFacets = {
  total: number;
  labels: FilterLabels;
  options?: FacetOption[];
};

export async function fetchBookFacets(
  query: string,
  facet?: ListFilterKey,
  search = '',
): Promise<BookFacets> {
  const params = new URLSearchParams(query);
  if (facet) params.set('facet', facet);
  if (search.trim()) params.set('q', search.trim());
  const res = await $fetch<{ data: BookFacets }>(`/api/books/facets?${params}`);
  return res.data;
}

/**
 * The options that the panel lists: the server's options, and any selected
 * value that has no books left, so that it can be cleared.
 */
export function visibleOptions(
  key: ListFilterKey,
  options: FacetOption[],
  selected: string[],
  labels: FilterLabels,
): Required<FacetOption>[] {
  const counts = new Map(options.map((option) => [option.value, option]));
  const fixed = Object.keys(FIXED_LABELS[key]);
  const order = isCatalogFilter(key)
    ? [...options.map((o) => o.value).filter((v) => v !== 'none'), 'none']
    : fixed;
  const missing = selected.filter((value) => !order.includes(value));
  return [...missing, ...order]
    .map((value) => ({
      value,
      label:
        FIXED_LABELS[key][value] ??
        counts.get(value)?.label ??
        labels[value] ??
        'Unavailable',
      count: counts.get(value)?.count ?? 0,
    }))
    .filter((o) => o.count > 0 || selected.includes(o.value));
}
