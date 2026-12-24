<script setup lang="ts">
/** Buttons for the places that a jump, or going back from one, left. */
defineProps<{
  /** Such as "page 12" or "42%"; null when there is no place to go to. */
  back: string | null;
  forward: string | null;
}>();
const emit = defineEmits<{ back: []; forward: [] }>();
</script>

<template>
  <div v-if="back || forward" class="flex shrink-0 items-center">
    <button
      v-if="back"
      v-tooltip="`Back to ${back} (Backspace)`"
      type="button"
      class="reader-back"
      :aria-label="`Back to ${back}`"
      @click="emit('back')"
    >
      <Icon name="lucide:undo-2" class="text-sm" />
      <!-- A phone has no room for the words beside both buttons. -->
      <span :class="forward && 'max-sm:hidden'">Back to {{ back }}</span>
    </button>
    <button
      v-if="forward"
      v-tooltip="`Forward to ${forward} (Shift+Backspace)`"
      type="button"
      class="reader-back"
      :aria-label="`Forward to ${forward}`"
      @click="emit('forward')"
    >
      <template v-if="!back">Forward to {{ forward }}</template>
      <Icon name="lucide:redo-2" class="text-sm" />
    </button>
  </div>
</template>
