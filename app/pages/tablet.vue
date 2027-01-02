<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import TabletIdleCoverFrame from '~/components/Tablet/TabletIdleCoverFrame.vue';
import TabletIdleScrolling from '~/components/Tablet/TabletIdleScrolling.vue';
import TabletNightCovers from '~/components/Tablet/TabletNightCovers.vue';
import TabletReadingDesk from '~/components/Tablet/TabletReadingDesk.vue';
import TabletSettingsModal from '~/components/Tablet/TabletSettingsModal.vue';
import { useHead } from '~/composables/useHead';
import { useThemeAppearance } from '~/composables/useThemeAppearance';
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
  activeIdleScreen,
  isNightHour,
  loadTabletDevicePrefs,
  saveTabletDevicePrefs,
  selectFeaturedBook,
} from '~/utils/tabletDisplay';

useHead({ title: 'Tablet Display — Delb' });

const STATE_POLL_MS = 60_000;
const COVERS_POLL_MS = 15 * 60_000;
const CLOCK_CHECK_MS = 30_000;

const route = useRoute();
const toast = useToastStore();

const prefs = ref<TabletDevicePrefs>(loadTabletDevicePrefs());

// The device's theme replaces the account's theme only while this page is open.
const { preview: themeOverride } = useThemeAppearance();
watch(
  () => prefs.value.theme,
  (theme) => (themeOverride.value = theme),
  { immediate: true },
);
onBeforeUnmount(() => (themeOverride.value = null));

const mode = ref<'idle' | 'desk'>(
  route.query.view === 'desk' ? 'desk' : 'idle',
);
const settingsOpen = ref(false);
const loading = ref(true);
const savingBookId = ref<string | null>(null);

const readers = ref<TabletReader[]>([]);
const activeReaderId = ref('');
const covers = ref<TabletCoverItem[]>([]);
/** Counts the sets of covers, so that the scrolling wall fades to a new one. */
const coverSet = ref(0);
const now = ref(new Date());
const rotationStep = ref(0);
const coverFrameTurn = ref(0);

const night = computed(() => isNightHour(now.value, prefs.value));

const currentIdleScreen = computed(() =>
  activeIdleScreen(prefs.value, rotationStep.value),
);

const featured = computed(() =>
  selectFeaturedBook(
    readers.value,
    activeReaderId.value,
    prefs.value.idleMode === 'rotate' ? coverFrameTurn.value : 0,
  ),
);

/** Whether the covers that scroll are on the screen. */
const showsWall = computed(() =>
  night.value
    ? prefs.value.nightScreen === 'tide'
    : currentIdleScreen.value !== 'cover-frame',
);

const scrollingOrder = computed<'color' | 'mixed'>(() =>
  night.value || currentIdleScreen.value === 'scrolling-mixed'
    ? 'mixed'
    : 'color',
);

const idleTransitionName = computed(() =>
  night.value || prefs.value.idleTransition === 'fade' ? 'idle-fade' : '',
);

const idleRenderKey = computed(() => {
  const screen = night.value
    ? `night-${prefs.value.nightScreen}`
    : `${currentIdleScreen.value}:${rotationStep.value}`;
  return showsWall.value ? `${screen}:${coverSet.value}` : screen;
});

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
      query: { limit: 120, order: 'random' },
    });
    covers.value = res.data?.items ?? [];
    coverSet.value += 1;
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

// The progress entry that the next change to the same book corrects. Each visit
// to the desk starts a new one. Leaving the desk keeps it, because a change
// that was still waiting is sent then.
let lastEntry: { userId: string; bookId: string; logId: string } | null = null;
watch(mode, (next) => {
  if (next === 'desk') lastEntry = null;
});

// Updates run one after another, because a correction needs the entry that the
// update before it saved.
let updates: Promise<void> = Promise.resolve();
function handleUpdateBook(payload: BookUpdatePayload) {
  resetIdleTimer();
  updates = updates.then(() => saveBookUpdate(payload));
}

