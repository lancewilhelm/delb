import {
  BOOK_MAX_HEIGHT,
  itemWidth,
  SHELF_EDGE,
  SHELF_FLOOR,
  type Bookcase,
  type Bookshelf,
  type Shelf,
  type ShelfBook,
  type ShelfItem,
} from './bookshelf';
import {
  BOOK_ORDERS,
  orderedIds,
  type BookOrder,
  type OrderedBook,
} from './bookshelf-order';

export const SHELF_GROUPS = [
  { id: 'none', label: 'Nothing' },
  { id: 'genre', label: 'Genre' },
  { id: 'author', label: 'Author' },
  { id: 'series', label: 'Series' },
] as const;
export const SHELF_SPACINGS = [
  { id: 'packed', label: 'Packed' },
  { id: 'gaps', label: 'Gaps' },
  { id: 'styled', label: 'Styled' },
] as const;

/** The rules that place every book when a reader does not use Custom. */
export type AutomaticView = {
  group: (typeof SHELF_GROUPS)[number]['id'];
  order: BookOrder;
  spacing: (typeof SHELF_SPACINGS)[number]['id'];
  newShelf: boolean;
  labels: boolean;
};
const base: AutomaticView = {
  group: 'none',
  order: 'author',
  spacing: 'gaps',
  newShelf: false,
  labels: true,
};
export const VIEW_PRESETS: {
  id: string;
  label: string;
  view: AutomaticView;
}[] = [
  { id: 'genre', label: 'By genre', view: { ...base, group: 'genre' } },
  { id: 'author', label: 'By author', view: { ...base, group: 'author' } },
  {
    id: 'series',
    label: 'By series',
    view: { ...base, group: 'series', order: 'series' },
  },
  {
    id: 'skyline',
    label: 'Skyline',
    view: { ...base, order: 'height', spacing: 'packed', labels: false },
  },
  {
    id: 'styled',
    label: 'Styled',
    view: { ...base, group: 'genre', spacing: 'styled' },
  },
];
export function presetOf(view: AutomaticView) {
  return VIEW_PRESETS.find(
    ({ view: preset }) =>
      preset.group === view.group &&
      preset.order === view.order &&
      preset.spacing === view.spacing &&
      preset.newShelf === view.newShelf &&
      preset.labels === view.labels,
  );
}
/** Read a stored view. Returns null when it is not one that Delb can show. */
export function parseAutomaticView(value: unknown): AutomaticView | null {
  if (!value || typeof value !== 'object') return null;
  const has = (key: string) => (value as Record<string, unknown>)[key];
  const group = SHELF_GROUPS.find(({ id }) => id === has('group'))?.id;
  const order = BOOK_ORDERS.find(({ id }) => id === has('order'))?.id;
  const spacing = SHELF_SPACINGS.find(({ id }) => id === has('spacing'))?.id;
  if (!group || !order || !spacing) return null;
  return {
    group,
    order,
    spacing,
    newShelf: has('newShelf') === true,
    labels: has('labels') === true,
  };
}

export type ViewedBook = OrderedBook & {
  authorNames?: string[];
  genre?: string | null;
};
export type ShelfLabel = { x: number; width: number; text: string };
export type ViewedBookshelf = {
  layout: Bookshelf;
  /** The labels on the front edge of each shelf, by shelf ID. */
  labels: Map<string, ShelfLabel[]>;
};

const names = new Intl.Collator(undefined, {
  numeric: true,
  sensitivity: 'base',
});
type Group = { text: string; sort: string | null; books: ViewedBook[] };
function groupBooks(books: ViewedBook[], by: AutomaticView['group']): Group[] {
  const groups = new Map<string, Group>();
  for (const book of books) {
    const { genre, authorSort, authorNames, series } = book;
    const [key, sort, text] =
      by === 'genre'
        ? [genre, genre, genre ?? 'No genre']
        : by === 'author'
          ? [authorSort, authorSort, authorNames?.[0] ?? 'Unknown author']
          : by === 'series'
            ? [series?.id, series?.name, series?.name ?? 'Not in a series']
            : ['', '', ''];
    const group = groups.get(key ?? '\0');
    if (group) group.books.push(book);
    else groups.set(key ?? '\0', { text, sort: sort ?? null, books: [book] });
  }
  return [...groups.values()].sort((a, b) =>
    a.sort === null || b.sort === null
      ? Number(a.sort === null) - Number(b.sort === null)
      : names.compare(a.sort, b.sort),
  );
}

const GROUP_GAP = { packed: 0, gaps: 16, styled: 20 };
const STACK_GAP = 4;
// Leave room for a short label above a group that has only one or two books.
const labelRoom = (text: string) => Math.min(70, text.length * 5 + 12);
const upright = (book: ShelfBook): ShelfItem => ({
  x: 0,
  horizontal: false,
  books: [{ ...book, offsetX: 0 }],
});
// In the Styled spacing, every other group ends with a short stack.
function itemsOf(books: ShelfBook[], stacked: boolean): ShelfItem[] {
  if (!stacked || books.length < 3) return books.map(upright);
  const flat = books
    .slice(-2)
    .sort((a, b) => b.height - a.height)
    .map((book) => ({ ...book, offsetX: 0 }));
  return [
    ...books.slice(0, -2).map(upright),
    { x: 0, horizontal: true, books: flat },
  ];
}

