<script setup lang="ts">
import { FetchError } from 'ofetch';
import {
  formatBulkConversionSummary,
  type BulkConversionSummary,
} from '~/utils/bulkConversionSummary';
import UiConfirmDialog from '~/components/ui/UiConfirmDialog.vue';
import UiCheckbox from '~/components/ui/UiCheckbox.vue';
import UiDropdownMenu from '~/components/ui/UiDropdownMenu.vue';
import UiPopover from '~/components/ui/UiPopover.vue';
import {
  noReadingStatus,
  readingStatusOptions,
} from '~/utils/bookReadingStatus';
import { useHead } from '~/composables/useHead';
import { useBookSelectionStore } from '~/stores/bookSelection';
import { useBooksIndexFiltersStore } from '~/stores/booksIndexFilters';
import { useAuth } from '~/composables/useAuth';
import { useAddedBooksStore } from '~/stores/addedBooks';
import { useUiStore } from '~/stores/ui';
import { clearDashboardCache } from '~/utils/dashboardCache';
import { $fetch } from '~/utils/apiFetch';
import { extractFetchErrorMessage } from '~/utils/responseError';
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  watch,
} from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import AppHeader from '~/components/AppHeader.vue';
import BookBulkEditModal from '~/components/Books/BookBulkEditModal.vue';
import BookExportModal from '~/components/Books/BookExportModal.vue';
import BookMergeModal from '~/components/Books/BookMergeModal.vue';
import BooksInfiniteGrid from '~/components/Books/BooksInfiniteGrid.vue';
import BooksInfiniteList from '~/components/Books/BooksInfiniteList.vue';
import BooksSortDropdown from '~/components/Books/SortDropdown.vue';
import BooksViewToggle from '~/components/Books/BooksViewToggle.vue';
import ModalWindow from '~/components/ModalWindow.vue';
import LibraryDateRange from '~/components/Books/LibraryDateRange.vue';
import ViewSelectorDropdown from '~/components/ViewSelectorDropdown.vue';
import BookshelfView from '~/components/Books/BookshelfView.vue';
const props = defineProps<{ shelfId?: string }>();

// Page metadata
useHead({
  title: props.shelfId ? 'Shelf' : 'Home',
});

const uiStore = useUiStore();
const addedBooks = useAddedBooksStore();
const { canEditCatalog } = useAuth();
const selectionStore = useBookSelectionStore();
const booksFiltersStore = useBooksIndexFiltersStore();
const route = useRoute();

type FetchErrorLike = {
  data?: { message?: string };
  statusMessage?: string;
  message?: string;
};

type UserBookStatus = 'to_be_read' | 'reading' | 'finished' | 'dnf';

type BulkStatusResponse = {
  success?: boolean;
  message?: string;
  data?: {
    requested: number;
    visible: number;
    updated: number;
    cleared: number;
    ignoredNotVisible: number;
    status: UserBookStatus | null;
  };
};

function refreshBooksGrid() {
  booksGridKey.value += 1;
  void bookshelfView.value?.refreshCatalog();
}

function toggleSelectMode() {
  if (selectionStore.selectMode) {
    selectionStore.setMode({ enabled: false });
    return;
  }

  selectionStore.setMode({ enabled: true, scope: { kind: 'all' } });
}

function getExplicitSelectedBookIds(): string[] {
  return Array.from(selectionStore.selectedBookIds);
}

function getExcludedBookIds(): string[] {
  return Array.from(selectionStore.excludedBookIds);
}

function selectionIsEmpty(): boolean {
  if (!selectionStore.selectMode) return true;
  if (selectionStore.allSelectedInScope) return false;
  return selectionStore.selectedBookIds.size === 0;
}

function toggleSelectAllInScope() {
  if (!selectionStore.selectMode) return;

  if (selectionStore.allSelectedInScope) {
    selectionStore.setSelectedAllInScope(false);
    return;
  }

  selectionStore.setSelectedAllInScope(true);
}

const selectedCountLabel = computed(() => {
  if (!selectionStore.selectMode) return '';
  if (selectionStore.allSelectedInScope) {
    const excluded = selectionStore.excludedBookIds.size;
    return excluded ? `All (except ${excluded})` : 'All';
  }
  return `${selectionStore.selectedBookIds.size}`;
});

const selectModeLabel = computed(() =>
  selectionStore.selectMode ? 'Done' : 'Select',
);
const selectAllLabel = computed(() =>
  selectionStore.allSelectedInScope ? 'Clear all' : 'Select all',
);

const showActions = computed(() => {
  if (!selectionStore.selectMode) return false;
  if (selectionStore.allSelectedInScope) return true;
  return selectionStore.selectedBookIds.size > 0;
});

async function resolveSelectedBookIds() {
  let ids = getExplicitSelectedBookIds();
  if (selectionStore.allSelectedInScope) {
    const excluded = new Set(getExcludedBookIds());
    const endpoint = booksEndpoint.value;
    const sort = booksSortKey.value;
    const sortDir = booksSortDir.value;
    let cursor: string | undefined;
    const seen = new Set<string>();
    ids = [];
    do {
      const response = await $fetch<{
        success: boolean;
        data: { books: { id: string }[]; nextCursor: string | null };
      }>(endpoint, {
        query: {
          sort,
          sortDir,
          limit: 200,
          cursor,
        },
      });
      if (!response.success)
        throw new Error('Could not load the full selection.');
      ids.push(
        ...response.data.books
          .map((book) => book.id)
          .filter((id) => !excluded.has(id)),
      );
      cursor = response.data.nextCursor || undefined;
      if (cursor && seen.has(cursor))
        throw new Error('Could not finish loading the selection.');
      if (cursor) seen.add(cursor);
    } while (cursor);
  }
  return ids;
}

