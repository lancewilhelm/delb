import type { ReadingDay } from '#shared/types/dashboard';
import {
  DASHBOARD_SPINE_MAX_HEIGHT,
  spineSize,
  type SpineBook,
} from './dashboardShelf';

const MAX_SCALE = 1.4;
/** Below this, spine titles can't be read, so the shelf grows taller instead. */
const MIN_SCALE = 0.55;
const SPINE_GAP = 1;
const SLOT_GAP = 6;
const YEAR_SLOT = { width: 34, height: 196 };
/** Space around the spines on each shelf, in screen pixels. */
const SHELF_INSET = 8;
export const YEAR_GROUND_PX = 10;
const ROW_GAP_PX = 14;

export type YearShelfItem<T> = {
  /** The finished book, or null for a place that the goal still has open. */
  book: T | null;
  /** The place on the shelf, from 1. */
  number: number;
  x: number;
  width: number;
  height: number;
};

/**
 * Stands a year's books on as few shelves as fit a box, as large as they fit.
 * Open places fill the rest of the last shelf only, so a large goal never
 * pushes the finished books onto smaller shelves.
 */
export function layoutYearShelf<T extends SpineBook>(
  books: T[],
  openPlaces: number,
  boxWidth: number,
  boxHeight: number,
): { scale: number; rowHeight: number; rows: YearShelfItem<T>[][] } {
  const sizes = books.map(spineSize);
  const tallest = DASHBOARD_SPINE_MAX_HEIGHT;
  const rowsAt = (scale: number) => {
    const room = (boxWidth - 2 * SHELF_INSET) / scale;
    const rows: YearShelfItem<T>[][] = [[]];
    let x = 0;
    books.forEach((book, index) => {
      const { width, height } = sizes[index]!;
      if (x > 0 && x + width > room) {
        rows.push([]);
        x = 0;
      }
      rows.at(-1)!.push({
        book,
        number: index + 1,
        x,
        width,
        height: Math.min(height, tallest),
      });
      x += width + SPINE_GAP;
    });
    for (let open = 0; open < openPlaces; open++) {
      x += SLOT_GAP;
      if (x + YEAR_SLOT.width > room) break;
      rows.at(-1)!.push({
        book: null,
        number: books.length + open + 1,
        x,
        ...YEAR_SLOT,
      });
      x += YEAR_SLOT.width;
    }
    return rows;
  };

  for (let count = 1; ; count++) {
    const fitting =
      ((boxHeight + ROW_GAP_PX) / count - ROW_GAP_PX - YEAR_GROUND_PX) /
      tallest;
    const scale = Math.max(MIN_SCALE, Math.min(MAX_SCALE, fitting));
    const rows = rowsAt(scale);
    if (rows.length <= count || scale === MIN_SCALE)
      return { scale, rowHeight: tallest * scale, rows };
  }
}

export type YearCell = {
  date: string;
  /** 0 for a day without reading, up to 3 for 50 pages or more. */
  level: 0 | 1 | 2 | 3;
  pages: number | null;
};

const ymd = (date: Date) => date.toISOString().slice(0, 10);

/**
 * The year as weeks from Sunday to Saturday, through `today` in the current
 * year. Places before January 1 are null.
 */
export function yearWeeks(
  year: number,
  today: string,
  days: ReadingDay[],
): (YearCell | null)[][] {
  const read = new Map(days.map((day) => [day.date, day.pages]));
  const weeks: (YearCell | null)[][] = [];
  const date = new Date(Date.UTC(year, 0, 1));
  let week: (YearCell | null)[] = Array.from(
    { length: date.getUTCDay() },
    () => null,
  );
  while (date.getUTCFullYear() === year && ymd(date) <= today) {
    if (week.length === 7) {
      weeks.push(week);
      week = [];
    }
    const key = ymd(date);
    const pages = read.get(key) ?? null;
    let level: YearCell['level'] = read.has(key) ? 1 : 0;
    if (pages !== null && pages >= 50) level = 3;
    else if (pages !== null && pages >= 20) level = 2;
    week.push({ date: key, level, pages });
    date.setUTCDate(date.getUTCDate() + 1);
  }
  weeks.push(week);
  return weeks;
}
