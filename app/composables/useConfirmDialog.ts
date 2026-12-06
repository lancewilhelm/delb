import { readonly, ref } from 'vue';

export type ConfirmDialogOptions = {
  title: string;
  message: string;
  confirmLabel?: string;
  cancelLabel?: string;
  tone?: 'danger' | 'default';
};

export type ActiveConfirmDialog = {
  title: string;
  message: string;
  confirmLabel: string;
  cancelLabel: string;
  tone: 'danger' | 'default';
};

const activeDialog = ref<ActiveConfirmDialog | null>(null);
let pendingResolve: ((confirmed: boolean) => void) | null = null;

export function resolveConfirmDialog(confirmed: boolean): void {
  const resolve = pendingResolve;
  pendingResolve = null;
  activeDialog.value = null;
  resolve?.(confirmed);
}

export function confirmDialog(options: ConfirmDialogOptions): Promise<boolean> {
  if (pendingResolve) {
    resolveConfirmDialog(false);
  }
  activeDialog.value = {
    title: options.title,
    message: options.message,
    confirmLabel: options.confirmLabel ?? 'Confirm',
    cancelLabel: options.cancelLabel ?? 'Cancel',
    tone: options.tone ?? 'default',
  };
  return new Promise<boolean>((resolve) => {
    pendingResolve = resolve;
  });
}

export function useConfirmDialogState() {
  return {
    activeDialog: readonly(activeDialog),
    resolve: resolveConfirmDialog,
  };
}
