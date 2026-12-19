export const SHELF_WIDTH = 340;
export const SHELF_CASE_GAP = 10;
export const SHELF_MIN_WIDTH = 120;
export const SHELF_MAX_WIDTH = 700;
export const SHELF_FLOOR = 14;
export const SHELF_EDGE = 2;
export const BOOK_MIN_HEIGHT = 120;
export const BOOK_MAX_HEIGHT = 230;
export const BOOK_MIN_WIDTH = 20;
export const BOOK_MAX_WIDTH = 55;
export const SHELF_MIN_HEIGHT = 120;
export const SHELF_MAX_HEIGHT = 500;
const BOOKSHELF_MAX_BOOKS = 20000;

export type ShelfBook = {
  id: string;
  offsetX?: number;
  width: number;
  height: number;
  manualWidth: boolean;
  manualHeight: boolean;
  sourcePages: number | null;
};
export type ShelfItem = { x: number; horizontal: boolean; books: ShelfBook[] };
export type Shelf = { id: string; height: number; items: ShelfItem[] };
export type Bookcase = { id: string; width: number; shelves: Shelf[] };
export type ShelfPicture = {
  id: string;
  assetId: string;
  x: number;
  y: number;
  width: number;
  height: number;
  rotation: number;
};
export type Bookshelf = {
  bookcases: Bookcase[];
  version?: 2;
  pictures?: ShelfPicture[];
};
export function itemWidth(item: ShelfItem): number {
  return Math.max(
    ...item.books.map((book) =>
      item.horizontal ? (book.offsetX ?? 0) + book.height : book.width,
    ),
  );
}
export function itemHeight(item: ShelfItem): number {
  return item.horizontal
    ? item.books.reduce((sum, book) => sum + book.width, 0)
    : item.books[0]!.height;
}
export function minimumShelfHeight(shelf: Shelf): number {
  return Math.max(
    SHELF_MIN_HEIGHT,
    ...shelf.items.map((item) => itemHeight(item) + SHELF_FLOOR),
  );
}
export function minimumBookcaseWidth(bookcase: Bookcase): number {
  return Math.max(
    SHELF_MIN_WIDTH,
    ...bookcase.shelves.flatMap((shelf) =>
      shelf.items.map((item) => item.x + itemWidth(item) + 2),
    ),
  );
}

/** Shift one horizontal book without moving the other books on its shelf. */
export function shiftStackBook(
  shelf: Shelf,
  shelfWidth: number,
  bookId: string,
  delta: number,
): ShelfItem[] | null {
  if (!Number.isInteger(delta)) return null;
  const items = structuredClone(shelf.items);
  const item = items.find((entry) =>
    entry.books.some((book) => book.id === bookId),
  );
  if (!item?.horizontal || item.books.length < 2) return null;
  const book = item.books.find((entry) => entry.id === bookId)!;
  book.offsetX = (book.offsetX ?? 0) + delta;
  const left = Math.min(...item.books.map((entry) => entry.offsetX ?? 0));
  item.x += left;
  for (const entry of item.books) entry.offsetX = (entry.offsetX ?? 0) - left;
  items.sort((a, b) => a.x - b.x);
  if (
    item.x < 2 ||
    items.some(
      (entry, i) =>
        entry.x + itemWidth(entry) > shelfWidth - 2 ||
        (i > 0 && items[i - 1]!.x + itemWidth(items[i - 1]!) > entry.x),
    )
  )
    return null;
  return items;
}
export function estimatedWidth(pages: number | null | undefined): number {
  return pages && pages > 0
    ? Math.max(22, Math.min(55, Math.round(20 + pages / 25)))
    : 32;
}
export function stableHeight(id: string): number {
  let hash = 0;
  for (const c of id) hash = (hash * 31 + c.charCodeAt(0)) >>> 0;
  return 180 + (hash % 41);
}
export function emptyShelf(height = 245): Shelf {
  return {
    id: crypto.randomUUID(),
    height,
    items: [],
  };
}
/** A new bookcase. It copies the shape of a neighbor when there is one. */
export function emptyBookcase(like?: Bookcase): Bookcase {
  return {
    id: crypto.randomUUID(),
    width: like?.width ?? SHELF_WIDTH,
    shelves: like
      ? like.shelves.map((shelf) => emptyShelf(shelf.height))
      : [emptyShelf(), emptyShelf(), emptyShelf()],
  };
}
export function emptyBookshelf(): Bookshelf {
  return { version: 2, pictures: [], bookcases: [emptyBookcase()] };
}
/**
 * Map the items of a shelf and keep runs of touching items together. An item
 * that becomes null is removed. Items behind a gap keep their position unless
 * the items before them need the space.
 */
