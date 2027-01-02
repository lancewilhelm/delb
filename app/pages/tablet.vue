<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import TabletIdleCoverFrame from '~/components/Tablet/TabletIdleCoverFrame.vue';
import TabletIdleScrolling from '~/components/Tablet/TabletIdleScrolling.vue';
import TabletReadingDesk from '~/components/Tablet/TabletReadingDesk.vue';
import TabletSettingsModal from '~/components/Tablet/TabletSettingsModal.vue';
import { useHead } from '~/composables/useHead';
import { useToastStore } from '~/stores/toast';
import type {
  TabletBook,
  TabletCoverItem,
  TabletDevicePrefs,
  TabletReader,
  TabletState,
} from '~/types/tablet';
import { $fetch } from '~/utils/apiFetch';
import {
  isNightHour,
  loadTabletDevicePrefs,
  saveTabletDevicePrefs,
} from '~/utils/tabletDisplay';

useHead({ title: 'Tablet Display — Delb' });

const STATE_POLL_MS = 60_000;
const COVERS_POLL_MS = 15 * 60_000;
const CLOCK_CHECK_MS = 30_000;

const route = useRoute();
const toast = useToastStore();

const prefs = ref<TabletDevicePrefs>(loadTabletDevicePrefs());
const mode = ref<'idle' | 'desk'>(
  route.query.view === 'desk' ? 'desk' : 'idle',
);
const settingsOpen = ref(false);
const loading = ref(true);
const savingBookId = ref<string | null>(null);

const readers = ref<TabletReader[]>([]);
const activeReaderId = ref('');
const covers = ref<TabletCoverItem[]>([]);
const now = ref(new Date());

const night = computed(() => isNightHour(now.value, prefs.value));

const activeReader = computed(
  () =>
    readers.value.find((reader) => reader.userId === activeReaderId.value) ??
    readers.value[0] ??
    null,
);

const featured = computed<{
  book: TabletBook | null;
  readerName: string | null;
}>(() => {
  const preferred = activeReader.value;
  if (preferred?.reading[0]) {
    return {
      book: preferred.reading[0],
      readerName: readers.value.length > 1 ? preferred.name : null,
    };
  }
  const anyReading = readers.value.find((reader) => reader.reading.length > 0);
  if (anyReading?.reading[0]) {
    return {
      book: anyReading.reading[0],
      readerName: readers.value.length > 1 ? anyReading.name : null,
    };
  }
  if (preferred?.queue[0]) {
    return {
      book: preferred.queue[0],
      readerName: readers.value.length > 1 ? preferred.name : null,
    };
  }
  return { book: null, readerName: null };
});

const scrollingOrder = computed<'color' | 'mixed'>(() =>
  prefs.value.idleMode === 'scrolling-mixed' ? 'mixed' : 'color',
);

async function fetchState() {
  try {
    const res = await $fetch<{ success: boolean; data: TabletState }>(
      '/api/tablet/state',
    );
    const list = res.data?.readers ?? [];
    readers.value = list;
    const stillExists = list.some(
      (reader) => reader.userId === activeReaderId.value,
    );
    if (!stillExists) {
      activeReaderId.value = res.data?.selfUserId || list[0]?.userId || '';
    }
  } catch {
    if (loading.value) {
      toast.show('Could not load reading state.', { tone: 'error' });
    }
  } finally {
    loading.value = false;
  }
}

async function fetchCovers() {
  try {
    const res = await $fetch<{
      success: boolean;
      data: { items: TabletCoverItem[]; total: number };
    }>('/api/tablet/covers', {
      query: { limit: 120 },
    });
    covers.value = res.data?.items ?? [];
  } catch {
    // Keep existing covers on transient failure.
  }
}

type BookUpdatePayload = {
  userId: string;
  bookId: string;
  status?: string;
  progressPage?: number | null;
  progressPercent?: number | null;
  rating?: number | null;
};

async function handleUpdateBook(payload: BookUpdatePayload) {
  resetIdleTimer();
  savingBookId.value = payload.bookId;
  try {
    const body: Record<string, unknown> = {};
    if (payload.status !== undefined) body.status = payload.status;
    if (payload.progressPage !== undefined)
      body.progressPage = payload.progressPage;
    if (payload.progressPercent !== undefined)
      body.progressPercent = payload.progressPercent;
    if (payload.rating !== undefined) body.rating = payload.rating;

    await $fetch(
      `/api/tablet/readers/${encodeURIComponent(payload.userId)}/books/${encodeURIComponent(payload.bookId)}`,
      {
        method: 'PUT',
        body,
      },
    );
    await fetchState();
  } catch {
    toast.show('Could not save that update.', { tone: 'error' });
    await fetchState();
  } finally {
    savingBookId.value = null;
  }
}

