import type { Directive, DirectiveBinding } from 'vue';

type TooltipSide = 'top' | 'right' | 'bottom' | 'left';

export type TooltipBindingValue =
  | string
  | {
      text: string;
      side?: TooltipSide;
      /**
       * Gap between the target and tooltip (px).
       * Default: 8
       */
      offset?: number;
      /**
       * Distance to keep from viewport edges (px).
       * Default: 8
       */
      viewportPadding?: number;
      /**
       * Show delay in ms.
       * Default: 150
       */
      showDelay?: number;
      /**
       * Hide delay in ms.
       * Default: 0
       */
      hideDelay?: number;
      /**
       * Max width (CSS value). If omitted, falls back to CSS `--tooltip-max-width`.
       */
      maxWidth?: string;
      /**
       * If true, keeps tooltip open when hovering the tooltip itself.
       * Note: tooltip is `pointer-events: none` by default in CSS; enabling this
       * also flips pointer-events to auto for the tooltip element.
       * Default: false
       */
      interactive?: boolean;

      /**
       * Whether the tooltip is allowed to flip to other sides to avoid clipping.
       * Default: true
       */
      autoFlip?: boolean;
    };

type TooltipState = {
  id: string;
  binding?: TooltipBindingValue;

  tooltipEl: HTMLDivElement | null;
  textEl: HTMLSpanElement | null;

  /**
   * The last tooltip text we rendered (used for cleanup logic).
   */
  lastText: string;

  open: boolean;

  showTimer: number | null;
  hideTimer: number | null;

  /** Whether resize and scroll listeners currently reposition the tooltip. */
  repositioning: boolean;

  /** Removes every listener the directive added for this element. */
  cleanupFns: Array<() => void>;
};

const states = new WeakMap<HTMLElement, TooltipState>();

const DEFAULTS = {
  side: 'top' as TooltipSide,
  offset: 8,
  viewportPadding: 8,
  showDelay: 500,
  hideDelay: 0,
  autoFlip: true,
  interactive: false,
};

function isBrowser(): boolean {
  return typeof window !== 'undefined' && typeof document !== 'undefined';
}

function normalizeBinding(value: TooltipBindingValue | undefined | null) {
  const v =
    typeof value === 'string' ? { text: value } : (value ?? { text: '' });
  return {
    text: v.text ?? '',
    side: v.side ?? DEFAULTS.side,
    offset: v.offset ?? DEFAULTS.offset,
    viewportPadding: v.viewportPadding ?? DEFAULTS.viewportPadding,
    showDelay: v.showDelay ?? DEFAULTS.showDelay,
    hideDelay: v.hideDelay ?? DEFAULTS.hideDelay,
    maxWidth: v.maxWidth,
    autoFlip: v.autoFlip ?? DEFAULTS.autoFlip,
    interactive: v.interactive ?? DEFAULTS.interactive,
  };
}

function nextId(): string {
  if (!isBrowser()) return 'tooltip-ssr';
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const w = window as any;
  w.__delbTooltipId = (w.__delbTooltipId ?? 0) + 1;
  return `tooltip-${w.__delbTooltipId}`;
}

function clearTimer(timer: number | null): void {
  if (timer != null) window.clearTimeout(timer);
}

function getScrollParents(el: Element): EventTarget[] {
  const parents: EventTarget[] = [];
  let cur: Element | null = el.parentElement;

  while (cur) {
    const { overflow, overflowX, overflowY } = window.getComputedStyle(cur);
    if (/(auto|scroll|overlay)/.test(overflow + overflowX + overflowY)) {
      parents.push(cur);
    }
    cur = cur.parentElement;
  }

  parents.push(window);
  return parents;
}

