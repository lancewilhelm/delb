<script setup lang="ts">
import ViewSelectorDropdown from '~/components/ViewSelectorDropdown.vue';
import { useNavigationLayout } from '~/composables/useNavigationLayout';

// The row of view tabs under the top bar. The sidebar lists the same views,
// so the row is left out in that layout.
defineProps<{ centered?: boolean }>();

const { sidebar } = useNavigationLayout();
</script>

<template>
  <div
    v-if="!sidebar"
    class="shrink-0 border-b border-(--contrast-border-color)"
    :class="centered ? 'px-4' : 'px-2'"
  >
    <div class="flex items-center" :class="{ 'justify-center': centered }">
      <ViewSelectorDropdown :class="{ 'justify-center': centered }" />
    </div>
  </div>
</template>
