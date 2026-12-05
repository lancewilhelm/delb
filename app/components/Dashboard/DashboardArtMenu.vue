<script setup lang="ts" generic="T extends string">
import { ref } from 'vue';
import UiDropdownMenu from '~/components/ui/UiDropdownMenu.vue';

const props = defineProps<{
  label: string;
  options: readonly { value: T; label: string }[];
  value: T;
  resettable?: boolean;
  canReset?: boolean;
}>();

const emit = defineEmits<{ (e: 'choose', value: T | null): void }>();
const open = ref(false);

function choose(value: T | null, close: (restoreFocus?: boolean) => void) {
  emit('choose', value);
  close(true);
}
</script>

<template>
  <UiDropdownMenu
    v-model:open="open"
    :label="props.label"
    focus-checked-first
    :wrapper-class="open ? 'art-menu is-open' : 'art-menu'"
    panel-class="art-menu-list"
  >
    <template #trigger="{ toggle, panelId }">
      <button
        type="button"
        class="art-menu-trigger"
        aria-haspopup="menu"
        :aria-expanded="open"
        :aria-controls="open ? panelId : undefined"
        :aria-label="props.label"
        @click="toggle"
      >
        <Icon name="lucide:ellipsis" />
      </button>
    </template>

    <template #default="{ close }">
      <div class="art-menu-head" aria-hidden="true">Card art</div>
      <button
        v-for="option in options"
        :key="option.value"
        type="button"
        role="menuitemradio"
        :aria-checked="option.value === value"
        @click="choose(option.value, close)"
      >
        {{ option.label }}
        <Icon v-if="option.value === value" name="lucide:check" />
      </button>
      <template v-if="resettable">
        <div class="art-menu-sep" role="separator"></div>
        <button
          type="button"
          role="menuitem"
          :disabled="!canReset"
          @click="choose(null, close)"
        >
          Use default
        </button>
      </template>
    </template>
  </UiDropdownMenu>
</template>

<style scoped>
.art-menu {
  position: absolute;
  top: 8px;
  right: 8px;
  z-index: 5;
}
.art-menu-trigger {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 50%;
  color: var(--contrast-text-color);
  background: color-mix(in srgb, var(--bg-color) 78%, transparent);
  backdrop-filter: blur(6px);
  transition: opacity 0.15s;
}
.art-menu.is-open .art-menu-trigger {
  box-shadow: 0 0 0 2px var(--main-color);
}
.art-menu-trigger:focus-visible {
  outline: 2px solid var(--main-color);
  outline-offset: 2px;
}
:deep(.art-menu-list) {
  position: absolute;
  top: 34px;
  right: -4px;
  z-index: 30;
  width: 176px;
  padding: 5px;
  border-radius: 10px;
  background: var(--sub-alt-color);
  border: 1px solid color-mix(in srgb, var(--sub-color) 60%, transparent);
  box-shadow: 0 14px 34px rgb(0 0 0 / 0.35);
  color: var(--contrast-text-color);
}
.art-menu-head {
  padding: 6px 8px 4px;
  font-size: 10.5px;
  letter-spacing: 0.08em;
  text-transform: uppercase;
  color: var(--contrast-sub-color);
}
:deep(.art-menu-list) button {
  display: flex;
  width: 100%;
  align-items: center;
  justify-content: space-between;
  padding: 6px 8px;
  border-radius: 6px;
  font-size: 13px;
  text-align: left;
  color: inherit;
}
:deep(.art-menu-list) button:hover:not(:disabled),
:deep(.art-menu-list) button:focus-visible {
  background: color-mix(in srgb, var(--sub-color) 22%, transparent);
  outline: none;
}
:deep(.art-menu-list) button[aria-checked='true'] {
  font-weight: 600;
}
:deep(.art-menu-list) button:disabled {
  opacity: 0.5;
  cursor: default;
}
.art-menu-sep {
  height: 1px;
  margin: 4px 2px;
  background: color-mix(in srgb, var(--sub-color) 32%, transparent);
}
</style>
