import { onScopeDispose } from 'vue';

export type ContextMenuCoords = { x: number; y: number };

function triggerLongPressHaptic() {
  if (
    typeof navigator === 'undefined' ||
    typeof navigator.vibrate !== 'function'
  ) {
    return;
  }
  try {
    navigator.vibrate(10);
  } catch {
    // Ignore browsers that block vibration without an active gesture.
  }
}

export function useLongPressContextMenu(options: {
  disabled?: () => boolean;
  delayMs?: number;
  moveThresholdPx?: number;
  onOpen: (
    coords: ContextMenuCoords,
    returnFocusEl?: HTMLElement | null,
  ) => void;
}) {
  const delayMs = options.delayMs ?? 500;
  const moveThresholdPx = options.moveThresholdPx ?? 10;

  let timer: ReturnType<typeof setTimeout> | undefined;
  let suppressTimer: ReturnType<typeof setTimeout> | undefined;
  let touchStart: ContextMenuCoords | undefined;
  let suppressNextClick = false;
  let lastLongPressAt = 0;

  function clearPressTimer() {
    if (timer !== undefined) {
      clearTimeout(timer);
      timer = undefined;
    }
    touchStart = undefined;
  }

  function clearSuppressTimer() {
    if (suppressTimer !== undefined) {
      clearTimeout(suppressTimer);
      suppressTimer = undefined;
    }
  }

  function cleanup() {
    clearPressTimer();
    clearSuppressTimer();
    suppressNextClick = false;
  }

  function onPointerDown(event: PointerEvent) {
    if (options.disabled?.()) return;
    if (event.pointerType !== 'touch' || event.button !== 0) return;

    clearPressTimer();
    clearSuppressTimer();
    suppressNextClick = false;

    const coords = { x: event.clientX, y: event.clientY };
    touchStart = coords;

    timer = setTimeout(() => {
      timer = undefined;
      touchStart = undefined;
      suppressNextClick = true;
      lastLongPressAt = Date.now();
      clearSuppressTimer();
      suppressTimer = setTimeout(() => {
        suppressTimer = undefined;
        suppressNextClick = false;
      }, 800);
      triggerLongPressHaptic();
      options.onOpen(coords, null);
    }, delayMs);
  }

  function onPointerMove(event: PointerEvent) {
    if (!touchStart) return;
    if (
      Math.hypot(event.clientX - touchStart.x, event.clientY - touchStart.y) >
      moveThresholdPx
    ) {
      clearPressTimer();
    }
  }

  function onPointerUp() {
    clearPressTimer();
  }

  function onPointerCancel() {
    clearPressTimer();
  }

  function onClickCapture(event: MouseEvent) {
    if (!suppressNextClick) return;
    suppressNextClick = false;
    clearSuppressTimer();
    event.preventDefault();
    event.stopPropagation();
  }

  function onContextMenu(event: MouseEvent) {
    if (options.disabled?.()) return;
    event.preventDefault();
    clearPressTimer();
    if (Date.now() - lastLongPressAt < 800) {
      return;
    }
    options.onOpen({ x: event.clientX, y: event.clientY }, null);
  }

  function onKeydown(event: KeyboardEvent) {
    if (options.disabled?.()) return;
    if (
      event.key !== 'ContextMenu' &&
      !(event.shiftKey && event.key === 'F10')
    ) {
      return;
    }
    event.preventDefault();
    const target = event.currentTarget as HTMLElement | null;
    const rect = target?.getBoundingClientRect();
    const coords = rect
      ? {
          x: Math.round(rect.left + rect.width / 2),
          y: Math.round(rect.top + 24),
        }
      : { x: 16, y: 16 };
    options.onOpen(coords, (event.target as HTMLElement | null) ?? target);
  }

  onScopeDispose(cleanup);

  return {
    onPointerDown,
    onPointerMove,
    onPointerUp,
    onPointerCancel,
    onClickCapture,
    onContextMenu,
    onKeydown,
  };
}
