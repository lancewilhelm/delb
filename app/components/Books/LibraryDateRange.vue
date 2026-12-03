<script setup lang="ts">
import UiDateInput from '~/components/ui/UiDateInput.vue';

defineProps<{ label: string }>();
const start = defineModel<string>('start', { required: true });
const end = defineModel<string>('end', { required: true });
const inputClass =
  'min-w-0 flex-1 px-2 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color) text-sm';
</script>

<template>
  <div class="grid grid-cols-2 gap-2">
    <div class="space-y-1">
      <div class="text-xs opacity-70">Start</div>
      <UiDateInput
        v-model="start"
        :aria-label="label + ' on or after'"
        :input-class="inputClass"
      />
    </div>
    <div class="space-y-1">
      <div class="text-xs opacity-70">End</div>
      <UiDateInput
        v-model="end"
        :aria-label="label + ' on or before'"
        :input-class="inputClass"
      />
    </div>
  </div>
</template>
