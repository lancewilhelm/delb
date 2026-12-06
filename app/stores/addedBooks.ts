import { defineStore } from 'pinia';
import { ref } from 'vue';

/**
 * What the Add book dialog did: `added` a new entry, `replaced` the file or
 * record of an existing entry, or `kept` an existing entry after a duplicate
 * review.
 */
export type AddedBookAction = 'added' | 'replaced' | 'kept';

export type AddedBook = { id: string; title: string };

export type AddedBooksToast = {
  id: number;
  action: AddedBookAction;
  /** How many books in a row this toast reports. Only `added` counts up. */
  count: number;
  /** The latest book, which the toast links to when it reports one book. */
  book: AddedBook;
};

export const ADDED_BOOKS_TOAST_MS = 6000;

/**
 * The toast's words: a lead such as "Added", followed by the book's title, or
 * the lead alone ("Added 3 books") when the toast reports several books.
 */
export function addedBooksToastText(toast: AddedBooksToast): {
  lead: string;
  title: string | null;
} {
  if (toast.count > 1)
    return { lead: `Added ${toast.count} books`, title: null };
  const title = toast.book.title.trim() || null;
  const lead = {
    added: title ? 'Added' : 'Added a book',
    replaced: title ? 'Replaced' : 'Replaced a book',
    kept: title ? 'Kept existing' : 'Kept the existing book',
  }[toast.action];
  return { lead, title };
}

/**
 * Reports books that the Add book dialog adds from any page. Pages that list
 * new books watch `revision` and reload, and `app.vue` shows the toast.
 */
export const useAddedBooksStore = defineStore('addedBooks', () => {
  /** Increases after every book the dialog adds, replaces, or keeps. */
  const revision = ref(0);
  const toast = ref<AddedBooksToast | null>(null);
  let nextId = 1;
  let timer: ReturnType<typeof setTimeout> | null = null;

  function clearTimer() {
    if (timer) clearTimeout(timer);
    timer = null;
  }

  function hideAfter(ms: number) {
    clearTimer();
    timer = setTimeout(() => {
      toast.value = null;
      timer = null;
    }, ms);
  }

  function bumpRevision() {
    revision.value++;
  }

  function notify(book: AddedBook, action: AddedBookAction = 'added') {
    revision.value++;
    const current = toast.value;
    // A batch of uploads updates one toast instead of replacing it per file.
    if (current && action === 'added' && current.action === 'added') {
      toast.value = { ...current, count: current.count + 1, book };
    } else {
      toast.value = { id: nextId++, action, count: 1, book };
    }
    hideAfter(ADDED_BOOKS_TOAST_MS);
  }

  function dismissToast() {
    clearTimer();
    toast.value = null;
  }

  /** Keeps the toast up while the pointer or focus is on it. */
  function holdToast() {
    clearTimer();
  }

  function releaseToast() {
    if (toast.value) hideAfter(ADDED_BOOKS_TOAST_MS / 2);
  }

  return {
    revision,
    toast,
    bumpRevision,
    notify,
    dismissToast,
    holdToast,
    releaseToast,
  };
});
