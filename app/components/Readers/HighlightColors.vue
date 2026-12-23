<script setup lang="ts">
import {
  HIGHLIGHT_COLORS,
  type Highlight,
  type HighlightColor,
} from '~/utils/readerMarks';

defineProps<{ selected?: Highlight['color'] }>();
defineEmits<{ pick: [color: HighlightColor] }>();
</script>

<template>
  <button
    v-for="(color, id) in HIGHLIGHT_COLORS"
    :key="id"
    type="button"
    class="reader-color"
    :aria-label="`Highlight in ${color.label.toLowerCase()}`"
    :aria-pressed="selected === undefined ? undefined : selected === id"
    @click="$emit('pick', id)"
  >
    <span :style="{ background: `rgb(${color.rgb})` }" />
  </button>
</template>