export function reflowItems(
  items: ShelfItem[],
  change: (item: ShelfItem) => ShelfItem | null,
): ShelfItem[] {
  const result: ShelfItem[] = [];
  let oldEnd = SHELF_EDGE;
  let end = SHELF_EDGE;
  for (const item of items) {
    const next = change(item);
    const x = item.x === oldEnd ? end : Math.max(item.x, end);
    oldEnd = item.x + itemWidth(item);
    end = next ? x + itemWidth(next) : x;
    if (next)
      result.push(next === item && x === item.x ? item : { ...next, x });
  }
  return result;
}
/** Insert a run of items at the position of its first item. */
export function insertItems(
  items: ShelfItem[],
  moving: ShelfItem[],
): ShelfItem[] {
  const x = moving[0]!.x;
  const at = items.findIndex((item) => item.x + itemWidth(item) / 2 > x);
  return at < 0
    ? [...items, ...moving]
    : [...items.slice(0, at), ...moving, ...items.slice(at)];
}
/**
 * Keep ordered items as close as possible to their requested positions without
 * overlaps. Returns null when they cannot fit on the shelf.
 */
export function settleItems(
  items: ShelfItem[],
  shelfHeight: number,
  shelfWidth: number,
): ShelfItem[] | null {
  if (items.some((item) => itemHeight(item) > shelfHeight - SHELF_FLOOR))
    return null;
  const positions: number[] = [];
  let end = SHELF_EDGE;
  for (const item of items) {
    const x = Math.max(Math.round(item.x), end);
    positions.push(x);
    end = x + itemWidth(item);
  }
  let limit = shelfWidth - SHELF_EDGE;
  for (let i = items.length - 1; i >= 0; i--) {
    limit = Math.min(positions[i]!, limit - itemWidth(items[i]!));
    positions[i] = limit;
  }
  if (limit < SHELF_EDGE) return null;
  return items.map((item, i) =>
    item.x === positions[i] ? item : { ...item, x: positions[i]! },
  );
}

export type ShelfDrop = {
  sourceItems: ShelfItem[];
  /** The destination in order. Positions are final only when valid. */
  items: ShelfItem[];
  moving: ShelfItem;
  x: number;
  bottom: number;
  valid: boolean;
};

