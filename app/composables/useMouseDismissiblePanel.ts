import { onBeforeUnmount, onMounted, type Ref } from 'vue';

export function useMouseDismissiblePanel({
  open,
  anchor,
  panel,
  close,
}: {
  open: Readonly<Ref<boolean>>;
  anchor: Readonly<Ref<HTMLElement | null>>;
  panel: Readonly<Ref<HTMLElement | null>>;
  close: () => void;
}) {
  function onMouseDown(event: MouseEvent) {
    if (!open.value) return;
    const target = event.target as Node | null;
    if (
      target &&
      (panel.value?.contains(target) || anchor.value?.contains(target))
    )
      return;
    close();
  }

  function onKeyDown(event: KeyboardEvent) {
    if (open.value && event.key === 'Escape') close();
  }

  onMounted(() => {
    document.addEventListener('mousedown', onMouseDown);
    document.addEventListener('keydown', onKeyDown);
  });

  onBeforeUnmount(() => {
    document.removeEventListener('mousedown', onMouseDown);
    document.removeEventListener('keydown', onKeyDown);
  });
}
