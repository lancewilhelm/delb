<script setup lang="ts">
import { computed } from 'vue';
import SearchCover from '~/components/SearchWindow/SearchCover.vue';
import type { SearchEntry } from '~/utils/searchEntries';
import { shortcutLabel } from '~/utils/shortcuts';

const props = defineProps<{
  entry: SearchEntry;
  highlighted: boolean;
  previewing: boolean;
  /** Set in the theme lists, where each theme can be a favorite. */
  favorite?: boolean;
  /** Set in a setting's own list, where each row would repeat its name. */
  hideDetail?: boolean;
}>();
defineEmits<{ preview: []; favorite: [] }>();

const value = computed(() => props.entry.value?.());
const swatches = computed(() => {
  const theme = props.entry.theme;
  return theme && [theme.mainColor, theme.subColor, theme.textColor];
});
</script>

<template>
  <div
    class="search-row"
    :class="{
      'is-current': highlighted,
      'is-book': entry.book,
      'is-setting': entry.kind === 'setting',
    }"
    role="option"
    :aria-selected="highlighted"
  >
    <SearchCover
      v-if="entry.book"
      :book="entry.book"
      class="search-row-cover"
    />
    <Icon v-else-if="entry.icon" :name="entry.icon" class="search-row-icon" />
    <span class="search-row-text">
      <span class="search-row-name">{{ entry.name }}</span>
      <span v-if="entry.detail && !hideDetail" class="search-row-detail">{{
        entry.detail
      }}</span>
    </span>
    <span v-if="entry.current?.()" class="search-row-value">Current</span>
    <span v-if="value" class="search-row-value">{{ value }}</span>
    <template v-if="entry.control.type === 'toggle'">
      <span class="sr-only">{{
        entry.control.model.value ? 'On' : 'Off'
      }}</span>
      <span
        class="search-row-switch"
        :class="{ 'is-on': entry.control.model.value }"
        aria-hidden="true"
      />
    </template>
    <span
      v-if="entry.control.type === 'color'"
      class="search-row-color"
      :style="{ background: entry.control.model.value }"
    />
    <template v-if="swatches">
      <button
        v-if="favorite !== undefined"
        type="button"
        tabindex="-1"
        class="search-row-button"
        :class="{ 'is-on': favorite }"
        :aria-label="`Favorite ${entry.name}`"
        :aria-pressed="favorite"
        @click.stop="$emit('favorite')"
      >
        <Icon :name="favorite ? 'fa6-solid:star' : 'fa6-regular:star'" />
      </button>
      <span
        class="search-row-swatches"
        :style="{ background: entry.theme?.bgColor }"
        aria-hidden="true"
      >
        <span
          v-for="(color, index) in swatches"
          :key="index"
          :style="{ background: color }"
        />
      </span>
    </template>
    <button
      v-if="entry.book"
      type="button"
      tabindex="-1"
      class="search-row-button"
      :class="{ 'is-on': previewing }"
      :aria-label="`Preview ${entry.name}`"
      :aria-pressed="previewing"
      :title="`Preview (${shortcutLabel('I')})`"
      @click.stop="$emit('preview')"
    >
      <Icon name="lucide:eye" />
    </button>
  </div>
</template>

<style scoped>
.search-row {
  display: flex;
  align-items: center;
  gap: 0.625rem;
  min-height: 2.25rem;
  padding: 0.1875rem 0.875rem;
  cursor: pointer;
}
.search-row.is-book {
  min-height: 2.875rem;
}
.search-row.is-current {
  background: var(--sub-alt-color);
  background: color-mix(in oklab, var(--sub-color) 45%, var(--bg-color));
}
.search-row-icon {
  width: 1.625rem;
  font-size: 1.125rem;
  color: var(--contrast-main-color);
}
.search-row-cover {
  flex: none;
  width: 1.625rem;
  height: 2.4375rem;
  font-size: 0.8125rem;
}
.search-row-text {
  display: flex;
  flex: 1;
  gap: 0.5rem;
  align-items: baseline;
  min-width: 0;
}
.is-book .search-row-text {
  flex-direction: column;
  gap: 0;
  align-items: stretch;
}
.search-row-name,
.search-row-detail {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.search-row-name {
  font-weight: 600;
}
.search-row-detail,
.search-row-value {
  font-size: 0.8125rem;
  opacity: 0.75;
}
.search-row-detail {
  flex-shrink: 2;
}
.search-row-value {
  flex: none;
  max-width: 45%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.search-row-switch {
  position: relative;
  flex: none;
  width: 2rem;
  height: 1.125rem;
  border: 1.5px solid var(--contrast-text-color);
  border-radius: 999px;
  opacity: 0.7;
}
.search-row-switch::after {
  position: absolute;
  top: 0.125rem;
  left: 0.125rem;
  width: 0.6875rem;
  height: 0.6875rem;
  content: '';
  background: var(--contrast-text-color);
  border-radius: 50%;
}
.search-row-switch.is-on {
  background: var(--main-color);
  border-color: var(--main-color);
  opacity: 1;
}
.search-row-switch.is-on::after {
  right: 0.125rem;
  left: auto;
  background: var(--bg-color);
}
.search-row-color {
  flex: none;
  width: 2rem;
  height: 1.125rem;
  border: 1px solid var(--contrast-border-color);
  border-radius: 4px;
}
.search-row-swatches {
  display: flex;
  flex: none;
  gap: 0.25rem;
  padding: 0.25rem 0.4375rem;
  border: 1px solid var(--contrast-border-color);
  border-radius: 999px;
}
.search-row-swatches span {
  width: 0.75rem;
  height: 0.75rem;
  border-radius: 50%;
}
.search-row-button {
  flex: none;
  width: 2rem;
  height: 2rem;
  font-size: 1.125rem;
  color: inherit;
  visibility: hidden;
}
.search-row.is-current .search-row-button,
.search-row:hover .search-row-button,
.search-row-button.is-on {
  visibility: visible;
}
.search-row-button:hover {
  background: var(--bg-color);
}
.is-book .search-row-button.is-on {
  color: var(--contrast-inverse-color);
  background: var(--main-color);
}
/* Touch screens have no hover, so the buttons always show. */
@media (hover: none), (max-width: 639px) {
  .search-row-button {
    width: 2.625rem;
    height: 2.625rem;
    margin-right: -0.5rem;
    visibility: visible;
  }
}
@media (max-width: 639px) {
  .search-row {
    min-height: 2.875rem;
  }
  .is-setting .search-row-text {
    flex-direction: column;
    gap: 0;
    align-items: stretch;
  }
}
</style>
