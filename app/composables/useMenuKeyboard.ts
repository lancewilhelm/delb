import {
  getNextMenuIndex,
  type MenuNavigationKey,
} from '~/utils/floatingPosition';

const MENU_ITEM_SELECTOR = [
  '[role="menuitem"]:not([disabled]):not([aria-disabled="true"])',
  '[role="menuitemradio"]:not([disabled]):not([aria-disabled="true"])',
  '[role="menuitemcheckbox"]:not([disabled]):not([aria-disabled="true"])',
  'a[href]',
].join(', ');

export function getMenuItems(panel: HTMLElement | null): HTMLElement[] {
  if (!panel) return [];
  return Array.from(panel.querySelectorAll<HTMLElement>(MENU_ITEM_SELECTOR));
}

export function focusMenuItem(
  panel: HTMLElement | null,
  preference: 'first' | 'checked-or-first' = 'first',
): void {
  if (!panel) return;
  if (preference === 'checked-or-first') {
    const checked = panel.querySelector<HTMLElement>(
      '[aria-checked="true"]:not([disabled]):not([aria-disabled="true"])',
    );
    if (checked) {
      checked.focus();
      return;
    }
  }
  getMenuItems(panel)[0]?.focus();
}

export function handleMenuKeydown(
  event: KeyboardEvent,
  panel: HTMLElement | null,
  options?: {
    onClose?: (restoreFocus: boolean) => void;
  },
): void {
  if (event.key === 'Escape') {
    event.preventDefault();
    event.stopPropagation();
    options?.onClose?.(true);
    return;
  }
  if (event.key === 'Tab') {
    options?.onClose?.(false);
    return;
  }
  if (
    event.key !== 'ArrowDown' &&
    event.key !== 'ArrowUp' &&
    event.key !== 'Home' &&
    event.key !== 'End'
  ) {
    return;
  }
  const items = getMenuItems(panel);
  if (!items.length) return;
  event.preventDefault();
  const activeIndex = items.findIndex(
    (item) => item === document.activeElement,
  );
  const nextIndex = getNextMenuIndex(
    activeIndex,
    items.length,
    event.key as MenuNavigationKey,
  );
  items[nextIndex]?.focus();
}
