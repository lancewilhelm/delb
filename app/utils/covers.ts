export type CoverVariant = 'thumb' | 'source' | 'spine';

export const COVER_GLOSS_OPTIONS = [
  { value: 'off', label: 'Off' },
  { value: 'classic', label: 'Classic' },
  { value: 'rounded', label: 'Rounded' },
] as const;

export type CoverGloss = (typeof COVER_GLOSS_OPTIONS)[number]['value'];

export function buildBookCoverUrl(opts: {
  bookId: string;
  variant?: CoverVariant;
  updatedAt?: string | number | Date | null;
}): string {
  const variant = opts.variant ?? 'thumb';
  const base = `/api/books/${encodeURIComponent(opts.bookId)}/cover?variant=${variant}`;

  const ts = opts.updatedAt ? new Date(opts.updatedAt).getTime() : NaN;
  if (!Number.isFinite(ts)) return base;

  return `${base}&v=${encodeURIComponent(String(ts))}`;
}

export function buildSavedBookCoverUrl(
  book: {
    id: string;
    coverImagePath?: string | null;
    updatedAt?: string | number | Date | null;
  } | null,
  variant: CoverVariant,
): string | null {
  if (!book?.id || !book.coverImagePath) return null;
  return buildBookCoverUrl({
    bookId: book.id,
    variant,
    updatedAt: book.updatedAt,
  });
}
