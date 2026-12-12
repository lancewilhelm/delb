import { ref } from 'vue';
import { defineStore } from 'pinia';

/**
 * Multi-select state for the Books grid.
 *
 * Design goals:
 * - Selection survives infinite scrolling pagination (loaded list changing).
 * - Supports both "select specific ids" and "select all in scope" behavior.
 *
 * NOTE:
 * - This store intentionally does NOT enforce permission rules; the UI should
 *   decide which actions are available for the current scope/user.
 */
export const useBookSelectionStore = defineStore('bookSelection', () => {
  /**
   * Whether multi-select mode is enabled.
   * When false, selection UI should be hidden and clicks should navigate.
   */
  const selectMode = ref(false);

  /**
   * Selection model:
   * - If `allSelectedInScope` is false:
   *   - `selectedBookIds` holds the selected book IDs.
   * - If `allSelectedInScope` is true:
   *   - All books in the current scope are considered selected,
   *     except for any IDs in `excludedBookIds`.
   *
   * This supports "Select all" without storing every ID.
   */
  const allSelectedInScope = ref(false);
  const selectedBookIds = ref<Set<string>>(new Set());
  const excludedBookIds = ref<Set<string>>(new Set());

  function normalizeId(id: string) {
    return String(id ?? '').trim();
  }

  function setMode(opts: { enabled: boolean }) {
    selectMode.value = opts.enabled;
    if (!opts.enabled) clearSelection();
  }

  function clearSelection() {
    allSelectedInScope.value = false;
    selectedBookIds.value = new Set();
    excludedBookIds.value = new Set();
  }

  function isSelected(bookIdRaw: string) {
    const bookId = normalizeId(bookIdRaw);
    if (!bookId) return false;

    if (allSelectedInScope.value) {
      return !excludedBookIds.value.has(bookId);
    }

    return selectedBookIds.value.has(bookId);
  }

  /** Replaces the set that records choices: exclusions under "all", else picks. */
  function editChoices(edit: (ids: Set<string>) => void) {
    const choices = allSelectedInScope.value
      ? excludedBookIds
      : selectedBookIds;
    const next = new Set(choices.value);
    edit(next);
    choices.value = next;
  }

  function toggle(bookIdRaw: string) {
    const bookId = normalizeId(bookIdRaw);
    if (!bookId) return;
    editChoices((ids) => {
      if (ids.has(bookId)) ids.delete(bookId);
      else ids.add(bookId);
    });
  }

  function applySelectionRange(bookIds: string[], selected: boolean) {
    if (!Array.isArray(bookIds) || bookIds.length === 0) return;
    // Under "all", selecting a book removes its exclusion.
    const add = selected !== allSelectedInScope.value;
    editChoices((ids) => {
      for (const raw of bookIds) {
        const id = normalizeId(raw);
        if (!id) continue;
        if (add) ids.add(id);
        else ids.delete(id);
      }
    });
  }

  /** Sets "select all" state and starts with no picks or exclusions. */
  function setSelectedAllInScope(selected: boolean) {
    clearSelection();
    allSelectedInScope.value = selected;
  }

  return {
    // state
    selectMode,
    allSelectedInScope,
    selectedBookIds,
    excludedBookIds,

    // actions
    setMode,
    clearSelection,

    isSelected,
    toggle,
    applySelectionRange,

    setSelectedAllInScope,
  };
});
