import { onBeforeUnmount, shallowRef, type Ref } from 'vue';

type Drag = {
  id: string;
  targetId: string;
  pointerId: number;
  x: number;
  y: number;
  handle: HTMLElement;
};

const EDGE = 48;

/**
 * Drags a list row by its handle, with a mouse or a finger. Each row carries
 * its ID in `data-row-id`. `drop` gets the row and the row it landed on.
 */
export function useRowDrag(
  scroller: Ref<HTMLElement | null>,
  drop: (id: string, targetId: string) => void,
) {
  const drag = shallowRef<Drag | null>(null);
  let frame = 0;

  function cancel() {
    const previous = drag.value;
    drag.value = null;
    cancelAnimationFrame(frame);
    if (previous?.handle.hasPointerCapture(previous.pointerId))
      previous.handle.releasePointerCapture(previous.pointerId);
  }

  function updateTarget() {
    const current = drag.value;
    if (!current) return;
    const targetId = document
      .elementFromPoint(current.x, current.y)
      ?.closest<HTMLElement>('[data-row-id]')?.dataset.rowId;
    if (targetId && targetId !== current.targetId)
      drag.value = { ...current, targetId };
  }

  /** Scrolls the list while the pointer is near its top or bottom. */
  function scroll() {
    const current = drag.value;
    if (!current) return;
    if (scroller.value) {
      const { top, bottom } = scroller.value.getBoundingClientRect();
      const past = Math.max(top + EDGE - current.y, 0);
      const below = Math.max(current.y - bottom + EDGE, 0);
      scroller.value.scrollTop +=
        Math.min(16, below / 3) - Math.min(16, past / 3);
    }
    updateTarget();
    frame = requestAnimationFrame(scroll);
  }

  function start(event: PointerEvent, id: string) {
    if (!event.isPrimary || event.button !== 0) return;
    cancel();
    event.preventDefault();
    const handle = event.currentTarget as HTMLElement;
    handle.setPointerCapture(event.pointerId);
    drag.value = {
      id,
      targetId: id,
      pointerId: event.pointerId,
      x: event.clientX,
      y: event.clientY,
      handle,
    };
    frame = requestAnimationFrame(scroll);
  }

  function move(event: PointerEvent) {
    if (drag.value?.pointerId !== event.pointerId) return;
    drag.value = { ...drag.value, x: event.clientX, y: event.clientY };
    updateTarget();
  }

  function end(event: PointerEvent) {
    const current = drag.value;
    if (current?.pointerId !== event.pointerId) return;
    cancel();
    if (current.targetId !== current.id) drop(current.id, current.targetId);
  }

  onBeforeUnmount(cancel);
  return { drag, start, move, end, cancel };
}
