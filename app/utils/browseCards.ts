import { isCardArtStyle, type CardArtStyle } from './dashboardArt';
import type { SpineBook } from './dashboardShelf';

export type BrowseCardPage =
  'shelves' | 'authors' | 'series' | 'publishers' | 'genres' | 'tags';

export type BrowseEntityKind =
  'author' | 'series' | 'publisher' | 'genre' | 'tag';

/** `relation` joins books to a name, as in “books by Maren Oldacre”. */
export const BROWSE_ENTITY_KINDS: Record<
  BrowseEntityKind,
  {
    label: string;
    plural: Exclude<BrowseCardPage, 'shelves'>;
    relation: string;
  }
> = {
  author: { label: 'Author', plural: 'authors', relation: 'by' },
  series: { label: 'Series', plural: 'series', relation: 'in' },
  publisher: { label: 'Publisher', plural: 'publishers', relation: 'from' },
  genre: { label: 'Genre', plural: 'genres', relation: 'in genre' },
  tag: { label: 'Tag', plural: 'tags', relation: 'tagged' },
};

export type BrowseCardArtSettings = Record<BrowseCardPage, CardArtStyle>;

export type BrowseCardRow = {
  id: string;
  name: string;
  bookCount: number;
  books?: (SpineBook & {
    coverImagePath?: string | null;
    updatedAt?: string;
  })[];
};

export const BROWSE_CARD_PREVIEWS = 25;

export function browseCardPreviewLimit(limit: number | undefined) {
  return limit === -1
    ? BROWSE_CARD_PREVIEWS
    : Math.min(limit ?? 8, BROWSE_CARD_PREVIEWS);
}

export function normalizeBrowseCardArt(
  settings?: Partial<BrowseCardArtSettings>,
): BrowseCardArtSettings {
  function styleFor(page: BrowseCardPage): CardArtStyle {
    const saved = settings?.[page];
    return isCardArtStyle(saved) ? saved : 'fan';
  }

  return {
    shelves: styleFor('shelves'),
    authors: styleFor('authors'),
    series: styleFor('series'),
    publishers: styleFor('publishers'),
    genres: styleFor('genres'),
    tags: styleFor('tags'),
  };
}
