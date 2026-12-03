<script setup lang="ts">
defineProps<{ offsetIndicator?: boolean }>();
const checked = defineModel<boolean>({ required: true });
</script>

<template>
  <label class="flex gap-2 cursor-pointer">
    <input v-model="checked" type="checkbox" class="peer sr-only" />
    <span
      class="h-4 w-4 border border-(--contrast-border-color) rounded transition peer-checked:bg-(--main-color) cursor-pointer shrink-0"
      :class="{ 'mt-0.5': offsetIndicator }"
    ></span>
    <slot />
  </label>
</template>
