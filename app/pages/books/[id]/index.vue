<script setup lang="ts">
import { useClipboard, useResizeObserver } from '@vueuse/core';
import { useHead } from '~/composables/useHead';
import { useShareCardStore } from '~/stores/shareCard';
import { useUserSettingsStore } from '~/stores/userSettings';
import { $fetch } from '~/utils/apiFetch';
import { buildBookCoverUrl } from '~/utils/covers';
import {
  type CachedBookFile,
  fetchBookDetail,
  getBookPreview,
  invalidateBookDetail,
} from '~/utils/bookPreviewCache';
import { clearDashboardCache } from '~/utils/dashboardCache';
import {
  computed,
  defineAsyncComponent,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  watch,
} from 'vue';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import AppHeader from '~/components/AppHeader.vue';
import BookFileUpload from '~/components/Books/BookFileUpload.vue';
import BookCover from '~/components/BookCover.vue';
import BooksBookPersonalShelves from '~/components/Books/BookPersonalShelves.vue';
import BooksBookNotes from '~/components/Books/BookNotes.vue';
import BookProgressLog from '~/components/Books/BookProgressLog.vue';
import BooksBookProgressHistory from '~/components/Books/BookProgressHistory.vue';
import BooksBookReviewEditor from '~/components/Books/BookReviewEditor.vue';
import BooksBookShareMenu from '~/components/Books/BookShareMenu.vue';
import BookSendToKindle from '~/components/Books/BookSendToKindle.vue';
import BooksTbrRationaleEditor from '~/components/Books/TbrRationaleEditor.vue';
import ModalWindow from '~/components/ModalWindow.vue';
import UiDateInput from '~/components/ui/UiDateInput.vue';
import ViewSelectorDropdown from '~/components/ViewSelectorDropdown.vue';
import { readDownloadFilename } from '~/utils/downloadFilename';
import { sanitizeDescriptionHtml } from '~/utils/descriptionHtml';

const BookEditor = defineAsyncComponent(
  () => import('~/components/Books/BookEditor.vue'),
);

// Page metadata
useHead({
  title: 'Book',
});

type UserBookStatus = 'to_be_read' | 'reading' | 'finished' | 'dnf';

type Book = {
  id: string;
  title: string;
  coverImagePath?: string | null;
  spineRevision?: string | null;
  updatedAt?: string | number | Date;
  createdByUserId?: string | null;
  canEdit?: boolean;
  hasPhysicalCopy?: boolean;
  hasAudiobookCopy?: boolean;

  /**
   * Per-user rating for this book.
   * Stored as integer half-stars (1..10 => 0.5..5.0), or null if unset.
   */
  userRating?: number | null;

  /**
   * Per-user reading status for this book.
   * Mutually exclusive. Null means "unset".
   */
  userStatus?: UserBookStatus | null;
  userStatusStartedAt?: string | number | Date | null;
  userStatusFinishedAt?: string | number | Date | null;
  userStatusDnfAt?: string | number | Date | null;
  userStatusTbrRank?: number | null;
  userProgressSyncEnabled?: boolean | null;

  // New schema: authors are related entities (many-to-many)
  authors?: { id: string; name: string }[];

  // New schema: tags are related entities (many-to-many)
  tags?: { id: string; name: string }[];

  // Shared bibliographic genres (many-to-many)
  genres?: { id: string; name: string }[];

  // New schema: publisher is a related entity; API returns denormalized for now
  publisher?: { id: string; name: string } | null;

  // New schema: series is a related entity; API returns denormalized for now
  series?: { id: string; name: string; index?: number | null } | null;

  // New schema: identifiers (multiple possible types)
  identifiers?: { type: string; value: string }[];

  // New schema: files (multiple formats possible); API returns denormalized for now
  files?: CachedBookFile[];

  // Extended metadata (best-effort; may be null/undefined)
  description?: string | null;
  published?: string | null;
  language?: string | null;
  pages?: number | null;

  createdAt: string | number | Date;
};

type FetchErrorLike = {
  data?: { message?: string };
  statusMessage?: string;
  message?: string;
};

const route = useRoute();
const bookId = computed(() => String(route.params.id || ''));

const loading = ref(false);
const errorMessage = ref<string | null>(null);
const book = ref<Book | null>(null);

// ------------------------------
// Status (per-user, mutually exclusive)
// ------------------------------
const STATUS_OPTIONS = [
  { value: null as UserBookStatus | null, label: 'No status' },
  { value: 'to_be_read' as const, label: 'To be read' },
  { value: 'reading' as const, label: 'Reading' },
  { value: 'finished' as const, label: 'Finished' },
  { value: 'dnf' as const, label: 'DNF' },
] as const;

const statusSaving = ref(false);
const statusErrorMessage = ref<string | null>(null);
const statusMetaSaving = ref(false);
const statusMetaErrorMessage = ref<string | null>(null);

const startedAtInput = ref('');
const finishedAtInput = ref('');
const dnfAtInput = ref('');
const tbrRankInput = ref('');

const progressSyncSaving = ref(false);
const progressSyncErrorMessage = ref<string | null>(null);
const progressSyncEnabledValue = ref(false);

const progressHistoryRevision = ref(0);

