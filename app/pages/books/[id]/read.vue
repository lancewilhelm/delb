<script setup lang="ts">
import {
  computed,
  defineAsyncComponent,
  onBeforeUnmount,
  onMounted,
  ref,
} from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useHead } from '~/composables/useHead';
import { useUserSettingsStore } from '~/stores/userSettings';
import type { ReaderTheme } from '~/stores/userSettings';
import { readerPalette, readerRootStyle } from '~/utils/epub/themes';
import { navigateBackOrReplace } from '~/utils/navigation';
import {
  readerEndpoints,
  READER_FORMATS,
  selectReaderFile,
  type ReaderFormat,
  type ReaderSource,
} from '~/utils/readerFile';
import { readResponseError } from '~/utils/responseError';
import '~/components/Readers/reader-chrome.css';

const EpubReader = defineAsyncComponent(
  () => import('~/components/Readers/EpubReader.vue'),
);
const ComicReader = defineAsyncComponent(
  () => import('~/components/Readers/ComicReader.vue'),
);
const PdfReader = defineAsyncComponent(
  () => import('~/components/Readers/PdfReader.vue'),
);

useHead({ title: 'Reader' });

type ReaderFileRow = { id?: string; format?: string | null };
type ConversionStatus = 'queued' | 'running' | 'succeeded' | 'failed';
type ConversionTask = { status: ConversionStatus; error: string | null };

const POLL_INTERVAL_MS = 1500;

const props = defineProps<{ source: ReaderSource }>();
const route = useRoute();
const router = useRouter();
const endpoints = readerEndpoints(props.source);
const openQuote =
  typeof route.query.quote === 'string' ? route.query.quote : undefined;

const loading = ref(true);
const errorMessage = ref<string | null>(null);
const bookTitle = ref('');
const progressSyncEnabled = ref(false);
/** The reader's own status and rating, or null without a signed-in reader. */
const reading = ref<{ finished: boolean; rating: number | null } | null>(null);
const file = ref<{ id: string; format: ReaderFormat } | null>(null);
/** The MOBI or AZW3 file that an editor can convert, when nothing else can be read. */
const convertibleFileId = ref('');
const converting = ref(false);
const convertError = ref('');
let pollTimer: ReturnType<typeof setTimeout> | undefined;
let disposed = false;

const userSettings = useUserSettingsStore();
const theme = userSettings.settingRef<ReaderTheme>('reader.theme');
const textOpacity = userSettings.settingRef<number>('reader.textOpacity');
const dimInterface = userSettings.settingRef<boolean>('reader.dimInterface');
const rootStyle = computed(() =>
  readerRootStyle(readerPalette(theme.value), {
    textOpacity: textOpacity.value,
    dimInterface: dimInterface.value,
  }),
);

const bookApi = computed(() =>
  props.source.kind === 'book'
    ? `/api/books/${encodeURIComponent(props.source.bookId)}`
    : null,
);

function backToBook() {
  navigateBackOrReplace(router, endpoints.back);
}

function isConvertible(format: string) {
  const value = format.trim().toLowerCase();
  return value === 'azw3' || value === 'mobi';
}

