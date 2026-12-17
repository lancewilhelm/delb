<script setup lang="ts">
import {
  READER_MIN_TEXT_OPACITY,
  useUserSettingsStore,
} from '~/stores/userSettings';

const userSettings = useUserSettingsStore();
const textOpacity = userSettings.settingRef<number>('reader.textOpacity');
const dimInterface = userSettings.settingRef<boolean>('reader.dimInterface');
</script>

<template>
  <div>
    <div class="reader-label reader-label--row">
      <span>Text opacity</span>
      <span class="tabular-nums normal-case tracking-normal"
        >{{ textOpacity ?? 100 }}%</span
      >
    </div>
    <div class="reader-size">
      <Icon
        name="lucide:sun-dim"
        class="shrink-0 text-base"
        aria-hidden="true"
      />
      <input
        v-model.number="textOpacity"
        type="range"
        :min="READER_MIN_TEXT_OPACITY"
        max="100"
        step="5"
        aria-label="Text opacity"
        :aria-valuetext="`${textOpacity ?? 100}%`"
        class="reader-slider min-w-0 flex-1"
      />
      <Icon name="lucide:sun" class="shrink-0 text-lg" aria-hidden="true" />
    </div>
    <label class="reader-check">
      <input v-model="dimInterface" type="checkbox" />
      Dim toolbars and menus too
    </label>
  </div>
</template>
