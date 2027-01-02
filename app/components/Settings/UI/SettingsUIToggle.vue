<script setup lang="ts">
const model = defineModel<boolean>();

defineProps<{
  title?: string;
  /** Accessible name for the switch when the toggle shows no title. */
  label?: string;
  disabled?: boolean;
}>();

function toggle() {
  model.value = !model.value;
}
</script>

<template>
  <div
    class="w-full grid grid-cols-[1fr_min-content] items-center gap-x-3 gap-y-0.5 mb-4"
  >
    <div v-if="title" class="row-start-1 col-start-1 text-sm font-medium">
      {{ title }}
    </div>
    <button
      type="button"
      role="switch"
      :aria-label="title ?? label"
      :aria-checked="Boolean(model)"
      :disabled="disabled"
      class="ui-switch-track col-start-2 row-span-2"
      @click.stop="toggle"
    >
      <span class="ui-switch-thumb" aria-hidden="true" />
    </button>
  </div>
</template>