function formatDateInput(value?: string | number | Date | null): string {
  if (!value) return '';
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return '';
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}-${m}-${day}`;
}

function syncStatusDateInputs() {
  startedAtInput.value = formatDateInput(book.value?.userStatusStartedAt);
  finishedAtInput.value = formatDateInput(book.value?.userStatusFinishedAt);
  dnfAtInput.value = formatDateInput(book.value?.userStatusDnfAt);
  const rawRank = book.value?.userStatusTbrRank;
  tbrRankInput.value =
    typeof rawRank === 'number' && Number.isFinite(rawRank)
      ? String(rawRank)
      : '';
}

function syncProgressSyncValue() {
  progressSyncEnabledValue.value = Boolean(book.value?.userProgressSyncEnabled);
}

const shareCard = useShareCardStore();
// The status before the select changed it, so a save can tell a new finish.
let statusBeforeEdit: UserBookStatus | null | undefined;

const selectedStatusValue = computed<string>({
  get() {
    // v-model on <select> works best with strings; use empty string for null
    const s = book.value?.userStatus ?? null;
    return s ?? '';
  },
  set(v) {
    // local optimistic update; commit happens via saveStatus()
    if (!book.value) return;
    chosenView.value ??= view.value;
    statusBeforeEdit = book.value.userStatus ?? null;
    book.value.userStatus = (
      v ? (v as UserBookStatus) : null
    ) as UserBookStatus | null;
  },
});

function applyStatusResponse(data?: {
  status?: UserBookStatus | null;
  startedAt?: string | number | Date | null;
  finishedAt?: string | number | Date | null;
  dnfAt?: string | number | Date | null;
  tbrRank?: number | null;
}) {
  if (!book.value) return;
  if (data && 'status' in data) {
    book.value.userStatus = (data?.status ?? null) as UserBookStatus | null;
  }
  if (data && 'startedAt' in data) {
    book.value.userStatusStartedAt = data?.startedAt ?? null;
  }
  if (data && 'finishedAt' in data) {
    book.value.userStatusFinishedAt = data?.finishedAt ?? null;
  }
  if (data && 'dnfAt' in data) {
    book.value.userStatusDnfAt = data?.dnfAt ?? null;
  }
  if (data && 'tbrRank' in data) {
    book.value.userStatusTbrRank = data?.tbrRank ?? null;
  }
  syncStatusDateInputs();
}

async function saveStatus(next: UserBookStatus | null) {
  if (!bookId.value) return;
  const previous = statusBeforeEdit;
  statusBeforeEdit = undefined;

  statusSaving.value = true;
  statusErrorMessage.value = null;

  try {
    const res = await fetch(
      `/api/books/${encodeURIComponent(bookId.value)}/status`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ status: next }),
      },
    );

    const text = await res.text().catch(() => '');

    const json = (text ? JSON.parse(text) : null) as {
      success?: boolean;
      data?: {
        status?: UserBookStatus | null;
        startedAt?: string | number | Date | null;
        finishedAt?: string | number | Date | null;
        dnfAt?: string | number | Date | null;
        tbrRank?: number | null;
      };
      message?: string;
    } | null;

    if (!res.ok || json?.success === false) {
      throw new Error(json?.message || `Failed to save status (${res.status})`);
    }

    applyStatusResponse(json?.data);
    invalidateBookDetail(bookId.value);
    clearDashboardCache();
    progressHistoryRevision.value++;
    if (json?.data?.status === 'finished' && previous !== 'finished') {
      shareCard.notifyFinished({
        id: bookId.value,
        title: book.value?.title || 'this book',
      });
    }
  } catch (err) {
    const e = err as FetchErrorLike;
    statusErrorMessage.value =
      e?.data?.message ||
      e?.statusMessage ||
      e?.message ||
      'Failed to save status';
  } finally {
    statusSaving.value = false;
  }
}

async function saveStatusDates(payload: {
  startedAt?: string | null;
  finishedAt?: string | null;
  dnfAt?: string | null;
}) {
  if (!bookId.value) return;

  statusMetaSaving.value = true;
  statusMetaErrorMessage.value = null;

  try {
    const res = await fetch(
      `/api/books/${encodeURIComponent(bookId.value)}/status`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      },
    );

    const text = await res.text().catch(() => '');
    const json = (text ? JSON.parse(text) : null) as {
      success?: boolean;
      data?: {
        status?: UserBookStatus | null;
        startedAt?: string | number | Date | null;
        finishedAt?: string | number | Date | null;
        dnfAt?: string | number | Date | null;
        tbrRank?: number | null;
      };
      message?: string;
    } | null;

    if (!res.ok || json?.success === false) {
      throw new Error(
        json?.message || `Failed to save status dates (${res.status})`,
      );
    }

    applyStatusResponse(json?.data);
    invalidateBookDetail(bookId.value);
    clearDashboardCache();
    progressHistoryRevision.value++;
  } catch (err) {
    const e = err as FetchErrorLike;
    statusMetaErrorMessage.value =
      e?.data?.message ||
      e?.statusMessage ||
      e?.message ||
      'Failed to save status dates';
    syncStatusDateInputs();
  } finally {
    statusMetaSaving.value = false;
  }
}

async function saveTbrRank(next: string) {
  if (!bookId.value) return;

  statusMetaSaving.value = true;
  statusMetaErrorMessage.value = null;

  try {
    const trimmed = (typeof next === 'string' ? next : (next ?? ''))
      .toString()
      .trim();
    const payload: { tbrRank?: number | null } = {};
    if (!trimmed) {
      payload.tbrRank = null;
    } else {
      const parsed = Number(trimmed);
      if (!Number.isFinite(parsed) || !Number.isInteger(parsed)) {
        throw new Error('TBR rank must be a whole number.');
      }
      payload.tbrRank = parsed;
    }

    const res = await fetch(
      `/api/books/${encodeURIComponent(bookId.value)}/status`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      },
    );

    const text = await res.text().catch(() => '');
    const json = (text ? JSON.parse(text) : null) as {
      success?: boolean;
      data?: {
        status?: UserBookStatus | null;
        startedAt?: string | number | Date | null;
        finishedAt?: string | number | Date | null;
        dnfAt?: string | number | Date | null;
        tbrRank?: number | null;
      };
      message?: string;
    } | null;

    if (!res.ok || json?.success === false) {
      throw new Error(
        json?.message || `Failed to save TBR rank (${res.status})`,
      );
    }

    applyStatusResponse(json?.data);
    invalidateBookDetail(bookId.value);
  } catch (err) {
    const e = err as FetchErrorLike;
    statusMetaErrorMessage.value =
      e?.data?.message ||
      e?.statusMessage ||
      e?.message ||
      'Failed to save TBR rank';
    syncStatusDateInputs();
  } finally {
    statusMetaSaving.value = false;
  }
}

async function saveProgressSync(next: boolean) {
  if (!bookId.value) return;

  progressSyncSaving.value = true;
  progressSyncErrorMessage.value = null;

  try {
    const res = await fetch(
      `/api/books/${encodeURIComponent(bookId.value)}/progress-sync`,
      {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ enabled: next }),
      },
    );

    const text = await res.text().catch(() => '');
    const json = (text ? JSON.parse(text) : null) as {
      success?: boolean;
      data?: { progressSyncEnabled?: boolean };
      message?: string;
    } | null;

    if (!res.ok || json?.success === false) {
      throw new Error(
        json?.message || `Failed to save progress sync (${res.status})`,
      );
    }

    if (book.value) {
      book.value.userProgressSyncEnabled =
        json?.data?.progressSyncEnabled ?? false;
    }
    invalidateBookDetail(bookId.value);
    syncProgressSyncValue();
    clearDashboardCache();
    progressHistoryRevision.value++;
  } catch (err) {
    const e = err as FetchErrorLike;
    progressSyncErrorMessage.value =
      e?.data?.message ||
      e?.statusMessage ||
      e?.message ||
      'Failed to save progress sync';
    syncProgressSyncValue();
  } finally {
    progressSyncSaving.value = false;
  }
}

const showStartedAt = computed(() => {
  const status = book.value?.userStatus ?? null;
  return (
    status === 'reading' ||
    status === 'finished' ||
    status === 'dnf' ||
    Boolean(book.value?.userStatusStartedAt)
  );
});

const showFinishedAt = computed(() => {
  const status = book.value?.userStatus ?? null;
  return status === 'finished' || Boolean(book.value?.userStatusFinishedAt);
});

const showDnfAt = computed(() => {
  const status = book.value?.userStatus ?? null;
  return status === 'dnf' || Boolean(book.value?.userStatusDnfAt);
});

const canEditBook = computed(() => Boolean(book.value?.canEdit));
const copiesSaving = ref(false);
const copiesError = ref('');
async function setCopy(kind: 'physical' | 'audiobook', value: boolean) {
  if (!book.value || copiesSaving.value) return;
  const id = book.value.id;
  copiesSaving.value = true;
  copiesError.value = '';
  try {
    const result = await $fetch<{ data: { updated: number } }>(
      '/api/books/bulk/copies',
      {
        method: 'POST',
        body: { bookIds: [id], [kind]: value },
      },
    );
    if (result.data.updated !== 1)
      throw new Error('You cannot edit this book.');
    invalidateBookDetail(id);
    if (book.value?.id !== id) return;
    if (kind === 'physical') book.value.hasPhysicalCopy = value;
    else book.value.hasAudiobookCopy = value;
  } catch (error) {
    copiesError.value =
      error instanceof Error ? error.message : 'Could not save copies.';
  } finally {
    copiesSaving.value = false;
  }
}

const showDeleteConfirm = ref(false);
const deleting = ref(false);

const descriptionExpanded = ref(false);
const descriptionContent = ref<HTMLElement | null>(null);
const longDescription = ref(false);
useResizeObserver(descriptionContent, () => {
  longDescription.value = (descriptionContent.value?.offsetHeight ?? 0) > 300;
});

// ------------------------------
// Rating (per-user, half-stars)
// ------------------------------
// Stored as integer half-stars (1..10). `null` means unset.
const ratingValue = ref<number | null>(null);
const ratingHoverValue = ref<number | null>(null);
const ratingSaving = ref(false);
const ratingError = ref('');

const effectiveRatingValue = computed(() => {
  return ratingHoverValue.value ?? ratingValue.value;
});

function clampHalfStarInt(v: number) {
  if (!Number.isFinite(v)) return null;
  const n = Math.round(v);
  if (n < 1) return 1;
  if (n > 10) return 10;
  return n;
}

function ratingToStarsText(v: number | null) {
  if (!v) return 'No rating';
  const stars = v / 2;
  // Keep one decimal only when needed
  const s = Number.isInteger(stars) ? String(stars) : stars.toFixed(1);
  return `${s} / 5`;
}

function iconForStarIndex(starIndex: number, v: number | null) {
  // starIndex is 1..5, v is half-star int 1..10 or null
  if (v == null) return 'lucide:star';

  const threshold = starIndex * 2; // full star boundary in half-star units
  if (v >= threshold) return 'typcn:star-full-outline';
  if (v === threshold - 1) return 'typcn:star-half-outline';
  return 'lucide:star';
}

function computeHalfStarValueFromPointer(
  e: MouseEvent,
  starIndex: number,
): number | null {
  const el = e.currentTarget as HTMLElement | null;
  if (!el) return null;

  const rect = el.getBoundingClientRect();
  const x = e.clientX - rect.left;
  const half = x < rect.width / 2 ? 1 : 2; // left=half, right=full
  return clampHalfStarInt(starIndex * 2 - (2 - half));
}

function onRatingMouseMove(e: MouseEvent, starIndex: number) {
  const v = computeHalfStarValueFromPointer(e, starIndex);
  if (v == null) return;
  ratingHoverValue.value = v;
}

function onRatingMouseLeave() {
  ratingHoverValue.value = null;
}

async function setRating(newRating: number | null) {
  if (!bookId.value || ratingSaving.value) return;

  ratingSaving.value = true;
  ratingError.value = '';
  try {
    const res = await fetch(
      `/api/books/${encodeURIComponent(bookId.value)}/rating`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ rating: newRating }),
      },
    );

    if (!res.ok) {
      const text = await res.text().catch(() => '');
      throw new Error(text || `Failed to save rating (${res.status}).`);
    }

    const json = (await res.json().catch(() => null)) as {
      success?: boolean;
      data?: { rating?: number | null };
    } | null;

    // Server returns half-star int or null
    const saved = (json?.data?.rating ?? null) as number | null;

    ratingValue.value = saved;
    if (book.value) book.value.userRating = saved;
    invalidateBookDetail(bookId.value);
  } catch (error) {
    ratingError.value =
      error instanceof Error ? error.message : 'Could not save rating.';
  } finally {
    ratingSaving.value = false;
  }
}

async function onRatingClick(e: MouseEvent, starIndex: number) {
  const v =
    e.detail === 0
      ? starIndex * 2
      : computeHalfStarValueFromPointer(e, starIndex);
  if (v == null) return;

  // Clicking the same value toggles it off (clear)
  const next = ratingValue.value === v ? null : v;
  await setRating(next);
}

const safeDescriptionHtml = computed(() => {
  const desc = book.value?.description;
  if (!desc) return '';
  return sanitizeDescriptionHtml(desc);
});

const spineFailed = ref(false);
const spineRatio = ref(1 / 3);
watch(
  () => [book.value?.id, book.value?.spineRevision],
  () => {
    spineFailed.value = false;
    spineRatio.value = 1 / 3;
  },
);
function onSpineLoaded(event: Event) {
  if (
    event.target instanceof HTMLImageElement &&
    event.target.naturalWidth &&
    event.target.naturalHeight
  )
    spineRatio.value = event.target.naturalWidth / event.target.naturalHeight;
}
const coverCacheKey = computed(() => {
  const raw = book.value?.updatedAt;
  if (!raw) return null;
  const ts = new Date(raw).getTime();
  if (Number.isNaN(ts)) return null;
  return String(ts);
});

const coverThumbUrl = computed(() => {
  const b = book.value;
  if (!b?.id || !b?.coverImagePath) return null;

  const base = buildBookCoverUrl({ bookId: b.id, variant: 'thumb' });
  const key = coverCacheKey.value;
  return key ? `${base}&v=${encodeURIComponent(key)}` : base;
});

/**
 * Full-resolution cover URL.
 *
 * Use the dedicated API so the client does not need to guess file extensions.
 * This returns the TRUE original cover bytes stored on disk (or best-effort fallback).
 */
const coverSourceUrl = computed(() => {
  const id = bookId.value;
  if (!id) return null;
  const key = coverCacheKey.value;
  const base = buildBookCoverUrl({ bookId: id, variant: 'source' });
  return key ? `${base}&v=${encodeURIComponent(key)}` : base;
});

const coverViewerOpen = ref(false);
const coverViewerSrc = ref<string | null>(null);

function openCoverViewer() {
  // Start optimistic: try the derived source URL; if it fails, we fall back to thumb in `onCoverViewerError`.
  coverViewerSrc.value = coverSourceUrl.value ?? coverThumbUrl.value;
  coverViewerOpen.value = Boolean(coverViewerSrc.value);
}

function closeCoverViewer() {
  coverViewerOpen.value = false;
  coverViewerSrc.value = null;
}

function onCoverViewerError() {
  // If the derived source wasn't available (wrong ext / missing file), fall back to thumb.
  if (coverViewerSrc.value !== coverThumbUrl.value) {
    coverViewerSrc.value = coverThumbUrl.value;
    return;
  }

  // If even thumb fails, close viewer.
  closeCoverViewer();
}

const downloadUrl = computed(() => {
  if (!bookId.value) return null;
  return `/api/books/${encodeURIComponent(bookId.value)}/download`;
});

const hasEpub = computed(() => {
  return (book.value?.files ?? []).some(
    (f) => (f.format || '').toLowerCase() === 'epub',
  );
});

const hasPdf = computed(() =>
  (book.value?.files ?? []).some(
    (file) => file.format?.trim().toLowerCase() === 'pdf',
  ),
);

const downloading = ref(false);

const downloadDropdownOpen = ref(false);
const downloadAnchorRef = ref<HTMLElement | null>(null);
const downloadPanelRef = ref<HTMLElement | null>(null);

function closeDownloadDropdown() {
  downloadDropdownOpen.value = false;
}

function toggleDownloadDropdown() {
  downloadDropdownOpen.value = !downloadDropdownOpen.value;
}

function onDocumentPointerDown(e: MouseEvent) {
  if (!downloadDropdownOpen.value) return;
  const target = e.target as Node | null;

  if (
    (downloadPanelRef.value &&
      target &&
      downloadPanelRef.value.contains(target)) ||
    (downloadAnchorRef.value &&
      target &&
      downloadAnchorRef.value.contains(target))
  ) {
    return;
  }

  closeDownloadDropdown();
}

function onDocumentKeyDown(e: KeyboardEvent) {
  if (!downloadDropdownOpen.value) return;
  if (e.key === 'Escape') closeDownloadDropdown();
}

onMounted(() => {
  document.addEventListener('mousedown', onDocumentPointerDown);
  document.addEventListener('keydown', onDocumentKeyDown);
});

onBeforeUnmount(() => {
  document.removeEventListener('mousedown', onDocumentPointerDown);
  document.removeEventListener('keydown', onDocumentKeyDown);
});

type BookFile = NonNullable<Book['files']>[number];

function getFileFormatLabel(file: BookFile) {
  const fmt = (file.format || '').trim().toLowerCase();
  if (fmt) return fmt.toUpperCase();

  // Fallback to extension from path when format is missing.
  const fromPath = (file.relativePath || '')
    .split('.')
    .pop()
    ?.trim()
    .toLowerCase();
  return (fromPath || 'FILE').toUpperCase();
}

const downloadChoices = computed(() => {
  const files = (book.value?.files ?? []) as BookFile[];
  if (!files.length) return [];

  const totals = new Map<string, number>();
  for (const f of files) {
    const key = getFileFormatLabel(f);
    totals.set(key, (totals.get(key) ?? 0) + 1);
  }

  const seen = new Map<string, number>();
  return files.map((file) => {
    const label = getFileFormatLabel(file);
    const next = (seen.get(label) ?? 0) + 1;
    seen.set(label, next);

    const total = totals.get(label) ?? 1;
    const displayLabel = total > 1 ? `${label} (${next})` : label;

    return { file, label: displayLabel };
  });
});

function guessDownloadFilename(b: Book, file?: BookFile | null) {
  const title = (b.title || 'book').trim();

  const preferred =
    file ??
    b.files?.find((f) => (f.format || '').toLowerCase() === 'epub') ??
    b.files?.[0];

  const ext = (preferred?.format || 'epub').trim().toLowerCase() || 'epub';
  return `${title}.${ext}`;
}

async function downloadBookFile(file?: BookFile | null) {
  if (!book.value || !downloadUrl.value || downloading.value) return;

  downloading.value = true;
  closeDownloadDropdown();

  try {
    const url = new URL(downloadUrl.value, window.location.origin);
    if (file?.id) {
      url.searchParams.set('fileId', file.id);
    }

    const res = await fetch(url.toString(), { method: 'GET' });
    if (!res.ok) {
      throw new Error(`Download failed (${res.status})`);
    }

    const blob = await res.blob();

    // Try to honor server-provided filename when available
    const contentDisposition = res.headers.get('content-disposition') || '';
    const filename =
      readDownloadFilename(contentDisposition) ||
      guessDownloadFilename(book.value, file ?? null);

    const blobUrl = URL.createObjectURL(blob);
    try {
      const a = document.createElement('a');
      a.href = blobUrl;
      a.download = filename;
      a.style.display = 'none';
      document.body.appendChild(a);
      a.click();
      a.remove();
    } finally {
      URL.revokeObjectURL(blobUrl);
    }
  } catch (err) {
    const e = err as FetchErrorLike;
    errorMessage.value =
      e?.data?.message ||
      e?.statusMessage ||
      e?.message ||
      'Failed to download book';
  } finally {
    downloading.value = false;
  }
}

function onDownloadClick() {
  const files = (book.value?.files ?? []) as BookFile[];
  if (!files.length || downloading.value) return;

  if (files.length === 1) {
    void downloadBookFile(files[0] ?? null);
    return;
  }

  toggleDownloadDropdown();
}

type DeleteBookMode = 'db_only' | 'everything';

const userSettingsStore = useUserSettingsStore();
const dashboardVisibilitySaving = ref(false);
const dashboardVisibilityFailed = ref(false);
const hiddenFromDashboard = computed(() => {
  const id = book.value?.id;
  return id
    ? Object.hasOwn(userSettingsStore.settings?.dashboardHiddenBooks ?? {}, id)
    : false;
});
watch(
  () => book.value?.id,
  () => {
    dashboardVisibilityFailed.value = false;
  },
);

async function updateDashboardVisibility() {
  const id = book.value?.id;
  if (!id || dashboardVisibilitySaving.value) return;
  dashboardVisibilitySaving.value = true;
  clearDashboardCache();
  try {
    if (dashboardVisibilityFailed.value) await userSettingsStore.flushPush();
    else
      await userSettingsStore.setDashboardBookHidden(
        id,
        !hiddenFromDashboard.value,
      );
    if (book.value?.id === id)
      dashboardVisibilityFailed.value = !userSettingsStore.synced;
  } finally {
    dashboardVisibilitySaving.value = false;
    clearDashboardCache();
  }
}

// Default to the user's saved preference (falls back to `everything` per store defaults)
const deleteMode = ref<DeleteBookMode>(
  (userSettingsStore.activeSettings.bookDelete
    ?.defaultMode as DeleteBookMode) ?? 'everything',
);

// “Remember my choice” toggle for this modal
const rememberDeleteChoice = ref(false);

const router = useRouter();
const chosenView = ref<'book' | 'reading' | null>(null);
const editing = computed(() => route.query.edit === '1' && canEditBook.value);
const view = computed(() =>
  editing.value
    ? 'book'
    : (chosenView.value ??
      (book.value?.userStatus === 'reading' ? 'reading' : 'book')),
);
const latestProgress = ref<{
  progressPercent: number;
  pageNumber: number | null;
} | null>(null);
const logOpen = ref(false);
const logButton = ref<HTMLButtonElement | null>(null);
function closeLogger() {
  logOpen.value = false;
  void nextTick(() => logButton.value?.focus());
}
function onProgressLogged() {
  progressHistoryRevision.value++;
  if (logOpen.value) closeLogger();
}
const statusLabel = computed(
  () =>
    STATUS_OPTIONS.find((option) => option.value === book.value?.userStatus)
      ?.label ?? '',
);
function fileName(relativePath: string) {
  return relativePath.split('/').pop() || relativePath;
}
const languageNames = new Intl.DisplayNames(undefined, { type: 'language' });
const identifierLabels = new Map([
  ['isbn13', 'ISBN-13'],
  ['isbn10', 'ISBN-10'],
  ['asin', 'ASIN'],
  ['google', 'Google Books ID'],
  ['hardcover', 'Hardcover ID'],
  ['goodreads', 'Goodreads ID'],
]);

function languageLabel(code: string) {
  try {
    return languageNames.of(code) ?? code;
  } catch {
    return code;
  }
}

function dateLabel(value: string | number | Date) {
  if (typeof value === 'string' && /^\d{4}$/.test(value)) return value;
  const monthOnly = typeof value === 'string' && /^\d{4}-\d{2}$/.test(value);
  const local = typeof value === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(value);
  const date = new Date(
    local ? value + 'T12:00:00' : monthOnly ? value + '-01T12:00:00' : value,
  );
  return Number.isNaN(date.getTime())
    ? String(value)
    : date.toLocaleDateString(undefined, {
        month: 'short',
        day: monthOnly ? undefined : 'numeric',
        year: 'numeric',
      });
}
function fileSummary(file: CachedBookFile) {
  const parts = [file.format.toUpperCase()];
  if (file.sizeBytes != null) {
    const divisor =
      file.sizeBytes >= 1024 ** 2
        ? 1024 ** 2
        : file.sizeBytes >= 1024
          ? 1024
          : 1;
    const units = divisor === 1 ? 'B' : divisor === 1024 ? 'KB' : 'MB';
    parts.push(
      new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 }).format(
        file.sizeBytes / divisor,
      ) +
        ' ' +
        units,
    );
  }
  if (file.createdAt) parts.push('added ' + dateLabel(file.createdAt));
  return parts.join(' · ');
}
function refreshFiles() {
  invalidateBookDetail(bookId.value);
  void loadBook();
}
function startEditing() {
  chosenView.value = 'book';
  void router.replace({ query: { ...route.query, edit: '1' } });
}
watch(
  () => route.query.edit,
  (next, previous) => {
    if (previous === '1' && next !== '1') {
      invalidateBookDetail(bookId.value);
      void loadBook();
    }
  },
);

async function deleteBook() {
  if (!bookId.value || deleting.value) return;

  deleting.value = true;
  errorMessage.value = null;

  try {
    const url = new URL(
      `/api/books/${encodeURIComponent(bookId.value)}`,
      window.location.origin,
    );

    // Server-supported delete modes (query param: `mode`)
    // - db_only:     DB rows only (no disk changes)
    // - everything:  DB rows + delete the book folder under `library/`
    url.searchParams.set('mode', deleteMode.value);

    // Persist preference if requested
    if (rememberDeleteChoice.value) {
      await userSettingsStore.updateSettings({
        bookDelete: {
          ...userSettingsStore.activeSettings.bookDelete,
          defaultMode: deleteMode.value,
        },
      });
    }

    const res = await fetch(url.toString(), {
      method: 'DELETE',
    });

    if (!res.ok) {
      throw new Error(`Delete failed (${res.status})`);
    }

    invalidateBookDetail(bookId.value);
    clearDashboardCache();
    showDeleteConfirm.value = false;
    router.back();
  } catch (err) {
    const e = err as FetchErrorLike;
    errorMessage.value =
      e?.data?.message ||
      e?.statusMessage ||
      e?.message ||
      'Failed to delete book';
  } finally {
    deleting.value = false;
  }
}

let bookLoadGeneration = 0;

function applyLoadedBook(loaded: Book | null) {
  book.value = loaded;
  syncStatusDateInputs();
  syncProgressSyncValue();
  ratingValue.value = loaded?.userRating ?? null;
  if (loaded?.title) {
    useHead({ title: loaded.title });
  }
}

function hydratePreview(id: string): boolean {
  if (!id) return false;
  const preview = getBookPreview(id) as Book | null;
  if (!preview) return false;
  applyLoadedBook(preview);
  return true;
}

// Seed immediately from cached card/prefetch state before mount so navigating
// from grid/list/dashboard paints cover + title + metadata on frame 0.
const initiallyHydrated = hydratePreview(bookId.value);
if (!initiallyHydrated && bookId.value) {
  loading.value = true;
}

async function loadBook() {
  const id = bookId.value;
  if (!id) return;

  const generation = ++bookLoadGeneration;
  errorMessage.value = null;

  const hasWarmBook = book.value?.id === id ? true : hydratePreview(id);
  loading.value = !hasWarmBook;

  try {
    const loaded = (await fetchBookDetail(id)) as Book | null;
    if (generation !== bookLoadGeneration) return;

    applyLoadedBook(loaded);

    if (!book.value) {
      errorMessage.value = 'Book not found';
    }
  } catch (err) {
    if (generation !== bookLoadGeneration) return;
    const e = err as FetchErrorLike;
    errorMessage.value =
      e?.data?.message ||
      e?.statusMessage ||
      e?.message ||
      'Failed to load book';
    book.value = null;
    ratingValue.value = null;
    ratingHoverValue.value = null;
  } finally {
    if (generation === bookLoadGeneration) {
      loading.value = false;
    }
  }
}

onMounted(() => {
  void loadBook();
});

watch(
  () => bookId.value,
  () => {
    chosenView.value = null;
    logOpen.value = false;
    latestProgress.value = null;
    void loadBook();
  },
);

// Copy composable for the file paths
const { copy } = useClipboard();
</script>

<template>
  <div class="flex flex-col w-full h-full overflow-hidden">
    <AppHeader class="w-full" />

    <div class="px-2 shrink-0 border-b border-(--contrast-border-color)">
      <ViewSelectorDropdown />
    </div>

    <div class="flex flex-col w-full h-full p-4 pt-2 sm:pt-4 overflow-auto">
      <div
        class="flex items-center gap-4 mb-2 sm:mb-4 text-(--contrast-main-color)"
      >
        <Icon
          v-tooltip="'Go back'"
          class="opacity-80 hover:opacity-100 text-3xl cursor-pointer"
          name="lucide:arrow-left"
          @click="$router.back()"
        />
      </div>

      <div v-if="loading" class="text-sm opacity-80">Loading...</div>

      <div
        v-else-if="errorMessage"
        class="text-sm text-(--contrast-error-color)"
      >
        {{ errorMessage }}
      </div>

      <main v-else-if="book" class="book-detail">
        <div v-if="editing" id="edit-controls" class="save-strip"></div>
        <section class="masthead" aria-label="Book">
          <div class="jacket" :style="{ '--spine-ratio': spineRatio }">
            <div v-if="editing" id="edit-jacket"></div>
            <template v-else>
              <div
                v-if="
                  userSettingsStore.activeSettings.coverStyle.showDetailSpine &&
                  book.spineRevision &&
                  !spineFailed
                "
                class="detail-artwork"
                :style="{ gridTemplateColumns: `${spineRatio * 1.5}fr 1fr` }"
              >
                <div
                  class="detail-spine rounded-sm shadow-md"
                  :class="{
                    'spine-gloss':
                      userSettingsStore.activeSettings.coverStyle
                        .detailSpineGloss,
                    grayscale:
                      userSettingsStore.activeSettings.coverStyle.grayscale,
                  }"
                >
                  <img
                    :src="`/api/books/${encodeURIComponent(book.id)}/spine?v=${encodeURIComponent(book.spineRevision)}`"
                    :alt="`Spine for ${book.title}`"
                    loading="eager"
                    fetchpriority="high"
                    @load="onSpineLoaded"
                    @error="spineFailed = true"
                  />
                </div>
                <BookCover
                  :src="coverThumbUrl"
                  :alt="`Cover for ${book.title}`"
                  :title="book.title"
                  priority
                  class="cursor-pointer w-full! h-auto! aspect-2/3"
                  @click="openCoverViewer"
                />
              </div>
              <BookCover
                v-else
                :src="coverThumbUrl"
                :alt="`Cover for ${book.title}`"
                :title="book.title"
                priority
                class="cursor-pointer standalone-cover h-auto! aspect-2/3 self-start justify-self-center"
                @click="openCoverViewer"
              />
            </template>
          </div>
          <div
            class="identity"
            :data-title-font="userSettingsStore.activeSettings.bookTitleFont"
          >
            <template v-if="editing"
              ><div id="edit-title"></div>
              <div id="edit-byline"></div
            ></template>
            <template v-else>
              <RouterLink
                v-if="book.series"
                :to="`/series/${book.series.id}`"
                class="italic"
                >{{ book.series.name
                }}<template v-if="book.series.index != null"
                  >, book {{ book.series.index }}</template
                ></RouterLink
              >
              <div class="title-line">
                <h1>{{ book.title }}</h1>
              </div>
              <div class="byline">
                <span v-if="book.authors?.length"
                  ><template v-for="(a, i) in book.authors" :key="a.id"
                    ><span v-if="i">, </span
                    ><RouterLink :to="`/authors/${a.id}`">{{
                      a.name
                    }}</RouterLink></template
                  ></span
                >
              </div>
            </template>
          </div>
          <div v-if="latestProgress" class="mast-progress">
            <div class="flex justify-between text-sm">
              <span>{{
                latestProgress.pageNumber != null
                  ? 'Page ' +
                    latestProgress.pageNumber +
                    (book.pages ? ' of ' + book.pages : '')
                  : 'Reading progress'
              }}</span
              ><strong
                >{{
                  Number(latestProgress.progressPercent.toFixed(1))
                }}%</strong
              >
            </div>
            <progress
              :value="latestProgress.progressPercent"
              max="100"
              aria-label="Reading progress"
            />
          </div>
          <div class="mast-actions">
            <RouterLink
              v-if="hasEpub || hasPdf"
              v-tooltip="'Read book'"
              aria-label="Read book"
              class="bd-btn primary"
              :to="`/books/${book.id}/read`"
            >
              <Icon name="lucide:book-open" class="text-lg" /> Read
            </RouterLink>

            <RouterLink
              v-if="hasEpub && hasPdf"
              class="bd-btn line"
              :to="`/books/${book.id}/read?format=pdf`"
            >
              Read PDF
            </RouterLink>

            <div v-if="book.files && book.files.length > 0" class="relative">
              <button
                ref="downloadAnchorRef"
                v-tooltip="'Download book'"
                class="bd-btn line"
                type="button"
                :disabled="downloading"
                :aria-expanded="downloadDropdownOpen"
                aria-haspopup="menu"
                @click="onDownloadClick"
              >
                <Icon
                  :name="
                    downloading ? 'lucide:loader-circle' : 'lucide:download'
                  "
                  class="text-lg"
                  :class="[downloading ? 'animate-spin' : '']"
                />
                {{
                  book.files.length === 1
                    ? book.files[0]?.format.toUpperCase()
                    : 'Download'
                }}
                <Icon
                  v-if="book.files.length > 1"
                  name="lucide:chevron-down"
                  class="text-base opacity-70"
                  :class="downloadDropdownOpen ? 'rotate-180' : ''"
                />
              </button>

              <div
                v-if="downloadDropdownOpen && downloadChoices.length > 1"
                ref="downloadPanelRef"
                class="absolute right-0 mt-1 w-44 bg-(--bg-color) border border-(--contrast-border-color) rounded-md shadow-lg z-150 overflow-hidden"
                role="menu"
              >
                <div
                  class="px-3 py-2 border-b border-(--contrast-border-color)"
                >
                  <div class="text-xs opacity-70">Download as</div>
                </div>

                <div>
                  <button
                    v-for="opt in downloadChoices"
                    :key="opt.file.id"
                    class="w-full px-3 py-2 text-left justify-start! gap-3 transition rounded-none! flex items-center hover:bg-(--sub-color)/15 text-(--contrast-main-color) opacity-80 hover:opacity-100"
                    role="menuitem"
                    type="button"
                    :disabled="downloading"
                    @click="downloadBookFile(opt.file)"
                  >
                    <span class="truncate text-sm">{{ opt.label }}</span>
                  </button>
                </div>
              </div>
            </div>
            <select
              v-model="selectedStatusValue"
              class="bd-select mast-status"
              :disabled="statusSaving"
              aria-label="Your status"
              @change="() => saveStatus(book?.userStatus ?? null)"
            >
              <option
                v-for="opt in STATUS_OPTIONS"
                :key="String(opt.value ?? '')"
                :value="opt.value ?? ''"
              >
                {{ opt.label }}
              </option>
            </select>

            <button
              ref="logButton"
              class="bd-btn line"
              :aria-expanded="logOpen"
              @click="logOpen = !logOpen"
            >
              <Icon name="lucide:plus" />{{
                book.pages ? 'Log page' : 'Log progress'
              }}
            </button>
            <BookSendToKindle
              v-if="book.files?.length"
              :key="book.id"
              :book-id="book.id"
              :files="book.files"
            />
            <BooksBookShareMenu
              :book-id="book.id"
              :user-status="book.userStatus"
              :finished-at="book.userStatusFinishedAt"
            />

            <button
              v-if="canEditBook"
              class="bd-btn line"
              aria-label="Edit book details"
              @click="startEditing"
            >
              <Icon name="lucide:pencil" />Edit
            </button>

            <span v-if="statusSaving || statusErrorMessage" role="status">{{
              statusSaving ? 'Saving…' : statusErrorMessage
            }}</span>
          </div>
        </section>
        <div class="mode-divider">
          <div
            v-if="!editing"
            class="mode-switch"
            role="group"
            aria-label="Book details view"
          >
            <button
              :aria-pressed="view === 'book'"
              @click="chosenView = 'book'"
            >
              Book
            </button>
            <button
              :aria-pressed="view === 'reading'"
              @click="chosenView = 'reading'"
            >
              My reading
            </button>
          </div>
        </div>
        <BookProgressLog
          v-if="logOpen"
          :key="'tray-' + book.id"
          :book-id="book.id"
          :pages="book.pages"
          :latest-page="latestProgress?.pageNumber"
          tray
          @logged="onProgressLogged"
          @cancel="closeLogger"
        />
        <section v-show="view === 'book'" class="detail-spread book-spread">
          <div
            v-if="editing"
            id="edit-description"
            class="fields catalog-description"
          ></div>
          <div
            v-else-if="
              safeDescriptionHtml || book.genres?.length || book.tags?.length
            "
            class="catalog-description"
          >
            <!-- Description -->
            <div
              v-if="book.description"
              class="min-w-0 book-description prose prose-sm max-w-none text-(--contrast-text-color)"
            >
              <div class="relative">
                <div
                  :class="[
                    descriptionExpanded ? '' : 'max-h-75 overflow-hidden',
                  ]"
                >
                  <!-- eslint-disable vue/no-v-html -->
                  <div
                    ref="descriptionContent"
                    class="book-description-content"
                    v-html="safeDescriptionHtml"
                  />
                  <!-- eslint-enable vue/no-v-html -->
                </div>

                <div
                  v-if="longDescription && !descriptionExpanded"
                  class="pointer-events-none absolute inset-x-0 bottom-0 h-16 bg-linear-to-t from-(--bg-color) to-transparent"
                />
              </div>

              <button
                v-if="longDescription"
                type="button"
                class="mt-2 text-sm underline opacity-80 hover:opacity-100 cursor-pointer"
                @click="descriptionExpanded = !descriptionExpanded"
              >
                {{ descriptionExpanded ? 'Read less' : 'Read more...' }}
              </button>
            </div>

            <!-- Genres and tags share one quiet line, as in the Masthead prototype. -->
            <p
              v-if="(book.genres ?? []).length || (book.tags ?? []).length"
              class="cats"
            >
              <span v-if="(book.genres ?? []).length"
                ><template v-for="(g, i) in book.genres ?? []" :key="g.id"
                  ><template v-if="i">, </template
                  ><RouterLink :to="`/genres/${encodeURIComponent(g.id)}`">{{
                    g.name
                  }}</RouterLink></template
                ></span
              >
              <span v-if="(book.tags ?? []).length"
                >Tagged
                <template v-for="(t, i) in book.tags ?? []" :key="t.id"
                  ><template v-if="i">, </template
                  ><RouterLink :to="`/tags/${encodeURIComponent(t.id)}`">{{
                    t.name
                  }}</RouterLink></template
                ></span
              >
            </p>
          </div>
          <aside class="fields edition">
            <h2>This edition</h2>
            <div v-if="editing" id="edit-edition" class="fields"></div>
            <dl v-if="!editing" class="edition-facts">
              <div v-if="book.publisher">
                <dt>Publisher</dt>
                <dd>
                  <RouterLink
                    class="bd-link"
                    :to="`/publishers/${book.publisher.id}`"
                    >{{ book.publisher.name }}</RouterLink
                  >
                </dd>
              </div>
              <div v-if="book.published">
                <dt>Published</dt>
                <dd>{{ dateLabel(book.published.substring(0, 10)) }}</dd>
              </div>
              <div v-if="book.pages">
                <dt>Pages</dt>
                <dd>{{ book.pages }}</dd>
              </div>
              <div v-if="book.language">
                <dt>Language</dt>
                <dd>{{ languageLabel(book.language) }}</dd>
              </div>
              <div v-for="(identifier, index) in book.identifiers" :key="index">
                <dt>
                  {{
                    identifierLabels.get(identifier.type.toLowerCase()) ??
                    identifier.type.toUpperCase()
                  }}
                </dt>
                <dd>{{ identifier.value }}</dd>
              </div>
              <div>
                <dt>Added</dt>
                <dd>
                  <time :title="new Date(book.createdAt).toLocaleString()">{{
                    dateLabel(book.createdAt)
                  }}</time>
                </dd>
              </div>
            </dl>
            <p v-else class="bd-sub">Added {{ dateLabel(book.createdAt) }}</p>
            <div v-if="editing" id="edit-tools" class="fields"></div>
            <div v-if="canEditBook && !editing">
              <button
                v-if="canEditBook"
                v-tooltip="'Delete book'"
                class="bd-btn quiet small edition-delete"
                type="button"
                :disabled="deleting"
                @click="showDeleteConfirm = true"
              >
                <Icon name="lucide:trash-2" class="text-xl" /> Delete book
              </button>
            </div>
          </aside>
          <section class="fields file-section">
            <h2>Files and copies</h2>
            <template v-if="book.files?.length">
              <div
                v-for="(file, index) in book.files"
                :key="file.id"
                class="file-entry"
              >
                <div class="file-summary">
                  <span class="file-badge" aria-hidden="true">{{
                    file.format.toUpperCase()
                  }}</span>
                  <div class="file-name">
                    <b>{{
                      file.downloadName ?? fileName(file.relativePath)
                    }}</b>
                    <span class="bd-sub">{{ fileSummary(file) }}</span>
                  </div>
                </div>
                <div class="bd-row">
                  <button
                    type="button"
                    class="bd-btn line small"
                    :disabled="downloading"
                    @click="downloadBookFile(file)"
                  >
                    <Icon name="lucide:download" aria-hidden="true" />Download
                  </button>
                  <BookFileUpload
                    v-if="canEditBook"
                    :book-id="book.id"
                    :file="file"
                    @saved="refreshFiles"
                  />
                  <button
                    v-tooltip="'Copy file path'"
                    type="button"
                    class="bd-btn quiet small"
                    aria-label="Copy file path"
                    :title="file.relativePath"
                    @click="copy(file.relativePath)"
                  >
                    <Icon name="lucide:copy" aria-hidden="true" />
                  </button>
                  <BookFileUpload
                    v-if="canEditBook && index === book.files.length - 1"
                    :book-id="book.id"
                    @saved="refreshFiles"
                  />
                </div>
              </div>
            </template>
            <BookFileUpload
              v-else-if="canEditBook"
              :key="book.id"
              :book-id="book.id"
              @saved="refreshFiles"
            />
            <div class="copies">
              <template v-if="canEditBook">
                <button
                  v-for="item in [
                    {
                      key: 'physical' as const,
                      label: 'a physical copy',
                      value: book.hasPhysicalCopy,
                    },
                    {
                      key: 'audiobook' as const,
                      label: 'an audiobook copy',
                      value: book.hasAudiobookCopy,
                    },
                  ]"
                  :key="item.key"
                  type="button"
                  role="switch"
                  :aria-checked="Boolean(item.value)"
                  :disabled="copiesSaving"
                  class="bd-toggle"
                  @click="setCopy(item.key, !item.value)"
                >
                  <span class="bd-track" aria-hidden="true"></span>
                  <span>The library has {{ item.label }}</span>
                </button>
                <p v-if="editing" class="bd-note">
                  Copies and files save right away.
                </p>
              </template>
              <p v-else class="bd-sub">
                {{
                  book.hasPhysicalCopy && book.hasAudiobookCopy
                    ? 'The library also has a physical copy and an audiobook copy.'
                    : book.hasPhysicalCopy
                      ? 'The library also has a physical copy.'
                      : book.hasAudiobookCopy
                        ? 'The library also has an audiobook copy.'
                        : 'No physical or audiobook copy is marked.'
                }}
              </p>
              <p v-if="copiesError" role="alert" class="bd-error">
                {{ copiesError }}
              </p>
            </div>
          </section>
        </section>
        <section
          v-show="view === 'reading'"
          class="detail-spread reading-spread"
        >
          <div class="fields">
            <section class="reading-progress" aria-label="Reading progress">
              <BooksBookProgressHistory
                :key="bookId"
                :book-id="bookId"
                :refresh-key="progressHistoryRevision"
                :pages="book.pages"
                :started="book.userStatus === 'reading' ? startedAtInput : ''"
                :status-label="statusLabel"
                @latest="latestProgress = $event"
              >
                <template v-if="!book.userStatus" #empty>
                  <p class="empty-reading">
                    You haven’t started this one, and it isn’t in your To be
                    read queue.
                  </p>
                  <div class="bd-row mt-3">
                    <button
                      type="button"
                      class="bd-btn primary small"
                      :disabled="statusSaving"
                      @click="saveStatus('reading')"
                    >
                      <Icon name="lucide:book-open" aria-hidden="true" />Start
                      reading
                    </button>
                    <button
                      type="button"
                      class="bd-btn line small"
                      :disabled="statusSaving"
                      @click="saveStatus('to_be_read')"
                    >
                      <Icon name="lucide:bookmark" aria-hidden="true" />Add to
                      To be read
                    </button>
                  </div>
                </template>
                <template #log>
                  <BookProgressLog
                    v-if="!logOpen"
                    :key="book.id"
                    :book-id="book.id"
                    :pages="book.pages"
                    :latest-page="latestProgress?.pageNumber"
                    @logged="onProgressLogged"
                  />
                </template>
              </BooksBookProgressHistory>
              <!-- Progress sync -->
              <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
                <div class="flex items-center justify-end gap-3">
                  <label class="bd-toggle"
                    ><input
                      v-model="progressSyncEnabledValue"
                      type="checkbox"
                      class="sr-only"
                      :disabled="progressSyncSaving"
                      @change="() => saveProgressSync(progressSyncEnabledValue)"
                    />
                    <span class="bd-track" aria-hidden="true"></span
                    ><span>Update progress from Delb’s reader</span>
                  </label>

                  <div class="text-xs opacity-70">
                    <span v-if="progressSyncSaving">Saving...</span>
                    <span
                      v-else-if="progressSyncErrorMessage"
                      class="text-(--contrast-error-color)"
                    >
                      {{ progressSyncErrorMessage }}
                    </span>
                  </div>
                </div>
              </div>
            </section>
            <section class="reading-notes">
              <BooksBookNotes
                :key="`notes-${book.id}`"
                :book-id="book.id"
                :current-page="latestProgress?.pageNumber"
              />
            </section>
          </div>
          <aside class="fields">
            <!-- Rating -->
            <div class="rating-panel">
              <h2>Rating and review</h2>

              <div>
                <div class="flex flex-wrap gap-2 items-center">
                  <div
                    class="flex gap-0.125 select-none"
                    role="group"
                    aria-label="Your rating"
                    @mouseleave="onRatingMouseLeave"
                  >
                    <button
                      v-for="starIndex in 5"
                      :key="starIndex"
                      type="button"
                      class="rating-star"
                      :disabled="ratingSaving"
                      :aria-label="`${starIndex} star`"
                      @mousemove="
                        (e: MouseEvent) => onRatingMouseMove(e, starIndex)
                      "
                      @click="(e: MouseEvent) => onRatingClick(e, starIndex)"
                    >
                      <Icon
                        :name="
                          iconForStarIndex(starIndex, effectiveRatingValue)
                        "
                        class="text-2xl"
                        :class="
                          (effectiveRatingValue ?? 0) >= starIndex * 2 - 1
                            ? 'text-(--contrast-main-color)'
                            : 'text-(--contrast-sub-color)'
                        "
                      />
                    </button>
                  </div>

                  <div class="text-xs opacity-70 whitespace-nowrap">
                    <span v-if="ratingSaving">Saving...</span>
                    <span v-else>{{ ratingToStarsText(ratingValue) }}</span>
                  </div>

                  <button
                    v-if="ratingValue != null"
                    type="button"
                    class="text-xs underline cursor-pointer opacity-70 hover:opacity-100 disabled:opacity-60 disabled:cursor-not-allowed"
                    :disabled="ratingSaving"
                    @click="() => setRating(null)"
                  >
                    Clear
                  </button>
                </div>
              </div>
              <p v-if="ratingError" class="bd-error" role="alert">
                {{ ratingError }}
              </p>
            </div>
            <BooksBookReviewEditor
              :key="`review-${book.id}`"
              :book-id="book.id"
            />
            <!-- Reading dates -->
            <div
              v-if="showStartedAt || showFinishedAt || showDnfAt"
              class="flex flex-wrap items-start justify-between gap-x-4 gap-y-2"
            >
              <div class="font-semibold">Dates</div>

              <div class="flex flex-col items-end gap-2">
                <div v-if="showStartedAt" class="flex items-center gap-2">
                  <div
                    class="text-xs uppercase tracking-wide opacity-60 w-20 text-right"
                  >
                    Started
                  </div>
                  <UiDateInput
                    v-model="startedAtInput"
                    input-class="px-2 py-1.5 rounded-md border border-(--contrast-border-color) bg-(--bg-color) text-sm"
                    aria-label="Started date"
                    clearable
                    @commit="
                      (value: string) =>
                        saveStatusDates({ startedAt: value || null })
                    "
                  />
                </div>

                <div v-if="showFinishedAt" class="flex items-center gap-2">
                  <div
                    class="text-xs uppercase tracking-wide opacity-60 w-20 text-right"
                  >
                    Finished
                  </div>
                  <UiDateInput
                    v-model="finishedAtInput"
                    input-class="px-2 py-1.5 rounded-md border border-(--contrast-border-color) bg-(--bg-color) text-sm"
                    aria-label="Finished date"
                    clearable
                    @commit="
                      (value: string) =>
                        saveStatusDates({ finishedAt: value || null })
                    "
                  />
                </div>

                <div v-if="showDnfAt" class="flex items-center gap-2">
                  <div
                    class="text-xs uppercase tracking-wide opacity-60 w-20 text-right"
                  >
                    DNF
                  </div>
                  <UiDateInput
                    v-model="dnfAtInput"
                    input-class="px-2 py-1.5 rounded-md border border-(--contrast-border-color) bg-(--bg-color) text-sm"
                    aria-label="DNF date"
                    clearable
                    @commit="
                      (value: string) =>
                        saveStatusDates({ dnfAt: value || null })
                    "
                  />
                </div>

                <div class="text-xs opacity-70 text-right">
                  <span v-if="statusMetaSaving">Saving...</span>
                  <span
                    v-else-if="statusMetaErrorMessage"
                    class="text-(--contrast-error-color)"
                  >
                    {{ statusMetaErrorMessage }}
                  </span>
                </div>
              </div>
            </div>

            <BooksBookPersonalShelves :key="book.id" :book-id="book.id" />
            <div v-if="book.userStatus === 'to_be_read'" class="queue">
              <label for="tbr-order" class="font-semibold"
                >Position in To be read</label
              >
              <div class="bd-row">
                <input
                  id="tbr-order"
                  v-model="tbrRankInput"
                  class="bd-input queue-position"
                  type="number"
                  min="1"
                  step="1"
                  :disabled="statusMetaSaving"
                  @change="saveTbrRank(tbrRankInput)"
                />
                <button
                  type="button"
                  class="bd-btn line small"
                  aria-label="Move up the queue"
                  :disabled="
                    statusMetaSaving ||
                    !book.userStatusTbrRank ||
                    book.userStatusTbrRank <= 1
                  "
                  @click="
                    saveTbrRank(String((book.userStatusTbrRank ?? 1) - 1))
                  "
                >
                  <Icon name="lucide:arrow-up" aria-hidden="true" />
                </button>
                <button
                  type="button"
                  class="bd-btn line small"
                  aria-label="Move down the queue"
                  :disabled="statusMetaSaving || !book.userStatusTbrRank"
                  @click="
                    saveTbrRank(String((book.userStatusTbrRank ?? 1) + 1))
                  "
                >
                  <Icon name="lucide:arrow-down" aria-hidden="true" />
                </button>
                <button
                  type="button"
                  class="bd-btn quiet small"
                  :disabled="statusSaving"
                  @click="saveStatus(null)"
                >
                  Remove
                </button>
              </div>
              <p v-if="statusMetaErrorMessage" class="bd-error" role="alert">
                {{ statusMetaErrorMessage }}
              </p>
            </div>
            <BooksTbrRationaleEditor :key="book.id" :book-id="book.id" />
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="font-semibold">Dashboard</span>
              <button
                type="button"
                class="px-2 py-1.5 rounded-md border border-(--contrast-border-color) text-sm"
                :disabled="dashboardVisibilitySaving"
                @click="updateDashboardVisibility"
              >
                {{
                  dashboardVisibilitySaving
                    ? 'Saving…'
                    : dashboardVisibilityFailed
                      ? 'Retry dashboard save'
                      : hiddenFromDashboard
                        ? 'Show on dashboard'
                        : 'Hide from dashboard'
                }}
              </button>
              <p
                v-if="dashboardVisibilityFailed"
                class="w-full text-xs text-(--contrast-error-color)"
                role="status"
              >
                Could not sync your dashboard preference.
              </p>
            </div>
          </aside>
        </section>
        <BookEditor v-if="editing" :key="book.id" inline :book-id="book.id" />
        <ModalWindow
          :open="showDeleteConfirm"
          @close="() => (showDeleteConfirm = false)"
        >
          <div class="flex flex-col gap-4 w-90 max-w-full">
            <div class="text-lg font-semibold text-(--contrast-error-color)">
              Delete book?
            </div>

            <div class="text-sm opacity-80">
              Choose what to delete. This action cannot be undone.
            </div>

            <div class="text-sm">
              <div class="opacity-70">Book</div>
              <div class="font-medium">{{ book.title }}</div>
              <div class="opacity-70">
                {{
                  (book.authors ?? [])
                    .map((a) => a.name)
                    .filter(Boolean)
                    .join(', ')
                }}
              </div>
            </div>

            <div class="text-sm space-y-3">
              <div class="font-semibold">Delete options</div>

              <!-- Option 1: DB only -->
              <label class="flex items-start gap-2 cursor-pointer">
                <input
                  v-model="deleteMode"
                  type="radio"
                  name="delete-mode"
                  value="db_only"
                  class="peer sr-only"
                  :disabled="deleting"
                />
                <span
                  class="h-4 w-4 mt-1 border border-(--contrast-border-color) rounded transition peer-checked:bg-(--main-color) cursor-pointer shrink-0"
                ></span>
                <div class="min-w-0">
                  <div class="font-medium">Database only</div>
                  <div class="opacity-70 text-xs">
                    Deletes the database record(s) only. The library folder and
                    files remain on disk.
                  </div>
                </div>
              </label>

              <!-- Option 2: Everything -->
              <label class="flex items-start gap-2 cursor-pointer">
                <input
                  v-model="deleteMode"
                  type="radio"
                  name="delete-mode"
                  value="everything"
                  class="peer sr-only"
                  :disabled="deleting"
                />
                <span
                  class="h-4 w-4 mt-1 border border-(--error-color) rounded transition peer-checked:bg-(--error-color) cursor-pointer shrink-0"
                ></span>
                <div class="min-w-0">
                  <div class="font-medium text-(--contrast-error-color)">
                    Everything (remove folder)
                  </div>
                  <div class="opacity-70 text-xs">
                    Deletes the database record(s) and removes the book’s folder
                    under <span class="font-mono">library/</span>.
                  </div>
                </div>
              </label>

              <!-- Remember choice -->
              <label class="flex items-center gap-2 cursor-pointer pt-1">
                <input
                  v-model="rememberDeleteChoice"
                  type="checkbox"
                  class="peer sr-only"
                  :disabled="deleting"
                />
                <span
                  class="h-4 w-4 border border-(--contrast-border-color) rounded transition peer-checked:bg-(--main-color) cursor-pointer shrink-0"
                ></span>
                <span class="opacity-80 text-xs">Remember my selection</span>
              </label>
            </div>

            <div class="flex gap-2 justify-end">
              <button
                class="px-3 py-2 rounded-md border border-(--contrast-border-color) hover:bg-(--sub-color)/10 text-sm"
                type="button"
                :disabled="deleting"
                @click="showDeleteConfirm = false"
              >
                Cancel
              </button>

              <button
                class="px-3 py-2 rounded-md bg-(--error-color) text-(--contrast-error-inverse-color) hover:opacity-90 text-sm disabled:opacity-60 disabled:cursor-not-allowed"
                type="button"
                :disabled="deleting"
                @click="deleteBook"
              >
                <span v-if="deleting">Deleting...</span>
                <span v-else>
                  {{
                    deleteMode === 'db_only'
                      ? 'Delete (DB only)'
                      : 'Delete (Everything)'
                  }}
                </span>
              </button>
            </div>
          </div>
        </ModalWindow>
      </main>

      <div v-else class="text-sm opacity-80">No book loaded.</div>

      <!-- Bottom of the Page -->

      <!-- Full Res Cover Modal -->
      <div
        v-if="coverViewerOpen"
        class="fixed inset-0 z-5000 bg-black/70 flex items-center justify-center"
        @click.self="closeCoverViewer"
      >
        <button
          type="button"
          class="fixed top-3 right-3 bg-(--bg-color) border border-(--contrast-border-color) rounded-full w-9 h-9 flex items-center justify-center hover:bg-(--sub-color)/10"
          @click="closeCoverViewer"
        >
          <Icon name="lucide:x" class="scale-135" />
        </button>

        <img
          v-if="coverViewerSrc"
          :src="coverViewerSrc"
          :alt="`Cover for ${book?.title ?? 'book'}`"
          class="block max-w-screen max-h-screen object-contain rounded-md"
          @error="onCoverViewerError"
        />
      </div>
    </div>
  </div>
</template>

<style scoped>
.book-detail {
  width: min(100%, 70rem);
  margin: 0 auto 4rem;
  overflow-wrap: break-word;
}
.masthead {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  grid-template-areas: 'art identity' 'art progress' 'art actions';
  grid-template-rows: 1fr auto auto;
  gap: 0 clamp(2rem, 4vw, 3.5rem);
  align-items: end;
  padding: 0 0 1rem;
}
.jacket {
  grid-area: art;
  --cover-width: 212px;
}
.detail-artwork {
  display: grid;
  align-items: stretch;
  gap: 8px;
  width: calc(var(--cover-width) * (1 + 1.5 * var(--spine-ratio)) + 8px);
  max-width: 100%;
}
.jacket > .standalone-cover {
  width: var(--cover-width) !important;
}
.identity {
  grid-area: identity;
  min-width: 0;
}
.title-line,
.byline,
.mast-actions,
.mode-divider,
.mode-switch {
  display: flex;
  align-items: center;
}
.title-line {
  justify-content: space-between;
  align-items: start;
  gap: 12px;
}
h1,
#edit-title :deep(input) {
  font: inherit;
  font-size: clamp(1.75rem, 4.2vw, 3.25rem);
  font-weight: 700;
  letter-spacing: var(--book-title-tracking, -0.035em);
  font-family: var(--book-title-family, inherit);
  line-height: var(--book-title-line-height, 1.08);
}
h1 {
  min-width: 0;
  text-wrap: balance;
}
.identity[data-title-font='PT Serif'] {
  --book-title-family: 'PT Serif', Georgia, serif;
}
.identity[data-title-font='Noto Serif'] {
  --book-title-family: 'Noto Serif', Georgia, serif;
}
.identity:is([data-title-font='PT Serif'], [data-title-font='Noto Serif']) {
  --book-title-tracking: -0.015em;
  --book-title-line-height: 1.16;
}
.byline {
  gap: 0.35rem 1rem;
  flex-wrap: wrap;
  margin-top: 0.6rem;
}
.byline a {
  text-decoration: underline;
  text-underline-offset: 0.2em;
  text-decoration-color: var(--contrast-border-color);
}
.mast-progress {
  grid-area: progress;
  max-width: 22rem;
  margin-top: 1rem;
}
progress {
  display: block;
  width: 100%;
  height: 4px;
  margin-top: 6px;
  appearance: none;
  border: 0;
  background: var(--sub-alt-color);
  border-radius: 4px;
}
progress::-webkit-progress-bar {
  background: var(--sub-alt-color);
}
progress::-webkit-progress-value {
  background: var(--main-color);
}
progress::-moz-progress-bar {
  background: var(--main-color);
}
.mast-actions {
  grid-area: actions;
  gap: 8px;
  flex-wrap: wrap;
  margin-top: 1rem;
}
.mast-status {
  min-width: 0;
  min-height: 42px;
  font-size: 0.92rem;
}
.mode-divider {
  gap: 14px;
  margin: 0.5rem 0 2rem;
}
.mode-divider::after {
  content: '';
  flex: 1;
  height: 1px;
  background: var(--contrast-border-color);
}
.mode-switch {
  padding: 2px;
  border: 1px solid var(--contrast-border-color);
  border-radius: 7px;
  background: var(--bg-alt-color);
}
.mode-switch button {
  padding: 6px 12px;
  font-size: 0.875rem;
  border-radius: 4px;
  line-height: 1.25;
}
.mode-switch button[aria-pressed='true'] {
  background: var(--contrast-text-color);
  color: var(--bg-color);
  font-weight: 650;
}
.detail-spread {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 17rem;
  gap: clamp(2.5rem, 6vw, 6rem);
  align-items: start;
}
.fields,
#edit-byline {
  display: grid;
  gap: 1rem;
  align-content: start;
  min-width: 0;
}
.book-spread {
  grid-template-areas: 'description edition' 'files edition';
  grid-template-rows: auto 1fr;
  row-gap: 0;
}
.catalog-description {
  grid-area: description;
  min-width: 0;
}
.book-spread .edition {
  grid-area: edition;
}
.file-section {
  grid-area: files;
}
.book-spread:has(.catalog-description) .file-section {
  margin-top: 36px;
  padding-top: 26px;
  border-top: 1px solid var(--bd-line);
}
/* My reading: progress, logging, and reader sync form one group; notes follow
   under the same hairline that separates sections in the Book view. */
.reading-progress {
  display: grid;
  gap: 1rem;
  min-width: 0;
}
.reading-notes {
  min-width: 0;
  margin-top: 20px;
  padding-top: 26px;
  border-top: 1px solid var(--bd-line);
}
.file-entry {
  display: grid;
  gap: 14px;
}
.file-summary {
  display: grid;
  grid-template-columns: 44px minmax(0, 1fr);
  align-items: center;
  gap: 12px;
}
.file-badge {
  height: 56px;
  display: grid;
  place-items: center;
  font-size: 0.66rem;
  letter-spacing: 0.06em;
  font-weight: 750;
  color: var(--bd-caption);
  background: var(--bd-raised);
  border: 1px solid var(--bd-line);
  border-radius: 4px;
}
.file-name {
  display: grid;
  gap: 2px;
  overflow-wrap: anywhere;
}
.file-name b {
  font-weight: 650;
}
.file-name .bd-sub {
  color: var(--bd-caption);
  font-size: 0.92rem;
}
.cats {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 18px;
  margin-top: 18px;
  font-size: 0.95rem;
  color: var(--bd-sub);
}
.cats a {
  color: var(--contrast-text-color);
  text-decoration: underline;
  text-underline-offset: 0.2em;
  text-decoration-thickness: 1px;
  text-decoration-color: color-mix(in oklab, currentColor 35%, transparent);
}
.cats a:hover {
  text-decoration-color: currentColor;
}
.copies {
  --copy-track: color-mix(in srgb, var(--bg-color) 79%, var(--text-color));
  display: grid;
  gap: 4px;
  margin-top: 4px;
}
.edition-facts {
  display: grid;
  gap: 14px;
}
.edition-facts dt {
  font-size: 0.8rem;
  font-weight: 550;
  color: var(--bd-caption);
}
.edition-facts .bd-link {
  color: var(--contrast-text-color);
}
.edition-facts dd {
  margin-top: 1px;
  overflow-wrap: anywhere;
}
.rating-star {
  width: 40px;
  height: 40px;
  display: grid;
  place-items: center;
  border-radius: 7px;
}
.rating-star:hover {
  background: var(--bd-well);
}
.empty-reading {
  max-width: 44ch;
  font-size: 1.15rem;
}
.queue {
  display: grid;
  gap: 8px;
}
.queue-position {
  width: 4.5rem;
}
.rating-panel h2 {
  margin-bottom: 0.5rem;
}
.fields h2 {
  font-size: 1.25rem;
  font-weight: 650;
}
#edit-title :deep(input),
#edit-byline :deep(input),
#edit-edition :deep(input),
#edit-description :deep(input),
#edit-description :deep(.description-editor-shell),
#edit-description :deep(.description-source) {
  background: color-mix(in oklab, var(--bg-alt-color) 75%, var(--bg-color));
  border: 0;
  border-bottom: 1px dashed var(--bd-sub);
  border-radius: 5px 5px 0 0;
}
/* The page scrolls inside a padded container, and sticky positioning stops at
   that padding. Lift the strip into the padding so nothing shows above it. */
.save-strip {
  --strip-lift: 0.5rem;
  position: sticky;
  top: calc(-1 * var(--strip-lift));
  margin-top: calc(-1 * var(--strip-lift));
  padding-top: var(--strip-lift);
  z-index: 20;
  /* Reserve the line's height, then paint the background and the line out to
     both edges of the scroll area. Painting past the box with
     border-image-outset adds no scrollbar, and the scroll area clips it at its
     edges, while the controls stay in the content column. */
  border-bottom: 1px solid transparent;
  border-image: linear-gradient(to top, var(--bd-line) 1px, var(--bg-color) 1px)
    fill 0 / 0 / 0 100vmax;
}
@media (min-width: 640px) {
  .save-strip {
    --strip-lift: 1rem;
  }
}
#edit-title :deep(input),
#edit-byline :deep(input),
.fields :deep(input:not([type='checkbox'])) {
  min-width: 0;
}
/* Let edit columns shrink to the page column instead of to their widest row. */
.fields,
#edit-edition,
#edit-description,
#edit-byline {
  grid-template-columns: minmax(0, 1fr);
}
#edit-edition :deep(*),
#edit-byline :deep(*) {
  min-width: 0;
}
/* Title, authors, and series edit in place: the label hides and the reset
   control sits under the field, as in the Masthead prototype. */
#edit-title :deep(.grid.gap-2),
#edit-byline :deep(.grid.gap-2) {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
#edit-title :deep(.grid.gap-2 > .flex:first-child),
#edit-byline :deep(.grid.gap-2 > .flex:first-child) {
  order: 2;
  min-height: 0;
}
#edit-title :deep(.grid.gap-2 > .flex:first-child label),
#edit-byline :deep(.grid.gap-2 > .flex:first-child label) {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
}
#edit-byline :deep(.edit-series-row) {
  grid-template-columns: minmax(0, 1fr) 5rem;
  gap: 4px 18px;
  font-size: 0.95rem;
}
#edit-title :deep(input) {
  padding: 2px 0px 2px 2px;
}
#edit-description :deep(.description-toolbar-btn) {
  min-width: 34px;
  height: 34px;
  padding: 0 8px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--bd-sub);
  font-size: 0.84rem;
  font-weight: 650;
}
#edit-description :deep(.description-toolbar-btn:hover),
#edit-description :deep(.description-toolbar-btn-active) {
  background: var(--bd-well);
  color: var(--contrast-text-color);
}
#edit-jacket {
  width: calc(var(--cover-width) + 32px);
  max-width: 100%;
}
#edit-jacket :deep(.edit-cover-tools) {
  width: 100%;
}
#edit-jacket :deep(.edit-jacket-images) {
  width: 100%;
  gap: 8px;
}
@media (pointer: coarse) {
  .mode-switch button {
    min-height: 44px;
  }
}
@media (max-width: 899px) {
  .detail-spread {
    grid-template-columns: minmax(0, 1fr);
    gap: 28px;
  }
  .book-spread {
    grid-template-areas: 'description' 'edition' 'files';
    grid-template-rows: auto auto auto;
    gap: 24px;
  }
  .catalog-description + .edition {
    padding-top: 24px;
    border-top: 1px solid var(--bd-line);
  }
  .book-spread:not(:has(.catalog-description)) {
    grid-template-areas: 'edition' 'files';
  }
  .book-spread:has(.catalog-description) .file-section {
    margin-top: 0;
  }
  /* Once the rating column stacks under Notes, divide them like the other
     sections (8px plus the 28px grid gap matches the 36px above Notes). */
  .reading-spread > aside {
    margin-top: 8px;
    padding-top: 26px;
    border-top: 1px solid var(--bd-line);
  }
}
@media (max-width: 699px) {
  .masthead {
    grid-template-columns: minmax(0, auto) minmax(6rem, 1fr);
    grid-template-areas: 'art actions' 'progress progress' 'identity identity';
    column-gap: 12px;
    row-gap: 12px;
  }
  .jacket {
    --cover-width: min(48vw, 188px);
    max-width: 59vw;
  }
  /* Beside the cover, the actions share the cover's height instead of
     setting it. contain: size keeps the column from growing the row, so a
     long list of actions can't push the cover down and open a gap above it. */
  .mast-actions {
    position: relative;
    display: grid;
    grid-auto-rows: minmax(0, 1fr);
    align-self: stretch;
    gap: 6px;
    margin: 0;
    contain: size;
  }
  .mast-actions > *,
  .mast-actions > a,
  .mast-actions > button,
  .mast-actions > .mast-status,
  .mast-actions > div > button,
  .mast-actions :deep(> div > button[aria-haspopup='menu']) {
    width: 100%;
    height: 100%;
    min-height: 0;
    justify-content: center;
    padding-block: 0;
  }
  /* Saving and error notes would take a row; show them under the column. */
  .mast-actions > [role='status'] {
    position: absolute;
    top: 100%;
    right: 0;
    height: auto;
    width: auto;
    margin-top: 4px;
    font-size: 0.78rem;
  }
  .mast-progress {
    max-width: none;
    margin: 0;
  }
  .mode-divider {
    margin-bottom: 1.25rem;
  }
}
.detail-spine {
  position: relative;
  min-width: 0;
  overflow: hidden;
}
.detail-spine img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: fill;
}

.book-description {
  line-height: 1.55;
}
.book-description :deep(.book-description-content > p:first-child) {
  font-size: clamp(1.08rem, 1.4vw, 1.2rem);
  line-height: 1.6;
}

.book-description :deep(.book-description-content),
.book-description :deep(.book-description-content p),
.book-description :deep(.book-description-content li),
.book-description :deep(.book-description-content blockquote) {
  font-weight: 400;
  line-height: 1.55;
}

.book-description :deep(.book-description-content p),
.book-description :deep(.book-description-content ul),
.book-description :deep(.book-description-content ol),
.book-description :deep(.book-description-content blockquote) {
  margin: 0.75rem 0;
}

.book-description :deep(.book-description-content > :first-child) {
  margin-top: 0;
}

.book-description :deep(.book-description-content > :last-child) {
  margin-bottom: 0;
}

.book-description :deep(.book-description-content h2) {
  font-size: 1.35rem;
  font-weight: 700;
  line-height: 1.3;
  margin: 1rem 0 0.5rem;
}

.book-description :deep(.book-description-content h3) {
  font-size: 1.12rem;
  font-weight: 700;
  line-height: 1.35;
  margin: 0.9rem 0 0.5rem;
}

.book-description :deep(.book-description-content ul),
.book-description :deep(.book-description-content ol) {
  padding-left: 1.5rem;
}

.book-description :deep(.book-description-content ul) {
  list-style: disc;
}

.book-description :deep(.book-description-content ol) {
  list-style: decimal;
}

.book-description :deep(.book-description-content blockquote) {
  border-left: 3px solid
    color-mix(in srgb, var(--main-color) 40%, var(--contrast-border-color));
  opacity: 0.85;
  padding-left: 0.9rem;
}

.book-description :deep(.book-description-content strong),
.book-description :deep(.book-description-content b) {
  color: color-mix(in srgb, var(--contrast-text-color) 92%, black);
  font-weight: 800;
  font-variation-settings: 'wght' 800;
}

.book-description :deep(.book-description-content em),
.book-description :deep(.book-description-content i) {
  font-style: italic;
}

.book-description :deep(.book-description-content a) {
  color: var(--contrast-main-color);
  text-decoration: underline;
}
</style>

<style>
.book-detail {
  --bd-line: var(--contrast-sub-alt-border-color);
  --bd-sub: var(--contrast-sub-color);
  --bd-well: color-mix(in oklab, var(--sub-alt-color) 45%, var(--bg-color));
  --bd-raised: color-mix(in oklab, var(--bd-well) 92%, var(--text-color));
  --bd-caption: color-mix(
    in oklab,
    var(--bd-sub) 45%,
    var(--contrast-text-color)
  );
}
.book-detail .bd-row,
.book-detail .bd-headrow,
.book-detail .bd-chips {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.book-detail .bd-h2 {
  font-size: 1.25rem;
  font-weight: 650;
  line-height: 1.3;
}
.book-detail .bd-headrow {
  justify-content: space-between;
  margin-bottom: 14px;
}
.book-detail .bd-btn {
  display: inline-flex;
  justify-content: center;
  align-items: center;
  gap: 7px;
  padding: 8px 14px;
  min-height: 42px;
  border-radius: 7px;
  font-size: 0.92rem;
  font-weight: 600;
  line-height: 1.2;
}
.book-detail .bd-btn.small {
  min-height: 36px;
  padding: 5px 11px;
  font-size: 0.86rem;
}
.book-detail .bd-btn.primary {
  background: var(--main-color);
  color: var(--contrast-inverse-color);
}
.book-detail .bd-btn.line {
  border: 1px solid var(--bd-line);
}
.book-detail .bd-btn.quiet {
  color: var(--bd-sub);
}
.book-detail .bd-btn.primary:hover:not(:disabled),
.book-detail .bd-btn.primary:active:not(:disabled) {
  background: color-mix(
    in oklab,
    var(--main-color) 86%,
    var(--contrast-text-color)
  );
}
.book-detail .bd-btn:not(.primary):hover:not(:disabled),
.book-detail .bd-btn:not(.primary):active:not(:disabled) {
  background: var(--bd-well);
  color: var(--contrast-text-color);
}
.book-detail .bd-btn.line:hover:not(:disabled) {
  border-color: var(--bd-sub);
}
.book-detail .bd-btn:disabled,
.book-detail .bd-chip:disabled,
.book-detail .bd-toggle:disabled {
  opacity: 0.65;
  cursor: default;
}
.book-detail .bd-sub,
.book-detail .bd-note {
  color: var(--bd-sub);
}
.book-detail .bd-note,
.book-detail .bd-error {
  font-size: 0.82rem;
}
.book-detail .bd-error {
  color: var(--contrast-error-color);
}
.book-detail .bd-count {
  margin-left: 6px;
  color: var(--bd-sub);
  font-size: 0.8rem;
  font-variant-numeric: tabular-nums;
}
.book-detail .bd-link {
  color: var(--bd-sub);
  text-decoration: underline;
  text-underline-offset: 0.2em;
}
.book-detail .bd-input,
.book-detail .bd-select {
  max-width: 100%;
  border: 1px solid var(--bd-line);
  border-radius: 7px;
  padding: 7px 10px;
  background: var(--bg-color);
  color: var(--contrast-text-color);
}
.book-detail .bd-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 38px;
  min-width: 0;
  max-width: 100%;
  padding: 6px 13px;
  border-radius: 999px;
  border: 1px solid var(--bd-line);
  font-size: 0.92rem;
  font-weight: 550;
  color: var(--bd-sub);
  overflow-wrap: anywhere;
}
.book-detail .bd-chip.add {
  border-style: dashed;
}
.book-detail .bd-chip[aria-pressed='true'] {
  background: color-mix(in oklab, var(--main-color) 15%, var(--bg-color));
  border-color: color-mix(in oklab, var(--main-color) 55%, var(--bg-color));
  color: var(--contrast-text-color);
}
.book-detail .bd-chip svg {
  flex: none;
}
.book-detail .bd-toggle,
.book-detail .bd-check {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  font-size: 0.95rem;
  text-align: left;
  cursor: pointer;
}
.book-detail .bd-toggle {
  border: 0;
  min-height: 40px;
}
/* The copy switches are buttons, so cancel the global button hover and press fills. */
.book-detail button.bd-toggle {
  justify-self: start;
}
.book-detail button.bd-toggle,
.book-detail button.bd-toggle:hover,
.book-detail button.bd-toggle:active,
.book-detail button.bd-toggle:focus-visible {
  justify-content: flex-start;
  padding: 0;
  border-radius: 0;
  background: transparent;
  color: var(--contrast-text-color);
  outline: none;
}
.book-detail button.bd-toggle:focus-visible .bd-track {
  outline: 2px solid var(--main-color);
  outline-offset: 2px;
}
.book-detail .copies .bd-toggle[aria-checked='false'] .bd-track {
  background-color: var(--copy-track);
}
.book-detail .bd-track {
  position: relative;
  flex: none;
  width: 38px;
  height: 22px;
  border-radius: 999px;
  background: color-mix(in oklab, var(--sub-alt-color) 84%, var(--text-color));
  transition: background-color 0.2s;
}
.book-detail .bd-track::after {
  position: absolute;
  content: '';
  width: 16px;
  height: 16px;
  top: 3px;
  left: 3px;
  border-radius: 50%;
  background: var(--bg-color);
  transition: transform 0.25s cubic-bezier(0.16, 1, 0.3, 1);
}
.book-detail .bd-toggle[aria-checked='true'] .bd-track,
.book-detail .bd-toggle input:checked + .bd-track {
  background: var(--main-color);
}
.book-detail .bd-toggle[aria-checked='true'] .bd-track::after,
.book-detail .bd-toggle input:checked + .bd-track::after {
  transform: translateX(16px);
  background: var(--contrast-inverse-color);
}
.book-detail .bd-toggle input:focus-visible + .bd-track {
  outline: 2px solid var(--main-color);
  outline-offset: 2px;
}
@media (prefers-reduced-motion: reduce) {
  .book-detail .bd-track,
  .book-detail .bd-track::after {
    transition: none;
  }
}
</style>
