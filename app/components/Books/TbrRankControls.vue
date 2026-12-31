<script setup lang="ts">
import type { TbrBook } from '~/types/tbr';

/** A book's rank, which opens "Move to position", and its reorder controls. */
defineProps<{
  book: TbrBook;
  count: number;
  disabled: boolean;
  /** Pointer handlers for the drag handle. Without them, only the rank shows. */
  handle?: Record<string, (event: PointerEvent) => void>;
}>();
const emit = defineEmits<{ move: [rank: number]; edit: [] }>();
</script>

<template>
  <div
    class="flex shrink-0 items-center gap-1 text-(--contrast-sub-color)"
    @contextmenu.stop
    @keydown.stop
  >
    <button
      v-tooltip="'Move to position'"
      type="button"
      class="min-w-8 justify-center p-1 text-xl sm:text-2xl leading-none tabular-nums rounded"
      :disabled="disabled"
      :aria-label="`Rank ${book.rank}. Move ${book.title} to a position`"
      aria-haspopup="dialog"
      @click="emit('edit')"
    >
      {{ book.rank }}
    </button>
    <template v-if="handle">
      <button
        type="button"
        class="touch-none cursor-grab active:cursor-grabbing hover:bg-transparent active:bg-transparent p-1"
        :disabled="disabled"
        :aria-label="`Reorder ${book.title}`"
        v-on="handle"
        @keydown.up.prevent="emit('move', book.rank - 1)"
        @keydown.down.prevent="emit('move', book.rank + 1)"
      >
        <Icon name="lucide:grip-vertical" />
      </button>
      <div class="flex flex-col gap-1">
        <button
          type="button"
          class="p-1 disabled:opacity-25"
          :disabled="disabled || book.rank === 1"
          :aria-label="`Move ${book.title} up`"
          @click="emit('move', book.rank - 1)"
        >
          <Icon name="lucide:chevron-up" />
        </button>
        <button
          type="button"
          class="p-1 disabled:opacity-25"
          :disabled="disabled || book.rank === count"
          :aria-label="`Move ${book.title} down`"
          @click="emit('move', book.rank + 1)"
        >
          <Icon name="lucide:chevron-down" />
        </button>
      </div>
    </template>
  </div>
</template>
