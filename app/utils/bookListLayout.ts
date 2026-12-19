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
