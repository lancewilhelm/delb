<script setup lang="ts">
import {
  computed,
  nextTick,
  onScopeDispose,
  ref,
  shallowRef,
  watch,
} from 'vue';
import { useEventListener } from '@vueuse/core';
import { useRoute, useRouter } from 'vue-router';
import themesList from '~/assets/json/themes.json';
import BooksViewFieldsSettings from '~/components/Books/BooksViewFieldsSettings.vue';
import SearchDialogFrame from '~/components/Search/DialogFrame.vue';
import SearchBookPreview from '~/components/SearchWindow/SearchBookPreview.vue';
import SearchWindowRow from '~/components/SearchWindow/SearchWindowRow.vue';
import SettingsAppearanceCustomTheme from '~/components/Settings/SettingsAppearanceCustomTheme.vue';
import SettingsUIInput from '~/components/Settings/UI/SettingsUIInput.vue';
import { useAuth } from '~/composables/useAuth';
import { useBookViewFields } from '~/composables/useBookViewFields';
import {
  useLibrarySearch,
  type SearchResponse,
} from '~/composables/useLibrarySearch';
import { useSearchWindow } from '~/composables/useSearchWindow';
import { useThemeAppearance } from '~/composables/useThemeAppearance';
import { useUiStore } from '~/stores/ui';
import { useUserSettingsStore } from '~/stores/userSettings';
import { $fetch } from '~/utils/apiFetch';
import { normalizeCustomTheme } from '~/utils/customTheme';
import { readDashboardCache } from '~/utils/dashboardCache';
import { debounce } from '~/utils/debounce';
import { navigateTo } from '~/utils/navigation';
import { createSearchCommands } from '~/utils/searchCommands';
import {
  COMMANDS_SCOPE,
  type SearchEntry,
  type SearchTheme,
} from '~/utils/searchEntries';
import { hasShortcutKey, shortcutLabel } from '~/utils/shortcuts';
import type { DashboardBook, DashboardOverview } from '#shared/types/dashboard';

const route = useRoute();
const router = useRouter();
const uiStore = useUiStore();
const userSettingsStore = useUserSettingsStore();
const appearance = useThemeAppearance();
const { user, loggedIn, canEditCatalog, isAdmin, signOut } = useAuth();

const themes = computed<SearchTheme[]>(() =>
  [
    ...themesList,
    {
      name: 'custom',
      ...normalizeCustomTheme(userSettingsStore.activeSettings.customTheme),
    },
  ].sort((a, b) => a.name.localeCompare(b.name)),
);
const commands = createSearchCommands({
  store: userSettingsStore,
  appearance,
  themes: () => themes.value,
  gridFields: useBookViewFields('grid').switches,
  listFields: useBookViewFields('list').switches,
  loggedIn: () => loggedIn.value,
  canEditCatalog: () => canEditCatalog.value,
  isAdmin: () => isAdmin.value,
  addBook: () => uiStore.setAddBookModalVisible(true),
  signOut: () => void signOut(),
});

// --- Continue reading
const reading = shallowRef<SearchEntry[]>([]);
function showReading(books: DashboardBook[] | undefined) {
  reading.value = (books ?? []).slice(0, 3).map((book) => {
    const authors = book.authorNames?.join(', ') ?? '';
    return {
      id: `book:${book.id}`,
      kind: 'book',
      name: book.title,
      detail: authors,
      control: { type: 'link', to: `/books/${book.id}` },
      book: { ...book, authors },
    };
  });
}
async function loadReading() {
  const userId = user.value?.id;
  showReading(readDashboardCache(userId)?.lists.reading);
  if (!userId) return;
  try {
    // The overview honors the tags that the reader leaves off the dashboard.
    const { data } = await $fetch<{ data: DashboardOverview }>(
      '/api/dashboard/overview',
      { query: { pile: 1 } },
    );
    if (user.value?.id === userId) showReading(data.lists.reading);
  } catch {
    // The books already shown still open.
  }
}

