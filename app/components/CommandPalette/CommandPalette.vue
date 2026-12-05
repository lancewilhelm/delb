<script setup lang="ts">
import { useCommandPalette } from '~/composables/useCommandPalette';
import { useThemeAppearance } from '~/composables/useThemeAppearance';
import { useUiStore } from '~/stores/ui';
import { useUserSettingsStore } from '~/stores/userSettings';
import {
  computed,
  isRef,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  watch,
} from 'vue';
import { useRoute } from 'vue-router';
import BooksViewFieldsSettings from '~/components/Books/BooksViewFieldsSettings.vue';
import CommandPaletteThemeItem from '~/components/CommandPalette/CommandPaletteThemeItem.vue';
import SettingsAppearanceCustomTheme from '~/components/Settings/SettingsAppearanceCustomTheme.vue';
import SettingsUIInput from '~/components/Settings/UI/SettingsUIInput.vue';
const userSettingsStore = useUserSettingsStore();
const appearance = useThemeAppearance();
const uiStore = useUiStore();
const dialogRef = ref<HTMLElement | null>(null);
const editorRef = ref<HTMLElement | null>(null);
let previousFocus: HTMLElement | null = null;
function containFocus(event: KeyboardEvent) {
  if (event.key !== 'Tab') return;
  const controls = Array.from(
    dialogRef.value?.querySelectorAll<HTMLElement>(
      'button:not([disabled]), input:not([disabled]), [tabindex="0"]',
    ) ?? [],
  );
  if (!controls.length) {
    event.preventDefault();
    return;
  }
  const index = controls.indexOf(document.activeElement as HTMLElement);
  if (event.shiftKey && index <= 0) {
    event.preventDefault();
    controls[controls.length - 1]?.focus();
  } else if (
    !event.shiftKey &&
    (index === -1 || index === controls.length - 1)
  ) {
    event.preventDefault();
    controls[0]?.focus();
  }
}

// --- Palette State
const {
  query,
  selectedOption,
  themePickerOpen,
  goBack,
  highlightedIndex,
  inputRef,
  optionsRef,
  filteredOptions,
  filteredThemes,
  selectOption,
  selectTheme,
  handleInputKeydown,
  setOptionRef,
  closePalette,
  debouncedPreviewTheme,
} = useCommandPalette();

function handleDialogKeydown(event: KeyboardEvent) {
  containFocus(event);
  if (event.key !== 'Escape') return;
  event.preventDefault();
  event.stopPropagation();
  if (selectedOption.value) goBack();
  else closePalette();
}

const numberInputValue = computed<number | string | null>({
  get: () => {
    const model = selectedOption.value?.numberInput?.model;
    return isRef(model) ? model.value : (model ?? null);
  },
  set: (value) => {
    if (selectedOption.value?.numberInput)
      selectedOption.value.numberInput.model = value;
  },
});

watch(selectedOption, async (option) => {
  if (!option?.slider && !option?.numberInput && !option?.panel) return;
  await nextTick();
  editorRef.value
    ?.querySelector<HTMLElement>('input, button, [tabindex="0"]')
    ?.focus();
});

// --- Keybinding for palette open/close
const route = useRoute();
function handleKeyDown(event: KeyboardEvent) {
  if (['/login', '/register'].includes(route.path)) return;
  const isMac = /Mac|iPod|iPhone|iPad/.test(navigator.platform);
  const cmdOrCtrl = isMac ? event.metaKey : event.ctrlKey;
  if (cmdOrCtrl && event.shiftKey && event.key.toLowerCase() === 'p') {
    event.preventDefault();
    uiStore.setCommandPaletteVisible(!uiStore.commandPaletteVisible);
    nextTick(() => inputRef.value?.focus());
  } else if (event.key === 'Escape') {
    closePalette();
  }
}
onMounted(() => {
  window.addEventListener('keydown', handleKeyDown);
  if (inputRef.value) inputRef.value.focus();
});

onBeforeUnmount(() => window.removeEventListener('keydown', handleKeyDown));

watch(
  () => uiStore.commandPaletteVisible,
  (newVal) => {
    if (newVal) {
      previousFocus = document.activeElement as HTMLElement;
      nextTick(() => {
        inputRef.value?.focus();
      });
    } else {
      previousFocus?.focus();
      previousFocus = null;
    }
  },
);
</script>

