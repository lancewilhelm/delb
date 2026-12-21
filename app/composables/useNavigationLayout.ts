import { useMediaQuery } from '@vueuse/core';
import { computed, ref } from 'vue';
import { useUserSettingsStore } from '~/stores/userSettings';
import type { NavigationLayout } from '~/utils/navItems';

// One drawer for the whole app, so the menu button and the sidebar agree.
const drawerOpen = ref(false);

/** Below this width the sidebar becomes a drawer behind a menu button. */
const WIDE_QUERY = '(min-width: 768px)';

export function useNavigationLayout() {
  const userSettingsStore = useUserSettingsStore();
  const layout =
    userSettingsStore.settingRef<NavigationLayout>('navigation.layout');
  const collapsed = userSettingsStore.settingRef<boolean>(
    'navigation.sidebarCollapsed',
  );
  const sidebar = computed(() => layout.value === 'sidebar');
  const wide = useMediaQuery(WIDE_QUERY);

  return { layout, sidebar, collapsed, wide, drawerOpen };
}