// --- Window
const library = useLibrarySearch((query, signal) =>
  $fetch<SearchResponse>('/api/search', { query, signal }),
);
const search = useSearchWindow({
  library,
  canSearchLibrary: () => loggedIn.value,
  commands: commands.commands,
  options: commands.options,
  reading: () => reading.value,
  navigate,
  close,
});
const {
  query,
  scope,
  sections,
  current,
  currentIndex,
  editingId,
  previewOpen,
  previewBook,
} = search;

const isOpen = computed(() => uiStore.searchWindow !== 'closed');
const inputRef = ref<HTMLInputElement | null>(null);
const listRef = ref<HTMLElement | null>(null);
const previewRef = ref<InstanceType<typeof SearchBookPreview> | null>(null);

function navigate(to: string) {
  if (to !== route.fullPath) return void navigateTo(to);
  // Force the visit, so that a settings group scrolls into view again.
  const { path, query, hash } = router.resolve(to);
  void router.replace({ path, query, hash, force: true });
}
function close() {
  uiStore.setSearchWindow('closed');
}
watch(
  () => uiStore.searchWindow,
  (mode) => {
    search.reset(mode === 'commands' ? COMMANDS_SCOPE : undefined);
    if (mode !== 'closed') void loadReading();
  },
  { flush: 'sync' },
);
// The input exists only while the window is open.
watch(inputRef, (input) => input?.focus(), { flush: 'sync' });

function stepBack() {
  if (search.stepBack()) focusInput();
  else close();
}
function focusInput() {
  void nextTick(() => inputRef.value?.focus());
}
watch([scope, editingId], async () => {
  await nextTick();
  if (scope.value?.panel || editingId.value)
    listRef.value
      ?.querySelector<HTMLElement>(
        '.search-window-editor :is(input, button, [tabindex="0"])',
      )
      ?.focus();
  else inputRef.value?.focus();
});

// The open preview takes the arrow keys, and gives them back when it closes.
watch(previewBook, (book, previous) => {
  if (previous && !book) focusInput();
});

function onInputKeydown(event: KeyboardEvent) {
  if (event.isComposing) return;
  if (
    previewRef.value &&
    (event.key === 'ArrowDown' || event.key === 'ArrowUp')
  ) {
    event.preventDefault();
    previewRef.value.focus();
  } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault();
    search.move(event.key === 'ArrowDown' ? 1 : -1);
  } else if (event.key === 'Enter') {
    event.preventDefault();
    // A held key acts once.
    if (!event.repeat) search.enter();
  } else if (event.key === 'Backspace' && !query.value && scope.value) {
    event.preventDefault();
    search.leaveScope();
  } else if (
    event.key === 'Delete' &&
    !query.value &&
    scope.value?.id === 'themes:favorites' &&
    current.value?.theme
  ) {
    event.preventDefault();
    const { name } = current.value.theme;
    search.move(1);
    toggleFavorite(name);
  }
}

// The reader's own movement picks a row, not a row that appears under a still
// pointer. While a preview is open, the pointer crosses rows on its way to it.
function onRowPointerMove(entry: SearchEntry) {
  if (!previewOpen.value && !editingId.value && entry.id !== current.value?.id)
    search.pick(entry);
}
function onRowClick(entry: SearchEntry) {
  search.pick(entry);
  search.activate(entry);
}

watch([currentIndex, sections], async () => {
  await nextTick();
  const list = listRef.value;
  if (!list || scope.value?.panel) return;
  if (currentIndex.value === 0) list.scrollTop = 0;
  else
    list
      .querySelector('[role="option"].is-current')
      ?.scrollIntoView({ block: 'nearest' });
});

// --- Themes
const inThemes = computed(() => !!scope.value?.id.startsWith('themes:'));
const favoriteThemes = computed(
  () => userSettingsStore.activeSettings.favoriteThemes ?? [],
);
function toggleFavorite(theme: string) {
  const favorites = favoriteThemes.value;
  void userSettingsStore.updateSettings({
    favoriteThemes: favorites.includes(theme)
      ? favorites.filter((name) => name !== theme)
      : [...favorites, theme],
  });
}
const previewedTheme = computed(() =>
  isOpen.value && inThemes.value ? (current.value?.theme?.name ?? null) : null,
);
// Each theme is its own stylesheet, so wait until the reader settles on one.
const previewTheme = debounce((theme: string) => {
  if (previewedTheme.value === theme) appearance.preview.value = theme;
}, 120);
watch(previewedTheme, (theme) => {
  if (theme) previewTheme(theme);
  else appearance.preview.value = null;
});
onScopeDispose(() => {
  appearance.preview.value = null;
});

