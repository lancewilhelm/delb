<script setup lang="ts">
import type { FilterChip } from '~/utils/bookFilters';

// The filters that are set, above the books, with the number of matches.
defineProps<{ chips: FilterChip[]; total: number | null }>();
const emit = defineEmits<{ remove: [chip: FilterChip]; clear: [] }>();
</script>

<template>
  <div
    class="flex shrink-0 items-center gap-2 overflow-x-auto border-b border-(--ui-border) px-4 py-2 text-sm whitespace-nowrap"
    role="group"
    aria-label="Active filters"
  >
    <span role="status" class="min-w-14 text-(--ui-muted) tabular-nums">
      <template v-if="total != null">
        {{ total }} {{ total === 1 ? 'book' : 'books' }}
      </template>
    </span>
    <span
      v-for="chip in chips"
      :key="chip.label"
      class="inline-flex shrink-0 items-center gap-1.5 rounded-md border border-(--ui-edge) bg-(--ui-well) py-1 pr-1 pl-2.5"
    >
      <span class="text-(--ui-muted)">{{ chip.label }}</span>
      <span class="max-w-60 truncate font-medium" :title="chip.text">{{
        chip.text
      }}</span>
      <button
        type="button"
        class="flex p-1"
        :aria-label="`Remove the ${chip.label.toLowerCase()} filter`"
        @click="emit('remove', chip)"
      >
        <Icon name="lucide:x" />
      </button>
    </span>
    <button type="button" class="shrink-0 underline" @click="emit('clear')">
      Clear
    </button>
  </div>
</template>