const addToShelfOpen = ref(false);
const addToShelfBusy = ref(false);
const addToShelfLoading = ref(false);
const addToShelfError = ref('');
const addToShelfResult = ref('');
const availableShelves = ref<Array<{ id: string; name: string }>>([]);
const chosenShelf = ref('');
async function openAddToShelf() {
  closeActionsDropdown();
  addToShelfError.value = '';
  addToShelfResult.value = '';
  addToShelfLoading.value = true;
  availableShelves.value = [];
  chosenShelf.value = '';
  addToShelfOpen.value = true;
  try {
    const response = await $fetch<{
      data: { shelves: Array<{ id: string; name: string }> };
    }>('/api/shelves');
    availableShelves.value = response.data.shelves;
    chosenShelf.value = response.data.shelves[0]?.id ?? '';
  } catch {
    addToShelfError.value = 'Could not load your Shelves.';
  } finally {
    addToShelfLoading.value = false;
  }
}
async function addSelectionToShelf() {
  if (!chosenShelf.value || addToShelfBusy.value) return;
  addToShelfBusy.value = true;
  addToShelfError.value = '';
  try {
    const ids = await resolveSelectedBookIds();
    if (!ids.length) throw new Error('No matching books are selected.');
    await $fetch(
      `/api/shelves/${encodeURIComponent(chosenShelf.value)}/books`,
      { method: 'POST', body: { action: 'add', bookIds: ids } },
    );
    addToShelfOpen.value = false;
    selectionStore.clearSelection();
    selectionStore.setMode({ enabled: false });
    addToShelfResult.value = 'Added the selected books to your Shelf.';
  } catch {
    addToShelfError.value =
      'Could not add these books. Check access and try again.';
  } finally {
    addToShelfBusy.value = false;
  }
}

const actionsOpen = ref(false);

function closeActionsDropdown() {
  actionsOpen.value = false;
}

const canMergeSelection = computed(
  () =>
    canEditCatalog.value &&
    (selectionStore.allSelectedInScope ||
      selectionStore.selectedBookIds.size >= 2),
);

type CatalogAction = 'edit' | 'merge' | 'delete' | 'export';
const catalogAction = ref<CatalogAction | null>(null);
const actionsTrigger = ref<HTMLButtonElement | null>(null);
const catalogBookIds = ref<string[]>([]);
const resolvingCatalogSelection = ref(false);
const deletingSelected = ref(false);
const catalogNotice = ref('');
const catalogError = ref('');
const queueingConversion = ref(false);
const deleteError = ref('');

async function openCatalogAction(action: CatalogAction) {
  if (
    resolvingCatalogSelection.value ||
    (action !== 'export' && !canEditCatalog.value)
  )
    return;
  closeActionsDropdown();
  actionsTrigger.value?.focus();
  catalogNotice.value = '';
  catalogError.value = '';
  deleteError.value = '';
  resolvingCatalogSelection.value = true;
  try {
    const ids = [...new Set(await resolveSelectedBookIds())];
    if (!ids.length) throw new Error('No matching books are selected.');
    if (action === 'merge' && ids.length < 2)
      throw new Error('Select at least two books to merge.');
    catalogBookIds.value = ids;
    catalogAction.value = action;
  } catch (error) {
    catalogError.value =
      extractFetchErrorMessage(error) ?? 'Could not load the selection.';
  } finally {
    resolvingCatalogSelection.value = false;
  }
}

function closeCatalogAction() {
  catalogAction.value = null;
  void nextTick(() => actionsTrigger.value?.focus());
}

function finishCatalogAction(message: string) {
  catalogNotice.value = message;
  catalogAction.value = null;
  selectionStore.setMode({ enabled: false });
  clearDashboardCache();
  refreshBooksGrid();
}

function bookCount(count: number) {
  return `${count} ${count === 1 ? 'book' : 'books'}`;
}

function onBulkMetadataSaved(result: {
  updated: number;
  skipped: number;
  syncQueued: number;
  preservedLastAuthorCount: number;
}) {
  const messages = [`Updated ${bookCount(result.updated)}.`];
  if (result.skipped) messages.push(`Skipped ${bookCount(result.skipped)}.`);
  if (result.preservedLastAuthorCount) {
    messages.push(
      `Kept the last author on ${bookCount(result.preservedLastAuthorCount)}.`,
    );
  }
  if (result.syncQueued) {
    messages.push(
      `Queued file metadata sync for ${bookCount(result.syncQueued)}.`,
    );
  }
  finishCatalogAction(messages.join(' '));
}

async function convertSelectedBooks() {
  if (
    !canEditCatalog.value ||
    resolvingCatalogSelection.value ||
    queueingConversion.value
  )
    return;
  closeActionsDropdown();
  actionsTrigger.value?.focus();
  catalogNotice.value = '';
  catalogError.value = '';
  queueingConversion.value = true;
  try {
    const bookIds = await resolveSelectedBookIds();
    if (!bookIds.length) throw new Error('No matching books are selected.');
    const { data } = await $fetch<{ data: BulkConversionSummary }>(
      '/api/books/convert-epub',
      { method: 'POST', body: { bookIds } },
    );
    catalogNotice.value = formatBulkConversionSummary(data);
  } catch (error) {
    catalogError.value =
      extractFetchErrorMessage(error) ?? 'Could not queue EPUB conversions.';
  } finally {
    queueingConversion.value = false;
  }
}

