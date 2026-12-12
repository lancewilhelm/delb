import { ref, type Ref } from 'vue';

/** A toast value that clears itself after a delay, for the toast stores. */
export function useTimedToast<T>() {
  const toast = ref<T | null>(null) as Ref<T | null>;
  let timer: ReturnType<typeof setTimeout> | null = null;

  /** Keeps the toast up, such as while the pointer or focus is on it. */
  function hold() {
    if (timer) clearTimeout(timer);
    timer = null;
  }

  function hideAfter(ms: number) {
    hold();
    timer = setTimeout(() => {
      toast.value = null;
      timer = null;
    }, ms);
  }

  function dismiss() {
    hold();
    toast.value = null;
  }

  return { toast, hold, hideAfter, dismiss };
}
