<script setup lang="ts">
import { computed, type Component } from 'vue';
import { useRoute } from 'vue-router';
import AppHeader from '~/components/AppHeader.vue';
import SettingsAdmin from '~/components/Settings/SettingsAdmin.vue';
import SettingsAppearance from '~/components/Settings/SettingsAppearance.vue';
import SettingsConnections from '~/components/Settings/SettingsConnections.vue';
import SettingsGeneral from '~/components/Settings/SettingsGeneral.vue';
import SettingsImport from '~/components/Settings/SettingsImport.vue';
import SettingsTabBarItem from '~/components/Settings/SettingsTabBarItem.vue';
import { useAuth } from '~/composables/useAuth';

const route = useRoute();
const settingsSegments = computed(() => {
  const page = route.params.page;
  return Array.isArray(page) ? page : (page?.split('/') ?? []);
});
const currentPageName = computed(() => settingsSegments.value[0] || 'general');
const adminPageName = computed(() => settingsSegments.value[1] || undefined);

interface Tab {
  name: string;
  component: Component;
  icon: string;
  admin?: boolean;
}

const tabs: Record<string, Tab> = {
  general: {
    name: 'General',
    component: SettingsGeneral,
    icon: 'lucide:settings',
  },
  connections: {
    name: 'Connections',
    component: SettingsConnections,
    icon: 'lucide:plug',
  },
  import: {
    name: 'Import',
    component: SettingsImport,
    icon: 'lucide:book-up',
  },
  appearance: {
    name: 'Appearance',
    component: SettingsAppearance,
    icon: 'lucide:palette',
  },
  admin: {
    name: 'Admin',
    component: SettingsAdmin,
    icon: 'lucide:shield-check',
    admin: true,
  },
};

const { isAdmin } = useAuth();
</script>

<template>
  <div class="flex flex-col items-center w-full h-full">
    <AppHeader class="w-full shrink-0" />

    <div
      class="flex flex-wrap justify-center gap-4 px-4 py-2 border-b border-(--contrast-border-color) w-full bg-(--sub-alt-color) settings-tab-bar"
    >
      <SettingsTabBarItem
        v-for="[key, tab] in Object.entries(tabs).filter(
          ([, t]) => !t.admin || isAdmin,
        )"
        :key="tab.name"
        :is-active-tab="currentPageName === tab.name"
        :icon="tab.icon"
        :path="`/settings/${key}`"
        :label="tab.name"
      />
    </div>
    <div
      class="flex flex-col items-center w-full h-full overflow-y-auto settings-tab-content"
    >
      <component
        :is="tabs[currentPageName]?.component"
        v-bind="currentPageName === 'admin' ? { page: adminPageName } : {}"
        class="justify-center w-full h-full max-w-225 p-4 pb-0"
      />
    </div>
  </div>
</template>
