<script setup lang="ts">
import { useThemeAppearance } from '~/composables/useThemeAppearance';
import { useUserSettingsStore } from '~/stores/userSettings';
import { ref } from 'vue';
import { computed } from 'vue';

const props = defineProps<{
  theme: {
    name: string;
    bgColor: string;
    mainColor: string;
    subColor: string;
    textColor: string;
  };
  selected?: boolean;
  highlighted?: boolean;
}>();
const emit = defineEmits<{
  (e: 'select', theme: typeof props.theme): void;
  (e: 'preview', name: string): void;
}>();

const userSettingsStore = useUserSettingsStore();
const appearance = useThemeAppearance();

const isFavorite = computed(() =>
  userSettingsStore.activeSettings.favoriteThemes.includes(props.theme.name),
);
const isCurrentTheme = computed(
  () => props.selected ?? appearance.resolved.value === props.theme.name,
);

function handleMouseOver() {
  isHovered.value = true;
  emit('preview', props.theme.name);
}
function toggleFavorite() {
  const favorites = userSettingsStore.activeSettings.favoriteThemes;
  userSettingsStore.updateSettings({
    favoriteThemes: isFavorite.value
      ? favorites.filter((name) => name !== props.theme.name)
      : [...(favorites || []), props.theme.name],
  });
}

const isHovered = ref(false);
const root = ref(null);
defineExpose({ el: root });
</script>

<template>
  <div
    ref="root"
    class="h-9 cursor-pointer px-3 py-1 flex items-center justify-between gap-2 hover:bg-(--sub-alt-color) command-palette-theme-item"
    :class="[
      highlighted ? 'bg-(--sub-color) text-(--contrast-text-color)' : '',
      isCurrentTheme ? 'bg-(--main-color) text-(--contrast-inverse-color)' : '',
    ]"
    @click="emit('select', theme)"
    @mouseenter.stop="handleMouseOver"
    @mouseover.stop
    @mouseleave="isHovered = false"
  >
    {{ theme.name }}
    <div class="flex gap-2 items-center">
      <Icon
        v-if="isFavorite"
        name="fa6-solid:star"
        class="text-(--contrast-text-color) scale-125 cursor-pointer"
        @click.stop.prevent="toggleFavorite"
      />
      <Icon
        v-if="isHovered && !isFavorite"
        name="fa6-regular:star"
        class="text-(--contrast-text-color) scale-125 cursor-pointer"
        @click.stop.prevent="toggleFavorite"
      />
      <div
        class="rounded-full p-1.5 flex gap-1"
        :style="{ backgroundColor: theme.bgColor }"
      >
        <div
          class="w-4 h-4 rounded-full"
          :style="{ backgroundColor: theme.mainColor }"
        />
        <div
          class="w-4 h-4 rounded-full"
          :style="{ backgroundColor: theme.subColor }"
        />
        <div
          class="w-4 h-4 rounded-full"
          :style="{ backgroundColor: theme.textColor }"
        />
      </div>
    </div>
  </div>
</template>
