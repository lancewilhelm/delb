import {
  itemHeight,
  itemWidth,
  settleItems,
  SHELF_EDGE,
  SHELF_FLOOR,
  SHELF_MAX_HEIGHT,
  SHELF_MAX_WIDTH,
  SHELF_MIN_HEIGHT,
  SHELF_MIN_WIDTH,
  type Bookcase,
  type Bookshelf,
  type ShelfItem,
} from './bookshelf';

/** The shape that every bookcase gets when they are set up together. */
export type BookcaseShape = { shelves: number; height: number; width: number };
export type BookcaseSetup = BookcaseShape & {
  /** Close the gaps and move books up, instead of keeping each shelf's books. */
  fill: boolean;
};

function mostCommon(values: number[]) {
  const counts = new Map<number, number>();
  for (const value of values) counts.set(value, (counts.get(value) ?? 0) + 1);
  return [...counts].sort((a, b) => b[1] - a[1])[0]![0];
}
export function shapeOf({ bookcases }: Bookshelf): BookcaseShape {
  return {
    shelves: mostCommon(bookcases.map((entry) => entry.shelves.length)),
    height: mostCommon(
      bookcases.flatMap((entry) => entry.shelves.map((shelf) => shelf.height)),
    ),
    width: mostCommon(bookcases.map((entry) => entry.width)),
  };
}
/** The smallest shelf that holds the tallest and the widest item. */
export function smallestShelf({ bookcases }: Bookshelf) {
  let height = SHELF_MIN_HEIGHT;
  let width = SHELF_MIN_WIDTH;
  for (const { shelves } of bookcases)
    for (const { items } of shelves)
      for (const item of items) {
        height = Math.max(height, itemHeight(item) + SHELF_FLOOR);
        width = Math.max(width, itemWidth(item) + 2 * SHELF_EDGE);
      }
  return { height, width };
}

/**
 * Give every bookcase the same shape. Books keep their order, sizes, and
 * stacks. A shelf that is too small for an item grows to hold it. Bookcases
 * that become empty are removed, and new ones are added when they are needed.
 */
export function setUpBookcases(
  layout: Bookshelf,
  setup: BookcaseSetup,
): Bookshelf {
  const smallest = smallestShelf(layout);
  const height = Math.min(
    SHELF_MAX_HEIGHT,
    Math.max(setup.height, smallest.height),
  );
  const width = Math.min(
    SHELF_MAX_WIDTH,
    Math.max(setup.width, smallest.width),
  );
  const count = Math.max(1, setup.shelves);
  const shelves = layout.bookcases.flatMap((entry) => entry.shelves);
  const packed = (items: ShelfItem[]) => {
    const rows: ShelfItem[][] = [];
    let end = width;
    for (const item of items) {
      if (end + itemWidth(item) > width - SHELF_EDGE) {
        rows.push([]);
        end = SHELF_EDGE;
      }
      rows.at(-1)!.push(item.x === end ? item : { ...item, x: end });
      end += itemWidth(item);
    }
    return rows;
  };
  const rows = setup.fill
    ? packed(shelves.flatMap((shelf) => shelf.items))
    : shelves.flatMap(({ items }) => {
        const settled = settleItems(items, height, width);
        return settled ? [settled] : packed(items);
      });
  while (rows.length && !rows.at(-1)!.length) rows.pop();
  // Keep the existing IDs in order, so that the same shelves stay in place.
  const caseIds = layout.bookcases.map((entry) => entry.id);
  const shelfIds = shelves.map((shelf) => shelf.id);
  const bookcases: Bookcase[] = [];
  do {
    bookcases.push({
      id: caseIds.shift() ?? crypto.randomUUID(),
      width,
      shelves: Array.from({ length: count }, () => ({
        id: shelfIds.shift() ?? crypto.randomUUID(),
        height,
        items: rows.shift() ?? [],
      })),
    });
  } while (rows.length);
  return { ...layout, bookcases };
}
