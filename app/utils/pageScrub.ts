/** The distance between two pages on the tape, in pixels. */
export const TAPE_PAGE_PX = 16;

export type ScrubSpeed = 'normal' | 'slow' | 'fine';

/** How far below the slider the finger is sets the speed. */
export function scrubSpeed(distanceBelow: number): ScrubSpeed {
  if (distanceBelow < 24) return 'normal';
  return distanceBelow < 96 ? 'slow' : 'fine';
}

/**
 * How many pages one pixel of a sideways drag is worth. `fine` follows the
 * tape, and `slow` is halfway. A short book is never faster when pulled down.
 */
export function pagesPerPixel(
  speed: ScrubSpeed,
  max: number,
  width: number,
): number {
  const normal = max / Math.max(1, width);
  if (speed === 'normal') return normal;
  const fine = Math.min(normal, 1 / TAPE_PAGE_PX);
  return speed === 'fine' ? fine : Math.sqrt(normal * fine);
}

/** The pages to draw around a position. They change once every ten pages. */
export function tapePages(position: number, max: number, reach = 60): number[] {
  const middle = Math.round(position / 10) * 10;
  const first = Math.max(0, middle - reach);
  const last = Math.min(max, middle + reach);
  return Array.from(
    { length: Math.max(0, last - first + 1) },
    (_, i) => first + i,
  );
}
