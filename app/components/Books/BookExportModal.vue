<script setup lang="ts">
import { ref, useId } from 'vue';
import ModalWindow from '~/components/ModalWindow.vue';
import { saveDownloadBlob } from '~/utils/bookDownload';
import { readDownloadFilename } from '~/utils/downloadFilename';
import { readResponseError } from '~/utils/responseError';

const props = defineProps<{ bookIds: string[] }>();
const emit = defineEmits<{ close: [] }>();
const titleId = useId();
const scope = ref<'selected' | 'all'>('selected');
const format = ref<'zip' | 'csv' | 'json'>('zip');
const fileFormat = ref<'all' | 'epub' | 'pdf' | 'mobi' | 'azw3' | 'cbz'>('all');
const submitting = ref(false);
const error = ref('');

function close() {
  if (!submitting.value) emit('close');
}

async function download() {
  if (submitting.value) return;
  submitting.value = true;
  error.value = '';
  try {
    const response = await fetch('/api/books/export', {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        ...(scope.value === 'all'
          ? { allVisible: true }
          : { bookIds: props.bookIds }),
        format: format.value,
        ...(format.value === 'zip' ? { fileFormat: fileFormat.value } : {}),
      }),
    });
    if (!response.ok) {
      throw new Error(
        await readResponseError(response, 'Could not export books.'),
      );
    }
    const filename = readDownloadFilename(
      response.headers.get('Content-Disposition') ?? '',
    );
    saveDownloadBlob(
      await response.blob(),
      filename ?? `delb-export.${format.value}`,
    );
    emit('close');
  } catch (cause) {
    error.value =
      cause instanceof Error ? cause.message : 'Could not export books.';
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <ModalWindow
    :open="true"
    :padded="false"
    :aria-labelledby="titleId"
    @close="close"
  >
    <form
      class="flex max-h-[calc(var(--viewport-height)-2rem)] w-[min(26rem,calc(100vw-2rem-2px))] flex-col"
      @submit.prevent="download"
    >
      <header class="ui-dialog-head shrink-0">
        <h2 :id="titleId" class="ui-dialog-title">Export books</h2>
        <button
          type="button"
          class="ui-btn ui-btn--quiet ui-btn--sm"
          aria-label="Close"
          :disabled="submitting"
          @click="close"
        >
          <Icon name="lucide:x" />
        </button>
      </header>

      <div class="min-h-0 overflow-y-auto px-4 py-3">
        <fieldset class="grid min-w-0 gap-3" :disabled="submitting">
          <label class="grid gap-1 text-sm font-medium">
            Books to export
            <select v-model="scope" class="ui-select w-full">
              <option value="selected">
                Selected books ({{ bookIds.length }})
              </option>
              <option value="all">All visible books</option>
            </select>
          </label>

          <label class="grid gap-1 text-sm font-medium">
            Export format
            <select v-model="format" class="ui-select w-full">
              <option value="zip">Ebook files (ZIP)</option>
              <option value="csv">Catalog spreadsheet (CSV)</option>
              <option value="json">Catalog data (JSON)</option>
            </select>
          </label>

          <label v-if="format === 'zip'" class="grid gap-1 text-sm font-medium">
            Ebook file format
            <select v-model="fileFormat" class="ui-select w-full">
              <option value="all">All formats</option>
              <option value="epub">EPUB only</option>
              <option value="pdf">PDF only</option>
              <option value="mobi">MOBI only</option>
              <option value="azw3">AZW3 only</option>
              <option value="cbz">CBZ only</option>
            </select>
          </label>
        </fieldset>
        <p
          v-if="error"
          class="mt-3 text-sm text-(--contrast-error-color)"
          role="alert"
        >
          {{ error }}
        </p>
      </div>

      <footer class="ui-dialog-foot shrink-0">
        <button
          type="button"
          class="ui-btn ui-btn--secondary"
          :disabled="submitting"
          @click="close"
        >
          Cancel
        </button>
        <button
          type="submit"
          class="ui-btn ui-btn--primary"
          :disabled="submitting"
        >
          {{ submitting ? 'Preparing…' : 'Download' }}
        </button>
      </footer>
    </form>
  </ModalWindow>
</template>
