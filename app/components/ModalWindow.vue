<script setup lang="ts">
import { ref } from 'vue';
import { useDialogFocus } from '~/composables/useDialogFocus';

type Props = {
  open: boolean;
  widthFull?: boolean;
  padded?: boolean;
  /** A tall window of a fixed size: edge to edge on phones, 760px wide above. */
  sheet?: boolean;
  role?: 'dialog' | 'alertdialog';
  ariaLabel?: string;
  ariaLabelledby?: string;
  ariaDescribedby?: string;
  initialFocus?: HTMLElement | null | (() => HTMLElement | null | undefined);
};

const props = withDefaults(defineProps<Props>(), {
  widthFull: false,
  padded: true,
  sheet: false,
  role: 'dialog',
  ariaLabel: undefined,
  ariaLabelledby: undefined,
  ariaDescribedby: undefined,
  initialFocus: undefined,
});

const emit = defineEmits(['close']);
const panelRef = ref<HTMLElement | null>(null);

const { onKeydown } = useDialogFocus({
  open: () => props.open,
  container: panelRef,
  onEscape: () => emit('close'),
  initialFocus: () =>
    typeof props.initialFocus === 'function'
      ? props.initialFocus()
      : props.initialFocus,
});

let closeOnPointerUp = false;

function onBackdropPointerDown(event: PointerEvent) {
  closeOnPointerUp = event.target === event.currentTarget;
}

function onBackdropClick() {
  if (closeOnPointerUp) {
    emit('close');
  }
  closeOnPointerUp = false;
}
</script>

<template>
  <Teleport to="body">
    <div
      v-if="open"
      class="fixed top-0 left-0 w-full h-full bg-(--ui-scrim) flex justify-center z-150"
      :class="sheet ? 'items-end sm:items-center' : 'items-center'"
      @pointerdown="onBackdropPointerDown"
      @click="onBackdropClick"
    >
      <div
        ref="panelRef"
        tabindex="-1"
        :role="role"
        aria-modal="true"
        :aria-label="ariaLabel"
        :aria-labelledby="ariaLabelledby"
        :aria-describedby="ariaDescribedby"
        class="ui-sheet overflow-hidden focus:outline-none"
        :class="[
          sheet
            ? 'w-full h-[calc(var(--viewport-height)-var(--top-inset)-0.5rem)] rounded-b-none rounded-t-2xl sm:m-6 sm:w-190 sm:h-[min(47rem,calc(var(--viewport-height)-3rem))] sm:rounded-xl'
            : 'm-4 md:max-w-[80%] lg:max-w-[60%]',
          widthFull ? 'w-full' : '',
          padded ? 'p-4' : '',
        ]"
        @keydown="onKeydown"
        @click.stop
      >
        <slot />
      </div>
    </div>
  </Teleport>
</template>
