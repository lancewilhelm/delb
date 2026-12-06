<script setup lang="ts">
import { ref, useId } from 'vue';
import UiChip from '~/components/ui/UiChip.vue';
import UiCombobox from '~/components/ui/UiCombobox.vue';
import {
  createSuggestionSearch,
  normalizeName,
  type NameSuggestion,
} from '~/composables/useBookEditorSuggestions';

const props = defineProps<{
  label: string;
  endpoint: string;
}>();

const names = defineModel<string[]>({ required: true });
const inputId = useId();
const input = ref('');
const focused = ref(false);
const { suggestions, open, searching, schedule } = createSuggestionSearch(
  props.endpoint,
  5,
  () => names.value.map((name) => ({ name })),
);

function addName(name: string) {
  const clean = normalizeName(name);
  if (!clean) return;
  if (!names.value.some((item) => item.toLowerCase() === clean.toLowerCase())) {
    names.value = [...names.value, clean];
  }
  input.value = '';
  schedule('');
}

function selectSuggestion(suggestion: NameSuggestion) {
  addName(suggestion.name);
}
</script>

<template>
  <div class="grid min-w-0 gap-1.5">
    <label :for="inputId" class="text-sm text-(--ui-muted)">{{ label }}</label>
    <div class="flex items-start gap-2">
      <UiCombobox
        :id="inputId"
        v-model="input"
        class="min-w-0 flex-1"
        :options="suggestions"
        :open="focused && Boolean(input.trim()) && open"
        :loading="searching"
        prevent-enter-submit
        @input="schedule(input)"
        @focus="focused = true"
        @blur="focused = false"
        @open="open = true"
        @close="open = false"
        @select="selectSuggestion"
        @submit="addName(input)"
      />
      <button
        type="button"
        class="ui-btn ui-btn--secondary"
        :aria-label="`Add an entry to ${label.toLowerCase()}`"
        :disabled="!input.trim()"
        @click="addName(input)"
      >
        <Icon name="lucide:plus" aria-hidden="true" />
      </button>
    </div>
    <div v-if="names.length" class="flex flex-wrap gap-1.5">
      <UiChip
        v-for="name in names"
        :key="name"
        :label="name"
        :remove-label="`Remove ${name} from ${label.toLowerCase()}`"
        @remove="names = names.filter((item) => item !== name)"
      />
    </div>
  </div>
</template>
