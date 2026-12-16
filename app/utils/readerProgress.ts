export type ProgressSegment = { start: number; end: number };

/**
 * Segments for the reader's progress bar, one per chapter, from the book
 * fractions (0 to 1) where the chapters start. A book with no chapters, or
 * with very many, gets one plain bar.
 */
export function progressSegments(
  starts: number[],
  max = 60,
): ProgressSegment[] {
  const sorted = [
    ...new Set(starts.filter((n) => Number.isFinite(n) && n >= 0 && n < 1)),
  ].sort((a, b) => a - b);
  if (!sorted.length || sorted.length > max) return [{ start: 0, end: 1 }];
  sorted[0] = 0;
  return sorted
    .map((start, i) => ({ start, end: sorted[i + 1] ?? 1 }))
    .filter((segment) => segment.end - segment.start > 0.002);
}

/** How much of a segment is filled, in percent, at a book fraction. */
export function segmentFill(segment: ProgressSegment, at: number): number {
  const fill = (at - segment.start) / (segment.end - segment.start);
  return Math.min(1, Math.max(0, fill)) * 100;
}
