<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import {
  pagesPerPixel,
  scrubSpeed,
  TAPE_PAGE_PX,
  tapePages,
  type ScrubSpeed,
} from '~/utils/pageScrub';

/** A slider for the whole book, and a tape below it with one tick per page. */
const props = defineProps<{
  value: number;
  max: number;
  label: string;
  disabled?: boolean;
}>();
const emit = defineEmits<{ change: [value: number] }>();

/** Half of the knob, which cannot pass the ends of the track. */
const KNOB_PX = 22;
const TAP_PX = 6;

/** The exact place while dragging. It can be between two pages. */
const position = ref(props.value);
const shown = computed(() => Math.round(position.value));
const speed = ref<ScrubSpeed | null>(null);
type Drag = {
  kind: 'slider' | 'tape';
  startX: number;
  x: number;
  moved: boolean;
};
let drag: Drag | null = null;

watch(
  () => props.value,
  (value) => {
    if (!drag && value !== shown.value) position.value = value;
  },
);

function moveTo(value: number) {
  const before = shown.value;
  position.value = Math.min(props.max, Math.max(0, value));
  if (shown.value !== before) emit('change', shown.value);
}

const boxOf = (event: PointerEvent) =>
  (event.currentTarget as HTMLElement).getBoundingClientRect();

function startDrag(kind: Drag['kind'], event: PointerEvent) {
  if (props.disabled || drag) return;
  (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
  drag = { kind, startX: event.clientX, x: event.clientX, moved: false };
  if (kind === 'tape') return;
  speed.value = 'normal';
  // Touching the knob must not move it. Touching the track brings it there.
  const box = boxOf(event);
  const travel = box.width - KNOB_PX * 2;
  const at = event.clientX - box.left - KNOB_PX;
  if (Math.abs(at - (position.value / props.max) * travel) > KNOB_PX * 1.5)
    moveTo((at / travel) * props.max);
}

function onMove(event: PointerEvent) {
  if (!drag) return;
  const dx = event.clientX - drag.x;
  drag.x = event.clientX;
  if (Math.abs(event.clientX - drag.startX) > TAP_PX) drag.moved = true;
  if (drag.kind === 'tape') {
    if (drag.moved) moveTo(position.value - dx / TAPE_PAGE_PX);
    return;
  }
  const box = boxOf(event);
  speed.value = scrubSpeed(event.clientY - box.bottom);
  const travel = box.width - KNOB_PX * 2;
  moveTo(position.value + dx * pagesPerPixel(speed.value, props.max, travel));
}

function endDrag(event: PointerEvent) {
  if (!drag) return;
  // A tap on the tape goes to the page under the finger.
  if (drag.kind === 'tape' && !drag.moved && event.type === 'pointerup') {
    const box = boxOf(event);
    const offset = event.clientX - box.left - box.width / 2;
    moveTo(shown.value + Math.round(offset / TAPE_PAGE_PX));
  }
  drag = null;
  speed.value = null;
  position.value = shown.value;
}

const pages = computed(() => tapePages(position.value, props.max));
const hint = computed(() => {
  if (speed.value === 'fine') return 'One at a time';
  if (speed.value === 'slow')
    return 'Slow. Pull down further for one at a time';
  return 'Pull down while you slide to slow down';
});
</script>

<template>
  <div class="slider" :class="{ 'is-disabled': disabled }">
    <div
      class="slider-track"
      @pointerdown="startDrag('slider', $event)"
      @pointermove="onMove"
      @pointerup="endDrag"
      @pointercancel="endDrag"
    >
      <input
        type="range"
        class="slider-range"
        min="0"
        :max="max"
        step="1"
        :value="shown"
        :aria-label="label"
        :style="{ '--slider-fill': `${(shown / max) * 100}%` }"
        :disabled="disabled"
        @input="moveTo(Number(($event.target as HTMLInputElement).value))"
      />
    </div>
    <div
      class="tape"
      aria-hidden="true"
      @pointerdown="startDrag('tape', $event)"
      @pointermove="onMove"
      @pointerup="endDrag"
      @pointercancel="endDrag"
    >
      <div
        class="tape-pages"
        :style="{
          transform: `translate3d(${-position * TAPE_PAGE_PX}px, 0, 0)`,
        }"
      >
        <span
          v-for="page in pages"
          :key="page"
          class="tape-tick"
          :class="{ 'is-ten': page % 10 === 0 }"
          :style="{ left: `${page * TAPE_PAGE_PX}px` }"
          ><b v-if="page % 10 === 0">{{ page }}</b></span
        >
      </div>
      <span class="tape-mark" />
      <b class="tape-now">{{ shown }}</b>
    </div>
    <p v-if="!disabled" class="slider-hint" :class="{ 'is-active': speed }">
      {{ hint }}
    </p>
  </div>
