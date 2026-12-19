import {
  emptyBookcase,
  insertItems,
  itemHeight,
  itemWidth,
  reflowItems,
  settleItems,
  SHELF_EDGE,
  SHELF_FLOOR,
  type Bookshelf,
  type Shelf,
  type ShelfBook,
  type ShelfItem,
} from './bookshelf';
import { bookshelfRows } from './bookshelf-selection';

/**
 * A new arrangement, and the other books that moved to a different shelf to
 * make space. These functions never change the layout that they receive. The
 * new layout shares every shelf that did not change.
 */
export type Arranged = { layout: Bookshelf; displaced: string[] };

const upright = (book: ShelfBook, x: number): ShelfItem => ({
  x,
  horizontal: false,
  books: [{ ...book, offsetX: 0 }],
});

export function findBook(layout: Bookshelf, id: string) {
  for (const bookcase of layout.bookcases)
    for (const shelf of bookcase.shelves)
      for (const item of shelf.items) {
        const book = item.books.find((entry) => entry.id === id);
        if (book) return { bookcase, shelf, item, book };
      }
}

/** Every book ID from left to right and top to bottom, one bookcase at a time. */
export function readingOrder(layout: Bookshelf): string[] {
  return layout.bookcases.flatMap((bookcase) =>
    bookcase.shelves.flatMap((shelf) =>
      shelf.items.flatMap((item) => itemIds(item)),
    ),
  );
}
// A stack is stored from the bottom up and read from the top down.
function itemIds(item: ShelfItem) {
  return item.books.map((book) => book.id).reverse();
}

function mapShelves(
  layout: Bookshelf,
  change: (shelf: Shelf) => ShelfItem[],
): Bookshelf {
  return {
    ...layout,
    bookcases: layout.bookcases.map((bookcase) => {
      const shelves = bookcase.shelves.map((shelf) => {
        const items = change(shelf);
        return items === shelf.items ? shelf : { ...shelf, items };
      });
      return shelves.every((shelf, i) => shelf === bookcase.shelves[i])
        ? bookcase
        : { ...bookcase, shelves };
    }),
  };
}

export function withShelfItems(
  layout: Bookshelf,
  shelfId: string,
  items: ShelfItem[],
): Bookshelf {
  return mapShelves(layout, (shelf) =>
    shelf.id === shelfId ? items : shelf.items,
  );
}

function withoutBooks(layout: Bookshelf, ids: ReadonlySet<string>): Bookshelf {
  return mapShelves(layout, (shelf) =>
    shelf.items.some((item) => item.books.some((book) => ids.has(book.id)))
      ? reflowItems(shelf.items, (item) => {
          const books = item.books.filter((book) => !ids.has(book.id));
          if (!books.length) return null;
          return books.length === item.books.length ? item : { ...item, books };
        })
      : shelf.items,
  );
}

function widthOf(items: ShelfItem[]) {
  return items.reduce((sum, item) => sum + itemWidth(item), 0);
}

// Put a displaced item in the nearest space that does not move other books.
function placeNearby(
  layout: Bookshelf,
  fromShelfId: string,
  item: ShelfItem,
): Bookshelf {
  const rows = bookshelfRows(layout);
  const from = rows.find((row) => row.shelf.id === fromShelfId)!;
  const distance = (row: (typeof rows)[number]) =>
    Math.abs(row.left - from.left) + Math.abs(row.floor - from.floor);
  for (const row of rows
    .filter((entry) => entry !== from)
    .sort((a, b) => distance(a) - distance(b))) {
    const { items, height } = row.shelf;
    if (itemHeight(item) > height - SHELF_FLOOR) continue;
    const limit = row.right - row.left - SHELF_EDGE;
    const starts = items.map((entry) => entry.x + itemWidth(entry));
    // Prefer the space after the last book to a gap between books.
    const at = [starts.length, ...starts.keys()].find(
      (i) =>
        (items[i]?.x ?? limit) - (starts[i - 1] ?? SHELF_EDGE) >=
        itemWidth(item),
    );
    if (at === undefined) continue;
    return withShelfItems(layout, row.shelf.id, [
      ...items.slice(0, at),
      { ...item, x: starts[at - 1] ?? SHELF_EDGE },
      ...items.slice(at),
    ]);
  }
  const bookcase = emptyBookcase(layout.bookcases.at(-1));
  bookcase.width = Math.max(bookcase.width, itemWidth(item) + 2 * SHELF_EDGE);
  const shelf = bookcase.shelves[0]!;
  shelf.height = Math.max(shelf.height, itemHeight(item) + SHELF_FLOOR);
  shelf.items = [{ ...item, x: SHELF_EDGE }];
  return { ...layout, bookcases: [...layout.bookcases, bookcase] };
}

