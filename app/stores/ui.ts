import { ref } from 'vue';
import { defineStore } from 'pinia';

export type BooksSortKey =
  'dateAdded' | 'alphabetical' | 'publishedDate' | 'pages' | 'dateFinished';
export type SortDirection = 'asc' | 'desc';
export type BooksViewMode = 'details' | 'grid' | 'list';
export type TbrViewMode = BooksViewMode | 'pile';
/** Every view that a page of books can offer. */
export type BookPageView = TbrViewMode | 'bookshelf';
export type SearchWindowMode = 'closed' | 'all' | 'commands';

/** The missing number of a series that the next added book fills. */
export type AddBookSeriesSlot = {
  seriesId: string;
  seriesName: string;
  number: number;
};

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
    /** To be read keeps its own view, apart from the other book pages. */
    const tbrViewMode = ref<TbrViewMode>('details');
    /** Whether the grid and list on To be read show each book's rationale. */
    const tbrRationaleVisible = ref(true);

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
    const addBookSeriesSlot = ref<AddBookSeriesSlot | null>(null);
    function setAddBookModalVisible(
      visible: boolean,
      slot: AddBookSeriesSlot | null = null,
    ) {
      addBookSeriesSlot.value = visible ? slot : null;
      addBookModalVisible.value = visible;
      addBookTab.value = 'upload';
    }
    /** The tab that the Add books window opens on. */
    const addBookTab = ref<'upload' | 'scan'>('upload');
    /** Opens the Add books window on its Scan tab. */
    function openScanner() {
      setAddBookModalVisible(true);
      addBookTab.value = 'scan';
    }
    function clearAddBookSeriesSlot() {
      addBookSeriesSlot.value = null;
    }

    function $reset() {
      // Insert reset logic here if needed
      searchWindow.value = 'closed';
      booksSortKey.value = 'dateAdded';
      booksSortDirection.value = 'desc';
      booksViewMode.value = 'grid';
      bookshelfActive.value = false;
      tbrViewMode.value = 'details';
      tbrRationaleVisible.value = true;
      setAddBookModalVisible(false);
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
      tbrViewMode,
      tbrRationaleVisible,

      // Unified add-book modal state (use this everywhere going forward)
      addBookModalVisible,
      addBookSeriesSlot,
      addBookTab,
      openScanner,
      clearAddBookSeriesSlot,
      setAddBookModalVisible,

      $reset,
    };
  },
  {
    persist: { omit: ['searchWindow', 'addBookSeriesSlot'] },
  },
);
