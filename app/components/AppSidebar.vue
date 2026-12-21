<script setup lang="ts">
import { onKeyStroke } from '@vueuse/core';
import { computed, nextTick, ref, watch } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import DelbLogo from '~/components/DelbLogo.vue';
import { useAuth } from '~/composables/useAuth';
import { useNavigationLayout } from '~/composables/useNavigationLayout';
import { useUiStore } from '~/stores/ui';
import {
  CATALOG_NAV_ITEMS,
  HOME_NAV_ITEM,
  PRIMARY_NAV_ITEMS,
  isNavItemActive,
  type NavItem,
} from '~/utils/navItems';

const route = useRoute();
const uiStore = useUiStore();
const { canEditCatalog } = useAuth();
const { collapsed, wide, drawerOpen } = useNavigationLayout();

const mainItems = [HOME_NAV_ITEM, ...PRIMARY_NAV_ITEMS];
const settingsItem: NavItem = {
  label: 'Settings',
  to: '/settings',
  icon: 'lucide:settings',
};

// On narrow screens the sidebar is a drawer, which always shows labels.
const iconsOnly = computed(() => wide.value && collapsed.value);
const shown = computed(() => wide.value || drawerOpen.value);
const panel = ref<HTMLElement | null>(null);

function isActive(item: NavItem) {
  return isNavItemActive(route.path, item);
}

/** A tooltip names each item while only its icon shows. */
function tip(label: string) {
  return iconsOnly.value ? { text: label, side: 'right' as const } : '';
}

// Each page mounts its own sidebar, so a link closes the shared drawer itself
// before the next page renders one.
function closeDrawer() {
  drawerOpen.value = false;
}

function openSearch() {
  closeDrawer();
  uiStore.setGlobalSearchVisible(true);
}

function openCommandPalette() {
  closeDrawer();
  uiStore.setCommandPaletteVisible(true);
}

function openAddBook() {
  closeDrawer();
  uiStore.setAddBookModalVisible(true);
}

watch(() => route.fullPath, closeDrawer);
watch(wide, closeDrawer);
watch(drawerOpen, async (open) => {
  if (!open) return;
  await nextTick();
  panel.value?.querySelector<HTMLElement>('a, button')?.focus();
});
onKeyStroke('Escape', () => {
  if (drawerOpen.value && !wide.value) closeDrawer();
});
</script>

<template>
  <Transition name="sidebar-scrim">
    <div
      v-if="!wide && drawerOpen"
      class="sidebar-scrim"
      aria-hidden="true"
      @click="closeDrawer"
    />
  </Transition>
  <Transition :name="wide ? '' : 'sidebar-drawer'">
    <nav
      v-if="shown"
      ref="panel"
      aria-label="Main"
      class="app-sidebar"
      :class="{ 'is-drawer': !wide, 'is-collapsed': iconsOnly }"
    >
      <div class="sidebar-head">
        <RouterLink
          v-if="iconsOnly"
          v-tooltip="tip('Dashboard')"
          to="/"
          class="sidebar-mark"
          aria-label="Delb dashboard"
        >
          <DelbLogo fill="currentColor" class="size-7" />
        </RouterLink>
        <RouterLink
          v-else
          to="/"
          class="sidebar-logo"
          aria-label="Delb dashboard"
        >
          Delb
        </RouterLink>
        <button
          v-if="wide"
          v-tooltip="tip('Expand sidebar')"
          type="button"
          class="sidebar-icon-button"
          :aria-label="collapsed ? 'Expand sidebar' : 'Collapse sidebar'"
          :aria-expanded="!collapsed"
          @click="collapsed = !collapsed"
        >
          <Icon
            :name="
              collapsed ? 'lucide:panel-left-open' : 'lucide:panel-left-close'
            "
          />
        </button>
      </div>

      <div class="sidebar-list">
        <RouterLink
          v-for="item in mainItems"
          :key="item.to"
          v-tooltip="tip(item.label)"
          :to="item.to"
          class="sidebar-item"
          :class="{ 'is-current': isActive(item) }"
          :aria-current="isActive(item) ? 'page' : undefined"
          :aria-label="iconsOnly ? item.label : undefined"
          @click="closeDrawer"
        >
          <Icon :name="item.icon" class="sidebar-item-icon" />
          <span v-if="!iconsOnly" class="truncate">{{ item.label }}</span>
        </RouterLink>

        <div v-if="iconsOnly" class="sidebar-rule" role="separator" />
        <div v-else class="sidebar-label">Browse</div>

        <RouterLink
          v-for="item in CATALOG_NAV_ITEMS"
          :key="item.to"
          v-tooltip="tip(item.label)"
          :to="item.to"
          class="sidebar-item"
          :class="{ 'is-current': isActive(item) }"
          :aria-current="isActive(item) ? 'page' : undefined"
          :aria-label="iconsOnly ? item.label : undefined"
          @click="closeDrawer"
        >
          <Icon :name="item.icon" class="sidebar-item-icon" />
          <span v-if="!iconsOnly" class="truncate">{{ item.label }}</span>
        </RouterLink>
      </div>

      <div class="sidebar-foot">
        <button
          v-if="canEditCatalog"
          v-tooltip="tip('Add book')"
          type="button"
          class="sidebar-item"
          aria-label="Add book"
          @click="openAddBook"
        >
          <Icon name="lucide:book-plus" class="sidebar-item-icon" />
          <span v-if="!iconsOnly" class="truncate">Add book</span>
        </button>
        <button
          v-tooltip="tip('Search')"
          type="button"
          class="sidebar-item"
          aria-label="Open global search"
          @click="openSearch"
        >
          <Icon name="lucide:search" class="sidebar-item-icon" />
          <span v-if="!iconsOnly" class="truncate">Search</span>
        </button>
        <button
          v-tooltip="tip('Command palette')"
          type="button"
          class="sidebar-item"
          aria-label="Open command palette"
          @click="openCommandPalette"
        >
          <Icon name="lucide:command" class="sidebar-item-icon" />
          <span v-if="!iconsOnly" class="truncate">Commands</span>
        </button>
        <RouterLink
          v-tooltip="tip(settingsItem.label)"
          :to="settingsItem.to"
          class="sidebar-item"
          :class="{ 'is-current': isActive(settingsItem) }"
          :aria-current="isActive(settingsItem) ? 'page' : undefined"
          :aria-label="iconsOnly ? settingsItem.label : undefined"
          @click="closeDrawer"
        >
          <Icon :name="settingsItem.icon" class="sidebar-item-icon" />
          <span v-if="!iconsOnly" class="truncate">{{
            settingsItem.label
          }}</span>
        </RouterLink>
      </div>
    </nav>
  </Transition>
