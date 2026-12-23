<script setup lang="ts">
import type { useReaderMarks } from '~/composables/useReaderMarks';
import ReaderHighlight from './ReaderHighlight.vue';
import ReaderSelection from './ReaderSelection.vue';

// The cards and messages for highlights, which both readers show over the page.
const props = defineProps<{ marks: ReturnType<typeof useReaderMarks> }>();
const {
  selection,
  opened,
  openedHighlight,
  notice,
  closeSelection,
  highlightSelection,
  updateHighlight,
  removeHighlight,
  copy,
  // eslint-disable-next-line vue/no-setup-props-reactivity-loss -- One object for the life of the reader.
} = props.marks;
</script>

<template>
  <ReaderSelection
    v-if="selection"
    :selected="selection"
    :box="selection.box"
    @highlight="highlightSelection"
    @note="highlightSelection('yellow', true)"
    @copy="copy(selection.text)"
    @close="closeSelection"
  />
  <ReaderHighlight
    v-else-if="opened && openedHighlight"
    :key="opened.id"
    :highlight="openedHighlight"
    :box="opened.box"
    :writing="opened.writing"
    @recolor="updateHighlight(openedHighlight, { color: $event })"
    @save="updateHighlight(openedHighlight, { note: $event })"
    @copy="copy(openedHighlight.text)"
    @remove="
      removeHighlight(openedHighlight);
      opened = null;
    "
    @close="opened = null"
  />
  <div
    v-if="notice"
    role="status"
    class="reader-pill absolute bottom-5 left-1/2 z-20 flex -translate-x-1/2 items-center gap-3 text-xs"
  >
    {{ notice.text }}
    <button
      v-if="notice.undo"
      type="button"
      class="font-semibold underline"
      @click="notice.undo"
    >
      Undo
    </button>
  </div>
</template>
