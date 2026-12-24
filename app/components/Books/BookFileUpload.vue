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
  <div class="file-upload">
    <input
      ref="input"
      type="file"
      hidden
      :accept="
        !file
          ? '.epub,.pdf,.mobi,.azw3,.cbz,.cbr,.cb7,.cbt'
          : file.format.toLowerCase() === 'cbz'
            ? '.cbz,.cbr,.cb7,.cbt'
            : '.' + file.format
      "
      @change="select"
    />
    <button
      v-if="!pending"
      type="button"
      class="bd-btn quiet small"
      @click="input?.click()"
    >
      <Icon
        :name="file ? 'lucide:upload' : 'lucide:plus'"
        aria-hidden="true"
      />{{ file ? 'Replace' : 'Add a format' }}
    </button>
    <div v-else class="bd-row pending" role="group" aria-live="polite">
      <span
        >{{ file ? 'Replace this file with' : 'Add' }} <b>{{ pending.name }}</b
        >?<template v-if="file?.format.toLowerCase() === 'epub'">
          Replacing the EPUB clears exact saved reading positions for all
          readers while keeping reading status and progress history.</template
        ></span
      >
      <button
        type="button"
        class="bd-btn line small"
        :disabled="busy"
        @click="upload"
      >
        {{ busy ? 'Saving…' : file ? 'Replace file' : 'Add file' }}
      </button>
      <button
        type="button"
        class="bd-btn quiet small"
        :disabled="busy"
        @click="
          pending = null;
          error = '';
        "
      >
        Cancel
      </button>
    </div>
    <p v-if="error" role="alert" class="bd-error">{{ error }}</p>
  </div>
</template>

<style scoped>
.file-upload {
  display: contents;
}
.pending {
  flex-basis: 100%;
  font-size: 0.9rem;
}
.pending b {
  font-weight: 600;
  overflow-wrap: anywhere;
}
</style>