// Pointer coordinates are in unscaled shelf units, with y measured from the shelf floor.
export function planShelfDrop(
  origin: Shelf,
  destination: Shelf,
  destinationWidth: number,
  bookId: string,
  whole: boolean,
  pointerX: number,
  pointerY: number,
  grabOffset: number,
  grabOffsetY = 0,
): ShelfDrop | null {
  const source = origin.items.find((item) =>
    item.books.some((book) => book.id === bookId),
  );
  const book = source?.books.find((entry) => entry.id === bookId);
  if (!source || !book) return null;
  const sourceIndex = source.books.findIndex((entry) => entry.id === bookId);
  const bookBottom = source.horizontal
    ? source.books
        .slice(0, sourceIndex)
        .reduce((sum, entry) => sum + entry.width, 0)
    : 0;
  const sourceHeight = source.horizontal ? book.width : book.height;
  const grabHeight =
    bookBottom +
    sourceHeight -
    Math.max(0, Math.min(sourceHeight, grabOffsetY));
  const downThreshold = Math.min(32, Math.max(8, grabHeight - 4));
  const moving: ShelfItem = whole
    ? structuredClone(source)
    : {
        x: source.x,
        horizontal: source.horizontal
          ? pointerY <= grabHeight + 32
          : pointerY <= grabHeight - downThreshold,
        books: [{ ...structuredClone(book), offsetX: 0 }],
      };
  const sourceItems = reflowItems(origin.items, (item) => {
    if (item !== source) return item;
    const books = whole ? [] : item.books.filter((entry) => entry !== book);
    return books.length ? { ...item, books } : null;
  });
  const others = destination.id === origin.id ? sourceItems : destination.items;
  const wantedX =
    pointerX -
    (whole || moving.horizontal || !source.horizontal
      ? grabOffset
      : Math.min(book.width / 2, grabOffset));
  const target = others.find(
    (item) =>
      item.horizontal &&
      pointerX >= item.x + itemWidth(item) * 0.25 &&
      pointerX <= item.x + itemWidth(item) * 0.75 &&
      pointerY >= 0 &&
      pointerY <= itemHeight(item) + 12,
  );
  let bottom = SHELF_FLOOR;
  let wanted: ShelfItem[];
  if (target) {
    moving.horizontal = true;
    wanted = others.map((item) =>
      item === target
        ? { ...item, books: [...item.books, ...moving.books] }
        : item,
    );
    bottom += itemHeight(target);
  } else {
    const x = Math.max(
      SHELF_EDGE,
      Math.min(
        Math.round(wantedX),
        destinationWidth - itemWidth(moving) - SHELF_EDGE,
      ),
    );
    wanted = insertItems(others, [{ ...moving, x }]);
  }
  const settled = settleItems(wanted, destination.height, destinationWidth);
  const items = settled ?? wanted;
  return {
    sourceItems,
    items,
    moving,
    x: items.find((item) => item.books.some((entry) => entry.id === bookId))!.x,
    bottom,
    valid: !!settled,
  };
}

