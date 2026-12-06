<script setup lang="ts">
defineProps<{ offsetIndicator?: boolean }>();
const checked = defineModel<boolean>({ required: true });
</script>

<template>
  <label class="flex gap-2.5 cursor-pointer min-w-0">
    <input
      v-model="checked"
      type="checkbox"
      class="sr-only ui-checkbox-input"
    />
    <span
      class="ui-checkbox-box"
      :class="{ 'mt-0.5': offsetIndicator }"
      aria-hidden="true"
    >
      <Icon v-if="checked" name="lucide:check" class="text-xs" />
    </span>
    <slot />
  </label>
</template>
