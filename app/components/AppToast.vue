<script setup lang="ts">
/**
 * One toast card in the region that `app.vue` places at the bottom of the
 * screen. The card shows while `toastKey` is set; a new key replays the
 * enter transition.
 */
defineProps<{ toastKey: number | null }>();

const emit = defineEmits<{
  (e: 'hold' | 'release'): void;
}>();
</script>

<template>
  <Transition
    enter-from-class="opacity-0 translate-y-2"
    enter-active-class="transition duration-200"
    leave-to-class="opacity-0 translate-y-2"
    leave-active-class="transition duration-150"
  >
    <div
      v-if="toastKey !== null"
      :key="toastKey"
      role="status"
      class="pointer-events-auto flex flex-wrap items-center gap-x-3 gap-y-1 max-w-[min(36rem,100%)] px-4 py-2.5 rounded-lg border border-(--contrast-border-color) bg-(--bg-color) text-(--contrast-text-color) shadow-lg"
      @mouseenter="emit('hold')"
      @mouseleave="emit('release')"
      @focusin="emit('hold')"
      @focusout="emit('release')"
    >
      <slot />
    </div>
  </Transition>
</template>
