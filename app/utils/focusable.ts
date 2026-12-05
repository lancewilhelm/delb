export const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"]):not([type="file"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(', ');

export type FocusableContainer = {
  querySelectorAll: (selector: string) => Iterable<HTMLElement>;
  contains?: (node: Node | null) => boolean;
  focus?: () => void;
  tabIndex?: number;
};

function isElementVisible(element: HTMLElement): boolean {
  if (typeof element.getClientRects === 'function') {
    if (element.getClientRects().length === 0) return false;
  }
  if (
    typeof window !== 'undefined' &&
    typeof window.getComputedStyle === 'function'
  ) {
    try {
      const style = window.getComputedStyle(element);
      if (style.visibility === 'hidden' || style.display === 'none') {
        return false;
      }
    } catch {
      // Synthetic test elements may not be real DOM Nodes accepted by getComputedStyle.
    }
  }
  return true;
}

export function getFocusableElements(
  container: FocusableContainer | null | undefined,
): HTMLElement[] {
  if (!container) return [];
  return Array.from(container.querySelectorAll(FOCUSABLE_SELECTOR)).filter(
    isElementVisible,
  );
}

export function trapTabFocus(
  container: FocusableContainer | null | undefined,
  event: Pick<KeyboardEvent, 'key' | 'shiftKey' | 'preventDefault'>,
  activeElement: Element | null = typeof document !== 'undefined'
    ? document.activeElement
    : null,
): boolean {
  if (event.key !== 'Tab' || !container) return false;
  const controls = getFocusableElements(container);
  if (!controls.length) {
    event.preventDefault();
    container.focus?.();
    return true;
  }
  const index = controls.indexOf(activeElement as HTMLElement);
  if (event.shiftKey && index <= 0) {
    event.preventDefault();
    controls.at(-1)?.focus();
    return true;
  }
  if (!event.shiftKey && (index === -1 || index === controls.length - 1)) {
    event.preventDefault();
    controls[0]?.focus();
    return true;
  }
  return false;
}

const dialogStack: symbol[] = [];

export function pushDialog(id: symbol): void {
  removeDialog(id);
  dialogStack.push(id);
}

export function removeDialog(id: symbol): void {
  const index = dialogStack.indexOf(id);
  if (index >= 0) dialogStack.splice(index, 1);
}

export function isTopDialog(id: symbol): boolean {
  return dialogStack.at(-1) === id;
}