/**
 * Place every book by rule on the bookcases of the custom arrangement. The
 * custom arrangement does not change. Books keep their sizes, shelves grow
 * when a book is too tall, and new bookcases follow when space runs out.
 */
export function automaticBookshelf(
  catalog: ViewedBook[],
  custom: Bookshelf,
  view: AutomaticView,
): ViewedBookshelf {
  const sizes = new Map(
    custom.bookcases.flatMap((bookcase) =>
      bookcase.shelves.flatMap((shelf) =>
        shelf.items.flatMap((item) =>
          item.books.map((book) => [book.id, book] as const),
        ),
      ),
    ),
  );
  const known = new Map(catalog.map((book) => [book.id, book]));
  const books = [...sizes.keys()].map(
    (id): ViewedBook => known.get(id) ?? { id, title: '' },
  );
  const bookcases: Bookcase[] = custom.bookcases.map((bookcase) => ({
    ...bookcase,
    shelves: bookcase.shelves.map((shelf) => ({ ...shelf, items: [] })),
  }));
  const rows = bookcases.flatMap((bookcase) =>
    bookcase.shelves.map((shelf) => ({ shelf, width: bookcase.width })),
  );
  const labels = new Map<string, ShelfLabel[]>();
  let at = 0;
  let end = SHELF_EDGE;
  const row = () => {
    if (at === rows.length) {
      const id = `view-${bookcases.length}`;
      const like = bookcases.at(-1)!;
      // Every book and every stack fits on the added shelves.
      const width = Math.max(like.width, BOOK_MAX_HEIGHT + 2 * SHELF_EDGE);
      const shelves = like.shelves.map(({ height }, i): Shelf => ({
        id: `${id}-${i}`,
        height,
        items: [],
      }));
      bookcases.push({ id, width, shelves });
      rows.push(...shelves.map((shelf) => ({ shelf, width })));
    }
    return rows[at]!;
  };
  const nextShelf = () => {
    at++;
    end = SHELF_EDGE;
  };
  // Returns the shelf that received the item.
  const place = (item: ShelfItem, gap: number, room = 0) => {
    const width = itemWidth(item);
    const needed = gap + Math.max(width, room);
    if (end > SHELF_EDGE && end + needed > row().width - SHELF_EDGE)
      nextShelf();
    while (width > row().width - 2 * SHELF_EDGE) nextShelf();
    const { shelf } = row();
    const x = end > SHELF_EDGE ? end + gap : end;
    shelf.items.push({ ...item, x });
    const height = item.horizontal
      ? item.books.reduce((sum, book) => sum + book.width, 0)
      : item.books[0]!.height;
    shelf.height = Math.max(shelf.height, height + SHELF_FLOOR);
    end = x + width;
    return { shelf, x };
  };
  for (const [index, group] of groupBooks(books, view.group).entries()) {
    if (view.newShelf && end > SHELF_EDGE) nextShelf();
    const items = itemsOf(
      orderedIds(group.books, view.order, (id) => sizes.get(id)).map((id) =>
        sizes.get(id)!,
      ),
      view.spacing === 'styled' && index % 2 === 0,
    );
    const showLabel = view.labels && view.group !== 'none';
    const room =
      showLabel && view.spacing !== 'packed' ? labelRoom(group.text) : 0;
    let labelled: Shelf | null = null;
    let labelX = 0;
    for (const [i, item] of items.entries()) {
      const placed = place(
        item,
        i === 0 ? GROUP_GAP[view.spacing] : item.horizontal ? STACK_GAP : 0,
        i === 0 ? room : 0,
      );
      if (!showLabel || placed.shelf === labelled) continue;
      // Repeat the label when a group continues on the next shelf.
      labelled = placed.shelf;
      labelX = placed.x;
      const onShelf = labels.get(labelled.id) ?? [];
      labels.set(labelled.id, [
        ...onShelf,
        { x: labelX, width: 0, text: group.text },
      ]);
    }
    if (room) end = Math.max(end, labelX + room - GROUP_GAP.gaps);
  }
  // A label can use the space up to the next one.
  for (const { shelf, width } of rows) {
    const onShelf = labels.get(shelf.id) ?? [];
    for (const [i, label] of onShelf.entries())
      label.width = (onShelf[i + 1]?.x ?? width) - label.x - SHELF_EDGE;
  }
  return { layout: { ...custom, bookcases }, labels };
}

/** The layout to save when an automatic view replaces the custom arrangement. */
export function customFromView({ layout }: ViewedBookshelf): Bookshelf {
  const own = (id: string) =>
    id.startsWith('view-') ? crypto.randomUUID() : id;
  return {
    ...layout,
    bookcases: layout.bookcases.map((bookcase) => ({
      ...bookcase,
      id: own(bookcase.id),
      shelves: bookcase.shelves.map((shelf) => ({
        ...shelf,
        id: own(shelf.id),
      })),
    })),
  };
}
