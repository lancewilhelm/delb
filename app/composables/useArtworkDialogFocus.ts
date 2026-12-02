import { nextTick, ref, watch, type WatchSource } from 'vue';

export function useArtworkDialogFocus(open: WatchSource<boolean>) {
  const dialog = ref<HTMLElement | null>(null);
  const closeButton = ref<HTMLButtonElement | null>(null);
  let previousFocus: HTMLElement | null = null;

  watch(
    open,
    async (isOpen) => {
      if (isOpen) {
        previousFocus =
          document.activeElement instanceof HTMLElement
            ? document.activeElement
            : null;
        await nextTick();
        closeButton.value?.focus();
      } else {
        previousFocus?.focus();
        previousFocus = null;
      }
    },
    { flush: 'sync' },
  );

  function trapFocus(event: KeyboardEvent) {
    if (event.key !== 'Tab') return;
    const controls = Array.from(
      dialog.value?.querySelectorAll<HTMLElement>(
        'button:not([disabled]), input:not([disabled]):not([type="file"]), textarea:not([disabled]), [tabindex="0"]',
      ) ?? [],
    ).filter((element) => element.getClientRects().length > 0);
    if (!controls.length) return;
    const index = controls.findIndex(
      (element) => element === document.activeElement,
    );
    if (event.shiftKey && index <= 0) {
      event.preventDefault();
      controls.at(-1)?.focus();
    } else if (
      !event.shiftKey &&
      (index < 0 || index === controls.length - 1)
    ) {
      event.preventDefault();
      controls[0]?.focus();
    }
  }

  return { dialog, closeButton, trapFocus };
}
