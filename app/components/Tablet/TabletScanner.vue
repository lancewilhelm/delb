<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { useBarcodeCamera } from '~/composables/useBarcodeCamera';
import type { TabletBook, TabletScanCamera } from '~/types/tablet';
import type { CheckResult } from '~/types/wishlist';
import { $fetch } from '~/utils/apiFetch';

const props = defineProps<{
  readerId: string;
  readerName: string;
  camera: TabletScanCamera;
}>();
const emit = defineEmits<{
  open: [book: TabletBook];
  close: [];
  activity: [];
}>();

type ScanResponse = {
  data: {
    outcome: 'added' | 'marked' | 'already' | 'review' | 'not_found';
    book?: { id: string };
  };
};

const video = ref<HTMLVideoElement | null>(null);
const message = ref('');
const busy = ref(false);
/** A scanned book that the library does not have. */
const missing = ref<{ isbn: string; title: string; authors: string } | null>(
  null,
);
/** Only the newest scan may change the screen. */
let request = 0;

const { state, error, notABook, start } = useBarcodeCamera(
  video,
  () => true,
  (isbn) => void check(isbn),
  () => props.camera,
);
onMounted(start);
watch(() => props.camera, start);

const hint = computed(() => {
  if (state.value === 'starting') return 'Starting the camera…';
  if (notABook.value) return 'Not an ISBN. Look for one that starts with 978.';
  return 'Hold the barcode up to the camera. If it looks blurred, move it back.';
});

async function openBook(bookId: string, current: number) {
  const found = await $fetch<{ data: { items: TabletBook[] } }>(
    '/api/tablet/books',
    { query: { readerId: props.readerId, bookId } },
  );
  if (current !== request) return;
  const book = found.data.items[0];
  if (book) emit('open', book);
  else message.value = `${props.readerName} cannot see this book.`;
}

async function run(work: (current: number) => Promise<void>, failed: string) {
  emit('activity');
  const current = ++request;
  busy.value = true;
  message.value = '';
  try {
    await work(current);
  } catch {
    if (current === request) message.value = failed;
  } finally {
    if (current === request) busy.value = false;
  }
}

function check(isbn: string) {
  missing.value = null;
  return run(async (current) => {
    const { data } = await $fetch<{ data: CheckResult }>(
      '/api/wishlist/check',
      { query: { isbn } },
    );
    if (current !== request) return;
    if (data.owned) return openBook(data.owned.book.id, current);
    if (!data.item) {
      message.value = `No book was found for ${isbn}.`;
      return;
    }
    missing.value = {
      isbn,
      title: data.item.volumeInfo.title ?? isbn,
      authors: data.item.volumeInfo.authors?.join(', ') ?? '',
    };
    message.value =
      data.outcome === 'maybe'
        ? 'The library has a similar book. It may be another edition.'
        : 'The library does not have this book.';
  }, 'Could not check that book. Scan it again.');
}

function add(isbn: string) {
  return run(async (current) => {
    const { data } = await $fetch<ScanResponse>('/api/books/scan', {
      method: 'POST',
      body: { isbn },
    });
    if (current !== request) return;
    if (data.book) return openBook(data.book.id, current);
    message.value =
      data.outcome === 'review'
        ? 'This may be a book that you have. Use Add books in Delb to decide.'
        : 'No details were found, so the book was not added.';
  }, 'Could not add the book. The signed-in account must be able to edit the library.');
}
</script>

<template>
  <div class="scanner">
    <div class="scanner-view">
      <video
        ref="video"
        playsinline
        muted
        aria-label="Camera"
        :class="{ 'is-mirrored': camera === 'user', 'is-off': state !== 'on' }"
      />
      <div v-if="error" class="scanner-error" role="alert">
        <p>{{ error }}</p>
        <button type="button" class="scanner-btn" @click="start">
          Try again
        </button>
      </div>
    </div>
    <div class="scanner-side">
      <div role="status">
        <p v-if="busy">Checking…</p>
        <template v-else-if="message">
          <p v-if="missing" class="scanner-title">{{ missing.title }}</p>
          <p v-if="missing?.authors" class="scanner-dim">
            {{ missing.authors }}
          </p>
          <p>{{ message }}</p>
        </template>
        <p v-else-if="!error">{{ hint }}</p>
      </div>
      <button
        v-if="missing && !busy"
        type="button"
        class="scanner-btn"
        @click="add(missing.isbn)"
      >
        Add to library
      </button>
      <button type="button" class="scanner-btn" @click="emit('close')">
        Stop scanning
      </button>
    </div>
  </div>
</template>

<!-- Plain CSS only, for the same older WebViews as TabletReadingDesk. -->
<style scoped>
.scanner {
  display: flex;
  flex-wrap: wrap;
}
.scanner p {
  margin: 0 0 14px;
}
.scanner-view {
  position: relative;
  flex: 1 1 420px;
  height: 420px;
  margin: 0 32px 24px 0;
  overflow: hidden;
  border-radius: 12px;
  background: #000;
}
.scanner-view video {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}
/* A front camera feels natural only as a mirror. The reader gets the original. */
.scanner-view .is-mirrored {
  transform: scaleX(-1);
}
.scanner-view .is-off {
  visibility: hidden;
}
.scanner-error {
  position: absolute;
  top: 0;
  right: 0;
  bottom: 0;
  left: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 24px;
  color: #fff;
  text-align: center;
}
.scanner-side {
  flex: 1 1 280px;
}
.scanner .scanner-title {
  margin-bottom: 4px;
  font-size: 30px;
  font-weight: 600;
  line-height: 1.15;
  overflow-wrap: break-word;
}
.scanner-dim {
  color: var(--contrast-sub-color, var(--sub-color));
}
.scanner .scanner-btn {
  display: block;
  height: 64px;
  margin: 12px 0 0;
  padding: 0 24px;
  border: 2px solid var(--contrast-border-color, var(--sub-color));
  border-radius: 10px;
  background: none;
  color: inherit;
  font: inherit;
  cursor: pointer;
  touch-action: manipulation;
}
.scanner .scanner-btn:focus-visible {
  outline: 3px solid var(--contrast-main-color, var(--main-color));
  outline-offset: 3px;
}
</style>
