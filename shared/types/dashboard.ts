export type DashboardShelf = 'reading' | 'finished' | 'tbr';

export type DashboardCounts = {
  total: number;
  none: number;
  to_be_read: number;
  reading: number;
  finished: number;
  dnf: number;
};

export type DashboardBook = {
  id: string;
  title: string;
  coverImagePath: string | null;
  hasPhysicalCopy: boolean;
  hasAudiobookCopy: boolean;
  updatedAt: string;
  /** When the book entry was created. Older cached overviews lack it. */
  addedAt?: string;
  progress: number | null;
  finishedDate: string | null;
  /** Set when the book has spine artwork (`/api/books/:id/spine?v=`). */
  spineRevision?: string | null;
  /**
   * Page count and bookshelf size, for sizing Shelf art spines. `shelfWidth`
   * is set only for a width set by hand; otherwise the width follows `pages`.
   */
  pages?: number | null;
  shelfWidth?: number | null;
  shelfHeight?: number | null;
  /** Author names in credit order. Older cached overviews lack it. */
  authorNames?: string[];
  /** When the reader's latest progress was recorded (ISO time), if ever. */
  progressAt?: string | null;
  /** True when the book has an ebook file the reader can open. */
  hasFile?: boolean;
};

/** Facts about the visible library as a whole. */
export type DashboardFacts = {
  authors: number;
  series: number;
  genres: number;
  physicalCopies: number;
  /** Books per file format, keyed by lowercase format (`epub`, `pdf`, …). */
  formats: Record<string, number>;
};

/** The reader's finished books in the current calendar year. */
export type DashboardYear = {
  year: number;
  finished: number;
  pages: number;
};

export type DashboardData = {
  counts: DashboardCounts;
  shelf: {
    kind: DashboardShelf;
    books: DashboardBook[];
    nextOffset: number | null;
  };
};

/** Status lists previewed on the dashboard overview. */
export type DashboardListKey =
  'reading' | 'to_be_read' | 'finished' | 'dnf' | 'none';

/** `GET /api/dashboard/overview` response data. */
export type DashboardOverview = {
  counts: DashboardCounts;
  /** Counts used to size previews after the reader's dashboard exclusions. */
  previewCounts?: DashboardCounts;
  /** Collection facts. Overviews cached before facts existed lack it. */
  facts?: DashboardFacts;
  /** The reader's year in reading. Older cached overviews lack it. */
  year?: DashboardYear;
  /** Most recently added visible books, newest first (cover wall). */
  recent: DashboardBook[];
  /** Up to 25 books per status list, in that list's order. */
  lists: Record<DashboardListKey, DashboardBook[]>;
  /**
   * Random samples for Pile art: up to 24 books from the whole scope (`all`)
   * and up to 10 per status list. Overviews cached before piles existed lack it.
   */
  piles?: Record<DashboardPileKey, DashboardBook[]>;
};

/** Piles the overview samples: the All books card and each status list. */
export type DashboardPileKey = 'all' | DashboardListKey;