</template>

<!-- Plain CSS only, for the same older WebViews as TabletReadingDesk. -->
<style scoped>
.slider {
  --slider-on: var(--contrast-main-color, var(--main-color));
  --slider-line: var(--contrast-border-color, var(--sub-color));
}
.slider.is-disabled {
  opacity: 0.55;
}
/* Pulling down slows the slider, so the page must not scroll from here. */
.slider-track {
  cursor: pointer;
  touch-action: none;
}
.slider-range {
  display: block;
  width: 100%;
  height: 56px;
  margin: 0;
  background: none;
  cursor: pointer;
  -webkit-appearance: none;
  appearance: none;
  /* The wrapper handles touches. Keys and screen readers use the input. */
  pointer-events: none;
}
.slider-range::-webkit-slider-runnable-track {
  height: 12px;
  border-radius: 6px;
  background: linear-gradient(
    to right,
    var(--slider-on) var(--slider-fill),
    var(--sub-alt-color) var(--slider-fill)
  );
  box-shadow: inset 0 0 0 1px var(--slider-line);
}
.slider-range::-webkit-slider-thumb {
  width: 44px;
  height: 44px;
  margin-top: -16px;
  border: 5px solid var(--bg-color);
  border-radius: 50%;
  background: var(--slider-on);
  -webkit-appearance: none;
}
.slider-range::-moz-range-track {
  height: 12px;
  border-radius: 6px;
  background: linear-gradient(
    to right,
    var(--slider-on) var(--slider-fill),
    var(--sub-alt-color) var(--slider-fill)
  );
  box-shadow: inset 0 0 0 1px var(--slider-line);
}
.slider-range::-moz-range-thumb {
  width: 36px;
  height: 36px;
  border: 5px solid var(--bg-color);
  border-radius: 50%;
  background: var(--slider-on);
}

.tape {
  position: relative;
  height: 84px;
  margin-top: 6px;
  overflow: hidden;
  border-top: 1px solid var(--slider-line);
  border-bottom: 1px solid var(--slider-line);
  cursor: grab;
  /* A sideways drag moves the tape; an up or down drag scrolls the page. */
  touch-action: pan-y;
}
.is-disabled .slider-track,
.is-disabled .tape {
  cursor: default;
}
.tape-pages {
  position: absolute;
  top: 0;
  left: 50%;
  will-change: transform;
}
.tape-tick {
  position: absolute;
  top: 0;
  width: 2px;
  height: 18px;
  margin-left: -1px;
  background: var(--slider-line);
}
.tape-tick.is-ten {
  height: 30px;
  background: var(--contrast-text-color, var(--text-color));
}
.tape-tick b {
  position: absolute;
  top: 36px;
  left: -40px;
  width: 82px;
  color: var(--contrast-sub-color, var(--sub-color));
  font-size: 18px;
  font-weight: 400;
  text-align: center;
}
.tape-mark {
  position: absolute;
  top: 0;
  left: 50%;
  width: 4px;
  height: 44px;
  margin-left: -2px;
  background: var(--slider-on);
}
.tape-now {
  position: absolute;
  bottom: 4px;
  left: 50%;
  min-width: 76px;
  padding: 0 8px;
  background: var(--bg-color);
  color: var(--slider-on);
  font-size: 24px;
  text-align: center;
  transform: translateX(-50%);
}
.slider .slider-hint {
  margin: 10px 0 0;
  color: var(--contrast-sub-color, var(--sub-color));
  font-size: 18px;
  text-align: center;
}
.slider .slider-hint.is-active {
  color: var(--slider-on);
}
</style>
