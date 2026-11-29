<script setup lang="ts">
import { ref } from 'vue';
import { readResponseError } from '~/utils/responseError';
const props = defineProps<{
  bookId: string;
  file?: { id: string; format: string };
}>();
const emit = defineEmits<{ saved: [] }>();
const input = ref<HTMLInputElement | null>(null);
const pending = ref<File | null>(null);
const busy = ref(false);
const error = ref('');
function select(event: Event) {
  const el = event.target;
  if (!(el instanceof HTMLInputElement)) return;
  pending.value = el.files?.[0] ?? null;
  el.value = '';
  error.value = '';
}
async function upload() {
  if (!pending.value || busy.value) return;
  busy.value = true;
  error.value = '';
  try {
    const data = new FormData();
    data.append('file', pending.value);
    const base = '/api/books/' + encodeURIComponent(props.bookId) + '/files';
    const res = await fetch(
      props.file ? base + '/' + encodeURIComponent(props.file.id) : base,
      { method: props.file ? 'PUT' : 'POST', body: data },
    );
    if (!res.ok)
      throw Error(await readResponseError(res, 'Could not save the file.'));
    pending.value = null;
    emit('saved');
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Could not save the file.';
  } finally {
    busy.value = false;
  }
}
</script>
<template>
  <div class="text-sm">
    <input
      ref="input"
      type="file"
      hidden
      :accept="file ? '.' + file.format : '.epub,.pdf,.mobi,.azw3'"
      @change="select"
    />
    <button
      v-if="!pending"
      type="button"
      class="underline"
      @click="input?.click()"
    >
      {{ file ? 'Replace ' + file.format.toUpperCase() : 'Add a format' }}
    </button>
    <div v-else class="flex flex-wrap gap-2 items-center">
      <span
        >{{ file ? 'Replace this file with' : 'Add' }} {{ pending.name }}?</span
      >
      <button type="button" class="underline" :disabled="busy" @click="upload">
        {{ busy ? 'Saving…' : 'Confirm' }}
      </button>
      <button
        type="button"
        class="underline"
        :disabled="busy"
        @click="
          pending = null;
          error = '';
        "
      >
        Cancel
      </button>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
  </div>
</template>
