<script setup lang="ts">
import { nextTick, onMounted, ref } from 'vue';
import type { ViewBox } from '~/utils/epub/view';
import type { Highlight, HighlightColor } from '~/utils/readerMarks';
import HighlightColors from './HighlightColors.vue';
import ReaderCard from './ReaderCard.vue';

// The card of a highlight that is already in the book. Its note is saved when
// the card closes.
const props = defineProps<{
  highlight: Highlight;
  box: ViewBox;
  /** Start in the note. */
  writing: boolean;
}>();
const emit = defineEmits<{
  recolor: [color: HighlightColor];
  save: [note: string];
  copy: [];
  remove: [];
  close: [];
}>();

const note = ref(props.highlight.note);
const input = ref<HTMLTextAreaElement | null>(null);

function close() {
  const text = note.value.trim();
  if (text !== props.highlight.note) emit('save', text);
  emit('close');
}

onMounted(async () => {
  await nextTick();
  if (props.writing) input.value?.focus({ preventScroll: true });
});
</script>

<template>
  <ReaderCard
    :box="box"
    label="Highlight"
    @close="close"
    @keydown.esc.stop.prevent="close"
  >
    <div class="flex shrink-0 items-center gap-0.5 px-2 pt-1.5">
      <HighlightColors
        :selected="highlight.color"
        @pick="emit('recolor', $event)"
      />
      <button
        type="button"
        class="reader-card-action ml-auto"
        @click="emit('copy')"
      >
        Copy
      </button>
      <button type="button" class="reader-card-action" @click="emit('remove')">
        Delete
      </button>
      <button type="button" class="reader-card-action" @click="close">
        Done
      </button>
    </div>
    <div class="min-h-0 overflow-y-auto px-3 pt-1.5 pb-3">
      <textarea
        ref="input"
        v-model="note"
        class="reader-note-input"
        rows="3"
        maxlength="10000"
        aria-label="Note"
        placeholder="Add a note"
      />
    </div>
  </ReaderCard>
</template>
