<script setup lang="ts">
import { useDropZone } from '@vueuse/core';
import { ref } from 'vue';
import AddBookRow from './AddBookRow.vue';
import { useAddBooksStore } from '~/stores/addBooks';
import { BOOK_FILE_ACCEPT } from '~/utils/addBookRows';

const store = useAddBooksStore();
const dropZone = ref<HTMLElement | null>(null);
const picker = ref<HTMLInputElement | null>(null);
const reviewingId = ref<string | null>(null);

const { isOverDropZone } = useDropZone(dropZone, {
  onDrop: (files) => files && store.addFiles(files),
});

function pick(event: Event) {
  const input = event.target as HTMLInputElement;
  store.addFiles(Array.from(input.files ?? []));
  // Choosing the same file again must still fire a change.
  input.value = '';
}
</script>

<template>
  <div class="flex flex-col gap-3 min-h-0">
    <button
      ref="dropZone"
      type="button"
      class="shrink-0 flex flex-col items-center justify-center gap-1.5 min-h-33 sm:min-h-37 p-4 rounded-lg border border-dashed bg-(--ui-well) cursor-pointer"
      :class="isOverDropZone ? 'border-(--ui-main)' : 'border-(--ui-sub)'"
      @click="picker?.click()"
    >
      <Icon name="lucide:upload" class="text-2xl text-(--ui-main)" />
      <span class="font-semibold">
        <span class="sm:hidden">Choose files</span>
        <span class="max-sm:hidden">Drop files here, or choose files</span>
      </span>
      <span class="text-[0.8125rem] text-(--ui-muted)">
        EPUB, PDF, MOBI, AZW3, or comics
      </span>
    </button>
    <input
      ref="picker"
      type="file"
      class="hidden"
      multiple
      :accept="BOOK_FILE_ACCEPT"
      @change="pick"
    />

    <ul
      v-if="store.uploads.length"
      aria-label="Uploads"
      class="m-0 list-none p-0 flex-1 min-h-0 overflow-y-auto overscroll-contain"
    >
      <AddBookRow
        v-for="row in store.uploads"
        :key="row.id"
        :row="row"
        :reviewing="reviewingId === row.id"
        @review="reviewingId = row.id"
        @reviewed="reviewingId = null"
        @undo="store.undo(row)"
        @remove="store.remove(row)"
      />
    </ul>
    <p v-else class="mx-auto mt-10 max-w-72 text-center text-(--ui-muted)">
      Files you choose upload right away and appear here.
    </p>
  </div>
</template>