/**
 * Fit ordered items on a shelf. If they are too wide, move the last items that
 * are not in keep to the nearest free space. Returns null when the kept items
 * do not fit on their own.
 */
export function makeSpace(
  layout: Bookshelf,
  shelfId: string,
  items: ShelfItem[],
  keep: ReadonlySet<string>,
): Arranged | null {
  const row = bookshelfRows(layout).find((entry) => entry.shelf.id === shelfId);
  if (!row) return null;
  const width = row.right - row.left;
  const kept = [...items];
  const moved: ShelfItem[] = [];
  for (
    let i = kept.length - 1;
    i >= 0 && widthOf(kept) > width - 2 * SHELF_EDGE;
    i--
  )
    if (!kept[i]!.books.some((book) => keep.has(book.id)))
      moved.unshift(...kept.splice(i, 1));
  const settled = settleItems(kept, row.shelf.height, width);
  if (!settled) return null;
  return {
    layout: moved.reduce(
      (next, item) => placeNearby(next, shelfId, item),
      withShelfItems(layout, shelfId, settled),
    ),
    displaced: moved.flatMap((item) => item.books.map((book) => book.id)),
  };
}

// Fit every changed shelf in turn.
function makeSpaceOn(
  layout: Bookshelf,
  shelfIds: string[],
  keep: ReadonlySet<string>,
): Arranged | null {
  let result: Arranged = { layout, displaced: [] };
  for (const id of shelfIds) {
    const shelf = bookshelfRows(result.layout).find(
      (row) => row.shelf.id === id,
    )!.shelf;
    const next = makeSpace(result.layout, id, shelf.items, keep);
    if (!next) return null;
    result = {
      layout: next.layout,
      displaced: [...result.displaced, ...next.displaced],
    };
  }
  return { ...result, displaced: [...new Set(result.displaced)] };
}

/** Take books off their shelves as one run that keeps its gaps and stacks. */
export function liftBooks(
  layout: Bookshelf,
  ids: ReadonlySet<string>,
): { layout: Bookshelf; items: ShelfItem[] } {
  const items: ShelfItem[] = [];
  let end = 0;
  for (const { shelf } of bookshelfRows(layout)) {
    let first: number | undefined;
    const start = end;
    for (const item of shelf.items) {
      const books = item.books.filter((book) => ids.has(book.id));
      if (!books.length) continue;
      const left = Math.min(...books.map((book) => book.offsetX ?? 0));
      first ??= item.x + left;
      const lifted: ShelfItem = {
        ...item,
        x: start + item.x + left - first,
        books: books.map((book) => ({
          ...book,
          offsetX: (book.offsetX ?? 0) - left,
        })),
      };
      items.push(lifted);
      end = lifted.x + itemWidth(lifted);
    }
  }
  return { layout: withoutBooks(layout, ids), items };
}

/** Insert lifted items at x. Close their gaps first if space is short. */
export function dropItems(
  lifted: { layout: Bookshelf; items: ShelfItem[] },
  shelfId: string,
  x: number,
): Arranged | null {
  const row = bookshelfRows(lifted.layout).find(
    (entry) => entry.shelf.id === shelfId,
  );
  const last = lifted.items.at(-1);
  if (!row || !last) return null;
  const width = row.right - row.left;
  const left = Math.max(
    SHELF_EDGE,
    Math.min(Math.round(x), width - SHELF_EDGE - last.x - itemWidth(last)),
  );
  return makeSpace(
    lifted.layout,
    shelfId,
    insertItems(
      row.shelf.items,
      lifted.items.map((item) => ({ ...item, x: left + item.x })),
    ),
    new Set(lifted.items.flatMap(itemIds)),
  );
}

