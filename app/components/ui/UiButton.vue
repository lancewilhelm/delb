<script setup lang="ts">
import { ref } from 'vue';

withDefaults(
  defineProps<{
    variant?: 'primary' | 'secondary' | 'quiet' | 'danger';
    size?: 'md' | 'sm';
    icon?: boolean;
    type?: 'button' | 'submit' | 'reset';
    disabled?: boolean;
  }>(),
  {
    variant: 'secondary',
    size: 'md',
    icon: false,
    type: 'button',
    disabled: false,
  },
);

const buttonRef = ref<HTMLButtonElement | null>(null);

defineExpose({
  focus: () => buttonRef.value?.focus(),
  el: buttonRef,
});
</script>

<template>
  <button
    ref="buttonRef"
    :type="type"
    :disabled="disabled"
    class="ui-btn"
    :class="[
      `ui-btn--${variant}`,
      size === 'sm' ? 'ui-btn--sm' : '',
      icon ? 'ui-btn--icon' : '',
    ]"
  >
    <slot />
  </button>
</template>
