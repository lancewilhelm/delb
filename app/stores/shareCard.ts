import { defineStore } from 'pinia';
import { ref } from 'vue';
import { useTimedToast } from '~/composables/useTimedToast';
import { useUserSettingsStore } from '~/stores/userSettings';

export type FinishedToast = {
  id: number;
  bookId: string;
  title: string;
};

const TOAST_MS = 9000;

/**
 * Opens the share card dialog from anywhere in the app and shows the
 * "Finished" toast after a reader marks one book as finished.
 */
export const useShareCardStore = defineStore('shareCard', () => {
  const openBookId = ref<string | null>(null);
  const {
    toast,
    hideAfter,
    dismiss: dismissToast,
    hold: holdToast,
  } = useTimedToast<FinishedToast>();
  let nextId = 1;

  function open(bookId: string) {
    dismissToast();
    openBookId.value = bookId;
  }

  function close() {
    openBookId.value = null;
  }

  /** Offers a share card unless the reader turned the offer off. */
  function notifyFinished(book: { id: string; title: string }) {
    const settings = useUserSettingsStore();
    if (settings.activeSettings.shareCard?.promptOnFinish === false) return;
    toast.value = { id: nextId++, bookId: book.id, title: book.title };
    hideAfter(TOAST_MS);
  }

  function releaseToast() {
    if (toast.value) hideAfter(TOAST_MS / 2);
  }

  function stopAsking() {
    const settings = useUserSettingsStore();
    void settings.updateSettings(
      { shareCard: { promptOnFinish: false } },
      { immediate: true },
    );
    dismissToast();
  }

  return {
    openBookId,
    toast,
    open,
    close,
    notifyFinished,
    dismissToast,
    holdToast,
    releaseToast,
    stopAsking,
  };
});
