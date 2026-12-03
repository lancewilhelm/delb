<script setup lang="ts" generic="Value extends string">
defineProps<{
  label: string;
  selected: Value;
  options: readonly { value: Value; label: string }[];
}>();

const emit = defineEmits<{ select: [value: Value] }>();
</script>

<template>
  <div class="segmented-options" role="group" :aria-label="label">
    <button
      v-for="option in options"
      :key="option.value"
      type="button"
      :aria-pressed="selected === option.value"
      @click="emit('select', option.value)"
    >
      {{ option.label }}
    </button>
  </div>
</template>
