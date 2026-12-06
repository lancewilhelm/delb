<script setup lang="ts">
import { computed } from 'vue';
import UiDropdownMenu from '~/components/ui/UiDropdownMenu.vue';
import { useUiStore, type BooksSortKey } from '~/stores/ui';

const uiStore = useUiStore();
type BooksSortOption = {
  id: BooksSortKey;
  label: string;
};

const booksSortOptions: BooksSortOption[] = [
  { id: 'dateAdded', label: 'Date added' },
  { id: 'alphabetical', label: 'Alphabetical' },
  { id: 'publishedDate', label: 'Published date' },
  { id: 'pages', label: 'Pages' },
  { id: 'dateFinished', label: 'Date finished' },
];

const activeBooksSortLabel = computed(() => {
  return (
    booksSortOptions.find((o) => o.id === uiStore.booksSortKey)?.label ??
    'Date added'
  );
});

function selectBooksSort(
  sortId: BooksSortOption['id'],
  close: (restoreFocus?: boolean) => void,
) {
  if (uiStore.booksSortKey === sortId) {
    uiStore.toggleBooksSortDirection();
  } else {
    uiStore.setBooksSortKey(sortId);
  }
  close(false);
}
</script>

<template>
  <UiDropdownMenu
    label="Sort books"
    panel-class="ui-sheet ui-menu-panel absolute right-0 mt-1.5 w-48 z-50 overflow-hidden"
  >
    <template #trigger="{ open, toggle, panelId }">
      <button
        type="button"
        class="p-1 flex items-center gap-2"
        aria-label="Sort books"
        :aria-expanded="open"
        :aria-controls="open ? panelId : undefined"
        aria-haspopup="menu"
        @click="toggle"
      >
        <Icon
          name="lucide:arrow-up-down"
          class="text-(--contrast-main-color) opacity-80 shrink-0 text-xl sm:text-lg"
        />
        <span class="hidden lg:block text-sm opacity-80">{{
          activeBooksSortLabel
        }}</span>
      </button>
    </template>

    <template #default="{ close }">
      <div
        class="px-2.5 py-1.5 text-[11px] font-medium uppercase tracking-wider text-(--ui-muted)"
      >
        Sort
      </div>

      <div>
        <button
          v-for="o in booksSortOptions"
          :key="o.id"
          type="button"
          class="ui-menu-item justify-between"
          :class="uiStore.booksSortKey === o.id ? 'font-semibold' : ''"
          role="menuitem"
          @click="selectBooksSort(o.id, close)"
        >
          <span class="truncate text-sm">{{ o.label }}</span>
          <Icon
            v-if="uiStore.booksSortKey === o.id"
            :name="
              uiStore.booksSortDirection === 'asc'
                ? 'lucide:arrow-up'
                : 'lucide:arrow-down'
            "
            class="text-(--contrast-main-color) opacity-80 shrink-0"
          />
        </button>
      </div>
    </template>
  </UiDropdownMenu>
</template>
