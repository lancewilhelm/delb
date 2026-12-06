<script setup lang="ts">
import { computed, nextTick, ref, useId } from 'vue';
import { useAuth } from '~/composables/useAuth';
import {
  openDeleteBookModal,
  openSendToKindleModal,
  openShelvesModal,
} from '~/composables/useBookQuickActions';
import { useDismissibleLayer } from '~/composables/useDismissibleLayer';
import {
  getKindleAvailability,
  type KindleAvailability,
} from '~/composables/useKindleAvailability';
import {
  focusMenuItem,
  handleMenuKeydown,
} from '~/composables/useMenuKeyboard';
import { useShareCardStore } from '~/stores/shareCard';
import { useUserSettingsStore } from '~/stores/userSettings';
import { $fetch } from '~/utils/apiFetch';
import {
  fetchBookDownload,
  getBookDownloadChoices,
  saveDownloadBlob,
} from '~/utils/bookDownload';
import type { CachedBookFile } from '~/utils/bookPreviewCache';
import {
  noReadingStatus,
  readingStatusOptions,
  type BookStatusChange,
} from '~/utils/bookReadingStatus';
import { clampFixedPosition } from '~/utils/floatingPosition';
import { navigateTo } from '~/utils/navigation';
import type { UserBookStatusValue } from '~~/shared/reading-status';

type StatusResponse =
  | { success: true; data: { status: UserBookStatusValue | null } }
  | { success: false; message: string };

type BookFilesResponse = {
  success: true;
  data: { files: CachedBookFile[] };
};

const statusOptions = [...readingStatusOptions, noReadingStatus];

const props = withDefaults(
  defineProps<{
    bookId: string;
    bookTitle: string;
    bookAuthors?: string;
    initialStatus?: string | null;
    triggerVariant?: 'overlay' | 'row';
    disabled?: boolean;
  }>(),
  {
    bookAuthors: '',
    initialStatus: null,
    triggerVariant: 'overlay',
    disabled: false,
  },
);

const emit = defineEmits<{
  (e: 'status-change', change: BookStatusChange): void;
  (e: 'shelves-change'): void;
  (e: 'deleted', bookId: string): void;
}>();

const { canEditCatalog } = useAuth();
const shareCard = useShareCardStore();
const userSettingsStore = useUserSettingsStore();

const triggerRef = ref<HTMLButtonElement | null>(null);
const panelRef = ref<HTMLElement | null>(null);
const isOpen = ref(false);
const openedViaTrigger = ref(true);
const anchorMode = ref<'trigger' | 'pointer'>('trigger');
const pointerOrigin = ref({ x: 0, y: 0 });
const menuPos = ref({ x: 0, y: 0 });

const currentStatus = ref<UserBookStatusValue | null>(
  normalizeStatus(props.initialStatus),
);
const statusUnavailable = ref(false);
const statusPending = ref(false);
const actionError = ref('');

let cachedFilesForBookId: string | null = null;
let cachedFiles: CachedBookFile[] | undefined;
const files = ref<CachedBookFile[]>([]);
const filesLoaded = ref(false);
const kindleAvailability = ref<KindleAvailability | null>(null);
let openToken = 0;

const statusLabelId = useId();

const downloadChoices = computed(() => getBookDownloadChoices(files.value));

const kindleFiles = computed(() =>
  files.value
    .map((file) => ({ id: file.id, format: file.format.trim().toLowerCase() }))
    .filter((file) => file.format === 'epub' || file.format === 'pdf'),
);

const hasKindleEmail = computed(() =>
  Boolean(userSettingsStore.settings.kindleEmail.trim()),
);

function normalizeStatus(
  value: string | null | undefined,
): UserBookStatusValue | null {
  if (
    value === 'to_be_read' ||
    value === 'reading' ||
    value === 'finished' ||
    value === 'dnf'
  ) {
    return value;
  }
  return null;
}

