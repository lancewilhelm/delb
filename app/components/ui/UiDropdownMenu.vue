<script setup lang="ts">
import { nextTick, ref, useId, watch } from 'vue';
import { useDismissibleLayer } from '~/composables/useDismissibleLayer';
import {
  focusMenuItem,
  handleMenuKeydown,
} from '~/composables/useMenuKeyboard';

const open = defineModel<boolean>('open', { default: false });

const props = withDefaults(
  defineProps<{
    label?: string;
    align?: 'left' | 'right';
    panelClass?: string;
    wrapperClass?: string;
    focusCheckedFirst?: boolean;
    menuRole?: 'menu' | 'none';
  }>(),
  {
    label: undefined,
    align: 'right',
    panelClass: '',
    wrapperClass: 'relative',
    focusCheckedFirst: false,
    menuRole: 'menu',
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

function openMenu() {
  open.value = true;
}

function toggle() {
  if (open.value) close(false);
  else openMenu();
}

watch(open, async (isOpen) => {
  if (!isOpen) return;
  await nextTick();
  if (!open.value || !panelRef.value) return;
  const active =
    typeof document !== 'undefined' ? document.activeElement : null;
  if (active && panelRef.value.contains(active)) return;
  focusMenuItem(
    panelRef.value,
    props.focusCheckedFirst ? 'checked-or-first' : 'first',
  );
});

useDismissibleLayer({
  open,
  containers: [rootRef, panelRef],
  onDismiss: (reason) => close(reason === 'escape'),
});

function onPanelKeydown(event: KeyboardEvent) {
  handleMenuKeydown(event, panelRef.value, { onClose: close });
}

defineExpose({ open, close, openMenu, toggle, panelRef });
</script>

<template>
  <div ref="rootRef" :class="wrapperClass">
    <slot
      name="trigger"
      :open="open"
      :toggle="toggle"
      :open-menu="openMenu"
      :close="close"
      :panel-id="panelId"
    />

    <div
      v-if="open"
      :id="panelId"
      ref="panelRef"
      :role="menuRole === 'menu' ? 'menu' : undefined"
      :aria-label="label"
      :class="[
        panelClass ||
          `absolute ${align === 'left' ? 'left-0' : 'right-0'} mt-1 border border-(--contrast-border-color) bg-(--bg-color) rounded-md shadow-lg z-50 overflow-hidden`,
      ]"
      @keydown="onPanelKeydown"
    >
      <slot :close="close" />
    </div>
  </div>
</template>
