<script setup lang="ts">
import UiCheckbox from '~/components/ui/UiCheckbox.vue';

defineProps<{ offsetIndicator?: boolean }>();
const checked = defineModel<boolean>({ required: true });
</script>

<template>
  <UiCheckbox
    v-model="checked"
    :class="offsetIndicator ? 'items-start!' : undefined"
  >
    <slot />
  </UiCheckbox>
</template>
