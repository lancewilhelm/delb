<script setup lang="ts">
import { computed, ref } from 'vue';
import { segmentFill, type ProgressSegment } from '~/utils/readerProgress';

const props = withDefaults(
  defineProps<{
    segments: ProgressSegment[];
    /** Book fraction from 0 to 1, or null before the book opens. */
    fraction: number | null;
    /** Steps on the slider. A PDF uses one step per page. */
    steps?: number;
    valueText: string;
    /** The label shown above the bar while the reader drags it. */
    label: (fraction: number) => string;
  }>(),
  { steps: 1000 },
);
const emit = defineEmits<{ commit: [fraction: number] }>();

const scrub = ref<number | null>(null);
const shown = computed(() => scrub.value ?? props.fraction ?? 0);
const sliderValue = computed(() => Math.round(shown.value * props.steps));

function onInput(event: Event) {
  scrub.value = Number((event.target as HTMLInputElement).value) / props.steps;
}

function onChange(event: Event) {
  const value = Number((event.target as HTMLInputElement).value) / props.steps;
  scrub.value = null;
  emit('commit', value);
}
</script>

<template>
  <div class="reader-progress relative">
    <div class="flex h-1 gap-[3px]" aria-hidden="true">
      <span
        v-for="(segment, i) in segments"
        :key="i"
        class="reader-segment"
        :style="{ flexGrow: segment.end - segment.start }"
        ><span :style="{ width: `${segmentFill(segment, shown)}%` }"
      /></span>
    </div>
    <input
      type="range"
      min="0"
      :max="steps"
      step="1"
      aria-label="Book progress"
      :aria-valuetext="valueText"
      class="reader-progress-input"
      :value="sliderValue"
      :disabled="fraction == null"
      @input="onInput"
      @change="onChange"
    />
    <span
      v-if="scrub != null"
      class="reader-pill pointer-events-none absolute -top-12 left-1/2 max-w-full -translate-x-1/2 truncate whitespace-nowrap"
    >
      {{ label(scrub) }}
    </span>
  </div>
</template>
