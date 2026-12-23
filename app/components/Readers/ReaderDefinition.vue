<script setup lang="ts">
import { ref, watch } from 'vue';
import type { ViewBox } from '~/utils/epub/view';
import { $fetch } from '~/utils/apiFetch';
import ReaderCard from './ReaderCard.vue';

// The dictionary card for the word that is selected in a reader.
const props = defineProps<{ term: string; box: ViewBox }>();
defineEmits<{ close: [] }>();

type Entry = {
  word: string;
  partOfSpeech: string;
  senses: { definition: string; example?: string }[];
};

const SHORT = 3;
const entries = ref<Entry[] | null>(null);
const failed = ref(false);
const expanded = ref(false);

watch(
  () => props.term,
  async (term, _, onCleanup) => {
    const controller = new AbortController();
    onCleanup(() => controller.abort());
    entries.value = null;
    failed.value = false;
    expanded.value = false;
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
    :label="`Definition of ${term}`"
    passive
    @close="$emit('close')"
  >
    <div
      class="reader-definition min-h-0 overflow-y-auto px-4 pt-3.5"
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
    </div>
    <div class="flex shrink-0 justify-end gap-1 px-2 py-1.5">
      <button
        v-if="!expanded && entries?.some((e) => e.senses.length > SHORT)"
        type="button"
        class="reader-card-action"
        @click="expanded = true"
      >
        More meanings
      </button>
      <button type="button" class="reader-card-action" @click="$emit('close')">
        Close
      </button>
    </div>
  </ReaderCard>
</template>