</template>

<style scoped>
.app-sidebar {
  z-index: 140;
  display: flex;
  flex: none;
  flex-direction: column;
  width: 13rem;
  height: 100%;
  padding-top: env(safe-area-inset-top);
  padding-bottom: env(safe-area-inset-bottom);
  overflow: hidden;
  background: var(--sub-alt-color);
  border-right: 1px solid var(--contrast-border-color);
  color: var(--contrast-main-color);
}
.app-sidebar.is-collapsed {
  width: 3.25rem;
}
.app-sidebar.is-drawer {
  position: fixed;
  inset-block: 0;
  left: 0;
  z-index: 160;
  width: min(17.5rem, 85vw);
  box-shadow: 4px 0 18px rgb(0 0 0 / 0.25);
}

.sidebar-head {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: space-between;
  height: 3rem;
  padding: 0 0.625rem 0 0.75rem;
}
.is-collapsed .sidebar-head {
  flex-direction: column;
  justify-content: center;
  gap: 0.5rem;
  height: auto;
  padding: 0.625rem 0 0.25rem;
}
.sidebar-logo {
  font-family: Poppins, sans-serif;
  font-size: 1.5rem;
  font-weight: 500;
  line-height: 1;
}
.sidebar-mark {
  display: inline-flex;
}
.sidebar-icon-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0.25rem;
  font-size: 1.25rem;
  color: inherit;
  background: transparent;
  border-radius: 6px;
}
.sidebar-icon-button:hover,
.sidebar-icon-button:active {
  background: transparent;
}

.sidebar-list {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}
.sidebar-foot {
  flex: none;
  padding: 0.375rem 0;
  border-top: 1px solid
    color-mix(in oklab, var(--contrast-border-color) 50%, transparent);
}
.sidebar-label {
  padding: 0.875rem 0.75rem 0.25rem;
  font-size: 0.6875rem;
  font-weight: 700;
  letter-spacing: 0.08em;
  text-transform: uppercase;
  color: var(--contrast-sub-color);
}
.sidebar-rule {
  height: 1px;
  margin: 0.625rem 0.75rem;
  background: color-mix(
    in oklab,
    var(--contrast-border-color) 50%,
    transparent
  );
}

/* The same treatment as the top bar's view tabs. */
.sidebar-item {
  display: flex;
  align-items: center;
  justify-content: flex-start;
  gap: 0.4375rem;
  width: 100%;
  height: 2.125rem;
  padding: 0 0.75rem;
  font-size: 0.9375rem;
  white-space: nowrap;
  color: inherit;
  text-align: left;
  background-color: transparent;
  border-radius: 0;
  opacity: 0.8;
  /* Only the hover effect: sizes must not animate when the sidebar collapses. */
  transition:
    background-color 0.3s,
    opacity 0.3s;
}
.sidebar-item-icon {
  flex: none;
  font-size: 1.125rem;
}
.sidebar-item:hover {
  background-color: color-mix(in oklab, var(--sub-color) 15%, transparent);
  opacity: 1;
}
.sidebar-item:active {
  background-color: color-mix(in oklab, var(--sub-color) 15%, transparent);
}
.sidebar-item.is-current {
  background-color: color-mix(in oklab, var(--sub-color) 20%, transparent);
  opacity: 1;
}
.is-collapsed .sidebar-item {
  justify-content: center;
  padding: 0;
}
.is-drawer .sidebar-item {
  height: 2.625rem;
  padding: 0 1rem;
  font-size: 1rem;
}
.app-sidebar :is(a, button):focus-visible {
  outline: 2px solid var(--contrast-main-color);
  outline-offset: -2px;
}

.sidebar-scrim {
  position: fixed;
  inset: 0;
  z-index: 155;
  background: var(--ui-scrim, rgb(0 0 0 / 0.52));
}
.sidebar-scrim-enter-active,
.sidebar-scrim-leave-active {
  transition: opacity 0.2s;
}
.sidebar-scrim-enter-from,
.sidebar-scrim-leave-to {
  opacity: 0;
}
.sidebar-drawer-enter-active,
.sidebar-drawer-leave-active {
  transition: transform 0.22s ease;
}
.sidebar-drawer-enter-from,
.sidebar-drawer-leave-to {
  transform: translateX(-100%);
}
@media (prefers-reduced-motion: reduce) {
  .sidebar-scrim-enter-active,
  .sidebar-scrim-leave-active,
  .sidebar-drawer-enter-active,
  .sidebar-drawer-leave-active {
    transition: none;
  }
}
</style>