function guessDownloadFilename(title: string, file?: CachedBookFile | null) {
  const safeTitle = (title || 'book')
    .trim()
    .replace(/[\\/:*?"<>|]+/g, '_')
    .replace(/\s+/g, ' ');
  const ext = (file?.format || 'epub').trim().toLowerCase() || 'epub';
  return `${safeTitle}.${ext}`;
}

function positionPanel() {
  if (typeof window === 'undefined') return;
  const panel = panelRef.value;
  if (!panel) return;
  const panelRect = panel.getBoundingClientRect();

  if (anchorMode.value === 'pointer') {
    menuPos.value = clampFixedPosition({
      x: pointerOrigin.value.x,
      y: pointerOrigin.value.y,
      panelWidth: panelRect.width,
      panelHeight: panelRect.height,
      viewportWidth: window.innerWidth,
      viewportHeight: window.innerHeight,
      padding: 8,
    });
    return;
  }

  const trigger = triggerRef.value;
  if (!trigger) return;
  const triggerRect = trigger.getBoundingClientRect();
  const fitsBelow =
    triggerRect.bottom + 6 + panelRect.height <= window.innerHeight - 8;
  const desiredY = fitsBelow
    ? triggerRect.bottom + 6
    : triggerRect.top - panelRect.height - 6;

  menuPos.value = clampFixedPosition({
    x: triggerRect.right - panelRect.width,
    y: desiredY,
    panelWidth: panelRect.width,
    panelHeight: panelRect.height,
    viewportWidth: window.innerWidth,
    viewportHeight: window.innerHeight,
    padding: 8,
  });
}

async function hydrateMenuData(token: number) {
  const id = props.bookId;
  const statusEndpoint = `/api/books/${encodeURIComponent(id)}/status`;

  const statusPromise = $fetch<StatusResponse>(statusEndpoint)
    .then((response) => {
      if (token !== openToken) return;
      if (!response.success) throw new Error(response.message);
      currentStatus.value = response.data.status;
      statusUnavailable.value = false;
    })
    .catch(() => {
      if (token !== openToken) return;
      statusUnavailable.value = true;
    });

  const filesPromise = (async () => {
    if (cachedFiles !== undefined && cachedFilesForBookId === id) {
      files.value = cachedFiles;
      filesLoaded.value = true;
      return;
    }
    try {
      const res = await $fetch<BookFilesResponse>(
        `/api/books/${encodeURIComponent(id)}/files`,
      );
      if (token !== openToken) return;
      cachedFilesForBookId = id;
      cachedFiles = res?.data?.files ?? [];
      files.value = cachedFiles;
      filesLoaded.value = true;
    } catch {
      if (token !== openToken) return;
      files.value = [];
      filesLoaded.value = true;
    }
  })();

  const kindlePromise = getKindleAvailability().then((info) => {
    if (token !== openToken) return;
    kindleAvailability.value = info;
  });

  await Promise.all([statusPromise, filesPromise, kindlePromise]);
  if (token !== openToken || !isOpen.value) return;
  await nextTick();
  positionPanel();
}

function openMenu(
  mode: 'trigger' | 'pointer',
  coords?: { x: number; y: number },
) {
  if (props.disabled) return;
  actionError.value = '';
  statusUnavailable.value = false;
  currentStatus.value = normalizeStatus(props.initialStatus);
  anchorMode.value = mode;
  openedViaTrigger.value = mode === 'trigger';
  if (coords) {
    pointerOrigin.value = coords;
    menuPos.value = coords;
  }
  isOpen.value = true;

  const token = ++openToken;
  void nextTick(() => {
    positionPanel();
    focusMenuItem(panelRef.value, 'checked-or-first');
  });
  void hydrateMenuData(token);
}

function closeMenu(restoreFocus = false) {
  if (!isOpen.value) return;
  isOpen.value = false;
  openToken++;
  actionError.value = '';
  if (restoreFocus && openedViaTrigger.value) {
    triggerRef.value?.focus();
  }
}

function toggleFromButton() {
  if (isOpen.value) {
    closeMenu(false);
    return;
  }
  openMenu('trigger');
}

function openFromButton() {
  if (!isOpen.value) openMenu('trigger');
}

function openAt(x: number, y: number) {
  openMenu('pointer', { x, y });
}

useDismissibleLayer({
  open: isOpen,
  containers: [triggerRef, panelRef],
  closeOnScroll: true,
  closeOnResize: true,
  onDismiss: (reason) => closeMenu(reason === 'escape'),
});

function onPanelKeydown(event: KeyboardEvent) {
  handleMenuKeydown(event, panelRef.value, {
    onClose: (restoreFocus) => closeMenu(restoreFocus),
  });
}

async function selectStatus(value: UserBookStatusValue | null) {
  if (statusPending.value || statusUnavailable.value) return;
  const previous = currentStatus.value;
  statusPending.value = true;
  actionError.value = '';
  try {
    const endpoint = `/api/books/${encodeURIComponent(props.bookId)}/status`;
    const saved = await $fetch<StatusResponse>(endpoint, {
      method: 'POST',
      body: { status: value },
    });
    if (!saved.success) throw new Error(saved.message);
    currentStatus.value = saved.data.status;
    emit('status-change', { bookId: props.bookId, status: saved.data.status });
    if (saved.data.status === 'finished' && previous !== 'finished') {
      shareCard.notifyFinished({
        id: props.bookId,
        title: props.bookTitle || 'this book',
      });
    }
    closeMenu(true);
  } catch {
    actionError.value = 'Failed to save reading status. Please try again.';
  } finally {
    statusPending.value = false;
  }
}

function onEditMetadata() {
  closeMenu(false);
  void navigateTo(`/books/${encodeURIComponent(props.bookId)}?edit=1`);
}

function onAddToShelf() {
  closeMenu(false);
  openShelvesModal({
    bookId: props.bookId,
    bookTitle: props.bookTitle,
    onChanged: () => emit('shelves-change'),
  });
}

async function onDownload(file: CachedBookFile) {
  actionError.value = '';
  try {
    const { blob, filename } = await fetchBookDownload({
      path: `/api/books/${encodeURIComponent(props.bookId)}/download`,
      fileId: file.id,
    });
    saveDownloadBlob(
      blob,
      filename || guessDownloadFilename(props.bookTitle, file),
    );
    closeMenu(true);
  } catch {
    actionError.value = 'Could not download this book. Please try again.';
  }
}

function onSendToKindle() {
  if (!kindleAvailability.value?.available || !kindleFiles.value.length) return;
  closeMenu(false);
  openSendToKindleModal({
    bookId: props.bookId,
    bookTitle: props.bookTitle,
    files: kindleFiles.value,
    maxAttachmentBytes: kindleAvailability.value.maxAttachmentBytes,
    senderAddress: kindleAvailability.value.senderAddress,
  });
}

function onDeleteBook() {
  closeMenu(false);
  openDeleteBookModal({
    bookId: props.bookId,
    bookTitle: props.bookTitle,
    bookAuthors: props.bookAuthors,
    onDeleted: (id) => emit('deleted', id),
  });
}

defineExpose({ openAt });
</script>

<template>
  <button
    v-if="!disabled"
    ref="triggerRef"
    type="button"
    :class="
      triggerVariant === 'overlay'
        ? 'ui-card-menu-btn ui-card-menu-btn--overlay'
        : 'ui-btn ui-btn--quiet ui-btn--sm w-8 px-0'
    "
    aria-haspopup="menu"
    :aria-expanded="isOpen ? 'true' : 'false'"
    :aria-label="`Actions for ${bookTitle}`"
    @click.stop.prevent="toggleFromButton"
    @keydown.down.stop.prevent="openFromButton"
  >
    <Icon name="lucide:ellipsis" class="text-base" aria-hidden="true" />
  </button>

  <Teleport to="body">
    <div
      v-if="isOpen"
      ref="panelRef"
      role="menu"
      :aria-label="`Actions for ${bookTitle}`"
      class="fixed z-90 w-60 max-w-[calc(100vw-16px)] max-h-[calc(100dvh-16px)] overflow-y-auto ui-sheet ui-menu-panel"
      :style="{ left: `${menuPos.x}px`, top: `${menuPos.y}px` }"
      @click.stop
      @keydown="onPanelKeydown"
    >
      <div :id="statusLabelId" class="ui-menu-label" role="presentation">
        Reading status
      </div>
      <div role="group" :aria-labelledby="statusLabelId">
        <div
          v-if="statusUnavailable"
          role="menuitem"
          aria-disabled="true"
          class="ui-menu-item"
        >
          Reading status unavailable
        </div>
        <button
          v-for="option in statusOptions"
          v-else
          :key="option.value ?? 'none'"
          type="button"
          role="menuitemradio"
          class="ui-menu-item"
          :aria-checked="currentStatus === option.value ? 'true' : 'false'"
          :disabled="statusPending"
          @click="selectStatus(option.value)"
        >
          <span class="ui-menu-slot" aria-hidden="true">
            <Icon
              v-if="currentStatus === option.value"
              name="lucide:check"
              class="text-sm text-(--ui-main)"
            />
          </span>
          <span class="truncate">{{ option.label }}</span>
        </button>
      </div>

      <div class="ui-menu-sep" role="separator" />

      <button
        v-if="canEditCatalog"
        type="button"
        role="menuitem"
        class="ui-menu-item"
        @click="onEditMetadata"
      >
        <span class="ui-menu-slot" aria-hidden="true">
          <Icon name="lucide:pencil" class="text-sm" />
        </span>
        <span class="truncate">Edit metadata</span>
      </button>

      <button
        type="button"
        role="menuitem"
        class="ui-menu-item"
        @click="onAddToShelf"
      >
        <span class="ui-menu-slot" aria-hidden="true">
          <Icon name="lucide:library" class="text-sm" />
        </span>
        <span class="truncate">Add to shelf…</span>
      </button>

      <template v-if="filesLoaded && downloadChoices.length === 1">
        <button
          type="button"
          role="menuitem"
          class="ui-menu-item"
          @click="onDownload(downloadChoices[0]!.file)"
        >
          <span class="ui-menu-slot" aria-hidden="true">
            <Icon name="lucide:download" class="text-sm" />
          </span>
          <span class="truncate">Download</span>
        </button>
      </template>

      <template v-else-if="filesLoaded && downloadChoices.length > 1">
        <button
          v-for="choice in downloadChoices"
          :key="choice.file.id"
          type="button"
          role="menuitem"
          class="ui-menu-item"
          @click="onDownload(choice.file)"
        >
          <span class="ui-menu-slot" aria-hidden="true">
            <Icon name="lucide:download" class="text-sm" />
          </span>
          <span class="truncate">Download {{ choice.label }}</span>
        </button>
      </template>

      <template v-if="filesLoaded && kindleFiles.length > 0">
        <button
          v-if="kindleAvailability?.available"
          type="button"
          role="menuitem"
          class="ui-menu-item"
          @click="onSendToKindle"
        >
          <span class="ui-menu-slot" aria-hidden="true">
            <Icon name="lucide:send" class="text-sm" />
          </span>
          <span class="min-w-0 flex-1">
            <span class="block truncate">Send to Kindle</span>
            <span v-if="!hasKindleEmail" class="ui-menu-sub">
              Add a Kindle email first
            </span>
          </span>
        </button>

        <div
          v-else-if="kindleAvailability"
          role="menuitem"
          aria-disabled="true"
          class="ui-menu-item"
        >
          <span class="ui-menu-slot" aria-hidden="true">
            <Icon name="lucide:send" class="text-sm" />
          </span>
          <span class="min-w-0 flex-1">
            <span class="block truncate">Send to Kindle</span>
            <span class="ui-menu-sub">Not configured on this server</span>
          </span>
        </div>
      </template>

      <template v-if="canEditCatalog">
        <div class="ui-menu-sep" role="separator" />
        <button
          type="button"
          role="menuitem"
          class="ui-menu-item ui-menu-item--danger"
          @click="onDeleteBook"
        >
          <span class="ui-menu-slot" aria-hidden="true">
            <Icon name="lucide:trash-2" class="text-sm" />
          </span>
          <span class="truncate">Delete book…</span>
        </button>
      </template>

      <div
        v-if="actionError"
        role="alert"
        class="px-2.5 py-2 text-xs text-(--ui-error-ink) border-t border-(--ui-rule) mt-1"
      >
        {{ actionError }}
      </div>
    </div>
  </Teleport>
</template>
