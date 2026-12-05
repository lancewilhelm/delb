<script setup lang="ts">
import { nextTick, ref, useId, watch } from 'vue';
import { useDismissibleLayer } from '~/composables/useDismissibleLayer';
import { getFocusableElements } from '~/utils/focusable';

const open = defineModel<boolean>('open', { default: false });

const props = withDefaults(
  defineProps<{
    label: string;
    align?: 'left' | 'right';
    panelClass?: string;
    wrapperClass?: string;
    focusSelector?: string;
  }>(),
  {
    align: 'right',
    panelClass: '',
    wrapperClass: 'relative',
    focusSelector: undefined,
  },
);

const rootRef = ref<HTMLElement | null>(null);
const panelRef = ref<HTMLElement | null>(null);
const panelId = useId();

function focusTrigger() {
  rootRef.value
    ?.querySelector<HTMLElement>('button:not([disabled]), [tabindex="0"]')
    ?.focus();
}

function close(restoreFocus = false) {
  open.value = false;
  if (restoreFocus) focusTrigger();
}

function toggle() {
  open.value = !open.value;
}

watch(open, async (isOpen) => {
  if (!isOpen) return;
  await nextTick();
  if (!open.value || !panelRef.value) return;
  if (props.focusSelector) {
    const target = panelRef.value.querySelector<HTMLElement>(
      props.focusSelector,
    );
    if (target) {
      target.focus();
      return;
    }
  }
  getFocusableElements(panelRef.value)[0]?.focus();
});

useDismissibleLayer({
  open,
  containers: [rootRef, panelRef],
  onDismiss: (reason) => close(reason === 'escape'),
});

defineExpose({ open, close, toggle, panelRef });
</script>

<template>
  <div ref="rootRef" :class="wrapperClass">
    <slot
      name="trigger"
      :open="open"
      :toggle="toggle"
      :close="close"
      :panel-id="panelId"
    />

    <div
      v-if="open"
      :id="panelId"
      ref="panelRef"
      role="dialog"
      :aria-label="label"
      :class="[
        panelClass ||
          `absolute ${align === 'left' ? 'left-0' : 'right-0'} mt-1 border border-(--contrast-border-color) bg-(--bg-color) rounded-md shadow-lg z-50`,
      ]"
    >
      <slot :close="close" />
    </div>
  </div>
</template>