function chooseBestSide(args: {
  preferred: TooltipSide;
  targetRect: DOMRect;
  tooltipRect: DOMRect;
  viewportPadding: number;
}): TooltipSide {
  const { preferred, targetRect, tooltipRect, viewportPadding } = args;

  const vw = window.innerWidth;
  const vh = window.innerHeight;

  const spaceTop = targetRect.top - viewportPadding;
  const spaceBottom = vh - targetRect.bottom - viewportPadding;
  const spaceLeft = targetRect.left - viewportPadding;
  const spaceRight = vw - targetRect.right - viewportPadding;

  const needH = tooltipRect.height;
  const needW = tooltipRect.width;

  const fits = (side: TooltipSide) => {
    if (side === 'top') return spaceTop >= needH;
    if (side === 'bottom') return spaceBottom >= needH;
    if (side === 'left') return spaceLeft >= needW;
    return spaceRight >= needW;
  };

  if (fits(preferred)) return preferred;

  const opposite: Record<TooltipSide, TooltipSide> = {
    top: 'bottom',
    bottom: 'top',
    left: 'right',
    right: 'left',
  };

  const candidates: TooltipSide[] = [
    opposite[preferred],
    'top',
    'bottom',
    'left',
    'right',
  ];

  for (const c of candidates) {
    if (fits(c)) return c;
  }

  // Nothing fits fully; choose the side with most space in the relevant axis
  const scores: Record<TooltipSide, number> = {
    top: spaceTop,
    bottom: spaceBottom,
    left: spaceLeft,
    right: spaceRight,
  };

  return (Object.entries(scores).sort((a, b) => b[1] - a[1])[0]?.[0] ??
    preferred) as TooltipSide;
}

function clamp(n: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, n));
}

function computePosition(args: {
  side: TooltipSide;
  offset: number;
  viewportPadding: number;
  targetRect: DOMRect;
  tooltipRect: DOMRect;
}): { x: number; y: number } {
  const { side, offset, viewportPadding, targetRect, tooltipRect } = args;

  const vw = window.innerWidth;
  const vh = window.innerHeight;

  let x = 0;
  let y = 0;

  if (side === 'top') {
    x = targetRect.left + targetRect.width / 2 - tooltipRect.width / 2;
    y = targetRect.top - tooltipRect.height - offset;
  } else if (side === 'bottom') {
    x = targetRect.left + targetRect.width / 2 - tooltipRect.width / 2;
    y = targetRect.bottom + offset;
  } else if (side === 'left') {
    x = targetRect.left - tooltipRect.width - offset;
    y = targetRect.top + targetRect.height / 2 - tooltipRect.height / 2;
  } else {
    x = targetRect.right + offset;
    y = targetRect.top + targetRect.height / 2 - tooltipRect.height / 2;
  }

  // Clamp to viewport so it doesn't get cut off
  x = clamp(x, viewportPadding, vw - viewportPadding - tooltipRect.width);
  y = clamp(y, viewportPadding, vh - viewportPadding - tooltipRect.height);

  return { x, y };
}

function ensureTooltipEl(state: TooltipState): void {
  if (state.tooltipEl) return;

  const el = document.createElement('div');
  el.className = 'tooltip';
  el.setAttribute('role', 'tooltip');
  el.setAttribute('data-state', 'closed');

  el.id = state.id;

  const content = document.createElement('div');
  content.className = 'tooltip-content';

  const text = document.createElement('span');

  content.appendChild(text);
  el.appendChild(content);

  document.body.appendChild(el);

  state.tooltipEl = el;
  state.textEl = text;
}

function setOpen(state: TooltipState, open: boolean): void {
  if (!state.tooltipEl) return;
  state.open = open;
  state.tooltipEl.setAttribute('data-state', open ? 'open' : 'closed');
  state.tooltipEl.style.display = open ? '' : 'none';
}

function updateTooltipContentAndOptions(
  el: HTMLElement,
  state: TooltipState,
  options: ReturnType<typeof normalizeBinding>,
): void {
  ensureTooltipEl(state);
  if (!state.tooltipEl) return;

  const nextText = options.text;
  const hasText = nextText.trim().length > 0;

  // aria-describedby / aria-label
  //
  // Prefer `aria-describedby` for naturally-focusable or explicitly focusable targets.
  // Some components (notably icon renderers) may set `aria-hidden="true"` on their
  // internal DOM. If we also make that element focusable (via tabindex), browsers
  // will warn/block aria-hidden when it (or its descendants) retains focus.
  //
  // If the target is aria-hidden, fall back to `aria-label` so we don't wire up
  // aria-describedby to an element that is explicitly hidden from AT.
  const isAriaHidden =
    el.getAttribute('aria-hidden') === 'true' ||
    // typings don't include `inert` on HTMLElement in older TS libs; read attribute
    el.hasAttribute('inert');

  if (hasText) {
    if (isAriaHidden) {
      el.removeAttribute('aria-describedby');
      // Only set aria-label if the element doesn't already have an accessible name.
      if (
        !el.hasAttribute('aria-label') &&
        !el.hasAttribute('aria-labelledby') &&
        !el.getAttribute('title')
      ) {
        el.setAttribute('aria-label', nextText);
      }
    } else {
      el.setAttribute('aria-describedby', state.id);
    }
  } else {
    el.removeAttribute('aria-describedby');

    // Best-effort cleanup:
    // only remove aria-label if it matches the previously rendered tooltip text.
    if (el.getAttribute('aria-label') === state.lastText) {
      el.removeAttribute('aria-label');
    }
  }

  // content
  if (state.textEl) state.textEl.textContent = nextText;
  state.lastText = nextText;

  // maxWidth
  if (options.maxWidth) {
    state.tooltipEl.style.maxWidth = options.maxWidth;
  } else {
    state.tooltipEl.style.removeProperty('max-width');
  }

  // interactive toggle (pointer-events)
  state.tooltipEl.style.pointerEvents = options.interactive ? 'auto' : 'none';
}

