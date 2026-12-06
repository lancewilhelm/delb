import { defineStore } from 'pinia';
import { ref } from 'vue';

export type ToastTone = 'default' | 'success' | 'error';

export type ToastItem = {
  id: number;
  message: string;
  tone: ToastTone;
  durationMs: number;
};

export const DEFAULT_TOAST_MS = 4500;

export const useToastStore = defineStore('toast', () => {
  const active = ref<ToastItem | null>(null);
  let nextId = 1;
  let timer: ReturnType<typeof setTimeout> | null = null;

  function clearTimer() {
    if (timer) clearTimeout(timer);
    timer = null;
  }

  function scheduleDismiss(ms: number) {
    clearTimer();
    if (ms <= 0) return;
    timer = setTimeout(() => {
      active.value = null;
      timer = null;
    }, ms);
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

  function dismiss() {
    clearTimer();
    active.value = null;
  }

  function hold() {
    clearTimer();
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