<template>
  <div
    v-if="uiStore.commandPaletteVisible"
    class="fixed top-0 left-0 w-full h-full flex items-center justify-center z-5000 bg-black/20"
    @click="closePalette"
    @mouseover="themePickerOpen ? debouncedPreviewTheme() : null"
  >
    <div
      ref="dialogRef"
      role="dialog"
      aria-modal="true"
      aria-label="Command palette"
      class="flex flex-col backdrop-blur-lg bg-(--bg-color)/80 w-150 h-150 m-4 rounded-lg shadow-lg font-mono command-palette border border-(--contrast-border-color)"
      @keydown="handleDialogKeydown"
      @click.stop
    >
      <div
        class="h-12 flex items-center px-3 py-2 border-b border-(--contrast-border-color) command-palette-search"
      >
        <Icon name="lucide:search" class="scale-125" />
        <input
          ref="inputRef"
          v-model="query"
          type="text"
          :disabled="
            !!(
              selectedOption?.slider ||
              selectedOption?.numberInput ||
              selectedOption?.panel
            )
          "
          role="combobox"
          aria-label="Command palette"
          aria-expanded="true"
          aria-controls="command-palette-options"
          :aria-activedescendant="
            highlightedIndex >= 0
              ? `command-palette-option-${highlightedIndex}`
              : undefined
          "
          placeholder="search"
          class="w-full bg-transparent px-2 rounded-t-lg rounded-b-none focus:outline-none command-palette-input"
          @keydown="handleInputKeydown"
        />
      </div>
      <button
        v-if="selectedOption"
        type="button"
        class="flex items-center gap-2 px-3 cursor-pointer hover:bg-(--sub-alt-color) command-palette-back h-9 border-b border-(--contrast-border-color)"
        @click="goBack"
      >
        <Icon
          name="lucide:arrow-left"
          class="text-(--contrast-main-color) scale-125 header-icon"
        />
        back <span class="ml-2 opacity-70">{{ selectedOption.label }}</span>
      </button>
      <div class="flex-1 min-h-0 overflow-hidden command-palette-options">
        <div
          v-if="themePickerOpen"
          id="command-palette-options"
          ref="optionsRef"
          role="listbox"
          class="h-full overflow-y-auto"
        >
          <CommandPaletteThemeItem
            v-for="(theme, i) in filteredThemes"
            :id="`command-palette-option-${i}`"
            :key="theme.name"
            :ref="
              (el) => {
                const domEl = el && 'el' in el && el.el ? el.el : el;
                setOptionRef(domEl as HTMLElement, i);
              }
            "
            role="option"
            :aria-selected="highlightedIndex === i"
            :theme="theme"
            :highlighted="highlightedIndex === i"
            :selected="
              (selectedOption?.themePicker === 'light' ||
              selectedOption?.themePicker === 'dark'
                ? userSettingsStore.activeSettings.themePreference[
                    selectedOption.themePicker
                  ]
                : appearance.resolved.value) === theme.name
            "
            @select="selectTheme"
            @preview="debouncedPreviewTheme"
            @add-favorite="
              () => {
                userSettingsStore.updateSettings({
                  favoriteThemes: [
                    ...(userSettingsStore.activeSettings.favoriteThemes || []),
                    theme.name,
                  ],
                });
              }
            "
            @delete-favorite="
              () => {
                userSettingsStore.updateSettings({
                  favoriteThemes:
                    userSettingsStore.activeSettings.favoriteThemes.filter(
                      (t: string) => t !== theme.name,
                    ),
                });
              }
            "
          />
        </div>
        <div
          v-else-if="selectedOption?.panel"
          ref="editorRef"
          class="h-full overflow-y-auto px-4 py-3"
        >
          <h2 class="mb-3 font-semibold">{{ selectedOption.label }}</h2>
          <SettingsAppearanceCustomTheme
            v-if="selectedOption.panel === 'custom-theme'"
          />
          <BooksViewFieldsSettings
            v-else
            :mode="selectedOption.panel === 'grid-fields' ? 'grid' : 'list'"
          />
        </div>
        <div
          v-else-if="selectedOption?.numberInput"
          ref="editorRef"
          class="flex flex-col w-full px-4 py-2 gap-2"
        >
          <SettingsUIInput
            v-model="numberInputValue"
            :title="selectedOption.label"
            :description="selectedOption.numberInput.description"
          />
        </div>
        <div
          v-else-if="
            selectedOption?.slider !== undefined &&
            selectedOption?.slider !== null
          "
          ref="editorRef"
          class="flex flex-col w-full px-4 py-2 gap-2"
        >
          {{ selectedOption.label }}
          <div class="flex items-center gap-4 w-full">
            <input
              v-model.number="selectedOption.slider.model"
              class="slider w-full"
              type="range"
              :aria-label="selectedOption.label"
              :min="selectedOption.slider.min"
              :max="selectedOption.slider.max"
              :step="selectedOption.slider.step ?? 1"
            />
            {{ selectedOption.slider.model }}{{ selectedOption.slider.suffix }}
          </div>
        </div>
        <div
          v-else
          id="command-palette-options"
          ref="optionsRef"
          role="listbox"
          class="h-full overflow-y-auto"
        >
          <div
            v-for="(result, i) in filteredOptions"
            :id="`command-palette-option-${i}`"
            :key="i"
            :ref="(el) => setOptionRef(el as HTMLElement | null, i)"
            role="option"
            :aria-selected="highlightedIndex === i"
            class="h-9 cursor-pointer px-3 py-1 hover:bg-(--sub-alt-color) flex items-center justify-between command-palette-option"
            :class="[
              highlightedIndex === i
                ? 'bg-(--sub-color) text-(--contrast-text-color)'
                : '',
            ]"
            @click="selectOption(result.option)"
          >
            <div class="flex items-center gap-2">
              <Icon
                v-if="result.option.icon"
                :name="result.option.icon"
                class="scale-125"
              />
              <span>{{ result.option.label }}</span>
              <span v-if="result.path" class="text-xs opacity-70">{{
                result.path
              }}</span>
              <Icon
                v-if="result.option.active"
                name="lucide:check"
                class="scale-125"
              />
            </div>
            <Icon
              v-if="result.option.toggle"
              :name="
                result.option.toggle.model ? 'ri:toggle-fill' : 'ri:toggle-line'
              "
              class="text-3xl"
            />
          </div>
          <div v-if="filteredOptions.length === 0" class="p-3">no results</div>
        </div>
      </div>
    </div>
  </div>
</template>
