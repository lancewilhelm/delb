import {
  nextTick,
  onScopeDispose,
  watch,
  type Ref,
  type WatchSource,
} from 'vue';
import {
  getFocusableElements,
  isTopDialog,
  pushDialog,
  removeDialog,
  trapTabFocus,
} from '~/utils/focusable';

export type UseDialogFocusOptions = {
  open: WatchSource<boolean>;
  container: Ref<HTMLElement | null>;
  onEscape?: () => void;
  initialFocus?: () => HTMLElement | null | undefined;
  restoreFocus?: boolean;
};

export function useDialogFocus(options: UseDialogFocusOptions) {
  const dialogId = Symbol('dialog');
  let active = false;
  let previousFocus: HTMLElement | null = null;
  let listenerAttached = false;

  function handleKeydown(event: KeyboardEvent) {
    if (!active || event.defaultPrevented || !isTopDialog(dialogId)) return;
    if (event.key === 'Escape' && options.onEscape) {
      event.preventDefault();
      event.stopPropagation();
      options.onEscape();
      return;
    }
    if (event.key === 'Tab') {
      trapTabFocus(options.container.value, event);
    }
  }

  function attachListener() {
    if (listenerAttached || typeof window === 'undefined') return;
    window.addEventListener('keydown', handleKeydown);
    listenerAttached = true;
  }

  function detachListener() {
    if (!listenerAttached || typeof window === 'undefined') return;
    window.removeEventListener('keydown', handleKeydown);
    listenerAttached = false;
  }

  function deactivate(shouldRestore: boolean) {
    if (!active) return;
    active = false;
    removeDialog(dialogId);
    detachListener();
    const target = previousFocus;
    previousFocus = null;
    if (
      shouldRestore &&
      options.restoreFocus !== false &&
      target?.isConnected
    ) {
      target.focus();
    }
  }

  watch(
    options.open,
    async (isOpen) => {
      if (isOpen) {
        if (active) return;
        active = true;
        previousFocus =
          typeof document !== 'undefined' &&
          document.activeElement instanceof HTMLElement
            ? document.activeElement
            : null;
        pushDialog(dialogId);
        attachListener();
        await nextTick();
        if (!active) return;
        const requested = options.initialFocus?.();
        if (requested?.isConnected) {
          requested.focus();
          return;
        }
        const container = options.container.value;
        if (!container) return;
        const current =
          typeof document !== 'undefined' ? document.activeElement : null;
        if (current && container.contains(current)) return;
        const firstFocusable = getFocusableElements(container)[0];
        if (firstFocusable) firstFocusable.focus();
        else container.focus();
      } else {
        deactivate(true);
      }
    },
    { immediate: true, flush: 'sync' },
  );

  onScopeDispose(() => {
    deactivate(false);
  });

  return { onKeydown: handleKeydown };
}