// The copied shelves grow when a book that still needs a place is too tall.
function roomyBookcase(layout: Bookshelf, books: ShelfBook[]) {
  const bookcase = emptyBookcase(layout.bookcases.at(-1));
  const tallest = Math.max(...books.map((book) => book.height)) + SHELF_FLOOR;
  for (const shelf of bookcase.shelves)
    shelf.height = Math.max(shelf.height, tallest);
  return bookcase;
}

/**
 * Stand books next to each other, in the given order, where the anchor is now.
 * A run that is wider than the shelf continues on the shelves after it.
 */
export function gatherBooks(
  layout: Bookshelf,
  ids: string[],
  anchorId: string,
): Arranged | null {
  const anchor = findBook(layout, anchorId);
  if (!anchor) return null;
  const keep = new Set(ids);
  const books = ids.flatMap((id) => findBook(layout, id)?.book ?? []);
  let result: Arranged = {
    layout: withoutBooks(layout, keep),
    displaced: [],
  };
  // Removing books that stood before the anchor can slide its neighbors left.
  const before = anchor.shelf.items
    .slice(0, anchor.shelf.items.indexOf(anchor.item))
    .flatMap((item) => itemIds(item))
    .filter((id) => !keep.has(id))
    .at(-1);
  let x = SHELF_EDGE;
  if (before) {
    const item = findBook(result.layout, before)!.item;
    x = item.x + itemWidth(item);
  }
  const started = bookshelfRows(layout).findIndex(
    (row) => row.shelf.id === anchor.shelf.id,
  );
  for (let at = started, next = 0; next < books.length; at++) {
    let row = bookshelfRows(result.layout)[at];
    if (!row) {
      result = {
        ...result,
        layout: {
          ...result.layout,
          bookcases: [
            ...result.layout.bookcases,
            roomyBookcase(result.layout, books.slice(next)),
          ],
        },
      };
      row = bookshelfRows(result.layout)[at]!;
    }
    const { shelf, left, right } = row;
    const run: ShelfItem[] = [];
    let end = x;
    let space = right - left - 2 * SHELF_EDGE;
    while (
      next < books.length &&
      books[next]!.width <= space &&
      books[next]!.height <= shelf.height - SHELF_FLOOR
    ) {
      run.push(upright(books[next]!, end));
      end += books[next]!.width;
      space -= books[next]!.width;
      next++;
    }
    if (at === started && !run.length) return null;
    if (run.length) {
      const placed = makeSpace(
        result.layout,
        shelf.id,
        insertItems(shelf.items, run),
        keep,
      );
      if (!placed) return null;
      result = {
        layout: placed.layout,
        displaced: [...result.displaced, ...placed.displaced],
      };
    }
    x = SHELF_EDGE;
  }
  return { ...result, displaced: [...new Set(result.displaced)] };
}

/** Put the given books in this order in the places that they already occupy. */
export function orderBooks(layout: Bookshelf, ids: string[]): Arranged | null {
  const chosen = new Set(ids);
  const places = readingOrder(layout).filter((id) => chosen.has(id));
  const next = new Map(
    places.map((id, i) => [id, findBook(layout, ids[i]!)!.book]),
  );
  return changeBooks(layout, chosen, (book) => ({
    ...next.get(book.id)!,
    offsetX: book.offsetX ?? 0,
  }));
}

