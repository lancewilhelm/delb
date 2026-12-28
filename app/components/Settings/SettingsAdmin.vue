<script setup lang="ts">
import type { Component } from 'vue';
import SettingsAdminBackups from '~/components/Settings/SettingsAdminBackups.vue';
import SettingsAdminDropbox from '~/components/Settings/SettingsAdminDropbox.vue';
import SettingsAdminKindle from '~/components/Settings/SettingsAdminKindle.vue';
import SettingsAdminLibrary from '~/components/Settings/SettingsAdminLibrary.vue';
import SettingsAdminLogs from '~/components/Settings/SettingsAdminLogs.vue';
import SettingsAdminMetadata from '~/components/Settings/SettingsAdminMetadata.vue';
import SettingsAdminNames from '~/components/Settings/SettingsAdminNames.vue';
import SettingsAdminSpines from '~/components/Settings/SettingsAdminSpines.vue';
import SettingsAdminUsers from '~/components/Settings/SettingsAdminUsers.vue';
import SettingsTabBarItem from '~/components/Settings/SettingsTabBarItem.vue';

const { page: currentPageName = 'library' } = defineProps<{ page?: string }>();

interface Tab {
  name: string;
  component: Component;
  icon: string;
  path: string;
}

const tabs: Record<string, Tab> = {
  library: {
    name: 'Library',
    component: SettingsAdminLibrary,
    icon: 'lucide:library',
    path: '/settings/admin/library',
  },
  names: {
    name: 'Similar names',
    component: SettingsAdminNames,
    icon: 'lucide:combine',
    path: '/settings/admin/names',
  },
  dropbox: {
    name: 'Dropbox',
    component: SettingsAdminDropbox,
    icon: 'lucide:inbox',
    path: '/settings/admin/dropbox',
  },
  metadata: {
    name: 'Metadata',
    component: SettingsAdminMetadata,
    icon: 'lucide:book-open',
    path: '/settings/admin/metadata',
  },
  spines: {
    name: 'Spine generation',
    component: SettingsAdminSpines,
    icon: 'lucide:sparkles',
    path: '/settings/admin/spines',
  },
  kindle: {
    name: 'Kindle',
    component: SettingsAdminKindle,
    icon: 'lucide:send',
    path: '/settings/admin/kindle',
  },
  users: {
    name: 'Users',
    component: SettingsAdminUsers,
    icon: 'lucide:users',
    path: '/settings/admin/users',
  },
  backups: {
    name: 'Backups',
    component: SettingsAdminBackups,
    icon: 'lucide:database-backup',
    path: '/settings/admin/backups',
  },
  logs: {
    name: 'Logs',
    component: SettingsAdminLogs,
    icon: 'lucide:scroll-text',
    path: '/settings/admin/logs',
  },
};
</script>

<template>
  <div
    class="flex flex-col items-center h-full overflow-hidden w-screen max-w-screen pt-0!"
  >
    <div
      class="flex justify-start sm:justify-center overflow-x-auto shrink-0 gap-4 px-4 py-2 border-b border-(--contrast-border-color) w-screen bg-(--sub-alt-color)"
    >
      <SettingsTabBarItem
        v-for="[tabKey, tab] in Object.entries(tabs)"
        :key="tab.name"
        :is-active-tab="currentPageName === tabKey"
        :icon="tab.icon"
        :path="tab.path"
        :label="tab.name"
      />
    </div>
    <div class="flex flex-col items-center w-full h-full overflow-y-auto">
      <component
        :is="
          currentPageName
            ? tabs[currentPageName]?.component
            : tabs.users?.component
        "
        class="justify-center w-full max-w-225 pt-4"
      />
    </div>
  </div>
</template>
