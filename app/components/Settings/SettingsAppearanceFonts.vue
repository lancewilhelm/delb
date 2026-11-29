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
  <div
    class="mt-5 w-full grid gap-2"
    role="group"
    aria-labelledby="book-title-font-label"
  >
    <div>
      <div id="book-title-font-label" class="text-sm font-semibold">
        Book title font
      </div>
      <p class="text-xs opacity-70">
        The title on each book’s details page. Choose a serif for a classic
        bookish look.
      </p>
    </div>
    <div class="grid grid-cols-1 sm:grid-cols-3 gap-2">
      <button
        v-for="font in bookTitleFonts"
        :key="font"
        type="button"
        class="rounded-lg py-2 px-3 text-lg"
        :class="
          bookTitleFont === font
            ? 'bg-(--main-color) text-(--contrast-inverse-color)'
            : 'bg-(--sub-color)'
        "
        :style="
          font === 'interface'
            ? undefined
            : { fontFamily: `'${font}', Georgia, serif` }
        "
        :aria-pressed="bookTitleFont === font"
        @click="bookTitleFont = font"
      >
        {{ font === 'interface' ? 'Interface font' : font }}
      </button>
    </div>
  </div>
</template>
