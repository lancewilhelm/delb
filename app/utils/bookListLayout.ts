import {
  bookFieldDefinition,
  type BookFieldPreference,
} from '~/utils/bookFields';

export const BOOK_LIST_PADDING = { x: 10, y: 6 };
const COLUMN_GAP_PX = 16;

/** The size of the cover that starts each list row. */
export function bookListCoverSize(rowHeightPx: number) {
  const height = Math.max(24, rowHeightPx - BOOK_LIST_PADDING.y * 2);
  return { width: Math.max(16, Math.round(height * (2 / 3))), height };
}

/**
 * The width below which a list scrolls sideways. `extraColumns` holds the
 * widths of columns that a page adds to the reader's chosen fields.
 */
export function bookListMinWidth(
  fields: BookFieldPreference[],
  rowHeightPx: number,
  extraColumns: number[] = [],
) {
  const widths = [
    ...fields
      .filter((field) => field.visible)
      .map((field) => bookFieldDefinition(field.id).width),
    ...extraColumns,
  ];
  return widths.reduce(
    (total, width) => total + width + COLUMN_GAP_PX,
    bookListCoverSize(rowHeightPx).width + BOOK_LIST_PADDING.x * 2,
  );
}

/** Prefix offsets keep virtual rows aligned when wrapped cells have different heights. */
export function bookListOffsets(
  ids: string[],
  measured: ReadonlyMap<string, number>,
  estimatedHeight: number,
): number[] {
  const offsets = [0];
  let total = 0;
  for (const id of ids) {
    total += measured.get(id) ?? estimatedHeight;
    offsets.push(total);
  }
  return offsets;
}

/** Returns the index of the row at a scroll position. */
export function bookListRowAt(offsets: number[], position: number) {
  let low = 0;
  let high = Math.max(0, offsets.length - 1);
  while (low < high) {
    const mid = Math.floor((low + high) / 2);
    if ((offsets[mid + 1] ?? Infinity) <= position) low = mid + 1;
    else high = mid;
  }
  return low;
}

export function bookListWindow(
  offsets: number[],
  top: number,
  height: number,
  buffer: number,
) {
  const count = Math.max(0, offsets.length - 1);
  const startIndex = Math.max(0, bookListRowAt(offsets, top) - buffer);
  const endIndex = Math.min(
    count,
    bookListRowAt(offsets, top + height) + 1 + buffer,
  );
  return {
    startIndex,
    endIndex,
    offsetY: offsets[startIndex] ?? 0,
    totalHeight: offsets[count] ?? 0,
  };
}
