/** One page of a comic. The size is 0 when the server could not read it. */
export type ComicPage = { width: number; height: number };

export type Comic = {
  pages: ComicPage[];
  rightToLeft: boolean;
  bookmarks: Array<{ label: string; page: number }>;
};

/** The shape of a page whose size is not known. */
const USUAL_RATIO = 1.5;

export function pageRatio(page: ComicPage | undefined): number {
  return page?.width && page.height ? page.height / page.width : USUAL_RATIO;
}

/**
 * The pages that show together, in reading order and counted from 1. The
 * cover stands alone. So does a wide image, because it is a drawing across
 * two pages that was scanned as one.
 */
export function comicSpreads(
  pages: readonly ComicPage[],
  double: boolean,
): number[][] {
  const wide = (index: number) => pageRatio(pages[index]) < 1;
  const spreads: number[][] = [];
  for (let i = 0; i < pages.length; i++) {
    const pair =
      double && i > 0 && i + 1 < pages.length && !wide(i) && !wide(i + 1);
    spreads.push(pair ? [i + 1, i + 2] : [i + 1]);
    if (pair) i++;
  }
  return spreads;
}

/**
 * The size that each page of a spread gets in an area. The pages of a pair
 * share one height, as they do in print.
 */
export function spreadSizes(
  pages: ReadonlyArray<ComicPage | undefined>,
  area: { width: number; height: number },
  fit: 'page' | 'width',
  zoom: number,
): Array<{ width: number; height: number }> {
  const widths = pages.map((page) => 1 / pageRatio(page));
  const across = widths.reduce((sum, width) => sum + width, 0);
  const toWidth = area.width / across;
  const height =
    (fit === 'width' ? toWidth : Math.min(toWidth, area.height)) * zoom;
  return widths.map((width) => ({
    width: Math.floor(width * height),
    height: Math.floor(height),
  }));
}
