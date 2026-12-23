<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { ViewBox } from '~/utils/epub/view';
import { $fetch } from '~/utils/apiFetch';
import type { HighlightColor, Selected } from '~/utils/readerMarks';
import { lookupTerm } from '~/utils/textSelection';
import HighlightColors from './HighlightColors.vue';
import ReaderCard from './ReaderCard.vue';

// What to do with the words that are selected in a reader. A word or a short
// phrase also shows its definition.
const props = defineProps<{ selected: Selected; box: ViewBox }>();
defineEmits<{
  highlight: [color: HighlightColor];
  note: [];
  copy: [];
  close: [];
}>();

type Entry = {
  word: string;
  partOfSpeech: string;
  senses: { definition: string; example?: string }[];
};

const SHORT = 3;
const term = computed(() => lookupTerm(props.selected.text));
const entries = ref<Entry[] | null>(null);
const failed = ref(false);
const expanded = ref(false);

watch(
  term,
  async (term, _, onCleanup) => {
    const controller = new AbortController();
    onCleanup(() => controller.abort());
    entries.value = null;
    failed.value = false;
    expanded.value = false;
    if (!term) return;
    try {
      const res = await $fetch<{ data: { entries: Entry[] } }>(
        '/api/dictionary',
        { query: { word: term }, signal: controller.signal },
      );
      if (!controller.signal.aborted) entries.value = res.data.entries;
    } catch {
      if (!controller.signal.aborted) failed.value = true;
    }
  },
  { immediate: true },
);
</script>

<template>
  <ReaderCard
    :box="box"
    label="Selected text"
    passive
    class="reader-selection"
    @close="$emit('close')"
  >
    <div class="flex shrink-0 items-center gap-0.5 px-2 py-1.5">
      <template v-if="selected.place">
        <HighlightColors @pick="$emit('highlight', $event)" />
        <button type="button" class="reader-card-action" @click="$emit('note')">
          Note
        </button>
      </template>
      <button type="button" class="reader-card-action" @click="$emit('copy')">
        Copy
      </button>
      <button
        type="button"
        class="reader-card-action ml-auto"
        @click="$emit('close')"
      >
        Close
      </button>
    </div>
    <div
      v-if="term"
      class="reader-definition min-h-0 overflow-y-auto px-4 pb-3.5"
      aria-live="polite"
    >
      <p v-if="failed" class="reader-muted">
        The dictionary could not be opened.
      </p>
      <p v-else-if="!entries" class="reader-muted">Looking up “{{ term }}”…</p>
      <p v-else-if="!entries.length" class="reader-muted">
        No definition found for “{{ term }}”.
      </p>
      <section
        v-for="entry in entries ?? []"
        :key="`${entry.word} ${entry.partOfSpeech}`"
      >
        <h2>
          {{ entry.word }}
          <span class="reader-muted">{{ entry.partOfSpeech }}</span>
        </h2>
        <ol>
          <li
            v-for="(sense, i) in expanded
              ? entry.senses
              : entry.senses.slice(0, SHORT)"
            :key="i"
          >
            {{ sense.definition }}
            <span v-if="sense.example" class="reader-muted block italic">
              {{ sense.example }}
            </span>
          </li>
        </ol>
      </section>
      <button
        v-if="!expanded && entries?.some((e) => e.senses.length > SHORT)"
        type="button"
        class="reader-card-action -ml-3"
        @click="expanded = true"
      >
        More meanings
      </button>
    </div>
  </ReaderCard>
</template>