// --- Shortcuts
useEventListener(window, 'keydown', (event: KeyboardEvent) => {
  if (['/login', '/register'].includes(route.path)) return;
  if (!hasShortcutKey(event) || event.altKey) return;
  const key = event.key.toLowerCase();
  if (key === 'k' && !event.shiftKey) {
    event.preventDefault();
    uiStore.setSearchWindow(isOpen.value ? 'closed' : 'all');
  } else if (key === 'p' && event.shiftKey) {
    event.preventDefault();
    uiStore.setSearchWindow(
      uiStore.searchWindow === 'commands' ? 'closed' : 'commands',
    );
  } else if (key === 'i' && !event.shiftKey && isOpen.value) {
    event.preventDefault();
    search.togglePreview();
  }
});

// --- Text
const enterLabel = computed(() => {
  const entry = current.value;
  if (!entry) return '';
  // Enter opens the book, or the link that the reader moved to.
  if (previewOpen.value) return 'Open';
  const { control } = entry;
  switch (control.type) {
    case 'link':
      if (entry.book) return 'Open book';
      return entry.matched ? 'Open' : 'Go';
    case 'run':
      return entry.kind === 'action' ? 'Run' : 'Apply';
    case 'toggle':
      return control.model.value ? 'Turn off' : 'Turn on';
    case 'scope':
      if (control.scope.panel) return 'Edit';
      return control.scope.entries ? 'Choose' : 'Show';
    default:
      return editingId.value === entry.id ? 'Done' : 'Adjust';
  }
});
const placeholder = computed(() => {
  if (scope.value) return `Search ${scope.value.label.toLowerCase()}`;
  return loggedIn.value
    ? 'Search books, pages, and settings'
    : 'Search settings';
});
const status = computed(() => {
  if (library.failed.value) return 'Could not search the library.';
  if (!query.value.trim() || scope.value?.panel) return '';
  if (library.pending.value) return currentIndex.value < 0 ? 'Searching…' : '';
  const count = sections.value.reduce(
    (total, { entries }) => total + entries.length,
    0,
  );
  if (!count) return `Nothing matches “${query.value.trim()}”.`;
  return `${count} ${count === 1 ? 'result' : 'results'}`;
});
const statusShown = computed(
  () => library.failed.value || (currentIndex.value < 0 && !!status.value),
);

function optionId(entry: SearchEntry | undefined) {
  return entry && `search-option-${entry.id.replace(/[^\w-]/g, '_')}`;
}
</script>