async function deleteSelectedBooks() {
  if (deletingSelected.value || !canEditCatalog.value) return;
  deletingSelected.value = true;
  deleteError.value = '';
  try {
    const { data } = await $fetch<{
      data: { deleted: number; skipped: number; failed: number };
    }>('/api/books/bulk/delete', {
      method: 'POST',
      body: { bookIds: catalogBookIds.value },
    });
    const messages = [`Deleted ${bookCount(data.deleted)}.`];
    if (data.skipped) messages.push(`Skipped ${bookCount(data.skipped)}.`);
    if (data.failed)
      messages.push(`Could not finish deleting ${bookCount(data.failed)}.`);
    finishCatalogAction(messages.join(' '));
  } catch (error) {
    deleteError.value =
      (error instanceof FetchError && error.data?.message) ||
      'Could not delete the selected books. Try again.';
  } finally {
    deletingSelected.value = false;
  }
}

type CopyChange = 'keep' | 'mark' | 'clear';
const copiesModalOpen = ref(false);
const copiesSubmitting = ref(false);
const copiesError = ref('');
const copiesResult = ref('');
const bulkPhysical = ref<CopyChange>('keep');
const bulkAudiobook = ref<CopyChange>('keep');

function openCopiesModal() {
  if (!canEditCatalog.value) return;
  copiesError.value = '';
  copiesResult.value = '';
  bulkPhysical.value = 'keep';
  bulkAudiobook.value = 'keep';
  copiesModalOpen.value = true;
  closeActionsDropdown();
}

async function applyBulkCopies() {
  if (copiesSubmitting.value) return;
  if (bulkPhysical.value === 'keep' && bulkAudiobook.value === 'keep') {
    copiesError.value = 'Choose at least one change.';
    return;
  }
  copiesSubmitting.value = true;
  copiesError.value = '';
  try {
    const ids = await resolveSelectedBookIds();
    if (!ids.length) throw new Error('No matching books are selected.');
    const result = await $fetch<{ data: { updated: number; skipped: number } }>(
      '/api/books/bulk/copies',
      {
        method: 'POST',
        body: {
          bookIds: ids,
          ...(bulkPhysical.value !== 'keep'
            ? { physical: bulkPhysical.value === 'mark' }
            : {}),
          ...(bulkAudiobook.value !== 'keep'
            ? { audiobook: bulkAudiobook.value === 'mark' }
            : {}),
        },
      },
    );
    copiesResult.value = `Updated ${result.data.updated} book(s).${result.data.skipped ? ` Skipped ${result.data.skipped} book(s) you cannot edit or no longer have access to.` : ''}`;
    copiesModalOpen.value = false;
    selectionStore.clearSelection();
    selectionStore.setMode({ enabled: false });
    refreshBooksGrid();
  } catch (error) {
    copiesError.value =
      error instanceof Error ? error.message : 'Could not update copies.';
  } finally {
    copiesSubmitting.value = false;
  }
}

const statusModalOpen = ref(false);
const statusSubmitting = ref(false);
const statusError = ref<string | null>(null);
const selectedBulkStatus = ref<UserBookStatus | null>(null);

const STATUS_OPTIONS = [noReadingStatus, ...readingStatusOptions];

function openStatusModal() {
  statusError.value = null;
  selectedBulkStatus.value = null;
  statusModalOpen.value = true;
  closeActionsDropdown();
}

function resetStatusModal() {
  statusModalOpen.value = false;
  statusError.value = null;
  selectedBulkStatus.value = null;
}

function closeStatusModal() {
  if (statusSubmitting.value) return;
  resetStatusModal();
}

async function applyBulkStatus() {
  if (statusSubmitting.value) return;

  statusError.value = null;

  if (selectionIsEmpty()) {
    statusError.value = 'Select at least one book.';
    return;
  }

  statusSubmitting.value = true;

  try {
    const ids = await resolveSelectedBookIds();
    if (!ids.length) throw new Error('No matching books are selected.');

    const res = await $fetch<BulkStatusResponse>('/api/books/bulk/status', {
      method: 'POST',
      body: { bookIds: ids, status: selectedBulkStatus.value },
    });

    if (!res?.success) {
      throw new Error(res?.message || 'Failed to apply status');
    }

    selectionStore.clearSelection();
    selectionStore.setMode({ enabled: false });

    resetStatusModal();
    refreshBooksGrid();
  } catch (err: unknown) {
    const e = err as FetchErrorLike;
    statusError.value =
      e?.data?.message ||
      e?.statusMessage ||
      e?.message ||
      'Failed to apply status';
  } finally {
    statusSubmitting.value = false;
  }
}

const errorMessage = ref<string | null>(null);

// Books grid error handler (keeps page-level message in sync)
function handleBooksGridError(message: string) {
  errorMessage.value = message;
}

// ------------------------------
// Books filters (Added date range)
// ------------------------------
const filtersOpen = ref(false);

const filtersHydrated = ref(false);
const titleFilter = ref('');

watch(titleFilter, () => {
  selectionStore.clearSelection();
});

// Avoid SSR hydration mismatches for persisted localStorage state by rendering defaults
// until the client has mounted (unless the URL explicitly deep-links a status filter).
const hasStatusDeepLink = computed(() => {
  const raw = route.query.status;
  const v = Array.isArray(raw) ? raw[0] : raw;
  return typeof v === 'string' && Boolean(v.trim());
});

