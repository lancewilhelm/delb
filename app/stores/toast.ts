import { defineStore } from 'pinia';
import { useTimedToast } from '~/composables/useTimedToast';

export type ToastTone = 'default' | 'success' | 'error';

export type ToastItem = {
  id: number;
  message: string;
  tone: ToastTone;
  durationMs: number;
};

export const DEFAULT_TOAST_MS = 4500;

export const useToastStore = defineStore('toast', () => {
  const {
    toast: active,
    hold,
    hideAfter,
    dismiss,
  } = useTimedToast<ToastItem>();
  let nextId = 1;

  function scheduleDismiss(ms: number) {
    if (ms > 0) hideAfter(ms);
    else hold();
  }

  function show(
    message: string,
    options?: { tone?: ToastTone; durationMs?: number },
  ) {
    const trimmed = message.trim();
    if (!trimmed) return;
    const durationMs = options?.durationMs ?? DEFAULT_TOAST_MS;
    active.value = {
      id: nextId++,
      message: trimmed,
      tone: options?.tone ?? 'default',
      durationMs,
    };
    scheduleDismiss(durationMs);
  }

  function release() {
    if (active.value && active.value.durationMs > 0) {
      scheduleDismiss(Math.max(1500, Math.round(active.value.durationMs / 2)));
    }
  }

  return {
    active,
    show,
    dismiss,
    hold,
    release,
  };
});
