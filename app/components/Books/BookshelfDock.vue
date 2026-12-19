<script setup lang="ts">
import { BOOK_ORDERS, type BookOrder } from '~~/shared/bookshelf-order';

export type DockSelection = {
  count: number;
  /** The title of the only selected book. */
  title: string | null;
  size: string | null;
  gather: { label: string; ids: string[] } | null;
  allFlat: boolean;
  stacked: boolean;
  canResize: boolean;
};
defineProps<{ selection: DockSelection | null; adding: boolean }>();
const emit = defineEmits<{
  gather: [];
  order: [order: BookOrder];
  'lay-flat': [];
  'stand-up': [];
  shift: [delta: number];
  'select-shelf': [];
  'toggle-adding': [];
  clear: [];
}>();
function onOrder(event: Event) {
  const select = event.target;
  if (!(select instanceof HTMLSelectElement)) return;
  const order = BOOK_ORDERS.find(({ id }) => id === select.value);
  select.value = '';
  if (order) emit('order', order.id);
}
</script>

<template>
  <div class="dock" role="group" aria-label="Arrange books">
    <p v-if="!selection" class="dock-hint">
      <span
        >Select a book to move, resize, or gather it.
        <span class="with-mouse"
          >Drag across empty space to select several.</span
        ></span
      >
    </p>
    <div v-else class="dock-tools" role="group" aria-label="Book options">
      <strong class="dock-title">{{
        selection.title ?? `${selection.count} books`
      }}</strong>
      <span v-if="selection.size" class="dock-size">{{ selection.size }}</span>
      <button
        v-if="selection.gather"
        type="button"
        class="primary"
        @click="emit('gather')"
      >
        {{ selection.gather.label }}
      </button>
      <select
        v-if="selection.count > 1"
        aria-label="Put the selected books in order"
        @change="onOrder"
      >
        <option value="">Put in order…</option>
        <option v-for="order in BOOK_ORDERS" :key="order.id" :value="order.id">
          {{ order.label }}
        </option>
      </select>
      <button v-if="!selection.allFlat" type="button" @click="emit('lay-flat')">
        Lay flat
      </button>
      <button v-else type="button" @click="emit('stand-up')">Stand up</button>
      <span
        v-if="selection.stacked"
        class="dock-shift"
        role="group"
        aria-label="Shift this book in its stack"
      >
        <button type="button" @click="emit('shift', -5)">Left</button>
        <button type="button" @click="emit('shift', 5)">Right</button>
      </span>
      <button type="button" @click="emit('select-shelf')">Select shelf</button>
      <button
        type="button"
        :aria-pressed="adding"
        title="Select more books without holding a key"
        @click="emit('toggle-adding')"
      >
        Select more
      </button>
      <span v-if="!selection.canResize" class="dock-size"
        >Only an Editor or Admin can change its size.</span
      >
      <button
        type="button"
        class="dock-close"
        aria-label="Close book options"
        @click="emit('clear')"
      >
        <Icon name="lucide:x" aria-hidden="true" />
      </button>
    </div>
  </div>
</template>

<style scoped>
.dock {
  flex: none;
  height: 52px;
  border-top: 1px solid var(--contrast-border-color);
  overflow-x: auto;
  scrollbar-width: thin;
  color: var(--contrast-text-color);
  font-size: 13px;
}
.dock-tools {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: max-content;
  height: 100%;
  padding: 0 8px;
}
.dock-hint {
  display: grid;
  place-items: center;
  height: 100%;
  padding: 0 12px;
  text-align: center;
  text-wrap: balance;
}
@media (hover: none) {
  .with-mouse {
    display: none;
  }
}
.dock-title {
  max-width: 220px;
  margin-right: 4px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.dock-size {
  margin-right: 4px;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.dock button,
.dock select {
  min-height: 34px;
  padding: 5px 11px;
  border: 1px solid transparent;
  border-radius: 8px;
  background: transparent;
  color: inherit;
  white-space: nowrap;
  cursor: pointer;
}
.dock select {
  border-color: color-mix(
    in srgb,
    var(--contrast-border-color) 60%,
    transparent
  );
  background: var(--bg-color);
}
.dock button:hover,
.dock button[aria-pressed='true'] {
  background: color-mix(in srgb, var(--sub-color) 25%, transparent);
}
.dock button.primary {
  background: var(--contrast-main-color);
  color: var(--bg-color);
  font-weight: 650;
}
.dock button.primary:hover {
  background: color-mix(
    in srgb,
    var(--contrast-main-color) 85%,
    var(--bg-color)
  );
}
.dock :is(button, select):focus-visible {
  outline: 2px solid var(--contrast-main-color);
  outline-offset: -2px;
}
.dock-shift {
  display: inline-flex;
}
.dock-tools .dock-close {
  display: inline-grid;
  place-items: center;
  margin-left: auto;
  padding: 5px 9px;
}
</style>
