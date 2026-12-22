import { ref } from 'vue';
import { defineStore } from 'pinia';

export type BooksSortKey =
  'dateAdded' | 'alphabetical' | 'publishedDate' | 'pages' | 'dateFinished';
export type SortDirection = 'asc' | 'desc';
export type BooksViewMode = 'grid' | 'list';
export type SearchWindowMode = 'closed' | 'all' | 'commands';

export const useUiStore = defineStore(
  'ui',
  () => {
    /**
     * The search window: closed, open on everything, or open on commands only.
     * It is not persisted, so a reload never reopens it.
     */
    const searchWindow = ref<SearchWindowMode>('closed');
    function setSearchWindow(mode: SearchWindowMode) {
      searchWindow.value = mode;
    }

    /**
     * Books "Sort" UI state.
     * Default must be "dateAdded" (date added to library).
     */
    const booksSortKey = ref<BooksSortKey>('dateAdded');
    const booksSortDirection = ref<SortDirection>('desc');
    const booksViewMode = ref<BooksViewMode>('grid');
    const bookshelfActive = ref(false);

    function setBooksSortKey(key: BooksSortKey) {
      booksSortKey.value = key;

      // Sensible defaults per sort mode:
      // - dateAdded => newest first
      // - publishedDate => newest first
      // - alphabetical => A-Z
      // - pages => shortest first (unknown counts always last)
      // - dateFinished => most recently finished first (no date always last)
      booksSortDirection.value =
        key === 'alphabetical' || key === 'pages' ? 'asc' : 'desc';
    }

    function setBooksSortDirection(dir: SortDirection) {
      booksSortDirection.value = dir;
    }

    function toggleBooksSortDirection() {
      booksSortDirection.value =
        booksSortDirection.value === 'asc' ? 'desc' : 'asc';
    }

    function setBooksViewMode(mode: BooksViewMode) {
      booksViewMode.value = mode;
    }

    function setBookshelfActive(active: boolean) {
      bookshelfActive.value = active;
    }

    /**
     * Unified "Add book" modal visibility.
     * This replaces the separate upload + add-by-metadata modals.
     */
    const addBookModalVisible = ref(false);
    function setAddBookModalVisible(visible: boolean) {
      addBookModalVisible.value = visible;
    }

    function $reset() {
      // Insert reset logic here if needed
      searchWindow.value = 'closed';
      booksSortKey.value = 'dateAdded';
      booksSortDirection.value = 'desc';
      booksViewMode.value = 'grid';
      bookshelfActive.value = false;
      addBookModalVisible.value = false;
    }

    return {
      searchWindow,
      setSearchWindow,

      booksSortKey,
      setBooksSortKey,
      booksSortDirection,
      setBooksSortDirection,
      toggleBooksSortDirection,
      booksViewMode,
      setBooksViewMode,
      bookshelfActive,
      setBookshelfActive,

      // Unified add-book modal state (use this everywhere going forward)
      addBookModalVisible,
      setAddBookModalVisible,

      $reset,
    };
  },
  {
    persist: { omit: ['searchWindow'] },
  },
);
