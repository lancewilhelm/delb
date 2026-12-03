<script setup lang="ts">
import { computed } from 'vue';
import type { createNameSuggestionField } from '~/composables/useBookEditorSuggestions';

const props = defineProps<{
  label: 'Publisher' | 'Series';
  baseline: string;
  search: ReturnType<typeof createNameSuggestionField>;
  ariaLabel?: string;
}>();

const name = defineModel<string>({ required: true });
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
</script>

<template>
  <div class="grid gap-2">
    <div class="flex items-center gap-1">
      <label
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
    <div class="relative">
      <input
        v-model="name"
        class="w-full px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
        :aria-label="ariaLabel"
        type="text"
        :placeholder="`${label} name`"
        @input="mirrorInput"
        @keydown.esc="search.clear()"
        @focus="search.focus()"
        @blur="search.blur()"
      />

      <div
        v-if="search.open && (search.searching || search.suggestions.length)"
        class="absolute z-50 mt-1 w-full rounded-md border border-(--contrast-border-color) bg-(--bg-color) shadow-lg overflow-hidden"
      >
        <div v-if="search.searching" class="px-3 py-2 text-sm opacity-70">
          Searching…
        </div>

        <div
          v-for="suggestion in search.suggestions"
          :key="suggestion.id"
          class="w-full px-3 py-2 text-left text-sm hover:bg-(--sub-color)/10 cursor-pointer"
          @pointerdown.prevent="
            name = suggestion.name;
            search.close();
          "
        >
          {{ suggestion.name }}
        </div>
      </div>
    </div>
  </div>
</template>
