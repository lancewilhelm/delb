<script setup lang="ts">
import { ref } from 'vue';
import ModalWindow from '~/components/ModalWindow.vue';
import type { TbrBook } from '~/types/tbr';

const props = defineProps<{ book: TbrBook; count: number }>();
const emit = defineEmits<{ move: [rank: number]; close: [] }>();
const rank = ref<number | string>(props.book.rank);
const input = ref<HTMLInputElement | null>(null);

function submit() {
  emit('move', Number(rank.value));
  emit('close');
}
</script>

<template>
  <ModalWindow
    open
    :padded="false"
    aria-labelledby="tbr-rank-title"
    :initial-focus="() => input"
    @close="emit('close')"
  >
    <form class="w-[min(24rem,calc(100vw-2rem))]" @submit.prevent="submit">
      <div class="ui-dialog-head">
        <div class="min-w-0 flex-1">
          <h2 id="tbr-rank-title" class="ui-dialog-title">Move to position</h2>
          <p class="ui-dialog-body wrap-anywhere">{{ book.title }}</p>
        </div>
      </div>
      <label class="flex items-center gap-3 px-5 pb-4 text-sm">
        Position
        <input
          ref="input"
          v-model="rank"
          type="number"
          inputmode="numeric"
          required
          min="1"
          :max="count"
          step="1"
          class="ui-input w-24"
          @focus="input?.select()"
        />
        of {{ count }}
      </label>
      <div class="ui-dialog-foot">
        <button
          type="button"
          class="ui-btn ui-btn--secondary"
          @click="emit('close')"
        >
          Cancel
        </button>
        <button type="submit" class="ui-btn ui-btn--primary">Move</button>
      </div>
    </form>
  </ModalWindow>
</template>
