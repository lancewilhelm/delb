<script setup lang="ts">
import { computed } from 'vue';
import SegmentedOptions from '~/components/ui/SegmentedOptions.vue';
import UiCheckbox from '~/components/ui/UiCheckbox.vue';
import UiPopover from '~/components/ui/UiPopover.vue';
import { BOOK_ORDERS } from '~~/shared/bookshelf-order';
import {
  parseAutomaticView,
  presetOf,
  SHELF_GROUPS,
  SHELF_SPACINGS,
  VIEW_PRESETS,
  type AutomaticView,
} from '~~/shared/bookshelf-views';

/** The automatic view, or null for the custom arrangement. */
const view = defineModel<AutomaticView | null>({ required: true });
defineProps<{ canEdit: boolean }>();
const emit = defineEmits<{ 'use-as-custom': [] }>();

const current = computed(() => {
  if (!view.value) return { id: 'custom', label: 'Custom' };
  return presetOf(view.value) ?? { id: '', label: 'Automatic' };
});
const spacings = SHELF_SPACINGS.map(({ id, label }) => ({ value: id, label }));
function change(part: Record<string, unknown>) {
  view.value = parseAutomaticView({ ...view.value, ...part });
}
function onSelect(key: 'group' | 'order', event: Event) {
  if (event.target instanceof HTMLSelectElement)
    change({ [key]: event.target.value });
}
</script>

<template>
  <UiPopover
    label="Bookshelf view"
    focus-selector="[aria-pressed='true']"
    panel-class="ui-sheet view-panel"
  >
    <template #trigger="{ open, toggle, panelId }">
      <button
        type="button"
        class="view-trigger"
        :aria-label="`Bookshelf view: ${current.label}`"
        title="Change how the books are arranged"
        :aria-expanded="open"
        :aria-controls="open ? panelId : undefined"
        aria-haspopup="dialog"
        @click="toggle"
      >
        {{ current.label }}
        <Icon name="lucide:chevron-down" aria-hidden="true" />
      </button>
    </template>
    <template #default="{ close }">
      <div class="view-presets" role="group" aria-label="View">
        <button
          type="button"
          :aria-pressed="current.id === 'custom'"
          @click="view = null"
        >
          Custom
        </button>
        <button
          v-for="preset in VIEW_PRESETS"
          :key="preset.id"
          type="button"
          :aria-pressed="current.id === preset.id"
          @click="view = { ...preset.view }"
        >
          {{ preset.label }}
        </button>
      </div>
      <p v-if="!view" class="view-note">
        Custom is the arrangement made by hand. The other views place the books
        by rule and leave it as it is.
      </p>
      <template v-else>
        <label class="view-row"
          >Group by
          <select :value="view.group" @change="onSelect('group', $event)">
            <option
              v-for="group in SHELF_GROUPS"
              :key="group.id"
              :value="group.id"
            >
              {{ group.label }}
            </option>
          </select>
        </label>
        <label class="view-row"
          >Order by
          <select :value="view.order" @change="onSelect('order', $event)">
            <option
              v-for="order in BOOK_ORDERS"
              :key="order.id"
              :value="order.id"
            >
              {{ order.label }}
            </option>
          </select>
        </label>
        <SegmentedOptions
          label="Spacing"
          :selected="view.spacing"
          :options="spacings"
          @select="change({ spacing: $event })"
        />
        <template v-if="view.group !== 'none'">
          <UiCheckbox
            label="Start each group on a new shelf"
            :model-value="view.newShelf"
            @update:model-value="change({ newShelf: $event })"
          />
          <UiCheckbox
            label="Label the groups"
            :model-value="view.labels"
            @update:model-value="change({ labels: $event })"
          />
        </template>
        <p class="view-note">
          Only you see this view. Your choice does not change the custom
          arrangement.
        </p>
        <button
          v-if="canEdit"
          type="button"
          class="view-use"
          @click="
            close(true);
            emit('use-as-custom');
          "
        >
          Use as custom arrangement…
        </button>
      </template>
    </template>
  </UiPopover>
</template>

<style scoped>
.view-trigger {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 34px;
  padding: 6px 10px;
  border-radius: 8px;
  color: var(--contrast-main-color);
  font-size: 13px;
  white-space: nowrap;
  cursor: pointer;
}
.view-trigger:hover,
.view-trigger[aria-expanded='true'] {
  background: color-mix(in srgb, var(--sub-color) 25%, transparent);
}
:deep(.view-panel) {
  position: absolute;
  z-index: 50;
  left: 0;
  display: grid;
  gap: 12px;
  width: 280px;
  max-height: 65vh;
  margin-top: 6px;
  padding: 12px;
  overflow-y: auto;
  color: var(--contrast-text-color);
  font-size: 13px;
}
.view-presets {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
}
.view-presets button,
.view-use,
.view-row select {
  min-height: 34px;
  padding: 5px 10px;
  border: 1px solid
    color-mix(in srgb, var(--contrast-border-color) 60%, transparent);
  border-radius: 8px;
  background: var(--bg-color);
  color: inherit;
  cursor: pointer;
}
.view-presets button:hover,
.view-use:hover {
  background: color-mix(in srgb, var(--sub-color) 25%, transparent);
}
.view-presets button[aria-pressed='true'] {
  border-color: var(--contrast-main-color);
  background: var(--contrast-main-color);
  color: var(--bg-color);
  font-weight: 650;
}
:is(.view-trigger, .view-presets button, .view-use, select):focus-visible {
  outline: 2px solid var(--contrast-main-color);
  outline-offset: 2px;
}
.view-trigger:focus-visible {
  outline-offset: -2px;
}
.view-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}
.view-row select {
  width: 170px;
}
.view-note {
  font-size: 12px;
  line-height: 1.45;
}
</style>