const shouldApplyPersistedFilters = computed(() => {
  return filtersHydrated.value || hasStatusDeepLink.value;
});

const addedStart = computed<string>({
  get: () =>
    shouldApplyPersistedFilters.value ? booksFiltersStore.addedStart : '',
  set: (v) => {
    booksFiltersStore.addedStart = v;
  },
});

const addedEnd = computed<string>({
  get: () =>
    shouldApplyPersistedFilters.value ? booksFiltersStore.addedEnd : '',
  set: (v) => {
    booksFiltersStore.addedEnd = v;
  },
});

const finishedStart = computed<string>({
  get: () =>
    shouldApplyPersistedFilters.value ? booksFiltersStore.finishedStart : '',
  set: (v) => {
    booksFiltersStore.finishedStart = v;
  },
});

const finishedEnd = computed<string>({
  get: () =>
    shouldApplyPersistedFilters.value ? booksFiltersStore.finishedEnd : '',
  set: (v) => {
    booksFiltersStore.finishedEnd = v;
  },
});

// ------------------------------
// Books filters (Status)
// ------------------------------
const includeNoStatus = computed<boolean>(() => {
  return shouldApplyPersistedFilters.value
    ? booksFiltersStore.includeNoStatus
    : false;
});

const filesFilter = computed<'any' | 'has' | 'none'>({
  get: () =>
    shouldApplyPersistedFilters.value ? booksFiltersStore.filesFilter : 'any',
  set: (v) => {
    booksFiltersStore.filesFilter = v;
  },
});

function isStatusSelected(status: UserBookStatus) {
  if (!shouldApplyPersistedFilters.value) return false;
  return booksFiltersStore.selectedStatuses.includes(status);
}

function toggleStatusSelected(status: UserBookStatus) {
  booksFiltersStore.toggleStatusSelected(status);
}

function toggleNoStatus() {
  booksFiltersStore.toggleNoStatus();
}

function clearFilters() {
  booksFiltersStore.clearAll();
  titleFilter.value = '';
}

