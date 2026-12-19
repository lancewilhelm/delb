<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import UiCheckbox from '~/components/ui/UiCheckbox.vue';
import UiPopover from '~/components/ui/UiPopover.vue';
import { SHELF_MAX_HEIGHT, SHELF_MAX_WIDTH } from '~~/shared/bookshelf';
import type { BookcaseSetup, BookcaseShape } from '~~/shared/bookshelf-setup';

/** The setup that the bookshelf previews, or null before the first change. */
const setup = defineModel<BookcaseSetup | null>({ required: true });
const props = defineProps<{
  current: BookcaseShape;
  smallest: { height: number; width: number };
  bookcases: number;
  planned: number | null;
}>();
const emit = defineEmits<{ add: []; apply: [] }>();

const open = ref(false);
const shown = computed(() => setup.value ?? { ...props.current, fill: true });
const sliders = computed(() => [
  {
    key: 'shelves' as const,
    label: 'Shelves in each bookcase',
    min: 1,
    max: Math.max(12, props.current.shelves),
    unit: '',
  },
  {
    key: 'height' as const,
    label: 'Shelf height',
    min: props.smallest.height,
    max: SHELF_MAX_HEIGHT,
    unit: ' mm',
  },
  {
    key: 'width' as const,
    label: 'Bookcase width',
    min: props.smallest.width,
    max: SHELF_MAX_WIDTH,
    unit: ' mm',
  },
]);
const amount = (count: number) => `${count} bookcase${count === 1 ? '' : 's'}`;
const summary = computed(() => {
  if (props.planned === null) return `${amount(props.bookcases)} now.`;
  return props.planned === props.bookcases
    ? `Still ${amount(props.planned)}.`
    : `${amount(props.planned)} instead of ${props.bookcases}.`;
});
function change(part: Partial<BookcaseSetup>) {
  setup.value = { ...shown.value, ...part };
}
function onSlide(key: keyof BookcaseShape, event: Event) {
  if (event.target instanceof HTMLInputElement)
    change({ [key]: Number(event.target.value) });
}
// Closing the panel in any way other than Apply cancels the preview.
watch(open, (isOpen) => {
  if (!isOpen) setup.value = null;
});
</script>

<template>
  <UiPopover
    v-model:open="open"
    label="Set up bookcases"
    focus-selector="input"
    panel-class="ui-sheet setup-panel"
  >
    <template #trigger="{ toggle, panelId }">
      <button
        type="button"
        class="setup-trigger"
        aria-label="Set up bookcases"
        title="Set up bookcases"
        :aria-expanded="open"
        :aria-controls="open ? panelId : undefined"
        aria-haspopup="dialog"
        @click="toggle"
      >
        <Icon name="lucide:rows-3" aria-hidden="true" />
        <span>Bookcases</span>
      </button>
    </template>
    <template #default="{ close }">
      <strong>All bookcases</strong>
      <label v-for="slider in sliders" :key="slider.key" class="setup-slider">
        <span
          >{{ slider.label }}
          <output>{{ shown[slider.key] }}{{ slider.unit }}</output></span
        >
        <input
          type="range"
          :min="slider.min"
          :max="slider.max"
          :value="shown[slider.key]"
          @input="onSlide(slider.key, $event)"
        />
      </label>
      <UiCheckbox
        label="Fill each shelf"
        :model-value="shown.fill"
        @update:model-value="change({ fill: $event })"
      />
      <p class="setup-note">
        {{
          shown.fill
            ? 'Books keep their order and move together to close the gaps.'
            : 'The books on each shelf stay together, with their gaps.'
        }}
      </p>
      <p class="setup-summary" role="status">{{ summary }}</p>
      <div class="setup-actions">
        <button
          type="button"
          class="primary"
          :disabled="!setup"
          @click="
            emit('apply');
            close(true);
          "
        >
          Apply
        </button>
        <button type="button" @click="close(true)">Cancel</button>
      </div>
      <button
        type="button"
        class="setup-add"
        @click="
          close(true);
          emit('add');
        "
      >
        <Icon name="lucide:plus" aria-hidden="true" /> Add bookcase
      </button>
    </template>
  </UiPopover>
</template>

<style scoped>
.setup-trigger {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 34px;
  padding: 6px 10px;
  border-radius: 8px;
  color: var(--contrast-main-color);
  font-size: 13px;
  cursor: pointer;
}
.setup-trigger:hover,
.setup-trigger[aria-expanded='true'] {
  background: color-mix(in srgb, var(--sub-color) 25%, transparent);
}
:deep(.setup-panel) {
  position: absolute;
  z-index: 50;
  left: 0;
  display: grid;
  gap: 12px;
  width: 280px;
  max-height: 65vh;
  margin-top: 6px;
  padding: 14px;
  overflow-y: auto;
  color: var(--contrast-text-color);
  font-size: 13px;
}
.setup-slider {
  display: grid;
  gap: 4px;
}
.setup-slider > span {
  display: flex;
  justify-content: space-between;
}
output {
  font-variant-numeric: tabular-nums;
}
input[type='range'] {
  width: 100%;
  accent-color: var(--contrast-main-color);
}
.setup-note {
  margin-top: -6px;
  font-size: 12px;
  line-height: 1.45;
}
.setup-summary {
  font-weight: 650;
}
.setup-actions {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
}
.setup-actions button,
.setup-add {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-height: 34px;
  padding: 5px 10px;
  border: 1px solid
    color-mix(in srgb, var(--contrast-border-color) 60%, transparent);
  border-radius: 8px;
  color: inherit;
  cursor: pointer;
}
.setup-actions .primary {
  background: var(--contrast-main-color);
  color: var(--bg-color);
  font-weight: 650;
}
button:disabled {
  opacity: 0.4;
  cursor: default;
}
:is(button, input):focus-visible {
  outline: 2px solid var(--contrast-main-color);
  outline-offset: 2px;
}
.setup-trigger:focus-visible {
  outline-offset: -2px;
}
@media (max-width: 600px) {
  .setup-trigger span {
    display: none;
  }
  /* At the bottom, the panel leaves the top of the preview visible. */
  :deep(.setup-panel) {
    position: fixed;
    right: 8px;
    bottom: 8px;
    left: 8px;
    width: auto;
    margin: 0;
  }
}
</style>
