<script setup lang="ts">
import { ref } from 'vue';
import { useDialogFocus } from '~/composables/useDialogFocus';

const props = withDefaults(
  defineProps<{
    open: boolean;
    label: string;
    /** The size and surface of the panel. */
    panelClass?: string;
  }>(),
  {
    panelClass:
      'backdrop-blur-lg bg-(--bg-color)/80 w-180 h-150 max-h-[calc(100dvh-2rem)] m-4 md:max-w-[80%] lg:max-w-[60%] rounded-lg shadow-lg border border-(--contrast-border-color)',
  },
);
const emit = defineEmits<{ close: [] }>();
const dialog = ref<HTMLElement | null>(null);

const { onKeydown } = useDialogFocus({
  open: () => props.open,
  container: dialog,
  onEscape: () => emit('close'),
});
</script>

<template>
  <Teleport to="body">
    <div
      v-if="open"
      class="fixed top-0 left-0 w-full h-full flex items-center justify-center z-5000 bg-black/20"
      @click="emit('close')"
    >
      <div
        ref="dialog"
        tabindex="-1"
        role="dialog"
        aria-modal="true"
        :aria-label="label"
        class="search-dialog-panel flex flex-col overflow-hidden focus:outline-none"
        :class="panelClass"
        @keydown="onKeydown"
        @click.stop
      >
        <slot />
      </div>
    </div>
  </Teleport>
</template>

<style>
[data-kindle] .search-dialog-panel {
  background: var(--bg-color);
  backdrop-filter: none;
}
@supports not (height: 100dvh) {
  [data-kindle] .search-dialog-panel {
    max-height: calc(100vh - 2rem);
  }
}
</style>
