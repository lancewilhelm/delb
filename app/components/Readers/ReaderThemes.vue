<script setup lang="ts">
import { computed } from 'vue';
import { useUserSettingsStore } from '~/stores/userSettings';
import type { ReaderTheme } from '~/stores/userSettings';
import { READER_THEMES, readerThemeId } from '~/utils/epub/themes';

const theme = useUserSettingsStore().settingRef<ReaderTheme>('reader.theme');
const themeChoice = computed({
  get: () => readerThemeId(theme.value),
  set: (value) => {
    theme.value = value;
  },
});
</script>

<template>
  <fieldset>
    <legend class="reader-label">Theme</legend>
    <div class="grid grid-cols-5 gap-2">
      <label
        v-for="(choice, value) in READER_THEMES"
        :key="value"
        class="cursor-pointer"
      >
        <input
          v-model="themeChoice"
          type="radio"
          name="reader-theme"
          :value="value"
          class="peer sr-only"
        />
        <span class="reader-theme">
          <span
            class="reader-swatch"
            aria-hidden="true"
            :style="
              choice.palette
                ? {
                    background: choice.palette.bg,
                    color: choice.palette.text,
                  }
                : {
                    background: 'var(--bg-color)',
                    color: 'var(--text-color)',
                  }
            "
            >Aa</span
          >
          <span class="reader-theme-name">{{ choice.label }}</span>
        </span>
      </label>
    </div>
  </fieldset>
</template>