const booksEndpoint = computed(() => {
  const q = {
    ...(props.shelfId ? { shelfId: props.shelfId } : {}),
    ...booksFiltersStore.addedDateQuery,
    ...booksFiltersStore.statusQuery,
    ...booksFiltersStore.filesQuery,
    ...booksFiltersStore.copyQuery,
    ...(titleFilter.value.trim() ? { title: titleFilter.value.trim() } : {}),
  };
  const pairs = Object.entries(q).filter(([, v]) => typeof v === 'string' && v);
  if (!pairs.length) return '/api/books';

  const query = pairs
    .map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(v)}`)
    .join('&');

  return `/api/books?${query}`;
});

// Allow deep-linking from dashboard via `?status=...`
watch(
  () => route.query.status,
  (raw) => {
    const v = Array.isArray(raw) ? raw[0] : raw;
    if (typeof v !== 'string' || !v.trim()) return;
    booksFiltersStore.setStatusFilterFromQueryParam(v);
  },
  { immediate: true },
);

const isFiltersApplied = computed(() => {
  if (!shouldApplyPersistedFilters.value) return false;
  return booksFiltersStore.isApplied || Boolean(titleFilter.value.trim());
});

// ------------------------------
// UI helpers
// ------------------------------
// Used to force-recreate the BooksInfiniteGrid (e.g. after upload) so it reloads from page 1.
const booksGridKey = ref(0);

const booksSortKey = computed(() => uiStore.booksSortKey);
const booksSortDir = computed(() => uiStore.booksSortDirection);
const booksViewMode = computed(() => uiStore.booksViewMode);
const hydrated = ref(false);
const bookshelfActive = computed(
  () => hydrated.value && uiStore.bookshelfActive,
);
const bookshelfView = ref<{
  canLeave: () => Promise<boolean>;
  refreshCatalog: () => Promise<void>;
} | null>(null);
// Books from the Add book dialog belong in the list right away.
watch(() => addedBooks.revision, refreshBooksGrid);
async function setBookshelfActive(active: boolean, nextMode?: 'grid' | 'list') {
  if (
    !active &&
    bookshelfActive.value &&
    bookshelfView.value &&
    !(await bookshelfView.value.canLeave())
  )
    return;
  if (nextMode) uiStore.setBooksViewMode(nextMode);
  uiStore.setBookshelfActive(active);
}
async function canLeave(): Promise<boolean> {
  if (!bookshelfActive.value || !bookshelfView.value) return true;
  return bookshelfView.value.canLeave();
}
defineExpose({ canLeave, refreshBooksGrid });
watch(bookshelfActive, (active) => {
  if (active) selectionStore.setMode({ enabled: false });
});
onMounted(() => {
  if (props.shelfId) selectionStore.setMode({ enabled: false });
  hydrated.value = true;
});
watch(
  () => props.shelfId,
  () => selectionStore.setMode({ enabled: false }),
);
onBeforeUnmount(() => {
  if (props.shelfId) selectionStore.setMode({ enabled: false });
});
const effectiveBooksViewMode = computed(() =>
  hydrated.value ? booksViewMode.value : 'grid',
);

onMounted(() => {
  filtersHydrated.value = true;
});
</script>

<template>
  <div class="flex flex-col w-full h-full overflow-hidden">
    <AppHeader class="w-full" />

    <div class="flex w-full h-full overflow-hidden">
      <!-- Sidebar intentionally removed from index page in favor of filter dropdown next to Sort -->

      <!-- Main content (fixed header + scrollable content area) -->
      <div class="flex-1 overflow-hidden flex flex-col min-h-0">
        <!-- Header (non-scrolling): view selector stays fixed -->
        <div class="px-2 shrink-0 border-b border-(--contrast-border-color)">
          <div class="flex flex-wrap items-center gap-x-4">
            <!-- View selector (mode) lives here (top-left) -->
            <ViewSelectorDropdown class="basis-28" />

            <!-- Books sort + filters -->
            <div
              class="ml-auto flex max-w-full shrink-0 flex-wrap items-center justify-end gap-1 whitespace-nowrap"
            >
              <BooksViewToggle
                :show-bookshelf="!!shelfId || hydrated"
                :bookshelf="bookshelfActive"
                @bookshelf="setBookshelfActive"
              />

              <span
                class="border-r border-(--contrast-border-color) mx-1 h-6"
              />

              <!-- Select / Actions (Books view only) -->
              <div class="flex items-center gap-2">
                <UiDropdownMenu
                  v-if="showActions"
                  v-model:open="actionsOpen"
                  label="Actions"
                  panel-class="ui-sheet ui-menu-panel absolute right-0 mt-1.5 w-60 z-50 overflow-hidden"
                >
                  <template #trigger="{ open, toggle, panelId }">
                    <button
                      ref="actionsTrigger"
                      class="p-1 flex items-center gap-2 h-full"
                      type="button"
                      aria-label="Actions"
                      aria-haspopup="menu"
                      :aria-expanded="open"
                      :aria-controls="open ? panelId : undefined"
                      @click="toggle"
                    >
                      <Icon
                        name="lucide:ellipsis"
                        class="text-(--contrast-main-color) opacity-80 shrink-0 text-xl sm:text-lg"
                      />
                      <span class="hidden lg:block text-sm opacity-80"
                        >Actions</span
                      >
                    </button>
                  </template>

                  <div
                    class="px-2.5 py-1.5 text-[11px] font-medium uppercase tracking-wider text-(--ui-muted)"
                  >
                    Actions
                  </div>

                  <div>
                    <button
                      class="ui-menu-item"
                      role="menuitem"
                      type="button"
                      @click="openAddToShelf"
                    >
                      <span class="truncate text-sm">Add to Shelf</span>
                    </button>
                    <button
                      v-if="canEditCatalog"
                      class="ui-menu-item"
                      role="menuitem"
                      type="button"
                      @click="openCopiesModal"
                    >
                      <span class="truncate text-sm">Set copies</span>
                    </button>

                    <button
                      class="ui-menu-item"
                      role="menuitem"
                      type="button"
                      @click="openStatusModal"
                    >
                      <span class="truncate text-sm">Set status</span>
                    </button>
                    <button
                      class="ui-menu-item"
                      role="menuitem"
                      type="button"
                      :disabled="resolvingCatalogSelection"
                      @click="openCatalogAction('export')"
                    >
                      <span class="truncate text-sm">Export…</span>
                    </button>
                    <template v-if="canEditCatalog">
                      <button
                        class="ui-menu-item"
                        role="menuitem"
                        type="button"
                        :disabled="resolvingCatalogSelection"
                        @click="openCatalogAction('edit')"
                      >
                        <span class="truncate text-sm">Edit metadata</span>
                      </button>
                      <button
                        v-if="canMergeSelection"
                        class="ui-menu-item"
                        role="menuitem"
                        type="button"
                        :disabled="resolvingCatalogSelection"
                        @click="openCatalogAction('merge')"
                      >
                        <span class="truncate text-sm">Merge books</span>
                      </button>
                      <button
                        class="ui-menu-item"
                        role="menuitem"
                        type="button"
                        :disabled="
                          resolvingCatalogSelection || queueingConversion
                        "
                        @click="convertSelectedBooks"
                      >
                        <span class="truncate text-sm">Convert to EPUB</span>
                      </button>
                      <button
                        class="ui-menu-item ui-menu-item--danger"
                        role="menuitem"
                        type="button"
                        :disabled="resolvingCatalogSelection"
                        @click="openCatalogAction('delete')"
                      >
                        <span class="truncate text-sm">Delete selected</span>
                      </button>
                    </template>
                  </div>
                </UiDropdownMenu>

                <!-- Seclected Count -->
                <div
                  v-if="selectionStore.selectMode"
                  class="text-sm opacity-70 hidden lg:block"
                >
                  {{ selectedCountLabel }} selected
                </div>

                <!-- Select All Button -->
                <button
                  v-if="selectionStore.selectMode"
                  class="p-1 flex items-center gap-2 h-full disabled:opacity-40 disabled:cursor-not-allowed"
                  type="button"
                  :aria-label="selectAllLabel"
                  :disabled="Boolean(titleFilter.trim())"
                  :title="
                    titleFilter.trim()
                      ? 'Select books individually while filtering by title'
                      : undefined
                  "
                  :aria-pressed="
                    selectionStore.allSelectedInScope ? 'true' : 'false'
                  "
                  @click="toggleSelectAllInScope"
                >
                  <Icon
                    :name="
                      selectionStore.allSelectedInScope
                        ? 'lucide:x-square'
                        : 'lucide:list-checks'
                    "
                    class="text-(--contrast-main-color) opacity-80 shrink-0 text-xl sm:text-lg"
                  />
                  <span class="hidden lg:block text-sm opacity-80">
                    {{ selectAllLabel }}
                  </span>
                </button>

                <!-- Toggle Select Button -->
                <button
                  class="p-1 flex items-center gap-2 h-full"
                  type="button"
                  :aria-label="selectModeLabel"
                  @click="toggleSelectMode"
                >
                  <Icon
                    :name="
                      selectionStore.selectMode
                        ? 'lucide:check-square'
                        : 'lucide:circle-check-big'
                    "
                    class="text-(--contrast-main-color) opacity-80 shrink-0 text-xl sm:text-lg"
                  />
                  <span class="hidden lg:block text-sm opacity-80">
                    {{ selectModeLabel }}
                  </span>
                </button>
              </div>

              <p v-if="copiesResult" class="text-sm" role="status">
                {{ copiesResult }}
              </p>
              <ModalWindow
                :open="copiesModalOpen"
                aria-label="Set copies"
                @close="!copiesSubmitting && (copiesModalOpen = false)"
              >
                <div class="flex flex-col gap-4 w-110 max-w-[90vw]">
                  <div class="text-lg font-semibold">Set copies</div>
                  <p class="text-sm opacity-80">
                    Changes apply to the selected books. Leave a field unchanged
                    to keep its current value.
                  </p>
                  <label
                    v-for="item in [
                      { label: 'Physical', model: bulkPhysical },
                      { label: 'Audiobook', model: bulkAudiobook },
                    ]"
                    :key="item.label"
                    class="flex justify-between items-center gap-3 text-sm"
                  >
                    {{ item.label }}
                    <select
                      :value="item.model"
                      class="px-2 py-1.5 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
                      :disabled="copiesSubmitting"
                      @change="
                        (event: Event) => {
                          const value = (event.target as HTMLSelectElement)
                            .value as CopyChange;
                          if (item.label === 'Physical') bulkPhysical = value;
                          else bulkAudiobook = value;
                        }
                      "
                    >
                      <option value="keep">Leave unchanged</option>
                      <option value="mark">Mark available</option>
                      <option value="clear">Clear mark</option>
                    </select>
                  </label>
                  <p
                    v-if="copiesError"
                    class="text-sm text-(--contrast-error-color)"
                    role="alert"
                  >
                    {{ copiesError }}
                  </p>
                  <div class="flex gap-2 justify-end">
                    <button
                      type="button"
                      class="px-3 py-2"
                      :disabled="copiesSubmitting"
                      @click="copiesModalOpen = false"
                    >
                      Cancel
                    </button>
                    <button
                      type="button"
                      class="px-3 py-2 bg-(--main-color) text-(--contrast-inverse-color) disabled:opacity-60"
                      :disabled="copiesSubmitting"
                      @click="applyBulkCopies"
                    >
                      {{ copiesSubmitting ? 'Applying…' : 'Apply' }}
                    </button>
                  </div>
                </div>
              </ModalWindow>

              <ModalWindow
                :open="statusModalOpen"
                :padded="false"
                aria-labelledby="bulk-status-title"
                @close="closeStatusModal"
              >
                <div class="w-[min(24rem,calc(100vw-2rem))]">
                  <div class="ui-dialog-head">
                    <div class="min-w-0 flex-1">
                      <h2 id="bulk-status-title" class="ui-dialog-title">
                        Set status
                      </h2>
                      <p class="ui-dialog-body">
                        This will overwrite the status of selected books that
                        already have one.
                      </p>
                    </div>
                    <button
                      type="button"
                      class="ui-btn ui-btn--quiet ui-btn--sm"
                      aria-label="Close"
                      :disabled="statusSubmitting"
                      @click="closeStatusModal"
                    >
                      <Icon name="lucide:x" />
                    </button>
                  </div>

                  <div class="px-5 pb-4 space-y-2.5">
                    <div class="text-xs font-medium text-(--ui-muted)">
                      Choose status
                    </div>

                    <div class="space-y-2">
                      <label
                        v-for="opt in STATUS_OPTIONS"
                        :key="String(opt.value ?? '')"
                        class="flex items-center gap-2.5 cursor-pointer text-sm"
                      >
                        <input
                          v-model="selectedBulkStatus"
                          type="radio"
                          name="bulk-status"
                          :value="opt.value"
                          class="peer sr-only"
                          :disabled="statusSubmitting"
                        />
                        <span
                          aria-hidden="true"
                          class="flex h-4 w-4 shrink-0 items-center justify-center rounded-full border transition peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-(--ui-main)"
                          :class="
                            selectedBulkStatus === opt.value
                              ? 'border-(--ui-main) bg-(--ui-well)'
                              : 'border-(--ui-edge-strong) bg-(--ui-well)'
                          "
                        >
                          <span
                            v-if="selectedBulkStatus === opt.value"
                            class="h-2 w-2 rounded-full bg-(--ui-main)"
                          />
                        </span>
                        <span class="min-w-0">{{ opt.label }}</span>
                      </label>
                    </div>

                    <p
                      v-if="statusError"
                      role="alert"
                      class="text-sm text-(--ui-error-ink)"
                    >
                      {{ statusError }}
                    </p>
                  </div>

                  <div class="ui-dialog-foot">
                    <button
                      class="ui-btn ui-btn--secondary"
                      type="button"
                      :disabled="statusSubmitting"
                      @click="closeStatusModal"
                    >
                      Cancel
                    </button>

                    <button
                      class="ui-btn ui-btn--primary"
                      type="button"
                      :disabled="statusSubmitting"
                      @click="applyBulkStatus"
                    >
                      {{ statusSubmitting ? 'Applying…' : 'Apply' }}
                    </button>
                  </div>
                </div>
              </ModalWindow>

              <UiPopover
                v-model:open="filtersOpen"
                label="Filters"
                focus-selector="#books-title-filter"
                panel-class="ui-sheet absolute right-0 mt-1.5 w-80 max-h-[calc(100dvh-6rem)] overflow-y-auto z-50"
              >
                <template #trigger="{ open, toggle, panelId }">
                  <button
                    type="button"
                    class="p-1 flex items-center gap-2 h-full"
                    :class="
                      isFiltersApplied
                        ? 'bg-(--main-color) hover:bg-(--main-color)/70'
                        : ''
                    "
                    :aria-expanded="open"
                    :aria-controls="open ? panelId : undefined"
                    aria-haspopup="dialog"
                    @click="toggle"
                  >
                    <Icon
                      name="lucide:funnel"
                      class="opacity-80 shrink-0 text-xl sm:text-lg"
                      :class="
                        isFiltersApplied
                          ? 'text-(--contrast-inverse-color)'
                          : 'text-(--contrast-main-color)'
                      "
                    />
                    <span
                      class="hidden lg:block text-sm opacity-80"
                      :class="
                        isFiltersApplied
                          ? 'text-(--contrast-inverse-color)'
                          : ''
                      "
                      >Filters</span
                    >
                  </button>
                </template>

                <div
                  class="p-2 border-b border-(--contrast-border-color) flex items-center justify-between gap-3"
                >
                  <div class="text-xs opacity-70">Filters</div>

                  <button
                    class="text-xs opacity-70 hover:opacity-100"
                    type="button"
                    @click="clearFilters"
                  >
                    Clear
                  </button>
                </div>

                <div class="p-2 space-y-2">
                  <label
                    for="books-title-filter"
                    class="block text-sm font-medium opacity-90"
                    >Title</label
                  >
                  <div
                    class="flex items-center gap-2 rounded-md border border-(--contrast-border-color) bg-(--sub-alt-color) px-2 focus-within:ring-2 focus-within:ring-(--main-color)"
                  >
                    <Icon
                      name="lucide:search"
                      class="shrink-0 opacity-60"
                      aria-hidden="true"
                    />
                    <input
                      id="books-title-filter"
                      v-model="titleFilter"
                      type="search"
                      placeholder="Filter by title"
                      class="min-w-0 flex-1 bg-transparent text-sm"
                    />
                  </div>
                  <div
                    v-if="selectionStore.selectMode && titleFilter.trim()"
                    class="text-xs opacity-70"
                  >
                    Select books individually while filtering by title.
                  </div>
                  <div class="border-t border-(--contrast-border-color)"></div>
                  <div class="text-sm font-medium opacity-90">Added date</div>

                  <LibraryDateRange
                    v-model:start="addedStart"
                    v-model:end="addedEnd"
                    label="Added"
                  />

                  <div class="border-t border-(--contrast-border-color)"></div>

                  <div>
                    <div class="text-sm font-medium opacity-90">
                      Finished date
                    </div>
                    <div class="text-xs opacity-70">
                      Your finished books with a finish date in this range
                    </div>
                  </div>
                  <LibraryDateRange
                    v-model:start="finishedStart"
                    v-model:end="finishedEnd"
                    label="Finished"
                  />

                  <div class="border-t border-(--contrast-border-color)"></div>

                  <div class="text-sm font-medium opacity-90">Status</div>

                  <div class="flex flex-col gap-2">
                    <UiCheckbox
                      :model-value="includeNoStatus"
                      label="No status"
                      @update:model-value="toggleNoStatus"
                    />

                    <UiCheckbox
                      v-for="opt in readingStatusOptions"
                      :key="opt.value"
                      :model-value="isStatusSelected(opt.value)"
                      :label="opt.label"
                      @update:model-value="toggleStatusSelected(opt.value)"
                    />
                  </div>

                  <div class="border-t border-(--contrast-border-color)"></div>

                  <label class="flex justify-between items-center gap-2 text-sm"
                    >Files
                    <select
                      v-model="filesFilter"
                      class="px-2 py-1 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
                    >
                      <option value="any">Any</option>
                      <option value="has">Has files</option>
                      <option value="none">No files</option>
                    </select>
                  </label>

                  <div class="border-t border-(--contrast-border-color)"></div>
                  <div class="text-sm font-medium opacity-90">Copies</div>
                  <label class="flex justify-between items-center gap-2 text-sm"
                    >Physical
                    <select
                      v-model="booksFiltersStore.physicalFilter"
                      class="px-2 py-1 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
                    >
                      <option value="any">Any</option>
                      <option value="marked">Marked</option>
                      <option value="unmarked">Not marked</option>
                    </select>
                  </label>
                  <label class="flex justify-between items-center gap-2 text-sm"
                    >Audiobook
                    <select
                      v-model="booksFiltersStore.audiobookFilter"
                      class="px-2 py-1 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
                    >
                      <option value="any">Any</option>
                      <option value="marked">Marked</option>
                      <option value="unmarked">Not marked</option>
                    </select>
                  </label>
                </div>
              </UiPopover>

              <BooksSortDropdown v-if="!bookshelfActive" />
            </div>
          </div>
        </div>

        <slot name="scope" />

        <!-- Body -->
        <p
          v-if="resolvingCatalogSelection"
          role="status"
          class="px-3 py-1 text-sm"
        >
          Loading selected books…
        </p>
        <p
          v-if="queueingConversion || catalogNotice"
          role="status"
          class="px-3 py-1 text-sm"
        >
          {{
            queueingConversion ? 'Queueing EPUB conversions…' : catalogNotice
          }}
        </p>
        <p
          v-if="catalogError"
          role="alert"
          class="px-3 py-1 text-sm text-(--contrast-error-color)"
        >
          {{ catalogError }}
        </p>
        <BookExportModal
          v-if="catalogAction === 'export'"
          :book-ids="catalogBookIds"
          @close="closeCatalogAction"
        />
        <BookMergeModal
          :open="catalogAction === 'merge'"
          :book-ids="catalogBookIds"
          @close="closeCatalogAction"
          @merged="finishCatalogAction('Merged the selected books.')"
        />
        <BookBulkEditModal
          v-if="catalogAction === 'edit'"
          :book-ids="catalogBookIds"
          @close="closeCatalogAction"
          @saved="onBulkMetadataSaved"
        />
        <UiConfirmDialog
          :open="catalogAction === 'delete'"
          :title="`Delete ${catalogBookIds.length} selected ${catalogBookIds.length === 1 ? 'book' : 'books'}?`"
          message="Delb will permanently remove these books, their library files, and everyone’s reading history for them."
          confirm-label="Delete selected"
          tone="danger"
          :busy="deletingSelected"
          :error="deleteError"
          @cancel="catalogAction = null"
          @confirm="deleteSelectedBooks"
        />
        <p v-if="addToShelfResult" role="status" class="px-3 py-1">
          {{ addToShelfResult }}
        </p>
        <ModalWindow
          :open="addToShelfOpen"
          :padded="false"
          aria-labelledby="bulk-add-shelf-title"
          @close="if (!addToShelfBusy) addToShelfOpen = false;"
        >
          <div class="w-[min(24rem,calc(100vw-2rem))]">
            <div class="ui-dialog-head">
              <h2 id="bulk-add-shelf-title" class="ui-dialog-title">
                Add to Shelf
              </h2>
              <button
                type="button"
                class="ui-btn ui-btn--quiet ui-btn--sm"
                aria-label="Close"
                :disabled="addToShelfBusy"
                @click="addToShelfOpen = false"
              >
                <Icon name="lucide:x" />
              </button>
            </div>
            <div class="px-5 pb-4 flex flex-col gap-3 text-sm">
              <p
                v-if="addToShelfLoading"
                role="status"
                class="text-(--ui-muted)"
              >
                Loading your Shelves…
              </p>
              <p
                v-else-if="!availableShelves.length && !addToShelfError"
                class="text-(--ui-muted)"
              >
                You don't have a Shelf yet.
                <RouterLink
                  to="/shelves"
                  class="underline text-(--ui-text)"
                  @click="addToShelfOpen = false"
                >
                  Create a Shelf
                </RouterLink>
                first.
              </p>
              <label
                v-else-if="availableShelves.length"
                class="flex flex-col gap-1"
              >
                Shelf
                <select v-model="chosenShelf" class="ui-select">
                  <option
                    v-for="shelf in availableShelves"
                    :key="shelf.id"
                    :value="shelf.id"
                  >
                    {{ shelf.name }}
                  </option>
                </select>
              </label>
              <p
                v-if="addToShelfError"
                role="alert"
                class="text-(--ui-error-ink)"
              >
                {{ addToShelfError }}
              </p>
            </div>
            <div class="ui-dialog-foot">
              <button
                type="button"
                class="ui-btn ui-btn--secondary"
                :disabled="addToShelfBusy"
                @click="addToShelfOpen = false"
              >
                Cancel
              </button>
              <button
                type="button"
                class="ui-btn ui-btn--primary"
                :disabled="!chosenShelf || addToShelfBusy"
                @click="addSelectionToShelf"
              >
                {{ addToShelfBusy ? 'Adding…' : 'Add books' }}
              </button>
            </div>
          </div>
        </ModalWindow>
        <div class="flex-1 min-h-0 overflow-hidden flex flex-col">
          <div class="flex flex-col flex-1 min-h-0">
            <!-- Only the books grid scrolls (BooksInfiniteGrid owns the scroller) -->
            <component
              v-if="
                !bookshelfActive &&
                (effectiveBooksViewMode === 'grid' ||
                  effectiveBooksViewMode === 'list')
              "
              :is="
                effectiveBooksViewMode === 'grid'
                  ? BooksInfiniteGrid
                  : BooksInfiniteList
              "
              :key="`${effectiveBooksViewMode}-${booksGridKey}-${booksSortKey}-${booksSortDir}-${effectiveBooksViewMode}`"
              :sort="booksSortKey"
              :sort-dir="booksSortDir"
              :endpoint="booksEndpoint"
              :empty-message="
                titleFilter.trim()
                  ? 'No books match this title.'
                  : shelfId
                    ? 'This Shelf is empty. Add books to get started.'
                    : undefined
              "
              :selection-enabled="true"
              class="flex-1 min-h-0"
              @error="handleBooksGridError"
            />
            <BookshelfView
              v-else
              :key="shelfId || 'library'"
              ref="bookshelfView"
              :endpoint="booksEndpoint"
              :personal-shelf-id="shelfId"
            />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
