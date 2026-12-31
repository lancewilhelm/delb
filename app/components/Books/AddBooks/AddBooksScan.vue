<script setup lang="ts">
import { useEventListener } from '@vueuse/core';
import { computed, nextTick, ref, watch } from 'vue';
import AddBookRow from './AddBookRow.vue';
import AddBooksCamera from './AddBooksCamera.vue';
import ScanCard from './ScanCard.vue';
import { useIsMobileDevice } from '~/composables/useIsMobileDevice';
import { useAddBooksStore } from '~/stores/addBooks';
import type { AddBookRow as Row } from '~/utils/addBookRows';

const props = defineProps<{ active: boolean; canEdit: boolean }>();
const emit = defineEmits<{
  /** No provider has the book, so another tab continues with it. */
  continueIn: [tab: 'search' | 'manual', isbn: string];
}>();

const store = useAddBooksStore();
const input = ref<HTMLInputElement | null>(null);
const isbn = ref('');
// The newest scan is the card, until the person opens an earlier one.
const openId = ref<string | null>(null);
const openRow = computed(
  () =>
    store.scans.find((row) => row.id === openId.value) ??
    store.scans[0] ??
    null,
);
watch(
  () => store.scans[0]?.id,
  () => (openId.value = null),
);
// The answer must be in view, even after the person scrolled the list.
const list = ref<HTMLElement | null>(null);
watch(
  () => openRow.value?.id,
  async () => {
    await nextTick();
    list.value
      ?.querySelector('[data-scan-card]')
      ?.scrollIntoView({ block: 'nearest' });
  },
);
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
  store.resolvingScan = row.id;
  emit('continueIn', tab, row.isbn ?? '');
}
</script>

<template>
  <div class="flex flex-col gap-3 min-h-0">
    <div
      v-if="canEdit"
      class="shrink-0 grid grid-cols-2 gap-1 p-1 rounded-lg bg-(--ui-well)"
      role="group"
      aria-label="What to do with a scan"
    >
      <button
        v-for="[checking, label] in [
          [true, 'Do we have it?'],
          [false, 'Add to library'],
        ] as const"
        :key="label"
        type="button"
        class="min-h-10 rounded-md text-sm cursor-pointer transition-colors"
        :class="
          store.checking === checking
            ? 'bg-(--ui-main) text-(--ui-on-main) font-semibold'
            : 'hover:bg-(--main-color)/10'
        "
        :aria-pressed="store.checking === checking"
        @click="store.checking = checking"
      >
        {{ label }}
      </button>
    </div>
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
        class="ui-input min-h-11! pl-11! text-base!"
      />
    </form>

    <p
      v-if="store.scansOffline"
      role="status"
      class="shrink-0 flex items-center gap-2.5 px-3 py-2 rounded-lg bg-amber-600/15 text-sm"
    >
      <Icon name="lucide:cloud-off" class="shrink-0 text-lg" />
      No signal. Keep scanning. Delb
      {{ store.checking ? 'checks' : 'adds' }} these when you’re back online.
    </p>

    <ul
      v-if="store.scans.length"
      ref="list"
      aria-label="Scanned books"
      aria-live="polite"
      class="m-0 list-none p-0 flex-1 min-h-0 overflow-y-auto overscroll-contain"
    >
      <template v-for="row in store.scans" :key="row.id">
        <ScanCard
          v-if="row === openRow"
          :row="row"
          :can-edit="canEdit"
          @continue-in="continueIn($event, row)"
        />
        <AddBookRow
          v-else
          :row="row"
          @review="openId = row.id"
          @undo="store.undo(row)"
          @remove="store.remove(row)"
        />
      </template>
    </ul>
    <p v-else class="mx-auto mt-10 max-w-72 text-center text-(--ui-muted)">
      {{
        store.checking
          ? 'Scan a book to see if you have it. Nothing is saved until you choose.'
          : 'Books you scan appear here. Each one is recorded as a physical copy.'
      }}
    </p>
  </div>
</template>