function record(value: unknown): value is Record<string, unknown> {
  return !!value && typeof value === 'object' && !Array.isArray(value);
}
function integer(value: unknown, min: number, max: number): value is number {
  return (
    typeof value === 'number' &&
    Number.isInteger(value) &&
    value >= min &&
    value <= max
  );
}
function id(value: unknown): value is string {
  return typeof value === 'string' && value.length > 0 && value.length <= 128;
}
// Validate the complete geometry before accepting a client-owned arrangement.
export function parseBookshelf(value: unknown): Bookshelf | null {
  if (
    !record(value) ||
    !Array.isArray(value.bookcases) ||
    value.bookcases.length < 1 ||
    value.bookcases.length > 1000
  )
    return null;
  if (
    !(value.version === undefined || value.version === 2) ||
    !(value.pictures === undefined || Array.isArray(value.pictures))
  )
    return null;
  const pictures: ShelfPicture[] = [];
  const pictureIds = new Set<string>();
  for (const picture of value.pictures ?? []) {
    if (
      !record(picture) ||
      !id(picture.id) ||
      pictureIds.has(picture.id) ||
      !id(picture.assetId) ||
      !integer(picture.x, -100000, 100000) ||
      !integer(picture.y, -100000, 100000) ||
      !integer(picture.width, 10, 4000) ||
      !integer(picture.height, 10, 4000) ||
      !integer(picture.rotation, -180, 180) ||
      pictures.length >= 100
    )
      return null;
    pictureIds.add(picture.id);
    pictures.push({
      id: picture.id,
      assetId: picture.assetId,
      x: picture.x,
      y: picture.y,
      width: picture.width,
      height: picture.height,
      rotation: picture.rotation,
    });
  }
  const result: Bookshelf = { bookcases: [], version: 2, pictures },
    ids = new Set<string>(),
    bookIds = new Set<string>();
  let total = 0;
  for (const rawCase of value.bookcases) {
    if (
      !record(rawCase) ||
      !id(rawCase.id) ||
      ids.has(rawCase.id) ||
      !Array.isArray(rawCase.shelves) ||
      rawCase.shelves.length < 1 ||
      rawCase.shelves.length > 1000
    )
      return null;
    ids.add(rawCase.id);
    const legacyWidths: number[] = [];
    for (const legacy of rawCase.shelves) {
      if (
        !record(legacy) ||
        !(
          legacy.width === undefined ||
          integer(legacy.width, SHELF_MIN_WIDTH, SHELF_MAX_WIDTH)
        )
      )
        return null;
      legacyWidths.push(
        legacy.width === undefined ? SHELF_WIDTH : legacy.width,
      );
    }
    if (!(
      rawCase.width === undefined ||
      integer(rawCase.width, SHELF_MIN_WIDTH, SHELF_MAX_WIDTH)
    ))
      return null;
    const caseWidth =
      rawCase.width === undefined ? Math.max(...legacyWidths) : rawCase.width;
    const bookcase: Bookcase = {
      id: rawCase.id,
      width: caseWidth,
      shelves: [],
    };
    for (const rawShelf of rawCase.shelves) {
      if (
        !record(rawShelf) ||
        !id(rawShelf.id) ||
        ids.has(rawShelf.id) ||
        !integer(rawShelf.height, SHELF_MIN_HEIGHT, SHELF_MAX_HEIGHT) ||
        !Array.isArray(rawShelf.items)
      )
        return null;
      ids.add(rawShelf.id);
      const shelf: Shelf = {
        id: rawShelf.id,
        height: rawShelf.height,
        items: [],
      };
      for (const rawItem of rawShelf.items) {
        if (
          !record(rawItem) ||
          !integer(rawItem.x, 2, bookcase.width - 2) ||
          typeof rawItem.horizontal !== 'boolean' ||
          !Array.isArray(rawItem.books) ||
          !rawItem.books.length ||
          (!rawItem.horizontal && rawItem.books.length !== 1)
        )
          return null;
        const item: ShelfItem = {
          x: rawItem.x,
          horizontal: rawItem.horizontal,
          books: [],
        };
        for (const rawBook of rawItem.books) {
          if (
            !record(rawBook) ||
            !id(rawBook.id) ||
            bookIds.has(rawBook.id) ||
            !integer(rawBook.width, BOOK_MIN_WIDTH, BOOK_MAX_WIDTH) ||
            !integer(rawBook.height, BOOK_MIN_HEIGHT, BOOK_MAX_HEIGHT) ||
            typeof rawBook.manualWidth !== 'boolean' ||
            typeof rawBook.manualHeight !== 'boolean' ||
            !(
              rawBook.offsetX === undefined ||
              integer(rawBook.offsetX, 0, SHELF_MAX_WIDTH)
            ) ||
            (!rawItem.horizontal && (rawBook.offsetX ?? 0) !== 0) ||
            !(
              rawBook.sourcePages === null ||
              integer(rawBook.sourcePages, 0, 1000000)
            )
          )
            return null;
          bookIds.add(rawBook.id);
          if (++total > BOOKSHELF_MAX_BOOKS) return null;
          item.books.push({
            id: rawBook.id,
            ...(rawBook.offsetX === undefined
              ? {}
              : { offsetX: rawBook.offsetX }),
            width: rawBook.width,
            height: rawBook.height,
            manualWidth: rawBook.manualWidth,
            manualHeight: rawBook.manualHeight,
            sourcePages: rawBook.sourcePages,
          });
        }
        if (
          item.x + itemWidth(item) > bookcase.width - 2 ||
          itemHeight(item) > shelf.height - SHELF_FLOOR
        )
          return null;
        shelf.items.push(item);
      }
      shelf.items.sort((a, b) => a.x - b.x);
      if (
        shelf.items.some(
          (item, i) =>
            i > 0 &&
            shelf.items[i - 1]!.x + itemWidth(shelf.items[i - 1]!) > item.x,
        )
      )
        return null;
      bookcase.shelves.push(shelf);
    }
    result.bookcases.push(bookcase);
  }
  return result;
}
