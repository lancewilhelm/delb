<script setup lang="ts">
import { useEventListener } from '@vueuse/core';
import { ref } from 'vue';
import AddBookRow from './AddBookRow.vue';
import AddBooksCamera from './AddBooksCamera.vue';
import { useIsMobileDevice } from '~/composables/useIsMobileDevice';
import { useAddBooksStore } from '~/stores/addBooks';
import type { AddBookRow as Row } from '~/utils/addBookRows';

const props = defineProps<{ active: boolean }>();
const emit = defineEmits<{
  /** No provider has the book, so another tab continues with it. */
  continueIn: [tab: 'search' | 'manual', isbn: string];
}>();

const store = useAddBooksStore();
const input = ref<HTMLInputElement | null>(null);
const isbn = ref('');
const reviewingId = ref<string | null>(null);
const isMobile = useIsMobileDevice();

function submit() {
  store.scan(isbn.value);
  isbn.value = '';
}

/** Focus opens the keyboard on a phone, where the person taps the field. */
function focus() {
  if (!isMobile.value) input.value?.focus();
}
defineExpose({ focus });

// A handheld scanner types into whatever has focus. After Undo or Review that
// is a button, so the first digit moves focus back to the field.
useEventListener(window, 'keydown', (event: KeyboardEvent) => {
  if (!props.active || !/^\d$/.test(event.key)) return;
  if (event.ctrlKey || event.metaKey || event.altKey) return;
  if (event.target === input.value) return;
  input.value?.focus();
});

function continueIn(tab: 'search' | 'manual', row: Row) {
  reviewingId.value = null;
  store.resolvingScan = row.id;
  emit('continueIn', tab, row.isbn ?? '');
}
</script>

<template>
  <div class="flex flex-col gap-3 min-h-0">
    <AddBooksCamera v-if="isMobile" :active="active" @scan="store.scan" />
    <form class="shrink-0 relative" @submit.prevent="submit">
      <Icon
        name="lucide:scan-barcode"
        class="absolute left-3.5 top-1/2 -translate-y-1/2 text-xl text-(--ui-muted) pointer-events-none"
      />
      <input
        ref="input"
        v-model="isbn"
        type="text"
        inputmode="numeric"
        enterkeyhint="done"
        autocomplete="off"
        aria-label="ISBN"
        placeholder="Scan or type an ISBN"
        class="ui-input min-h-13! pl-11! text-base!"
      />
    </form>

    <ul
      v-if="store.scans.length"
      aria-label="Scanned books"
      aria-live="polite"
      class="m-0 list-none p-0 flex-1 min-h-0 overflow-y-auto overscroll-contain"
    >
      <AddBookRow
        v-for="row in store.scans"
        :key="row.id"
        :row="row"
        :reviewing="reviewingId === row.id"
        @review="reviewingId = row.id"
        @reviewed="reviewingId = null"
        @undo="store.undo(row)"
        @remove="store.remove(row)"
      >
        <template #review>
          <div class="mb-3 p-3 rounded-lg bg-(--ui-well)">
            <p class="mb-2.5">The metadata provider does not have this ISBN.</p>
            <div class="flex flex-wrap gap-2">
              <button
                type="button"
                class="ui-btn ui-btn--primary flex-1 max-sm:min-h-11"
                @click="continueIn('search', row)"
              >
                Search by title
              </button>
              <button
                type="button"
                class="ui-btn ui-btn--secondary flex-1 max-sm:min-h-11"
                @click="continueIn('manual', row)"
              >
                Enter details
              </button>
              <button
                type="button"
                class="ui-btn ui-btn--quiet max-sm:min-h-11"
                @click="store.remove(row)"
              >
                Skip
              </button>
            </div>
          </div>
        </template>
      </AddBookRow>
    </ul>
    <p v-else class="mx-auto mt-10 max-w-72 text-center text-(--ui-muted)">
      Books you scan appear here. Each one is recorded as a physical copy.
    </p>
  </div>
</template>