<template>
  <SearchDialogFrame
    :open="isOpen"
    label="Search and commands"
    :panel-class="previewBook ? 'search-window is-previewing' : 'search-window'"
    @close="close"
  >
    <!-- Escape goes back one step, and closes the window only from the start. -->
    <div class="contents" @keydown.esc.prevent.stop="stepBack">
      <div class="search-window-top">
        <Icon name="lucide:search" class="search-window-icon" />
        <button
          v-if="scope"
          type="button"
          class="search-window-chip"
          :aria-label="`Leave ${scope.label}`"
          @click="search.leaveScope()"
        >
          {{ scope.label }}
          <Icon name="lucide:x" />
        </button>
        <input
          ref="inputRef"
          v-model="query"
          type="text"
          role="combobox"
          aria-label="Search and commands"
          aria-expanded="true"
          aria-autocomplete="list"
          aria-controls="search-window-options"
          :aria-activedescendant="optionId(current)"
          :placeholder="placeholder"
          :disabled="!!scope?.panel"
          autocomplete="off"
          autocapitalize="off"
          spellcheck="false"
          enterkeyhint="go"
          @keydown="onInputKeydown"
        />
        <button type="button" class="search-window-close" @click="close">
          Close
        </button>
      </div>

      <div class="search-window-body">
        <div
          v-if="scope?.panel"
          ref="listRef"
          class="search-window-list search-window-panel"
        >
          <div class="search-window-editor">
            <SettingsAppearanceCustomTheme
              v-if="scope.panel === 'custom-theme'"
            />
            <BooksViewFieldsSettings
              v-else
              :mode="scope.panel === 'grid-fields' ? 'grid' : 'list'"
            />
          </div>
        </div>
        <div
          v-else
          id="search-window-options"
          ref="listRef"
          class="search-window-list"
          role="listbox"
          aria-label="Results"
          :aria-busy="library.pending.value"
        >
          <p v-if="statusShown" class="search-window-status">{{ status }}</p>
          <div
            v-for="section in sections"
            :key="section.label"
            role="group"
            :aria-label="section.label"
          >
            <div class="search-window-heading" aria-hidden="true">
              {{ section.label }}
            </div>
            <!-- Pressing a row keeps the focus in the field, where the keys work. -->
            <template v-for="entry in section.entries" :key="entry.id">
              <SearchWindowRow
                :id="optionId(entry)"
                :entry="entry"
                :highlighted="entry.id === current?.id"
                :hide-detail="!!scope?.entries"
                :previewing="previewOpen && entry.id === current?.id"
                :favorite="
                  inThemes && entry.theme
                    ? favoriteThemes.includes(entry.theme.name)
                    : undefined
                "
                @mousedown.prevent
                @pointermove="onRowPointerMove(entry)"
                @click="onRowClick(entry)"
                @preview="search.togglePreview(entry)"
                @favorite="entry.theme && toggleFavorite(entry.theme.name)"
              />
              <div
                v-if="editingId === entry.id"
                class="search-window-editor search-window-inline"
                @keydown.enter.prevent="stepBack"
              >
                <input
                  v-if="entry.control.type === 'slider'"
                  v-model.number="entry.control.model.value"
                  type="range"
                  class="slider"
                  :aria-label="entry.name"
                  :min="entry.control.min"
                  :max="entry.control.max"
                  :step="entry.control.step"
                />
                <input
                  v-else-if="entry.control.type === 'color'"
                  v-model="entry.control.model.value"
                  type="color"
                  class="search-window-color"
                  :aria-label="entry.name"
                />
                <SettingsUIInput
                  v-else-if="entry.control.type === 'number'"
                  v-model="entry.control.model.value"
                  :description="entry.control.hint"
                />
              </div>
            </template>
          </div>
        </div>
        <SearchBookPreview
          v-if="previewBook"
          ref="previewRef"
          :book="previewBook"
          @open="current && search.activate(current)"
          @back="stepBack"
          @move="search.moveBook"
          @type="inputRef?.focus()"
          @leave="close"
        />
      </div>

      <div class="search-window-foot" aria-hidden="true">
        <span v-if="enterLabel"
          ><kbd>↵</kbd> <strong>{{ enterLabel }}</strong></span
        >
        <span v-if="current?.book"
          ><kbd>{{ shortcutLabel('I') }}</kbd>
          {{ previewOpen ? 'Hide preview' : 'Preview' }}</span
        >
        <template v-if="previewBook">
          <span><kbd>↑</kbd> <kbd>↓</kbd> Links</span>
          <span><kbd>←</kbd> <kbd>→</kbd> Other books</span>
        </template>
        <span v-else-if="!scope?.panel"><kbd>↑</kbd> <kbd>↓</kbd> Move</span>
        <span v-if="!scope && !previewBook"><kbd>&gt;</kbd> Commands only</span>
        <span v-if="scope?.id === 'themes:favorites'"
          ><kbd>del</kbd> Remove</span
        >
        <span class="search-window-escape"
          ><kbd>esc</kbd>
          {{ scope || previewOpen || editingId ? 'Back' : 'Close' }}</span
        >
      </div>
      <span class="sr-only" role="status">{{ status }}</span>
    </div>
  </SearchDialogFrame>