function updatePrefs(next: TabletDevicePrefs) {
  prefs.value = next;
  saveTabletDevicePrefs(next);
  resetIdleTimer();
}

function wakeDesk() {
  mode.value = 'desk';
  resetIdleTimer();
}

function enterIdle() {
  clearIdleTimer();
  settingsOpen.value = false;
  mode.value = 'idle';
}

function selectReader(userId: string) {
  activeReaderId.value = userId;
  resetIdleTimer();
}

// ------------------------------
// Idle timer
// ------------------------------
let idleTimer: ReturnType<typeof setTimeout> | undefined;

function clearIdleTimer() {
  if (idleTimer !== undefined) {
    clearTimeout(idleTimer);
    idleTimer = undefined;
  }
}

function resetIdleTimer() {
  clearIdleTimer();
  const seconds = prefs.value.idleTimeoutSeconds;
  if (mode.value !== 'desk' || settingsOpen.value || seconds <= 0) return;
  idleTimer = setTimeout(() => {
    if (!settingsOpen.value) mode.value = 'idle';
  }, seconds * 1000);
}

watch([mode, settingsOpen, () => prefs.value.idleTimeoutSeconds], () => {
  resetIdleTimer();
});

// ------------------------------
// Screen Wake Lock (best-effort)
// ------------------------------
type WakeLockSentinelLike = { release: () => Promise<void> };
type NavigatorWithWakeLock = Navigator & {
  wakeLock?: { request: (type: 'screen') => Promise<WakeLockSentinelLike> };
};

let wakeLock: WakeLockSentinelLike | null = null;

async function releaseWakeLock() {
  const current = wakeLock;
  wakeLock = null;
  if (!current) return;
  try {
    await current.release();
  } catch {
    // Ignore release errors when the tab is already hidden.
  }
}

async function syncWakeLock() {
  if (typeof navigator === 'undefined' || typeof document === 'undefined') {
    return;
  }
  const api = (navigator as NavigatorWithWakeLock).wakeLock;
  if (!api) return;
  if (document.visibilityState !== 'visible' || night.value) {
    await releaseWakeLock();
    return;
  }
  if (wakeLock) return;
  try {
    wakeLock = await api.request('screen');
  } catch {
    // Some browsers or power states refuse wake lock.
  }
}

watch(night, () => {
  void syncWakeLock();
});

function onVisibilityChange() {
  void syncWakeLock();
  if (
    typeof document !== 'undefined' &&
    document.visibilityState === 'visible'
  ) {
    now.value = new Date();
    void fetchState();
  }
}

let statePoll: ReturnType<typeof setInterval> | undefined;
let coversPoll: ReturnType<typeof setInterval> | undefined;
let clockPoll: ReturnType<typeof setInterval> | undefined;

onMounted(() => {
  void fetchState();
  void fetchCovers();
  void syncWakeLock();
  resetIdleTimer();
  document.addEventListener('visibilitychange', onVisibilityChange);
  statePoll = setInterval(() => {
    void fetchState();
  }, STATE_POLL_MS);
  coversPoll = setInterval(() => {
    void fetchCovers();
  }, COVERS_POLL_MS);
  clockPoll = setInterval(() => {
    now.value = new Date();
  }, CLOCK_CHECK_MS);
});

onBeforeUnmount(() => {
  clearIdleTimer();
  if (statePoll) clearInterval(statePoll);
  if (coversPoll) clearInterval(coversPoll);
  if (clockPoll) clearInterval(clockPoll);
  document.removeEventListener('visibilitychange', onVisibilityChange);
  void releaseWakeLock();
});
</script>

<template>
  <div class="tablet-page">
    <template v-if="mode === 'idle'">
      <TabletIdleCoverFrame
        v-if="prefs.idleMode === 'cover-frame'"
        :book="featured.book"
        :reader-name="featured.readerName"
        :night="night"
        @wake="wakeDesk"
      />
      <TabletIdleScrolling
        v-else
        :covers="covers"
        :order="scrollingOrder"
        :night="night"
        :featured-book="featured.book"
        :featured-reader-name="featured.readerName"
        @wake="wakeDesk"
      />
    </template>
    <TabletReadingDesk
      v-else
      :readers="readers"
      :active-reader-id="activeReaderId"
      :loading="loading"
      :saving-book-id="savingBookId"
      @select-reader="selectReader"
      @update-book="handleUpdateBook"
      @enter-idle="enterIdle"
      @open-settings="settingsOpen = true"
      @activity="resetIdleTimer"
    />
    <TabletSettingsModal
      :open="settingsOpen"
      :prefs="prefs"
      @update:prefs="updatePrefs"
      @close="settingsOpen = false"
      @exit="settingsOpen = false"
    />
  </div>
</template>

<style scoped>
.tablet-page {
  width: 100%;
  height: var(--viewport-height);
  overflow: hidden;
  background: var(--bg-color);
}
</style>
