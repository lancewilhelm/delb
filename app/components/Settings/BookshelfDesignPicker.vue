<script setup lang="ts">
import '~/assets/css/bookcase.css';
import {
  BOOKSHELF_DESIGNS,
  type BookshelfDesign,
  type BookshelfStyle,
} from '~/stores/userSettings';
import { bookshelfVariables } from '~/utils/bookshelfStyle';

defineProps<{ current: BookshelfStyle }>();
const emit = defineEmits<{ select: [design: BookshelfDesign] }>();

const labels: Record<BookshelfDesign, string> = {
  classic: 'Classic',
  traditional: 'Traditional',
  modern: 'Modern',
  industrial: 'Industrial',
  floating: 'Floating',
};
// Invented books for the previews: width, height, and color.
const shelves = [
  [
    [15, 52, '#7d4f43'],
    [12, 46, '#4f5d6b'],
    [18, 55, '#3f5f4b'],
    [13, 49, '#7a5c33'],
    [14, 53, '#41597a'],
  ],
  [
    [16, 50, '#3f5f4b'],
    [12, 54, '#7a5c33'],
    [15, 45, '#41597a'],
  ],
] as const;
</script>

<template>
  <div class="design-picker" role="group" aria-label="Bookcase design">
    <button
      v-for="design in BOOKSHELF_DESIGNS"
      :key="design"
      type="button"
      :aria-pressed="current.design === design"
      @click="emit('select', design)"
    >
      <span
        class="design-preview"
        aria-hidden="true"
        :data-shelf-design="design"
        :style="bookshelfVariables(current)"
      >
        <span
          v-for="(books, index) in shelves"
          :key="index"
          class="shelf-viewport"
        >
          <span class="shelf-canvas">
            <span
              v-for="[width, height, color] in books"
              :key="color"
              class="design-book"
              :style="{
                width: `${width}px`,
                height: `${height}px`,
                background: color,
              }"
            />
          </span>
        </span>
      </span>
      {{ labels[design] }}
    </button>
  </div>
</template>

<style scoped>
.design-picker {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(112px, 1fr));
  gap: 8px;
}
.design-picker button {
  display: grid;
  justify-items: center;
  gap: 8px;
  padding: 8px 4px;
  border: 1px solid
    color-mix(in srgb, var(--contrast-border-color) 45%, transparent);
  border-radius: 8px;
  color: var(--contrast-text-color);
  font-size: 12px;
  cursor: pointer;
}
.design-picker button:hover {
  background: color-mix(in srgb, var(--sub-color) 12%, transparent);
}
.design-picker button[aria-pressed='true'] {
  border-color: var(--contrast-main-color);
  box-shadow: inset 0 0 0 1px var(--contrast-main-color);
  color: var(--contrast-main-color);
  font-weight: 650;
}
.design-picker button:focus-visible {
  outline: 2px solid var(--contrast-main-color);
  outline-offset: 2px;
}
/* The bookcase is drawn at its real size and then made smaller. */
.design-preview {
  display: block;
  width: 110px;
  height: 148px;
  margin: 17px -16px -27px;
  transform: scale(0.72);
  transform-origin: top center;
}
.shelf-viewport {
  position: relative;
  display: block;
  height: 74px;
}
.shelf-canvas {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: flex-end;
  padding: 0 2px 14px;
}
.design-book {
  position: relative;
  border-radius: 2px 2px 0 0;
  box-shadow:
    inset 2px 0 2px #ffffff26,
    inset -2px 0 3px #0003;
}
</style>
