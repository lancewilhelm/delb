<script setup lang="ts" generic="Option extends { id: string; name: string }">
import { computed, ref, useId, watch } from 'vue';
import { resolveComboboxKey } from '~/utils/comboboxNavigation';

const props = withDefaults(
  defineProps<{
    modelValue: string;
    options: readonly Option[];
    open: boolean;
    loading?: boolean;
    id?: string;
    ariaLabel?: string;
    ariaLabelledby?: string;
    placeholder?: string;
    disabled?: boolean;
    inputClass?: string;
    listboxClass?: string;
    preventEnterSubmit?: boolean;
  }>(),
  {
    loading: false,
    id: undefined,
    ariaLabel: undefined,
    ariaLabelledby: undefined,
    placeholder: undefined,
    disabled: false,
    inputClass:
      'w-full px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)',
    listboxClass:
      'absolute z-50 mt-1 w-full max-h-56 overflow-y-auto rounded-md border border-(--contrast-border-color) bg-(--bg-color) shadow-lg',
    preventEnterSubmit: false,
  },
);

const emit = defineEmits<{
  'update:modelValue': [value: string];
  input: [event: Event];
  select: [option: Option];
  submit: [];
  close: [];
  open: [];
  focus: [event: FocusEvent];
  blur: [event: FocusEvent];
}>();

const listboxId = useId();
const highlightedIndex = ref(-1);

const isListVisible = computed(
  () => props.open && (props.loading || props.options.length > 0),
);

function optionId(index: number): string {
  return `${listboxId}-opt-${index}`;
}

watch(
  () => props.open,
  (isOpen) => {
    if (!isOpen) highlightedIndex.value = -1;
  },
);

watch(
  () => props.options,
  () => {
    highlightedIndex.value = -1;
  },
);

function selectOption(option: Option) {
  highlightedIndex.value = -1;
  emit('select', option);
}

function onInput(event: Event) {
  const target = event.target as HTMLInputElement | null;
  if (target) emit('update:modelValue', target.value);
  emit('input', event);
}

function onKeydown(event: KeyboardEvent) {
  if (event.isComposing) return;
  const action = resolveComboboxKey({
    key: event.key,
    open: isListVisible.value,
    count: props.options.length,
    highlightedIndex: highlightedIndex.value,
  });

  switch (action.type) {
    case 'highlight':
      event.preventDefault();
      if (action.open) emit('open');
      highlightedIndex.value = action.index;
      return;
    case 'select': {
      event.preventDefault();
      const option = props.options[action.index];
      if (option) selectOption(option);
      return;
    }
    case 'close':
      event.preventDefault();
      event.stopPropagation();
      highlightedIndex.value = -1;
      emit('close');
      return;
    case 'submit':
      if (props.preventEnterSubmit) event.preventDefault();
      emit('submit');
      return;
    case 'none':
      return;
  }
}
</script>

<template>
  <div class="relative">
    <input
      :id="id"
      :value="modelValue"
      :class="inputClass"
      type="text"
      role="combobox"
      autocomplete="off"
      aria-autocomplete="list"
      :aria-expanded="isListVisible"
      :aria-controls="isListVisible ? listboxId : undefined"
      :aria-activedescendant="
        isListVisible && highlightedIndex >= 0
          ? optionId(highlightedIndex)
          : undefined
      "
      :aria-label="ariaLabel"
      :aria-labelledby="ariaLabelledby"
      :placeholder="placeholder"
      :disabled="disabled"
      @input="onInput"
      @keydown="onKeydown"
      @focus="emit('focus', $event)"
      @blur="emit('blur', $event)"
    />

    <div
      v-if="isListVisible"
      :id="listboxId"
      role="listbox"
      :class="listboxClass"
    >
      <div v-if="loading" class="px-3 py-2 text-sm opacity-70">Searching…</div>

      <div
        v-for="(option, index) in options"
        :id="optionId(index)"
        :key="option.id"
        role="option"
        :aria-selected="index === highlightedIndex"
        class="w-full px-3 py-2 text-left text-sm cursor-pointer"
        :class="
          index === highlightedIndex
            ? 'bg-(--sub-color)/20'
            : 'hover:bg-(--sub-color)/10'
        "
        @pointerenter="highlightedIndex = index"
        @pointerdown.prevent="selectOption(option)"
      >
        {{ option.name }}
      </div>
    </div>
  </div>
</template>