/** Change books in place, and make space on each of their shelves. */
export function changeBooks(
  layout: Bookshelf,
  ids: ReadonlySet<string>,
  change: (book: ShelfBook) => ShelfBook,
): Arranged | null {
  const touched: string[] = [];
  const changed = mapShelves(layout, (shelf) => {
    if (!shelf.items.some((item) => item.books.some((b) => ids.has(b.id))))
      return shelf.items;
    touched.push(shelf.id);
    return reflowItems(shelf.items, (item) =>
      item.books.some((book) => ids.has(book.id))
        ? {
            ...item,
            books: item.books.map((book) =>
              ids.has(book.id) ? change(book) : book,
            ),
          }
        : item,
    );
  });
  return makeSpaceOn(changed, touched, ids);
}

/** Stack books where the first one stands, with the first book on top. */
export function layFlat(layout: Bookshelf, ids: string[]): Arranged | null {
  const first = ids[0] && findBook(layout, ids[0]);
  if (!first) return null;
  const books = ids.flatMap((id) => findBook(layout, id)?.book ?? []);
  const stack: ShelfItem = {
    x: 0,
    horizontal: true,
    books: books.reverse().map((book) => ({ ...book, offsetX: 0 })),
  };
  return dropItems(
    { layout: withoutBooks(layout, new Set(ids)), items: [stack] },
    first.shelf.id,
    first.item.x,
  );
}

/** Stand stacked books upright beside the rest of their stack. */
export function standUp(layout: Bookshelf, ids: string[]): Arranged | null {
  const chosen = new Set(ids);
  const touched: string[] = [];
  const changed = mapShelves(layout, (shelf) => {
    const flat = (item: ShelfItem) =>
      item.horizontal && item.books.some((book) => chosen.has(book.id));
    if (!shelf.items.some(flat)) return shelf.items;
    touched.push(shelf.id);
    const spare = new Map<ShelfItem, ShelfItem[]>();
    const rest = reflowItems(shelf.items, (item) => {
      if (!flat(item)) return item;
      const books = item.books.filter((book) => !chosen.has(book.id));
      const left = books.length ? { ...item, books } : null;
      spare.set(
        item,
        item.books
          .filter((book) => chosen.has(book.id))
          .reverse()
          .map((book) => upright(book, 0)),
      );
      return left;
    });
    const items: ShelfItem[] = [];
    let index = 0;
    for (const item of shelf.items) {
      const standing = spare.get(item);
      const kept =
        !standing || item.books.some((book) => !chosen.has(book.id))
          ? rest[index++]!
          : null;
      if (kept) items.push(kept);
      let end = kept ? kept.x + itemWidth(kept) : item.x;
      for (const entry of standing ?? []) {
        items.push({ ...entry, x: end });
        end += itemWidth(entry);
      }
    }
    return items;
  });
  return makeSpaceOn(changed, touched, chosen);
}

export type SizeAxis = 'height' | 'width';
/**
 * The sizes beside a book that it can match. An upright book matches the item
 * on each side, and a stack counts as one height. A stacked book matches the
 * books directly above and below it.
 */
export function neighborSizes(
  layout: Bookshelf,
  id: string,
  axis: SizeAxis,
): { id: string; size: number }[] {
  const found = findBook(layout, id);
  if (!found) return [];
  const { shelf, item, book } = found;
  if (item.horizontal) {
    const at = item.books.indexOf(book);
    return [item.books[at - 1], item.books[at + 1]].flatMap((entry) =>
      entry ? [{ id: entry.id, size: entry[axis] }] : [],
    );
  }
  const at = shelf.items.indexOf(item);
  return [shelf.items[at - 1], shelf.items[at + 1]].flatMap((entry) => {
    if (!entry || (axis === 'width' && entry.horizontal)) return [];
    const top = entry.books.at(-1)!;
    return [
      { id: top.id, size: axis === 'width' ? top.width : itemHeight(entry) },
    ];
  });
}
/** The closest neighbor size within reach, or undefined. */
export function snapSize(
  size: number,
  neighbors: { id: string; size: number }[],
  reach: number,
) {
  return neighbors
    .filter((entry) => Math.abs(entry.size - size) <= reach)
    .sort((a, b) => Math.abs(a.size - size) - Math.abs(b.size - size))[0];
}
