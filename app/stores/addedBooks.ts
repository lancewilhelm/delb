import { defineStore } from 'pinia';
import { ref } from 'vue';
import { useTimedToast } from '~/composables/useTimedToast';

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
  const {
    toast,
    hideAfter,
    dismiss: dismissToast,
    hold: holdToast,
  } = useTimedToast<AddedBooksToast>();
  let nextId = 1;

  /** Reloads the pages that list new books, without a toast. */
  function refresh() {
    revision.value++;
  }

  /** Reloads the pages after a book's change was undone. */
  function forget(bookId: string) {
    if (toast.value?.book.id === bookId) dismissToast();
    refresh();
  }

  function notify(book: AddedBook, action: AddedBookAction = 'added') {
    refresh();
    const current = toast.value;
    // A batch of uploads updates one toast instead of replacing it per file.
    if (current && action === 'added' && current.action === 'added') {
      toast.value = { ...current, count: current.count + 1, book };
    } else {
      toast.value = { id: nextId++, action, count: 1, book };
    }
    hideAfter(ADDED_BOOKS_TOAST_MS);
  }

  function releaseToast() {
    if (toast.value) hideAfter(ADDED_BOOKS_TOAST_MS / 2);
  }

  return {
    revision,
    toast,
    refresh,
    forget,
    notify,
    dismissToast,
    holdToast,
    releaseToast,
  };
});