async function saveBookUpdate(payload: BookUpdatePayload) {
  savingBookId.value = payload.bookId;
  try {
    const body: Record<string, unknown> = {};
    if (payload.status !== undefined) body.status = payload.status;
    if (payload.progressPage !== undefined)
      body.progressPage = payload.progressPage;
    if (payload.progressPercent !== undefined)
      body.progressPercent = payload.progressPercent;
    if (payload.rating !== undefined) body.rating = payload.rating;

    const hasProgress =
      payload.progressPage !== undefined ||
      payload.progressPercent !== undefined;
    if (
      hasProgress &&
      lastEntry?.userId === payload.userId &&
      lastEntry.bookId === payload.bookId
    )
      body.progressLogId = lastEntry.logId;

    const res = await $fetch<{ data?: TabletBook }>(
      `/api/tablet/readers/${encodeURIComponent(payload.userId)}/books/${encodeURIComponent(payload.bookId)}`,
      {
        method: 'PUT',
        body,
      },
    );
    if (hasProgress || payload.status !== undefined) {
      const logId = res.data?.progressLogId;
      lastEntry = logId
        ? { userId: payload.userId, bookId: payload.bookId, logId }
        : null;
    }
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
// Idle screen rotation
// ------------------------------
let rotationTimer: ReturnType<typeof setInterval> | undefined;

function clearRotationTimer() {
  if (rotationTimer !== undefined) {
    clearInterval(rotationTimer);
    rotationTimer = undefined;
  }
}

function syncRotationTimer() {
  clearRotationTimer();
  if (
    mode.value !== 'idle' ||
    night.value ||
    prefs.value.idleMode !== 'rotate'
  ) {
    return;
  }
  const seconds = prefs.value.idleRotateSeconds;
  if (seconds <= 0) return;
  rotationTimer = setInterval(() => {
    const previous = activeIdleScreen(prefs.value, rotationStep.value);
    if (previous === 'cover-frame') {
      coverFrameTurn.value += 1;
    }
    rotationStep.value += 1;
  }, seconds * 1000);
}

watch(
  [
    mode,
    night,
    () => prefs.value.idleMode,
    () => prefs.value.idleRotateSeconds,
    () => prefs.value.idleRotateModes.join(','),
  ],
  () => {
    syncRotationTimer();
  },
);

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
  // Only the plain clock lets the tablet sleep.
  const maySleep = night.value && prefs.value.nightScreen === 'clock';
  if (document.visibilityState !== 'visible' || maySleep) {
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

watch([night, () => prefs.value.nightScreen], () => {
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
  syncRotationTimer();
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
  clearRotationTimer();
  if (statePoll) clearInterval(statePoll);
  if (coversPoll) clearInterval(coversPoll);
  if (clockPoll) clearInterval(clockPoll);
  document.removeEventListener('visibilitychange', onVisibilityChange);
  void releaseWakeLock();
});
</script>

<template>
  <div class="tablet-page">
    <div v-if="mode === 'idle'" class="idle-stage">
      <Transition :name="idleTransitionName">
        <TabletNightCovers
          v-if="
            night &&
            (prefs.nightScreen === 'bedside' ||
              prefs.nightScreen === 'lamplight')
          "
          :key="idleRenderKey"
          class="idle-layer"
          :screen="prefs.nightScreen"
          :readers="readers"
          :active-reader-id="activeReaderId"
          :covers="covers"
          @wake="wakeDesk"
        />
        <TabletIdleCoverFrame
          v-else-if="!showsWall"
          :key="idleRenderKey"
          class="idle-layer"
          :book="featured.book"
          :reader-name="featured.readerName"
          :night="night"
          @wake="wakeDesk"
        />
        <TabletIdleScrolling
          v-else
          :key="idleRenderKey"
          class="idle-layer"
          :covers="covers"
          :order="scrollingOrder"
          :night="night"
          :featured-book="featured.book"
          :featured-reader-name="featured.readerName"
          @wake="wakeDesk"
        />
      </Transition>
    </div>
    <TabletReadingDesk
      v-else
      :readers="readers"
      :active-reader-id="activeReaderId"
      :loading="loading"
      :saving-book-id="savingBookId"
      :scan-camera="prefs.scanCamera"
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
.idle-stage {
  position: relative;
  width: 100%;
  height: 100%;
  overflow: hidden;
  background: #000;
}
.idle-layer {
  position: absolute;
  top: 0;
  right: 0;
  bottom: 0;
  left: 0;
}
.idle-fade-enter-active,
.idle-fade-leave-active {
  transition: opacity 1.1s ease;
}
.idle-fade-enter-from,
.idle-fade-leave-to {
  opacity: 0;
}
@media (prefers-reduced-motion: reduce) {
  .idle-fade-enter-active,
  .idle-fade-leave-active {
    transition: none;
  }
}
</style>
