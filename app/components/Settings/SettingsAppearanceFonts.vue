<script setup lang="ts">
import { useUserSettingsStore } from '~/stores/userSettings';
import {
  bookTitleFonts,
  fontFamilies,
  type BookTitleFont,
} from '~/utils/fontFamilies';

const userSettingsStore = useUserSettingsStore();
const bookTitleFont =
  userSettingsStore.settingRef<BookTitleFont>('bookTitleFont');
</script>

<template>
  <div class="w-full grid grid-cols-2 md:grid-cols-4 gap-2">
    <button
      v-for="[family, fallback] in fontFamilies"
      :key="family"
      type="button"
      class="rounded-lg"
      :class="
        userSettingsStore.activeSettings.fontFamily === family
          ? 'bg-(--main-color) text-(--contrast-inverse-color)'
          : 'bg-(--sub-color)'
      "
      :style="{ fontFamily: `'${family}', ${fallback}` }"
      :aria-pressed="userSettingsStore.activeSettings.fontFamily === family"
      @click="userSettingsStore.updateSettings({ fontFamily: family })"
    >
      {{ family }}
    </button>
  </div>
  <div class="mt-4 flex flex-wrap items-center gap-x-4 gap-y-2">
    <label for="book-title-font" class="text-sm font-semibold"
      >Book title font</label
    >
    <select
      id="book-title-font"
      v-model="bookTitleFont"
      class="rounded-md border border-(--contrast-border-color) bg-(--bg-color) px-2 py-1.5 text-sm"
    >
      <option v-for="font in bookTitleFonts" :key="font" :value="font">
        {{ font === 'interface' ? 'Interface font' : font }}
      </option>
    </select>
  </div>
</template>