function reposition(el: HTMLElement, state: TooltipState): void {
  if (!state.tooltipEl) return;
  const options = normalizeBinding(state.binding);

  // If no text, keep it closed and bail
  if (!options.text.trim()) {
    setOpen(state, false);
    return;
  }

  const targetRect = el.getBoundingClientRect();

  // Prepare measurement: show invisibly so we can measure size
  const prevDisplay = state.tooltipEl.style.display;
  const prevOpacity = state.tooltipEl.style.opacity;

  state.tooltipEl.style.display = '';
  state.tooltipEl.style.opacity = '0';
  state.tooltipEl.setAttribute('data-state', 'open');

  // Tooltip may wrap based on content/maxWidth; allow layout
  const tooltipRect = state.tooltipEl.getBoundingClientRect();

  const side = options.autoFlip
    ? chooseBestSide({
        preferred: options.side,
        targetRect,
        tooltipRect,
        viewportPadding: options.viewportPadding,
      })
    : options.side;

  // After changing side, size might not change, but position does
  const { x, y } = computePosition({
    side,
    offset: options.offset,
    viewportPadding: options.viewportPadding,
    targetRect,
    tooltipRect,
  });

  state.tooltipEl.style.setProperty('--tooltip-x', `${x}px`);
  state.tooltipEl.style.setProperty('--tooltip-y', `${y}px`);

  // Restore visible state according to current open flag
  state.tooltipEl.style.opacity = prevOpacity;
  state.tooltipEl.style.display = prevDisplay;
  state.tooltipEl.setAttribute('data-state', state.open ? 'open' : 'closed');
}

function attachRepositionListeners(el: HTMLElement, state: TooltipState): void {
  if (state.repositioning) return;
  state.repositioning = true;

  const cb = () => {
    if (!state.open) return;
    reposition(el, state);
  };

  window.addEventListener('resize', cb, { passive: true });
  state.cleanupFns.push(() => window.removeEventListener('resize', cb));
  for (const p of getScrollParents(el)) {
    p.addEventListener('scroll', cb, { passive: true });
    state.cleanupFns.push(() => p.removeEventListener('scroll', cb));
  }
}

function show(el: HTMLElement, state: TooltipState): void {
  const options = normalizeBinding(state.binding);

  clearTimer(state.hideTimer);
  state.hideTimer = null;

  clearTimer(state.showTimer);
  state.showTimer = window.setTimeout(() => {
    updateTooltipContentAndOptions(el, state, options);
    reposition(el, state);
    setOpen(state, true);
    attachRepositionListeners(el, state);

    // after opening, reposition again next frame to account for fonts/layout
    requestAnimationFrame(() => {
      if (!state.open) return;
      reposition(el, state);
      setOpen(state, true);
    });
  }, options.showDelay);
}

function hide(state: TooltipState): void {
  const options = normalizeBinding(state.binding);

  clearTimer(state.showTimer);
  state.showTimer = null;

  clearTimer(state.hideTimer);
  state.hideTimer = window.setTimeout(() => {
    setOpen(state, false);
    // Scroll and resize listeners stay until unmount; the open flag guards them.
    state.repositioning = false;
  }, options.hideDelay);
}