async function loadBook() {
  loading.value = true;
  errorMessage.value = null;
  convertibleFileId.value = '';
  try {
    const res = await fetch(endpoints.book, { cache: 'no-store' });
    if (!res.ok) throw new Error('This book could not be found.');
    const json = (await res.json().catch(() => null)) as {
      data?: {
        book?: {
          title?: string;
          canEdit?: boolean;
          userProgressSyncEnabled?: boolean | null;
          userStatus?: string | null;
          userRating?: number | null;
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
    reading.value = bookApi.value
      ? {
          finished: book?.userStatus === 'finished',
          rating: book?.userRating ?? null,
        }
      : null;
    const files = (json?.data?.files ?? book?.files ?? []).filter(
      (f): f is { id: string; format: string } =>
        typeof f.id === 'string' && typeof f.format === 'string',
    );
    const selected = selectReaderFile(files, route.query.format);
    if (!selected) {
      const convertible = files
        .filter((f) => isConvertible(f.format))
        .sort(
          (a, b) =>
            Number(b.format.trim().toLowerCase() === 'azw3') -
            Number(a.format.trim().toLowerCase() === 'azw3'),
        );
      if (bookApi.value && book?.canEdit && convertible[0]) {
        convertibleFileId.value = convertible[0].id;
        void pollConversion();
        throw new Error(
          'This book has no EPUB, PDF, or CBZ file to read. Convert its ' +
            `${convertible[0].format.trim().toUpperCase()} file to EPUB to read it here.`,
        );
      }
      throw new Error(
        convertible.length
          ? 'This book has no EPUB, PDF, or CBZ file to read. Ask an editor to convert it to EPUB, or download the file.'
          : 'This book has no EPUB, PDF, or CBZ file to read.',
      );
    }
    file.value = {
      id: selected.id,
      format:
        READER_FORMATS.find(
          (format) => format === selected.format.trim().toLowerCase(),
        ) ?? 'epub',
    };
  } catch (err) {
    errorMessage.value =
      err instanceof Error ? err.message : 'This book could not be opened.';
  } finally {
    loading.value = false;
  }
}

/** Follow the book's latest conversion, and open the EPUB when it succeeds. */
async function pollConversion() {
  clearTimeout(pollTimer);
  if (!bookApi.value || disposed) return;
  let task: ConversionTask | null = null;
  try {
    const res = await fetch(`${bookApi.value}/file-tasks`, {
      cache: 'no-store',
    });
    if (res.ok) {
      const json = (await res.json().catch(() => null)) as {
        data?: { latestConversion?: ConversionTask | null };
      } | null;
      task = json?.data?.latestConversion ?? null;
    }
  } catch {
    // A failed poll is retried while a conversion runs.
  }
  if (disposed) return;
  const active = task?.status === 'queued' || task?.status === 'running';
  if (active || (converting.value && !task)) {
    converting.value = true;
    pollTimer = setTimeout(() => void pollConversion(), POLL_INTERVAL_MS);
    return;
  }
  if (!converting.value) return;
  converting.value = false;
  if (task?.status === 'succeeded') {
    await loadBook();
  } else if (task?.status === 'failed') {
    convertError.value = task.error || 'The conversion failed.';
  }
}

async function convertToEpub() {
  const sourceFileId = convertibleFileId.value;
  if (!bookApi.value || !sourceFileId || converting.value) return;
  convertError.value = '';
  converting.value = true;
  try {
    const res = await fetch(`${bookApi.value}/conversions`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ sourceFileId, replaceExisting: false }),
    });
    if (res.status === 409) {
      const body = (await res.json().catch(() => null)) as {
        data?: { code?: string };
        message?: string;
      } | null;
      const code = body?.data?.code;
      // Someone else converted the book or started a conversion meanwhile.
      if (code === 'epub_exists') {
        converting.value = false;
        await loadBook();
        return;
      }
      if (code !== 'conversion_in_progress') {
        throw new Error(body?.message || 'Could not start the conversion.');
      }
    } else if (!res.ok) {
      throw new Error(
        await readResponseError(res, 'Could not start the conversion.'),
      );
    }
    await pollConversion();
  } catch (err) {
    converting.value = false;
    convertError.value =
      err instanceof Error ? err.message : 'Could not start the conversion.';
  }
}

onMounted(() => void loadBook());
onBeforeUnmount(() => {
  disposed = true;
  clearTimeout(pollTimer);
});
</script>

<template>
  <PdfReader
    v-if="file?.format === 'pdf'"
    :source="source"
    :file-id="file.id"
    :title="bookTitle"
    :progress-sync-enabled="progressSyncEnabled"
    :reading="reading"
    :open-quote="openQuote"
    @back="backToBook"
  />
  <ComicReader
    v-else-if="file?.format === 'cbz'"
    :source="source"
    :file-id="file.id"
    :title="bookTitle"
    :progress-sync-enabled="progressSyncEnabled"
    :reading="reading"
    @back="backToBook"
  />
  <EpubReader
    v-else-if="file"
    :source="source"
    :file-id="file.id"
    :title="bookTitle"
    :progress-sync-enabled="progressSyncEnabled"
    :reading="reading"
    :open-quote="openQuote"
    @back="backToBook"
  />
  <section
    v-else
    class="reader-root flex h-full w-full flex-col items-center justify-center gap-4 p-6 text-center"
    :style="rootStyle"
    aria-label="Reader"
  >
    <p v-if="loading" role="status" class="text-sm reader-muted">
      Opening book…
    </p>
    <template v-else>
      <h1 v-if="bookTitle" class="max-w-md text-lg font-medium">
        {{ bookTitle }}
      </h1>
      <p role="alert" class="max-w-md text-sm reader-muted">
        {{ errorMessage }}
      </p>
      <p v-if="convertError" role="alert" class="max-w-md text-sm">
        {{ convertError }}
      </p>
      <div class="flex flex-wrap justify-center gap-2">
        <button
          v-if="convertibleFileId"
          type="button"
          class="reader-pill reader-pill--primary"
          :disabled="converting"
          :aria-busy="converting"
          @click="convertToEpub"
        >
          <Icon
            :name="converting ? 'lucide:loader-circle' : 'lucide:book-open'"
            class="text-sm"
            :class="{ 'animate-spin': converting }"
          />
          {{ converting ? 'Converting to EPUB…' : 'Convert to EPUB' }}
        </button>
        <button type="button" class="reader-pill" @click="backToBook">
          Back to book
        </button>
      </div>
      <p v-if="converting" role="status" class="text-xs reader-muted">
        The reader opens when the EPUB is ready. This takes up to a minute.
      </p>
    </template>
  </section>
</template>
