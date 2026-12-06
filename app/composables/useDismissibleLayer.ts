import { onScopeDispose, watch, type Ref, type WatchSource } from 'vue';

export type DismissReason =
  'outside' | 'escape' | 'scroll' | 'resize' | 'focusout';

export type UseDismissibleLayerOptions = {
  open: WatchSource<boolean>;
  containers: Array<Ref<HTMLElement | null>>;
  onDismiss: (reason: DismissReason) => void;
  closeOnScroll?: boolean;
  closeOnResize?: boolean;
  closeOnFocusOut?: boolean;
};

export function useDismissibleLayer(options: UseDismissibleLayerOptions) {
  let attached = false;

  function isInside(target: EventTarget | null): boolean {
    if (!target || typeof Node === 'undefined' || !(target instanceof Node)) {
      return false;
    }
    return options.containers.some((container) =>
      container.value?.contains(target),
    );
  }

  function onPointerDown(event: Event) {
    if (isInside(event.target)) return;
    options.onDismiss('outside');
  }

  function onKeydown(event: KeyboardEvent) {
    if (event.key !== 'Escape' || event.defaultPrevented) return;
    event.preventDefault();
    event.stopPropagation();
    options.onDismiss('escape');
  }

  function onFocusIn(event: Event) {
    if (isInside(event.target)) return;
    options.onDismiss('focusout');
  }

  function onScroll() {
    options.onDismiss('scroll');
  }

  function onResize() {
    options.onDismiss('resize');
  }

  function attach() {
    if (attached || typeof document === 'undefined') return;
    attached = true;
    document.addEventListener('pointerdown', onPointerDown, true);
    document.addEventListener('keydown', onKeydown);
    if (options.closeOnFocusOut) {
      document.addEventListener('focusin', onFocusIn);
    }
    if (options.closeOnScroll) {
      document.addEventListener('scroll', onScroll, true);
    }
    if (options.closeOnResize && typeof window !== 'undefined') {
      window.addEventListener('resize', onResize);
    }
  }

  function detach() {
    if (!attached || typeof document === 'undefined') return;
    attached = false;
    document.removeEventListener('pointerdown', onPointerDown, true);
    document.removeEventListener('keydown', onKeydown);
    if (options.closeOnFocusOut) {
      document.removeEventListener('focusin', onFocusIn);
    }
    if (options.closeOnScroll) {
      document.removeEventListener('scroll', onScroll, true);
    }
    if (options.closeOnResize && typeof window !== 'undefined') {
      window.removeEventListener('resize', onResize);
    }
  }

  watch(
    options.open,
    (isOpen) => {
      if (isOpen) attach();
      else detach();
    },
    { immediate: true, flush: 'sync' },
  );

  onScopeDispose(detach);
}