</template>

<style>
/* The frame renders the panel, so these rules cannot be scoped to this file. */
.search-window {
  width: 40rem;
  max-width: calc(100% - 2rem);
  height: 31.25rem;
  max-height: calc(100vh - 2rem);
  max-height: calc(100dvh - 2rem);
  color: var(--contrast-text-color);
  background: var(--bg-color);
  border: 1px solid var(--contrast-border-color);
  border-radius: 10px;
  box-shadow: 0 14px 40px rgb(0 0 0 / 0.35);
  transition: width 0.16s ease-out;
}
.search-window.is-previewing {
  width: 57.5rem;
}
@media (prefers-reduced-motion: reduce) {
  .search-window {
    transition: none;
  }
}
@media (max-width: 639px) {
  .search-window,
  .search-window.is-previewing {
    width: 100%;
    max-width: none;
    height: 100%;
    max-height: none;
    padding-top: env(safe-area-inset-top);
    padding-bottom: env(safe-area-inset-bottom);
    border: 0;
    border-radius: 0;
    box-shadow: none;
  }
}
</style>

<style scoped>
.search-window-top {
  display: flex;
  flex: none;
  gap: 0.5625rem;
  align-items: center;
  height: 3.125rem;
  padding: 0 0.875rem;
  border-bottom: 1px solid var(--contrast-border-color);
}
.search-window-icon {
  font-size: 1.125rem;
  color: var(--contrast-main-color);
}
.search-window-top input {
  flex: 1;
  min-width: 0;
  padding: 0;
  font-size: 1rem;
  background: transparent;
  border-radius: 0;
  outline: none;
}
.search-window-top input::placeholder {
  color: var(--contrast-text-color);
  opacity: 0.6;
}
.search-window-chip {
  flex: none;
  gap: 0.3125rem;
  max-width: 55%;
  padding: 0.1875rem 0.5625rem;
  font-size: 0.8125rem;
  font-weight: 600;
  white-space: nowrap;
  background: var(--sub-alt-color);
}
.search-window-close {
  display: none;
  margin-right: -0.5rem;
  padding: 0.5rem;
  font-size: 0.875rem;
}
.search-window-body {
  display: flex;
  flex: 1;
  min-height: 0;
}
.search-window-list {
  position: relative;
  flex: 1;
  min-width: 0;
  padding: 0.25rem 0 0.5rem;
  overflow-y: auto;
  overscroll-behavior: contain;
}
.search-window-panel {
  padding: 1rem;
}
.search-window-heading {
  padding: 0.625rem 0.875rem 0.1875rem;
  font-size: 0.75rem;
  font-weight: 700;
  opacity: 0.75;
}
.search-window-status {
  padding: 1rem 0.875rem;
  opacity: 0.8;
}
.search-window-inline {
  padding: 0.5rem 1.125rem 0.875rem 3.125rem;
  background: var(--sub-alt-color);
  background: color-mix(in oklab, var(--sub-color) 45%, var(--bg-color));
}
.search-window-inline .slider {
  width: 100%;
}
.search-window-color {
  width: 3.5rem;
  height: 2.25rem;
  padding: 0.1875rem;
  cursor: pointer;
}
.search-window-foot {
  display: flex;
  flex: none;
  gap: 1rem;
  padding: 0.4375rem 0.875rem;
  overflow: hidden;
  font-size: 0.78125rem;
  white-space: nowrap;
  border-top: 1px solid var(--contrast-border-color);
}
.search-window-foot span {
  opacity: 0.85;
}
.search-window-escape {
  margin-left: auto;
}
kbd {
  padding: 0 0.3125rem;
  font-family: inherit;
  font-size: 0.71875rem;
  font-weight: 600;
  border: 1px solid var(--contrast-border-color);
  border-radius: 4px;
}
@media (max-width: 639px) {
  .search-window-close {
    display: block;
  }
  .search-window-foot {
    display: none;
  }
  .is-previewing .search-window-list {
    display: none;
  }
}
</style>
