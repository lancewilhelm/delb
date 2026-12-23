/** A part of a page, in fractions of its width and height. */
export type Panel = { x: number; y: number; width: number; height: number };

export const WHOLE_PAGE: Panel = { x: 0, y: 0, width: 1, height: 1 };

type Box = { left: number; top: number; right: number; bottom: number };

/** How far a pixel is from the paper color before it counts as ink. */
const INK = 45;
/** Ink that a gutter may hold, for scanned pages with specks. */
const SPECKS = 0.015;
/** Parts smaller than this are page numbers and stray marks. */
const SMALLEST_AREA = 0.01;
const MOST_PANELS = 24;
/** Panels that cover less of the drawing than this would leave art out. */
const LEAST_COVER = 0.6;

/**
 * Find the panels of a comic page in reading order. The page is cut along
 * its empty rows and columns, again and again, until no part has a gutter. A
 * page with no plain paper color, or whose parts do not look like panels, is
 * one panel.
 */
export function findPanels(
  gray: ArrayLike<number>,
  width: number,
  height: number,
  rightToLeft: boolean,
): Panel[] {
  const paper = paperColor(gray, width, height);
  if (paper == null) return [WHOLE_PAGE];
  const inked = (x: number, y: number) =>
    Math.abs(gray[y * width + x]! - paper) > INK;
  const gutter = Math.max(2, Math.round(Math.min(width, height) * 0.008));

  /** The stretches between gutters, along one side of a box. */
  function parts(box: Box, rows: boolean): Array<[number, number]> {
    const [start, end] = rows ? [box.top, box.bottom] : [box.left, box.right];
    const [from, to] = rows ? [box.left, box.right] : [box.top, box.bottom];
    const allowed = Math.floor((to - from) * SPECKS);
    const found: Array<[number, number]> = [];
    let last = -1;
    for (let line = start; line < end; line++) {
      let ink = 0;
      for (let at = from; at < to && ink <= allowed; at++) {
        if (rows ? inked(at, line) : inked(line, at)) ink++;
      }
      if (ink <= allowed) continue;
      const open = found.at(-1);
      if (open && line - last <= gutter) open[1] = line + 1;
      else found.push([line, line + 1]);
      last = line;
    }
    return found;
  }

  const boxes: Box[] = [];
  function cut(box: Box, depth: number) {
    const rows = parts(box, true);
    const columns = parts(box, false);
    if (!rows.length || !columns.length) return;
    if (depth < 8 && rows.length > 1) {
      for (const [top, bottom] of rows) cut({ ...box, top, bottom }, depth + 1);
    } else if (depth < 8 && columns.length > 1) {
      if (rightToLeft) columns.reverse();
      for (const [left, right] of columns) {
        cut({ ...box, left, right }, depth + 1);
      }
    } else {
      boxes.push({
        left: columns[0]![0],
        right: columns.at(-1)![1],
        top: rows[0]![0],
        bottom: rows.at(-1)![1],
      });
    }
  }
  cut({ left: 0, top: 0, right: width, bottom: height }, 0);

  const area = (box: Box) => (box.right - box.left) * (box.bottom - box.top);
  const panels = boxes.filter(
    (box) => area(box) >= width * height * SMALLEST_AREA,
  );
  if (panels.length < 2 || panels.length > MOST_PANELS) return [WHOLE_PAGE];
  const all = {
    left: Math.min(...panels.map((box) => box.left)),
    top: Math.min(...panels.map((box) => box.top)),
    right: Math.max(...panels.map((box) => box.right)),
    bottom: Math.max(...panels.map((box) => box.bottom)),
  };
  const covered = panels.reduce((sum, box) => sum + area(box), 0);
  if (covered < area(all) * LEAST_COVER) return [WHOLE_PAGE];
  return panels.map((box) => ({
    x: box.left / width,
    y: box.top / height,
    width: (box.right - box.left) / width,
    height: (box.bottom - box.top) / height,
  }));
}

/** The color of the edge of the page, when most of the edge is near white or black. */
function paperColor(
  gray: ArrayLike<number>,
  width: number,
  height: number,
): number | null {
  const edge: number[] = [];
  for (let x = 0; x < width; x++) {
    edge.push(gray[x]!, gray[(height - 1) * width + x]!);
  }
  for (let y = 0; y < height; y++) {
    edge.push(gray[y * width]!, gray[y * width + width - 1]!);
  }
  edge.sort((a, b) => a - b);
  const middle = edge[Math.floor(edge.length / 2)];
  if (middle == null || (middle > 60 && middle < 195)) return null;
  const plain = edge.filter((value) => Math.abs(value - middle) <= INK).length;
  return plain >= edge.length * 0.7 ? middle : null;
}

/** Find the panels of a loaded image. */
export function imagePanels(
  image: HTMLImageElement,
  rightToLeft: boolean,
): Panel[] {
  const width = Math.min(480, image.naturalWidth);
  const height = Math.round(
    (width * image.naturalHeight) / Math.max(1, image.naturalWidth),
  );
  const context = document
    .createElement('canvas')
    .getContext('2d', { willReadFrequently: true });
  // A strip for scrolling has no page to divide.
  if (!context || !width || !height || height > width * 4) return [WHOLE_PAGE];
  context.canvas.width = width;
  context.canvas.height = height;
  context.fillStyle = '#fff';
  context.fillRect(0, 0, width, height);
  context.drawImage(image, 0, 0, width, height);
  const { data } = context.getImageData(0, 0, width, height);
  const gray = new Uint8Array(width * height);
  for (let i = 0; i < gray.length; i++) {
    gray[i] =
      data[i * 4]! * 0.3 + data[i * 4 + 1]! * 0.59 + data[i * 4 + 2]! * 0.11;
  }
  return findPanels(gray, width, height, rightToLeft);
}

/** The CSS that puts a panel of a page in the middle of an area. */
export function panelStyle(
  panel: Panel,
  page: { width: number; height: number },
  area: { width: number; height: number },
) {
  // Keep a little of the gutter, so that the border of the panel shows.
  const gutter = panel === WHOLE_PAGE ? 0 : 0.006;
  const left = Math.max(0, panel.x - gutter);
  const top = Math.max(0, panel.y - gutter);
  const right = Math.min(1, panel.x + panel.width + gutter);
  const bottom = Math.min(1, panel.y + panel.height + gutter);
  const scale = Math.min(
    area.width / ((right - left) * page.width),
    area.height / ((bottom - top) * page.height),
    // A tiny panel at full size would be a blur.
    5,
  );
  const x = area.width / 2 - ((left + right) / 2) * page.width * scale;
  const y = area.height / 2 - ((top + bottom) / 2) * page.height * scale;
  const percent = (value: number) => `${(value * 100).toFixed(2)}%`;
  return {
    width: `${page.width}px`,
    height: `${page.height}px`,
    transform: `translate(${x.toFixed(1)}px, ${y.toFixed(1)}px) scale(${scale.toFixed(4)})`,
    clipPath: `inset(${percent(top)} ${percent(1 - right)} ${percent(1 - bottom)} ${percent(left)})`,
  };
}
