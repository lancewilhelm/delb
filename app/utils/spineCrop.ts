import type { SpineEdits } from '~~/shared/spine-artwork';

export type CropInsets = Omit<SpineEdits, 'stretch'>;
export type CropEdge = keyof CropInsets;

export function createSpineCropDrag<T extends CropInsets>(
  adjust: (initial: T, edges: CropEdge[], dx: number, dy: number) => void,
) {
  let drag: {
    pointerId: number;
    x: number;
    y: number;
    width: number;
    height: number;
    initial: T;
    edges: CropEdge[];
  } | null = null;

  function start(
    event: PointerEvent,
    canvas: HTMLElement,
    initial: T,
    edges: CropEdge[],
  ) {
    const rect = canvas.getBoundingClientRect();
    if (!rect.width || !rect.height) return;
    drag = {
      pointerId: event.pointerId,
      x: event.clientX,
      y: event.clientY,
      width: rect.width,
      height: rect.height,
      initial: { ...initial },
      edges,
    };
    canvas.setPointerCapture(event.pointerId);
    event.preventDefault();
  }

  function move(event: PointerEvent) {
    if (!drag || drag.pointerId !== event.pointerId) return;
    adjust(
      drag.initial,
      drag.edges,
      ((event.clientX - drag.x) * 100) / drag.width,
      ((event.clientY - drag.y) * 100) / drag.height,
    );
  }

  function stop(event: PointerEvent) {
    if (drag?.pointerId === event.pointerId) drag = null;
  }

  return { start, move, stop };
}

function clampCropPct(value: number, opposite: number) {
  return Math.max(
    0,
    Math.min(
      90,
      Math.floor((95 - opposite) * 10 + 0.000001) / 10,
      Math.round(value * 10) / 10,
    ),
  );
}

export function resizeSpineCrop<T extends CropInsets>(
  initial: T,
  edges: CropEdge[],
  dx: number,
  dy: number,
): T {
  const next = { ...initial };
  if (edges.includes('left'))
    next.left = clampCropPct(initial.left + dx, initial.right);
  if (edges.includes('right'))
    next.right = clampCropPct(initial.right - dx, initial.left);
  if (edges.includes('top'))
    next.top = clampCropPct(initial.top + dy, initial.bottom);
  if (edges.includes('bottom'))
    next.bottom = clampCropPct(initial.bottom - dy, initial.top);
  return next;
}