function cleanup(state: TooltipState, el: HTMLElement): void {
  clearTimer(state.showTimer);
  clearTimer(state.hideTimer);
  state.showTimer = null;
  state.hideTimer = null;

  el.removeAttribute('aria-describedby');

  for (const fn of state.cleanupFns) fn();
  state.cleanupFns = [];

  // remove tooltip from DOM
  if (state.tooltipEl?.parentNode) {
    state.tooltipEl.parentNode.removeChild(state.tooltipEl);
  }
  state.tooltipEl = null;
  state.textEl = null;
  state.open = false;
}

function getOrCreateState(el: HTMLElement): TooltipState {
  let state = states.get(el);
  if (state) return state;

  state = {
    id: nextId(),
    tooltipEl: null,
    textEl: null,
    lastText: '',
    open: false,
    showTimer: null,
    hideTimer: null,
    repositioning: false,
    cleanupFns: [],
  };
  states.set(el, state);
  return state;
}

function bindEvents(el: HTMLElement, state: TooltipState): void {
  const onShow = () => show(el, state);
  const onHide = () => hide(state);

  // Close if you click/tap elsewhere
  const onPointerDown = (ev: Event) => {
    if (!state.open) return;

    const t = ev.target as Node | null;
    if (!t) return;

    // If interactive tooltip is enabled, allow clicks within tooltip without closing
    const opts = normalizeBinding(state.binding);
    if (opts.interactive && state.tooltipEl && state.tooltipEl.contains(t)) {
      return;
    }

    // If click is on the target, keep it open (you might want click tooltips later)
    if (el.contains(t)) return;

    hide(state);
  };

  // Hover, plus focus and blur for keyboard users
  const events = [
    ['pointerenter', onShow],
    ['pointerleave', onHide],
    ['focus', onShow],
    ['blur', onHide],
  ] as const;
  for (const [type, fn] of events) el.addEventListener(type, fn);
  document.addEventListener('pointerdown', onPointerDown, true);

  state.cleanupFns.push(() => {
    for (const [type, fn] of events) el.removeEventListener(type, fn);
    document.removeEventListener('pointerdown', onPointerDown, true);
  });
}

function updateFromBinding(
  el: HTMLElement,
  state: TooltipState,
  binding: DirectiveBinding<TooltipBindingValue>,
): void {
  state.binding = binding.value;

  const options = normalizeBinding(binding.value);
  updateTooltipContentAndOptions(el, state, options);

  // If binding changed while open, reposition
  if (state.open) {
    reposition(el, state);
    setOpen(state, true);
  }
}

/**
 * Usage:
 * - v-tooltip="'Hello'"
 * - v-tooltip="{ text: 'Hello', side: 'right' }"
 */
const tooltipDirective: Directive<HTMLElement, TooltipBindingValue> = {
  mounted(el, binding) {
    if (!isBrowser()) return;

    const state = getOrCreateState(el);

    // Make sure element can receive focus for accessibility if it's not naturally focusable.
    //
    // IMPORTANT: Do not add `tabindex` to elements that are `aria-hidden="true"` (common
    // for decorative icon spans). Focus + aria-hidden triggers browser warnings and
    // hides focus from assistive technology users.
    const isAriaHidden = el.getAttribute('aria-hidden') === 'true';
    if (
      !isAriaHidden &&
      !el.hasAttribute('tabindex') &&
      !(el instanceof HTMLButtonElement) &&
      !(el instanceof HTMLAnchorElement) &&
      el.getAttribute('role') !== 'button' &&
      el.getAttribute('role') !== 'link'
    ) {
      // Only add tabindex if tooltip text exists; keep it minimal
      const options = normalizeBinding(binding.value);
      if (options.text.trim()) el.setAttribute('tabindex', '0');
    }

    bindEvents(el, state);
    updateFromBinding(el, state, binding);
  },

  updated(el, binding) {
    if (!isBrowser()) return;

    const state = getOrCreateState(el);

    // Reuse existing tooltip; just update content/options
    updateFromBinding(el, state, binding);

    // If text becomes empty, ensure closed + cleanup tooltip DOM
    const options = normalizeBinding(binding.value);
    if (!options.text.trim() && state.open) {
      hide(state);
    }
  },

  beforeUnmount(el) {
    if (!isBrowser()) return;

    const state = states.get(el);
    if (!state) return;

    cleanup(state, el);
    states.delete(el);
  },
};

export default tooltipDirective;
