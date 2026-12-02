<script setup lang="ts">
import type { SeriesSpineReference } from '~~/shared/spine-series-references';

defineProps<{
  items: SeriesSpineReference[];
  limit: number;
  disabled: boolean;
  compact?: boolean;
}>();

const selected = defineModel<string[]>({ required: true });
</script>

<template>
  <div class="series-reference-list" :class="{ compact }">
    <label
      v-for="item in items"
      :key="item.bookId"
      class="series-reference"
      :title="item.title"
    >
      <img
        :src="`/api/books/${encodeURIComponent(item.bookId)}/spine?v=${encodeURIComponent(item.revision)}`"
        alt=""
        loading="lazy"
      />
      <input
        v-model="selected"
        type="checkbox"
        :value="item.bookId"
        :aria-label="`Use ${item.title} as a series reference`"
        :disabled="
          disabled ||
          (!selected.includes(item.bookId) && selected.length >= limit)
        "
      />
    </label>
  </div>
</template>

<style scoped>
.series-reference-list {
  display: flex;
  max-width: 100%;
  overflow-x: auto;
  gap: 8px;
  padding: 2px 2px 5px;
}
.series-reference {
  display: flex;
  flex: 0 0 auto;
  flex-direction: column;
  align-items: center;
  gap: 5px;
  cursor: pointer;
}
.series-reference img {
  width: 36px;
  height: 90px;
  object-fit: contain;
  background: var(--bg-color);
}
.series-reference input:focus-visible {
  outline: 2px solid var(--contrast-main-color);
  outline-offset: 2px;
}
.series-reference-list.compact {
  padding-bottom: 4px;
}
.compact .series-reference {
  gap: 4px;
}
.compact .series-reference img {
  width: 32px;
  height: 80px;
}
</style>
