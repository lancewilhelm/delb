<script setup lang="ts">
defineProps<{ label: string; min: number; max: number }>();
const value = defineModel<number>({ required: true });
</script>

<template>
  <div class="space-y-1">
    <div class="text-sm">{{ label }}</div>
    <div class="flex items-center gap-2">
      <input
        v-model.number="value"
        :aria-label="label"
        type="range"
        :min="min"
        :max="max"
        step="1"
        class="slider w-full!"
      />
      <span class="w-10 text-right">{{ value }}%</span>
    </div>
  </div>
</template>
