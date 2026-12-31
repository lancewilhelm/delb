<script setup lang="ts">
import { useEventListener } from '@vueuse/core';
import { computed, nextTick, ref, watch } from 'vue';
import AddBooksManual from './AddBooks/AddBooksManual.vue';
import AddBooksScan from './AddBooks/AddBooksScan.vue';
import AddBooksSearch from './AddBooks/AddBooksSearch.vue';
import AddBooksUpload from './AddBooks/AddBooksUpload.vue';
import ModalWindow from '~/components/ModalWindow.vue';
import { useAuth } from '~/composables/useAuth';
import { useAddBooksStore } from '~/stores/addBooks';
import { useUiStore } from '~/stores/ui';

defineOptions({ name: 'BookAddModal' });

const uiStore = useUiStore();
const store = useAddBooksStore();
// Readers cannot add books, so they get only the scanner, and only its checks.
const { canEditCatalog } = useAuth();

const TABS = [
  { key: 'upload', label: 'Upload', icon: 'lucide:upload' },
  { key: 'search', label: 'Search', icon: 'lucide:search' },
  { key: 'scan', label: 'Scan', icon: 'lucide:scan-barcode' },
  { key: 'manual', label: 'Manual', icon: 'lucide:pen-line' },
] as const;
type Tab = (typeof TABS)[number]['key'];

const tab = ref<Tab>('upload');
const search = ref<InstanceType<typeof AddBooksSearch> | null>(null);
const scan = ref<InstanceType<typeof AddBooksScan> | null>(null);
const manual = ref<InstanceType<typeof AddBooksManual> | null>(null);

const toReview = computed<Partial<Record<Tab, number>>>(() => ({
  upload: store.uploadsToReview,
  scan: store.scansToReview,
}));

const summary = computed(() => {
  const counts: string[] = [];
  if (tab.value === 'upload' && store.uploads.length) {
    const finished = store.uploads.filter((row) =>
      ['added', 'replaced'].includes(row.status),
    ).length;
    counts.push(`${finished} of ${store.uploads.length} added`);
  }
  if (tab.value === 'scan' && store.scans.length)
    counts.push(`${store.scans.length} scanned`);
  if (tab.value === 'search' && search.value?.results.length)
    counts.push(
      `${search.value.results.length} ${search.value.results.length === 1 ? 'result' : 'results'}`,
    );
  if (toReview.value[tab.value])
    counts.push(`${toReview.value[tab.value]} to review`);
  if (tab.value === 'scan' && store.scansOffline)
    counts.push(`${store.scansOffline} waiting for signal`);
  return counts.join(' · ');
});

async function select(next: Tab) {
  tab.value = next;
  await nextTick();
  if (next === 'search') search.value?.focus();
  if (next === 'scan') scan.value?.focus();
}

function close() {
  uiStore.setAddBookModalVisible(false);
}

watch(
  () => uiStore.addBookModalVisible,
  async (open) => {
    if (!open) {
      store.clearFinished();
      return;
    }
    tab.value = canEditCatalog.value ? uiStore.addBookTab : 'scan';
    if (!canEditCatalog.value) store.checking = true;
    await nextTick();
    manual.value?.reset();
    if (tab.value === 'scan') scan.value?.focus();
  },
  { immediate: true },
);
store.resume();
useEventListener(window, 'online', () => void store.runScans());

async function continueScan(next: 'search' | 'manual', isbn: string) {
  if (next === 'search') search.value?.startPhysical();
  else manual.value?.startPhysical(isbn);
  await select(next);
  if (next === 'manual') manual.value?.focus();
}
</script>

<template>
  <ModalWindow
    :open="uiStore.addBookModalVisible"
    sheet
    :padded="false"
    aria-labelledby="add-books-title"
    @close="close"
  >
    <div
      class="flex flex-col gap-3 sm:gap-3.5 h-full px-4 pt-2 pb-[max(1rem,env(safe-area-inset-bottom))] sm:px-6 sm:pt-4"
    >
      <div class="flex items-center justify-between -mr-2.5">
        <h2 id="add-books-title" class="text-xl font-semibold">
          {{ canEditCatalog ? 'Add books' : 'Scan books' }}
        </h2>
        <button
          type="button"
          aria-label="Close"
          class="grid place-items-center size-11 text-xl opacity-80 hover:opacity-100 cursor-pointer"
          @click="close"
        >
          <Icon name="lucide:x" />
        </button>
      </div>

      <div
        v-if="canEditCatalog"
        class="grid grid-cols-4 gap-1.5 sm:gap-2"
        role="group"
        aria-label="How to add books"
      >
        <button
          v-for="option in TABS"
          :key="option.key"
          type="button"
          class="relative flex max-sm:flex-col items-center justify-center gap-0.5 sm:gap-2 min-h-13 sm:min-h-11.5 rounded-lg border text-[0.8125rem] sm:text-sm cursor-pointer transition-colors"
          :class="
            tab === option.key
              ? 'border-(--ui-main) bg-(--main-color)/20 font-semibold'
              : 'border-(--ui-rule) hover:bg-(--main-color)/10'
          "
          :aria-pressed="tab === option.key"
          @click="select(option.key)"
        >
          <Icon :name="option.icon" class="text-xl" />
          {{ option.label }}
          <span
            v-if="toReview[option.key]"
            class="absolute -top-1.5 -right-1 min-w-5 px-1.5 rounded-full bg-(--ui-main) text-(--ui-on-main) text-xs font-semibold leading-5 text-center"
          >
            {{ toReview[option.key] }}<span class="sr-only"> to review</span>
          </span>
        </button>
      </div>

      <p v-if="uiStore.addBookSeriesSlot" class="text-sm">
        The next book you add becomes number
        {{ uiStore.addBookSeriesSlot.number }} in
        {{ uiStore.addBookSeriesSlot.seriesName }}.
      </p>

      <!-- Hidden tabs stay mounted, so a search or a half-typed form is kept. -->
      <AddBooksUpload
        v-if="canEditCatalog"
        v-show="tab === 'upload'"
        class="flex-1"
      />
      <AddBooksSearch
        v-if="canEditCatalog"
        v-show="tab === 'search'"
        ref="search"
        class="flex-1"
        @close="close"
      />
      <AddBooksScan
        v-show="tab === 'scan'"
        ref="scan"
        class="flex-1"
        :active="tab === 'scan'"
        :can-edit="canEditCatalog"
        @continue-in="continueScan"
      />
      <AddBooksManual
        v-if="canEditCatalog"
        v-show="tab === 'manual'"
        ref="manual"
        class="flex-1"
        @close="close"
      />

      <div v-if="tab !== 'manual'" class="add-books-footer">
        <span class="text-(--ui-muted)" role="status">{{ summary }}</span>
        <button
          type="button"
          class="ui-btn ui-btn--primary max-sm:min-h-11"
          @click="close"
        >
          Done
        </button>
      </div>
    </div>
  </ModalWindow>
</template>

<style>
.add-books-footer {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-top: 12px;
  border-top: 1px solid var(--ui-rule);
}
</style>
