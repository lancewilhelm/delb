<script setup lang="ts">
import { computed, useId } from 'vue';
import UiCombobox from '~/components/ui/UiCombobox.vue';
import type {
  createNameSuggestionField,
  NameSuggestion,
} from '~/composables/useBookEditorSuggestions';

const props = defineProps<{
  label: 'Publisher' | 'Series';
  baseline: string;
  search: ReturnType<typeof createNameSuggestionField>;
  ariaLabel?: string;
}>();

const name = defineModel<string>({ required: true });
const inputId = useId();
const changed = computed(() => name.value.trim() !== props.baseline.trim());

function reset() {
  const baseline = props.baseline.trim();
  name.value = baseline;
  props.search.setQuery(baseline);
}

function mirrorInput(event: Event) {
  if (!(event.target instanceof HTMLInputElement)) return;
  const input = event.target;
  const composing = 'composing' in input && input.composing;
  props.search.setQuery(composing ? name.value : input.value);
}

function selectSuggestion(suggestion: NameSuggestion) {
  name.value = suggestion.name;
  props.search.close();
}
</script>

<template>
  <div class="grid gap-2">
    <div class="flex items-center gap-1">
      <label
        :for="inputId"
        class="text-sm opacity-70"
        :class="changed ? 'text-(--contrast-error-color)' : ''"
        >{{ label }}</label
      >
      <Icon
        v-if="changed"
        v-tooltip="`Reset ${label.toLowerCase()}`"
        name="ri:reset-left-line"
        class="text-(--contrast-error-color) cursor-pointer text-sm"
        @click="reset"
      />
    </div>
    <UiCombobox
      :id="inputId"
      v-model="name"
      :options="search.suggestions"
      :open="search.open"
      :loading="search.searching"
      :aria-label="ariaLabel"
      :placeholder="`${label} name`"
      @input="mirrorInput"
      @select="selectSuggestion"
      @open="search.focus()"
      @close="search.clear()"
      @focus="search.focus()"
      @blur="search.blur()"
    />
  </div>
</template>
