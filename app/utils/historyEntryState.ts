import { v4 as uuid } from 'uuid';
import type { SavedBookList } from '~/composables/useBookPaging';

/** What a library page needs to look the same when the reader comes back. */
export type HistoryEntryState = {
  titleFilter?: string;
  bookList?: SavedBookList;
};

const STATE_KEY = 'delbEntryId';
const MAX_ENTRIES = 10;
const entries = new Map<string, HistoryEntryState>();

/**
 * Returns memory that belongs to the current browser history entry. Going back
 * finds it again, while a new link to the same page starts empty. The router
 * keeps extra keys in history.state, so the ID stays with its entry.
 */
export function historyEntryState(): HistoryEntryState {
  let id: string | undefined = window.history.state?.[STATE_KEY];
  if (!id) {
    id = uuid();
    window.history.replaceState(
      { ...window.history.state, [STATE_KEY]: id },
      '',
    );
  }
  const state = entries.get(id) ?? {};
  entries.delete(id);
  entries.set(id, state);
  if (entries.size > MAX_ENTRIES) {
    entries.delete(entries.keys().next().value!);
  }
  return state;
}

/** Forgets every entry, so that the next account never sees these books. */
export function clearHistoryEntryStates() {
  entries.clear();
}
