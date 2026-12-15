<script setup lang="ts">
import { defineAsyncComponent, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useHead } from '~/composables/useHead';
import { navigateBackOrReplace } from '~/utils/navigation';
import {
  readerEndpoints,
  selectReaderFile,
  type ReaderSource,
} from '~/utils/readerFile';

const EpubReader = defineAsyncComponent(
  () => import('~/components/Readers/EpubReader.vue'),
);
const PdfReader = defineAsyncComponent(
  () => import('~/components/Readers/PdfReader.vue'),
);

useHead({ title: 'Reader' });

type ReaderFileRow = { id?: string; format?: string | null };

const props = defineProps<{ source: ReaderSource }>();
const route = useRoute();
const router = useRouter();
const endpoints = readerEndpoints(props.source);

const loading = ref(true);
const errorMessage = ref<string | null>(null);
const bookTitle = ref('');
const progressSyncEnabled = ref(false);
const file = ref<{ id: string; format: 'epub' | 'pdf' } | null>(null);

function backToBook() {
  navigateBackOrReplace(router, endpoints.back);
}

onMounted(async () => {
  try {
    const res = await fetch(endpoints.book);
    if (!res.ok) throw new Error('This book could not be found.');
    const json = (await res.json().catch(() => null)) as {
      data?: {
        book?: {
          title?: string;
          userProgressSyncEnabled?: boolean | null;
          files?: ReaderFileRow[];
        };
        files?: ReaderFileRow[];
      };
    } | null;
    const book = json?.data?.book;
    const title = book?.title?.trim() ?? '';
    bookTitle.value = title;
    if (title) useHead({ title: `Reading · ${title}` });
    progressSyncEnabled.value = Boolean(book?.userProgressSyncEnabled);
    const files = (json?.data?.files ?? book?.files ?? []).filter(
      (f): f is { id: string; format: string } =>
        typeof f.id === 'string' && typeof f.format === 'string',
    );
    const selected = selectReaderFile(files, route.query.format);
    if (!selected) {
      throw new Error(
        'This book has no EPUB or PDF file to read. Convert a MOBI or AZW3 file to EPUB from the book page.',
      );
    }
    file.value = {
      id: selected.id,
      format: selected.format.trim().toLowerCase() === 'pdf' ? 'pdf' : 'epub',
    };
  } catch (err) {
    errorMessage.value =
      err instanceof Error ? err.message : 'This book could not be opened.';
  } finally {
    loading.value = false;
  }
});
</script>

<template>
  <PdfReader
    v-if="file?.format === 'pdf'"
    :source="source"
    :file-id="file.id"
    :title="bookTitle"
    :progress-sync-enabled="progressSyncEnabled"
    @back="backToBook"
  />
  <EpubReader
    v-else-if="file"
    :source="source"
    :file-id="file.id"
    :title="bookTitle"
    :progress-sync-enabled="progressSyncEnabled"
    @back="backToBook"
  />
  <div
    v-else
    class="flex h-full w-full flex-col items-center justify-center gap-3 p-6 text-center"
  >
    <p v-if="loading" role="status" class="text-sm opacity-80">Opening book…</p>
    <template v-else>
      <p role="alert" class="max-w-md text-sm">{{ errorMessage }}</p>
      <button
        type="button"
        class="rounded-md border border-(--contrast-border-color) px-3 py-1.5 text-sm"
        aria-label="Back to book"
        @click="backToBook"
      >
        Back to book
      </button>
    </template>
  </div>
</template>
