<script setup lang="ts">
const model = defineModel<boolean>({ default: false });

withDefaults(
  defineProps<{
    label?: string;
    disabled?: boolean;
  }>(),
  {
    label: undefined,
    disabled: false,
  },
);
</script>

<template>
  <label
    class="flex items-center gap-2.5 select-none min-w-0"
    :class="disabled ? 'cursor-not-allowed opacity-70' : 'cursor-pointer'"
  >
    <input
      v-model="model"
      type="checkbox"
      :disabled="disabled"
      class="sr-only ui-checkbox-input"
    />
    <span class="ui-checkbox-box" aria-hidden="true">
      <Icon v-if="model" name="lucide:check" class="text-xs" />
    </span>
    <span v-if="label || $slots.default" class="grid gap-0.5 min-w-0 flex-1">
      <span class="text-sm leading-snug">
        <slot>{{ label }}</slot>
      </span>
    </span>
  </label>
</template>
