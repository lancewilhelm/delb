<script setup lang="ts">
import { computed } from 'vue';
import {
  bookColumnStyle,
  bookFieldDefinition,
  type BookFieldPreference,
} from '~/utils/bookFields';
import { BOOK_LIST_PADDING, bookListCoverSize } from '~/utils/bookListLayout';

const props = defineProps<{
  fields: BookFieldPreference[];
  rowHeightPx: number;
  layoutMinWidth: number;
}>();

const visibleFields = computed(() =>
  props.fields.filter((field) => field.visible),
);
</script>

<template>
  <div
    class="flex items-center gap-4 w-full bg-(--bg-color) border-b border-(--contrast-border-color)/50 text-xs uppercase tracking-wide text-(--contrast-text-color)/70"
    :style="{
      minWidth: `${layoutMinWidth}px`,
      padding: `${BOOK_LIST_PADDING.y}px ${BOOK_LIST_PADDING.x}px`,
    }"
  >
    <slot name="lead" />
    <div
      class="shrink-0"
      :style="{ width: `${bookListCoverSize(rowHeightPx).width}px` }"
    />
    <div
      v-for="field in visibleFields"
      :key="field.id"
      :style="bookColumnStyle(field.id)"
    >
      {{ bookFieldDefinition(field.id).label }}
    </div>
    <slot name="trail" />
  </div>
</template>
