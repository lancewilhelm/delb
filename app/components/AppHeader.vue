<script setup lang="ts">
import { useAuth } from '~/composables/useAuth';
import { useIsMobileDevice } from '~/composables/useIsMobileDevice';
import { useUiStore } from '~/stores/ui';
import { useUserSettingsStore } from '~/stores/userSettings';
import { computed, ref, watch } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import AppSidebar from '~/components/AppSidebar.vue';
import BookAddModal from '~/components/Books/BookAddModal.vue';
import { useNavigationLayout } from '~/composables/useNavigationLayout';
import {
  CATALOG_NAV_ITEMS,
  HOME_NAV_ITEM,
  PRIMARY_NAV_ITEMS,
  isNavItemActive,
} from '~/utils/navItems';

// Pages pass classes for the top bar; the sidebar layout renders more than
// one root, so the classes go on the bar itself.
defineOptions({ inheritAttrs: false });

const uiStore = useUiStore();
const { canEditCatalog } = useAuth();

function openAddBook() {
  uiStore.setAddBookModalVisible(true);
}

const isMobileDevice = useIsMobileDevice();
const userSettingsStore = useUserSettingsStore();
const mobileSearchButton = userSettingsStore.mobileSettingRef<boolean>(
  'mobileSpecific.searchButton',
);

const route = useRoute();
const { sidebar, wide, drawerOpen } = useNavigationLayout();
const menuButton = ref<HTMLButtonElement | null>(null);
const pageTitle = computed(() => {
  if (route.path.startsWith('/settings')) return 'Settings';
  return [HOME_NAV_ITEM, ...PRIMARY_NAV_ITEMS, ...CATALOG_NAV_ITEMS].find(
    (item) => isNavItemActive(route.path, item),
  )?.label;
});

// Closing the drawer removes the focused item, so return focus to the button.
watch(drawerOpen, (open) => {
  const focused = document.activeElement;
  if (!open && (focused === document.body || focused?.closest('.app-sidebar')))
    menuButton.value?.focus();
});
</script>

<template>
  <div
    v-if="!sidebar"
    v-bind="$attrs"
    class="z-140 flex justify-between items-center h-[calc(2.5rem+env(safe-area-inset-top))] pt-[env(safe-area-inset-top)] app-header bg-(--sub-alt-color) border-b border-(--contrast-border-color)"
  >
    <!--
      iOS takes the status bar color from a fixed element at the top of the
      page. Pseudo-elements do not count, so this must be a real element.
    -->
    <div
      aria-hidden="true"
      class="fixed top-0 inset-x-0 h-px z-140 pointer-events-none bg-(--sub-alt-color)"
    />

    <!-- Left: app/home -->
    <div class="flex items-center gap-3 sm:gap-4 px-2 app-header-left">
      <RouterLink
        v-tooltip="'Dashboard'"
        class="text-(--contrast-main-color) cursor-pointer header-icon font-medium text-2xl logo"
        aria-label="Delb dashboard"
        to="/"
      >
        Delb
      </RouterLink>
      <button
        v-if="canEditCatalog"
        type="button"
        aria-label="Add book"
        class="header-action header-icon"
        @click="openAddBook"
      >
        <Icon name="lucide:book-plus" />
      </button>
    </div>

    <!-- Right: actions -->
    <div class="flex gap-3 items-center p-4 justify-self-end app-header-right">
      <button
        v-if="!isMobileDevice || !mobileSearchButton"
        v-tooltip="'Open global search'"
        type="button"
        aria-label="Open global search"
        class="header-action header-icon"
        @click="uiStore.setGlobalSearchVisible(!uiStore.globalSearchVisible)"
      >
        <Icon name="lucide:search" />
      </button>
      <button
        v-tooltip="'Open command palette'"
        type="button"
        aria-label="Open command palette"
        class="header-action header-icon"
        @click="
          uiStore.setCommandPaletteVisible(!uiStore.commandPaletteVisible)
        "
      >
        <Icon name="lucide:command" />
      </button>
      <RouterLink
        v-tooltip="'Open Settings'"
        aria-label="Open Settings"
        class="header-action header-icon"
        to="/settings"
      >
        <Icon name="lucide:settings" />
      </RouterLink>
    </div>
  </div>
  <template v-else>
    <Teleport defer to="#app-sidebar">
      <AppSidebar />
    </Teleport>
    <!-- Narrow screens: a slim bar with the menu button for the drawer. -->
    <div
      v-if="!wide"
      v-bind="$attrs"
      class="z-140 flex shrink-0 items-center gap-3 h-[calc(2.75rem+env(safe-area-inset-top))] pt-[env(safe-area-inset-top)] px-3 app-header bg-(--sub-alt-color) border-b border-(--contrast-border-color) text-(--contrast-main-color)"
    >
      <div
        aria-hidden="true"
        class="fixed top-0 inset-x-0 h-px z-140 pointer-events-none bg-(--sub-alt-color)"
      />
      <button
        ref="menuButton"
        type="button"
        aria-label="Open menu"
        :aria-expanded="drawerOpen"
        class="header-action"
        @click="drawerOpen = true"
      >
        <Icon name="lucide:menu" />
      </button>
      <span v-if="pageTitle" class="flex-1 truncate font-semibold">{{
        pageTitle
      }}</span>
      <RouterLink
        v-else
        class="flex-1 font-medium text-2xl logo"
        aria-label="Delb dashboard"
        to="/"
        >Delb</RouterLink
      >
      <button
        v-if="!isMobileDevice || !mobileSearchButton"
        type="button"
        aria-label="Open global search"
        class="header-action"
        @click="uiStore.setGlobalSearchVisible(!uiStore.globalSearchVisible)"
      >
        <Icon name="lucide:search" />
      </button>
    </div>
  </template>
  <BookAddModal v-if="canEditCatalog" />

  <!-- Mobile: Search button at bottom right of screen -->
  <button
    v-if="isMobileDevice && mobileSearchButton"
    v-tooltip="'Open global search'"
    type="button"
    aria-label="Open global search"
    class="absolute bottom-[calc(1.75rem+env(safe-area-inset-bottom))] right-7 p-4 bg-(--sub-alt-color)/80 border border-(--contrast-border-color) z-1000 rounded-full flex cursor-pointer items-center justify-center"
    @click="uiStore.setGlobalSearchVisible(!uiStore.globalSearchVisible)"
  >
    <Icon name="lucide:search" class="text-(--contrast-main-color) text-2xl" />
  </button>
</template>

<style scoped>
.header-action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--contrast-main-color);
  font-size: 1.25rem;
  line-height: 1;
  cursor: pointer;
  background: transparent;
  border-radius: 6px;
}

.header-action:hover,
.header-action:active {
  background: transparent;
}

.app-header :is(a, button):focus-visible {
  outline: 2px solid var(--contrast-main-color);
  outline-offset: 2px;
}
.logo {
  font-family: Poppins, sans-serif;
}
</style>
