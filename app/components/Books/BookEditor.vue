<script setup lang="ts">
import { onClickOutside } from '@vueuse/core';
import { useGlobalSettingsStore } from '~/stores/globalSettings';
import { useUserSettingsStore } from '~/stores/userSettings';
import { $fetch } from '~/utils/apiFetch';
import { buildBookCoverUrl } from '~/utils/covers';
import { invalidateBookDetail } from '~/utils/bookPreviewCache';
import { clearDashboardCache } from '~/utils/dashboardCache';
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  reactive,
  ref,
  watch,
} from 'vue';
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRouter } from 'vue-router';
import AppHeader from '~/components/AppHeader.vue';
import BookCover from '~/components/BookCover.vue';
import BookMetadataSearchModal from '~/components/BookMetadataSearchModal.vue';
import ModalWindow from '~/components/ModalWindow.vue';
import UiChip from '~/components/ui/UiChip.vue';
import ViewSelectorDropdown from '~/components/ViewSelectorDropdown.vue';
import BookDescriptionEditor from '~/components/Books/BookDescriptionEditor.vue';
import SpineArtworkEditor from '~/components/Books/SpineArtworkEditor.vue';
import {
  formatDateOnly,
  getBookEditorLeavePrompt,
  getBookEditorLeavePromptMessage,
  hasBookEditorUnsavedChanges,
  normalizeIdentifierType,
  normalizeIdentifierValue,
  parseIdentifierRows,
  serializeIdentifierRows,
  sortBaselineAuthors,
  type BookEditorLeavePrompt,
} from '~/utils/bookEditorDirty';
import {
  extractFetchErrorMessage,
  readResponseError,
} from '~/utils/responseError';

defineOptions({ name: 'BookEditor' });

const props = withDefaults(
  defineProps<{
    mode?: 'edit' | 'create';
    bookId?: string | null;
    inline?: boolean;
  }>(),
  {
    mode: 'edit',
    bookId: null,
  },
);

interface GoogleBookVolumeInfo {
  title?: string;
  authors?: string[];
  publisher?: string;
  publishedDate?: string;
  description?: string;
  industryIdentifiers?: Array<{
    type: string;
    identifier: string;
  }>;
  pageCount?: number;
  categories?: string[];

  // Not a standard Google Books field, but if present from other sources/mapping, we can import it.
  series?: string;
  seriesIndex?: number;

  imageLinks?: {
    smallThumbnail?: string;
    thumbnail?: string;
  };
  language?: string;
}

interface GoogleBookItem {
  id: string;
  volumeInfo: GoogleBookVolumeInfo;
}

interface ImportFields {
  title: boolean;
  authors: boolean;
  description: boolean;
  publisher: boolean;
  published: boolean;
  language: boolean;
  genres: boolean;
  cover: boolean;

  // new: identifiers + series + pages
  identifiers: boolean;
  series: boolean;
  seriesIndex: boolean;
  pages: boolean;
}

interface MetadataImportSelection {
  /**
   * The modal emits a Google-Books-shaped item for both Google Books and Hardcover.
   * For Hardcover, the server proxy already:
   * - filters non-author contributions (e.g. cover artists)
   * - provides tags/genres, identifiers, series, seriesIndex, publishedDate when available
   */
  source?: 'googleBooks' | 'hardcover';
  item: GoogleBookItem;
  fields: ImportFields;
}

function normalizeNameFromExternal(input: string): string {
  return (input ?? '').toString().replace(/\s+/g, ' ').trim();
}

function extractIsbnsFromGoogle(item: GoogleBookItem): {
  isbn10?: string;
  isbn13?: string;
} {
  const ids = item.volumeInfo.industryIdentifiers ?? [];
  const isbn13 = ids.find((x) => x.type === 'ISBN_13')?.identifier;
  const isbn10 = ids.find((x) => x.type === 'ISBN_10')?.identifier;

  return {
    isbn10: isbn10 ? normalizeIdentifierValue(isbn10) : undefined,
    isbn13: isbn13 ? normalizeIdentifierValue(isbn13) : undefined,
  };
}

function uniqByLower(values: string[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const v of values) {
    const cleaned = normalizeNameFromExternal(v);
    if (!cleaned) continue;
    const key = cleaned.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(cleaned);
  }
  return out;
}

function normalizeGooglePublishedDateToDateOnlyOrRaw(
  input: string | undefined,
): string | null {
  const v = (input ?? '').trim();
  if (!v) return null;

  // Google Books can return:
  // - "YYYY"
  // - "YYYY-MM"
  // - "YYYY-MM-DD"
  const mDay = v.match(/^(\d{4}-\d{2}-\d{2})$/);
  if (mDay?.[1]) return mDay[1];

  const mMonth = v.match(/^(\d{4})-(\d{2})$/);
  if (mMonth?.[1] && mMonth?.[2]) return `${mMonth[1]}-${mMonth[2]}-01`;

  const mYear = v.match(/^(\d{4})$/);
  if (mYear?.[1]) return `${mYear[1]}-01-01`;

  return v;
}

function getGoogleCoverUrl(item: GoogleBookItem): string | null {
  const raw =
    item.volumeInfo.imageLinks?.thumbnail ||
    item.volumeInfo.imageLinks?.smallThumbnail ||
    null;

  if (!raw) return null;

  // Note: thumbnails often come with `http://` + `&edge=curl`, normalize a bit
  return raw.replace('&edge=curl', '');
}

type Book = {
  id: string;
  title: string;
  coverImagePath?: string | null;
  updatedAt?: string | number | Date;
  description?: string | null;
  published?: string | null;
  language?: string | null;

  // New: optional page count coming from API (used by edit form reset logic)
  pages?: number | null;

  // related entities (denormalized by API)
  authors?: { id: string; name: string; position?: number | null }[];
  tags?: { id: string; name: string }[];
  genres?: { id: string; name: string }[];

  publisher?: { id: string; name: string } | null;
  series?: { id: string; name: string; index?: number | null } | null;

  // new: identifiers (lean v1 UI)
  identifiers?: { type: string; value: string }[];
};

type BookGetResponse = {
  success?: boolean;
  message?: string;
  data?: {
    book?: Book;
    authors?: { id: string; name: string; position?: number | null }[];
  };
};

type GoogleBooksSearchResponse = {
  kind: string;
  totalItems: number;
  items?: GoogleBookItem[];
};

type NameSearchResponse = {
  success?: boolean;
  message?: string;
  data?: {
    results?: { id: string; name: string }[];
  };
};

type NameChip = {
  id?: string; // present when linked to an existing DB row
  name: string;
};

const router = useRouter();
const userSettingsStore = useUserSettingsStore();

const isCreateMode = computed(() => props.mode === 'create');
const currentBookId = ref((props.bookId ?? '').toString());

watch(
  () => props.bookId,
  (next) => {
    if (isCreateMode.value) return;
    currentBookId.value = (next ?? '').toString();
  },
);

const activeBookId = computed(() => currentBookId.value);

const loading = ref(false);
const saving = ref(false);
const spineModalOpen = ref(false);
const spineEditor = ref<{
  save: () => Promise<void>;
  reset: () => void;
  busy: boolean;
  changed: boolean;
  generating: boolean;
  source: string | null;
  previewStyle: Record<string, string>;
  aspect: number;
  imageLoaded: (event: Event) => void;
} | null>(null);
const errorMessage = ref<string | null>(null);
const successMessage = ref<string | null>(null);

function makeEmptyBook(): Book {
  return {
    id: '',
    title: '',
    coverImagePath: null,
    description: '',
    published: '',
    language: '',
    pages: null,
    authors: [],
    tags: [],
    genres: [],
    publisher: null,
    series: null,
    identifiers: [],
  };
}

const book = ref<Book | null>(isCreateMode.value ? makeEmptyBook() : null);

const coverResetPending = ref(false);

const coverCacheKey = computed(() => {
  const raw = book.value?.updatedAt;
  if (!raw) return null;
  const ts = new Date(raw).getTime();
  if (Number.isNaN(ts)) return null;
  return String(ts);
});

const coverThumbUrl = computed(() => {
  // If the user has requested a reset, reflect that immediately in the edit UI,
  // but do not persist until Save is pressed.
  if (coverResetPending.value) return null;

  const b = book.value;
  if (!b?.id || !b?.coverImagePath) return null;

  const base = buildBookCoverUrl({ bookId: b.id, variant: 'thumb' });
  const key = coverCacheKey.value;
  return key ? `${base}&v=${encodeURIComponent(key)}` : base;
});

const coverSourceUrl = computed(() => {
  const b = book.value;
  if (!b?.id || !b?.coverImagePath) return null;

  const base = buildBookCoverUrl({ bookId: b.id, variant: 'source' });
  const key = coverCacheKey.value;
  return key ? `${base}&v=${encodeURIComponent(key)}` : base;
});

// Cover upload UI
const coverToolsOpen = ref(false);
const coverFileInput = ref<HTMLInputElement | null>(null);
const selectedCoverFile = ref<File | null>(null);
const coverPreviewUrl = ref<string | null>(null);
const coverUploading = ref(false);

// Cover-from-URL preview (client-side fetch)
const coverUrlInput = ref('');
const coverUrlLoading = ref(false);
let lastCoverUrlAbort: AbortController | null = null;

function pickCoverFile() {
  coverFileInput.value?.click();
}

function revokeCoverPreviewUrl() {
  if (coverPreviewUrl.value) {
    URL.revokeObjectURL(coverPreviewUrl.value);
    coverPreviewUrl.value = null;
  }
}

function onCoverFileChange(e: Event) {
  const input = e.target as HTMLInputElement | null;
  const file = input?.files?.[0] ?? null;

  selectedCoverFile.value = file;

  revokeCoverPreviewUrl();
  coverPreviewUrl.value = file ? URL.createObjectURL(file) : null;
}

function clearSelectedCover() {
  selectedCoverFile.value = null;

  revokeCoverPreviewUrl();

  if (coverFileInput.value) {
    coverFileInput.value.value = '';
  }
}

async function previewCoverFromUrl() {
  const url = coverUrlInput.value.trim();
  if (!url) return;

  if (coverUrlLoading.value) return;

  // Cancel any in-flight fetch
  if (lastCoverUrlAbort) {
    lastCoverUrlAbort.abort();
    lastCoverUrlAbort = null;
  }

  const controller = new AbortController();
  lastCoverUrlAbort = controller;

  coverUrlLoading.value = true;
  errorMessage.value = null;
  successMessage.value = null;

  try {
    const res = await fetch(url, { signal: controller.signal });

    if (!res.ok) {
      const text = await res.text().catch(() => '');
      setError(text || `Failed to fetch image (${res.status}).`);
      return;
    }

    const contentType = res.headers.get('content-type') || '';
    if (!contentType.toLowerCase().startsWith('image/')) {
      setError('URL did not return an image.');
      return;
    }

    const blob = await res.blob();

    // Convert to File so existing upload logic works unchanged
    const filenameFromUrl = (() => {
      try {
        const u = new URL(url);
        const base = u.pathname.split('/').filter(Boolean).pop() || '';
        return base || 'cover';
      } catch {
        return 'cover';
      }
    })();

    const file = new File([blob], filenameFromUrl, {
      type: contentType || blob.type || 'image/*',
    });

    selectedCoverFile.value = file;

    revokeCoverPreviewUrl();
    coverPreviewUrl.value = URL.createObjectURL(file);

    setSuccess('Preview loaded. Click Save to apply.');
  } catch (e: unknown) {
    // Ignore abort errors
    if (e instanceof DOMException && e.name === 'AbortError') return;
    setError(e instanceof Error ? e.message : 'Failed to fetch image.');
  } finally {
    coverUrlLoading.value = false;
    lastCoverUrlAbort = null;
  }
}

function resetCoverPreview() {
  // Undo any pending "clear cover" action and revert to the currently-saved cover.
  coverResetPending.value = false;

  // Also drop any pending new cover preview.
  clearSelectedCover();
}

function resetSavedCover() {
  // "Clear cover" should blank the cover in the edit screen until Save is pressed.
  coverResetPending.value = true;

  // If there was a pending new cover, drop it so the UI truly reflects "cleared".
  clearSelectedCover();

  setSuccess('Cover cleared. Click Save to apply.');
}

async function uploadPendingCoverIfAny() {
  if (!book.value?.id) return;
  if (coverUploading.value) return;

  coverUploading.value = true;

  try {
    // If a reset was queued, persist it even if no new cover is selected.
    // This keeps "Reset cover" as a pending edit-screen state until Save is pressed.
    if (coverResetPending.value) {
      const clearRes = await fetch(
        `/api/books/${encodeURIComponent(book.value.id)}`,
        {
          method: 'PUT',
          headers: {
            'Content-Type': 'application/json',
            Accept: 'application/json',
          },
          body: JSON.stringify({
            coverImagePath: null,
          }),
        },
      );

      if (!clearRes.ok) {
        throw new Error(
          await readResponseError(
            clearRes,
            `Failed to reset cover (${clearRes.status}).`,
          ),
        );
      }

      coverResetPending.value = false;

      // Reload so `coverImagePath` is consistent before applying a new upload.
      await loadBook({ silent: true });
    }

    // If no cover file is selected, we're done (this may have been a reset-only save).
    if (!selectedCoverFile.value) return;

    const fd = new FormData();
    fd.append('file', selectedCoverFile.value);

    const res = await fetch(
      `/api/books/${encodeURIComponent(book.value.id)}/cover`,
      {
        method: 'POST',
        body: fd,
      },
    );

    if (!res.ok) {
      throw new Error(
        await readResponseError(res, `Failed to upload cover (${res.status}).`),
      );
    }

    const payload = (await res.json().catch(() => null)) as {
      data?: {
        embeddedEpubs?: number;
        totalEpubs?: number;
        storageFallbacks?: number;
        warnings?: string[];
      };
    } | null;
    const embeddedEpubs = payload?.data?.embeddedEpubs ?? 0;
    const totalEpubs = payload?.data?.totalEpubs ?? embeddedEpubs;
    const storageFallbacks = payload?.data?.storageFallbacks ?? 0;

    clearSelectedCover();

    // Reload without unmounting the staged spine editor.
    await loadBook({ silent: true });
    const successMessage =
      embeddedEpubs > 0
        ? totalEpubs === 1
          ? 'Cover saved and embedded in the EPUB.'
          : `Cover saved and embedded in all ${totalEpubs} EPUBs.`
        : 'Cover saved. This book has no EPUB file to update.';
    setSuccess(
      storageFallbacks > 0
        ? `${successMessage} Delb safely handled ${
            storageFallbacks === 1
              ? 'an existing file'
              : `${storageFallbacks} existing files`
          } on the library storage.`
        : successMessage,
    );
  } finally {
    coverUploading.value = false;
  }
}

onBeforeUnmount(() => {
  if (lastCoverUrlAbort) {
    lastCoverUrlAbort.abort();
    lastCoverUrlAbort = null;
  }

  revokeCoverPreviewUrl();
});

const form = reactive({
  title: '',
  description: '',
  published: '', // date-only (YYYY-MM-DD)
  language: '',

  // New: page count (optional)
  pages: '' as string, // keep as string for input; normalized on save

  // Chip editors store names in the UI; server resolves/creates and links.
  publisher: '' as string,
  series: '' as string,
  seriesIndex: '' as string, // keep as string for input

  // new: identifiers (lean v1)
  identifiers: '' as string, // serialized list (one per line) of type:value
});

const identifierTypeInput = ref('');
const identifierValueInput = ref('');

// Authors (chips + typeahead)
const authorInput = ref('');
const authorChips = ref<NameChip[]>([]);
const authorSuggestions = ref<{ id: string; name: string }[]>([]);
const authorSuggestOpen = ref(false);
const authorSearching = ref(false);
let authorSearchTimer: ReturnType<typeof setTimeout> | null = null;

const tagInput = ref('');
const tagChips = ref<NameChip[]>([]);
const tagSuggestions = ref<{ id: string; name: string }[]>([]);
const tagSuggestOpen = ref(false);
const tagSearching = ref(false);
let tagSearchTimer: ReturnType<typeof setTimeout> | null = null;

const genreInput = ref('');
const genreChips = ref<NameChip[]>([]);
const genreSuggestions = ref<{ id: string; name: string }[]>([]);
const genreSuggestOpen = ref(false);
const genreSearching = ref(false);
let genreSearchTimer: ReturnType<typeof setTimeout> | null = null;

const publisherInput = ref('');
const publisherSuggestions = ref<{ id: string; name: string }[]>([]);
const publisherSuggestOpen = ref(false);
const publisherSearching = ref(false);
const publisherFocused = ref(false);
let publisherSearchTimer: ReturnType<typeof setTimeout> | null = null;

const seriesInput = ref('');
const seriesSuggestions = ref<{ id: string; name: string }[]>([]);
const seriesSuggestOpen = ref(false);
const seriesSearching = ref(false);
const seriesFocused = ref(false);
let seriesSearchTimer: ReturnType<typeof setTimeout> | null = null;

const titleMissing = computed(() => !form.title.trim());
const authorsMissing = computed(
  () => authorChips.value.length === 0 && !authorInput.value.trim(),
);
const saveDisabled = computed(
  () =>
    saving.value ||
    spineEditor.value?.busy ||
    titleMissing.value ||
    authorsMissing.value,
);
const saveLabel = computed(() => (isCreateMode.value ? 'Create' : 'Save'));
const backTooltip = computed(() =>
  isCreateMode.value ? 'Back to library' : 'Back to book',
);
const displayTitle = computed(() => {
  const t = form.title.trim();
  if (t) return t;
  return book.value?.title || 'Untitled';
});

function normalizeName(name: string): string {
  return (name ?? '').toString().replace(/\s+/g, ' ').trim();
}

function splitTokens(input: string): string[] {
  // Split on commas; ignore empties
  return (input ?? '')
    .split(',')
    .map((s) => normalizeName(s))
    .filter((s) => s.length > 0);
}

/**
 * Pure chip helpers (avoid Vue template ref auto-unwrapping issues).
 */
function chipNormalize(name: string): string {
  return normalizeName(name);
}

function chipAdd(chips: NameChip[], name: string): NameChip[] {
  const cleaned = chipNormalize(name);
  if (!cleaned) return chips;

  const exists = chips.some(
    (c) => c.name.toLowerCase() === cleaned.toLowerCase(),
  );
  if (exists) return chips;

  return [...chips, { name: cleaned }];
}

function chipAddFromSuggestion(
  chips: NameChip[],
  suggestion: { id: string; name: string },
): NameChip[] {
  const cleaned = chipNormalize(suggestion.name);
  if (!cleaned) return chips;

  const exists = chips.some((c) => {
    if (c.id && c.id === suggestion.id) return true;
    return c.name.toLowerCase() === cleaned.toLowerCase();
  });
  if (exists) return chips;

  return [...chips, { id: suggestion.id, name: cleaned }];
}

function chipRemove(chips: NameChip[], index: number): NameChip[] {
  if (index < 0 || index >= chips.length) return chips;
  return chips.filter((_, i) => i !== index);
}

function chipCommitFromComma(
  chips: NameChip[],
  input: string,
): { chips: NameChip[]; input: string; committed: boolean } {
  if (!input.includes(',')) return { chips, input, committed: false };

  const tokens = splitTokens(input);
  const endsWithComma = input.trimEnd().endsWith(',');

  if (endsWithComma) {
    let next = chips;
    for (const t of tokens) next = chipAdd(next, t);
    return { chips: next, input: '', committed: true };
  }

  // commit all but last token
  if (tokens.length <= 1) return { chips, input, committed: false };

  let next = chips;
  for (const t of tokens.slice(0, -1)) next = chipAdd(next, t);

  const keep = tokens[tokens.length - 1] ?? '';
  return { chips: next, input: keep, committed: true };
}

function chipCommitOnEnter(
  chips: NameChip[],
  input: string,
): { chips: NameChip[]; input: string; committed: boolean } {
  const tokens = splitTokens(input);
  if (!tokens.length) return { chips, input, committed: false };

  let next = chips;
  for (const t of tokens) next = chipAdd(next, t);

  return { chips: next, input: '', committed: true };
}

async function fetchSuggestions(
  endpoint: string,
  query: string,
  take: number,
): Promise<{ id: string; name: string }[]> {
  const q = normalizeName(query);
  if (!q) return [];

  const res = await fetch(
    `${endpoint}?q=${encodeURIComponent(q)}&limit=${encodeURIComponent(String(take))}`,
    { method: 'GET', headers: { Accept: 'application/json' } },
  );
  if (!res.ok) return [];

  const json = (await res.json()) as NameSearchResponse;
  return (json?.data?.results ?? []).slice(0, take);
}

async function fetchAuthorSuggestions(query: string) {
  const q = normalizeName(query);
  if (!q) {
    authorSuggestions.value = [];
    authorSuggestOpen.value = false;
    return;
  }

  authorSearching.value = true;
  try {
    const results = await fetchSuggestions('/api/authors/search', q, 5);

    const filtered = results.filter((r) => {
      const nm = normalizeName(r.name).toLowerCase();
      return !authorChips.value.some(
        (c) => (c.id && c.id === r.id) || c.name.toLowerCase() === nm,
      );
    });

    authorSuggestions.value = filtered;
    authorSuggestOpen.value = true;
  } finally {
    authorSearching.value = false;
  }
}

async function fetchTagSuggestions(query: string) {
  const q = normalizeName(query);
  if (!q) {
    tagSuggestions.value = [];
    tagSuggestOpen.value = false;
    return;
  }

  tagSearching.value = true;
  try {
    const results = await fetchSuggestions('/api/tags/search', q, 8);

    const filtered = results.filter((r) => {
      const nm = normalizeName(r.name).toLowerCase();
      return !tagChips.value.some(
        (c) => (c.id && c.id === r.id) || c.name.toLowerCase() === nm,
      );
    });

    tagSuggestions.value = filtered;
    tagSuggestOpen.value = true;
  } finally {
    tagSearching.value = false;
  }
}

async function fetchGenreSuggestions(query: string) {
  const q = normalizeName(query);
  if (!q) {
    genreSuggestions.value = [];
    genreSuggestOpen.value = false;
    return;
  }

  genreSearching.value = true;
  try {
    const results = await fetchSuggestions('/api/genres/search', q, 8);

    const filtered = results.filter((r) => {
      const nm = normalizeName(r.name).toLowerCase();
      return !genreChips.value.some(
        (c) => (c.id && c.id === r.id) || c.name.toLowerCase() === nm,
      );
    });

    genreSuggestions.value = filtered;
    genreSuggestOpen.value = true;
  } finally {
    genreSearching.value = false;
  }
}

async function fetchPublisherSuggestions(query: string) {
  const q = normalizeName(query);
  if (!q) {
    publisherSuggestions.value = [];
    publisherSuggestOpen.value = false;
    return;
  }

  publisherSearching.value = true;
  try {
    const results = await fetchSuggestions('/api/publishers/search', q, 5);
    publisherSuggestions.value = results;
    publisherSuggestOpen.value = true;
  } finally {
    publisherSearching.value = false;
  }
}

async function fetchSeriesSuggestions(query: string) {
  const q = normalizeName(query);
  if (!q) {
    seriesSuggestions.value = [];
    seriesSuggestOpen.value = false;
    return;
  }

  seriesSearching.value = true;
  try {
    const results = await fetchSuggestions('/api/series/search', q, 5);
    seriesSuggestions.value = results;
    seriesSuggestOpen.value = true;
  } finally {
    seriesSearching.value = false;
  }
}

watch(
  () => authorInput.value,
  (v) => {
    const committed = chipCommitFromComma(authorChips.value, v);
    if (committed.committed) {
      authorChips.value = committed.chips;
      authorInput.value = committed.input;
      authorSuggestOpen.value = false;
    }

    // Debounced search for typeahead (only when there is a non-empty token being typed)
    if (authorSearchTimer) {
      clearTimeout(authorSearchTimer);
      authorSearchTimer = null;
    }

    const q = normalizeName(authorInput.value);
    if (!q) {
      authorSuggestions.value = [];
      authorSuggestOpen.value = false;
      return;
    }

    authorSearchTimer = setTimeout(() => {
      fetchAuthorSuggestions(q);
    }, 250);
  },
);

watch(
  () => tagInput.value,
  (v) => {
    const committed = chipCommitFromComma(tagChips.value, v);
    if (committed.committed) {
      tagChips.value = committed.chips;
      tagInput.value = committed.input;
      tagSuggestOpen.value = false;
    }

    if (tagSearchTimer) {
      clearTimeout(tagSearchTimer);
      tagSearchTimer = null;
    }

    const q = normalizeName(tagInput.value);
    if (!q) {
      tagSuggestions.value = [];
      tagSuggestOpen.value = false;
      return;
    }

    tagSearchTimer = setTimeout(() => {
      fetchTagSuggestions(q);
    }, 250);
  },
);

watch(
  () => genreInput.value,
  (v) => {
    const committed = chipCommitFromComma(genreChips.value, v);
    if (committed.committed) {
      genreChips.value = committed.chips;
      genreInput.value = committed.input;
      genreSuggestOpen.value = false;
    }

    if (genreSearchTimer) {
      clearTimeout(genreSearchTimer);
      genreSearchTimer = null;
    }

    const q = normalizeName(genreInput.value);
    if (!q) {
      genreSuggestions.value = [];
      genreSuggestOpen.value = false;
      return;
    }

    genreSearchTimer = setTimeout(() => {
      fetchGenreSuggestions(q);
    }, 250);
  },
);

watch(
  () => publisherInput.value,
  (v) => {
    // Only search/show suggestions while the input is actively focused.
    // This prevents the dropdown from opening on initial hydration when the field has a value.
    if (!publisherFocused.value) return;

    if (publisherSearchTimer) {
      clearTimeout(publisherSearchTimer);
      publisherSearchTimer = null;
    }

    const q = normalizeName(v);
    if (!q) {
      publisherSuggestions.value = [];
      publisherSuggestOpen.value = false;
      return;
    }

    publisherSearchTimer = setTimeout(() => {
      fetchPublisherSuggestions(q);
    }, 250);
  },
);

watch(
  () => seriesInput.value,
  (v) => {
    // Only search/show suggestions while the input is actively focused.
    // This prevents the dropdown from opening on initial hydration when the field has a value.
    if (!seriesFocused.value) return;

    if (seriesSearchTimer) {
      clearTimeout(seriesSearchTimer);
      seriesSearchTimer = null;
    }

    const q = normalizeName(v);
    if (!q) {
      seriesSuggestions.value = [];
      seriesSuggestOpen.value = false;
      return;
    }

    seriesSearchTimer = setTimeout(() => {
      fetchSeriesSuggestions(q);
    }, 250);
  },
);

onBeforeUnmount(() => {
  if (authorSearchTimer) {
    clearTimeout(authorSearchTimer);
    authorSearchTimer = null;
  }
  if (tagSearchTimer) {
    clearTimeout(tagSearchTimer);
    tagSearchTimer = null;
  }
  if (genreSearchTimer) {
    clearTimeout(genreSearchTimer);
    genreSearchTimer = null;
  }
  if (publisherSearchTimer) {
    clearTimeout(publisherSearchTimer);
    publisherSearchTimer = null;
  }
  if (seriesSearchTimer) {
    clearTimeout(seriesSearchTimer);
    seriesSearchTimer = null;
  }
});

function setError(msg: string) {
  errorMessage.value = msg;
  successMessage.value = null;
}

function setSuccess(msg: string) {
  successMessage.value = msg;
  errorMessage.value = null;
}

let originalPayload: Record<string, unknown> = {};
function bookToForm(b: Book) {
  form.title = b.title ?? '';

  // Hydrate author chips from the ordered author list.
  // We keep both `id` and `name` so chips can be linked to DB authors.
  authorChips.value = sortBaselineAuthors(b.authors).map((a) => ({
    id: a.id,
    name: a.name,
  }));

  authorInput.value = '';
  authorSuggestions.value = [];
  authorSuggestOpen.value = false;

  form.description = b.description ?? '';
  form.published = formatDateOnly(b.published ?? '');
  form.language = b.language ?? '';

  // Pages (optional)
  form.pages = typeof b.pages === 'number' ? String(b.pages) : '';

  // Series / publisher are edited by name in the UI.
  form.publisher = b.publisher?.name ?? '';
  form.series = b.series?.name ?? '';
  form.seriesIndex =
    typeof b.series?.index === 'number' && !Number.isNaN(b.series.index)
      ? String(b.series.index)
      : '';

  // Tags (chips)
  tagChips.value = (b.tags ?? []).map((t) => ({ id: t.id, name: t.name }));
  tagInput.value = '';
  tagSuggestions.value = [];
  tagSuggestOpen.value = false;

  // Genres (chips)
  genreChips.value = (b.genres ?? []).map((g) => ({ id: g.id, name: g.name }));
  genreInput.value = '';
  genreSuggestions.value = [];
  genreSuggestOpen.value = false;

  // Identifiers (lean v1): render as newline list
  const ids = (b.identifiers ?? [])
    .map((i) => ({ type: i.type, value: i.value }))
    .filter(
      (i) =>
        (i.type ?? '').toString().trim().length > 0 &&
        (i.value ?? '').toString().trim().length > 0,
    );

  form.identifiers = serializeIdentifierRows(ids);
  identifierTypeInput.value = '';
  identifierValueInput.value = '';

  // Single-value typeaheads
  publisherInput.value = form.publisher;
  seriesInput.value = form.series;
  publisherSuggestions.value = [];
  publisherSuggestOpen.value = false;
  seriesSuggestions.value = [];
  seriesSuggestOpen.value = false;
  originalPayload = buildPayload();
}

async function loadBook({ silent = false }: { silent?: boolean } = {}) {
  if (!activeBookId.value) {
    if (isCreateMode.value) {
      const blank = makeEmptyBook();
      book.value = blank;
      bookToForm(blank);
      return;
    }

    setError('Missing book id.');
    return;
  }

  if (!silent) loading.value = true;
  errorMessage.value = null;
  successMessage.value = null;

  try {
    const res = await fetch(
      `/api/books/${encodeURIComponent(activeBookId.value)}`,
      {
        method: 'GET',
        headers: {
          Accept: 'application/json',
        },
      },
    );

    if (!res.ok) {
      const text = await res.text().catch(() => '');
      setError(text || `Failed to load book (${res.status}).`);
      return;
    }

    const json = (await res.json()) as BookGetResponse;
    if (!json?.success || !json.data?.book) {
      setError(json?.message || 'Failed to load book.');
      return;
    }

    // Ensure authors are present on the book object for form hydration.
    const hydratedBook: Book = {
      ...json.data.book,
      authors: (json.data.authors ?? json.data.book.authors ?? []).slice(),
    };

    book.value = hydratedBook;
    bookToForm(hydratedBook);
  } catch (e: unknown) {
    setError(e instanceof Error ? e.message : 'Failed to load book.');
  } finally {
    if (!silent) loading.value = false;
  }
}

function normalizeStringOrNullFromOptional(
  input: string | null | undefined,
): string | null {
  const v = (input ?? '').toString().trim();
  return v.length ? v : null;
}

function normalizeSeriesIndex(input: string): number | null {
  const v = (input ?? '').trim();
  if (!v.length) return null;
  const n = Number(v);
  if (!Number.isFinite(n)) {
    throw new Error('Series index must be a number.');
  }
  return n;
}

function normalizeDateOnlyOrNull(input: string): string | null {
  const v = formatDateOnly(input);
  if (!v) return null;

  // Enforce date-only display/saves as YYYY-MM-DD when it looks like a date.
  // If it doesn't match, still allow raw (lean v1), but we won't preserve timestamps.
  const m = v.match(/^(\d{4}-\d{2}-\d{2})$/);
  const dateOnly = m?.[1] ?? null;
  return dateOnly ?? v;
}

function normalizePagesOrNull(input: string): number | null {
  const raw = (input ?? '').toString().trim();
  if (!raw) return null;

  // Accept only non-negative integers
  if (!/^\d+$/.test(raw)) return null;

  const n = Number(raw);
  if (!Number.isInteger(n) || n < 0) return null;

  return n;
}

function addIdentifier() {
  const type = normalizeIdentifierType(identifierTypeInput.value);
  const value = normalizeIdentifierValue(identifierValueInput.value, type);
  if (!type || !value) {
    setError('Enter both an identifier type and a value.');
    return false;
  }
  const rows = parseIdentifierRows(form.identifiers);
  if (rows.some((row) => row.type === type)) {
    setError(
      'Remove the existing identifier of this type before adding its replacement.',
    );
    return false;
  }
  form.identifiers = serializeIdentifierRows([...rows, { type, value }]);
  identifierTypeInput.value = '';
  identifierValueInput.value = '';
  return true;
}
function moveAuthorEarlier(index: number) {
  const moved = authorChips.value.splice(index, 1)[0];
  if (moved) authorChips.value.splice(index - 1, 0, moved);
}
function commitPendingChips() {
  const committedAuthors = chipCommitOnEnter(
    authorChips.value,
    authorInput.value,
  );
  if (committedAuthors.committed) {
    authorChips.value = committedAuthors.chips;
    authorInput.value = committedAuthors.input;
    authorSuggestOpen.value = false;
  }

  const committedTags = chipCommitOnEnter(tagChips.value, tagInput.value);
  if (committedTags.committed) {
    tagChips.value = committedTags.chips;
    tagInput.value = committedTags.input;
    tagSuggestOpen.value = false;
  }

  const committedGenres = chipCommitOnEnter(genreChips.value, genreInput.value);
  if (committedGenres.committed) {
    genreChips.value = committedGenres.chips;
    genreInput.value = committedGenres.input;
    genreSuggestOpen.value = false;
  }
}

function buildPayload() {
  return {
    title: normalizeStringOrNullFromOptional(form.title),
    // send names (server will link/create as needed)
    authors: authorChips.value.map((c) => c.name),
    tags: tagChips.value.map((c) => c.name),
    genres: genreChips.value.map((c) => c.name),

    description: normalizeStringOrNullFromOptional(form.description),
    published: normalizeDateOnlyOrNull(form.published),
    language: normalizeStringOrNullFromOptional(form.language),

    pages: normalizePagesOrNull(form.pages),

    publisherName: normalizeStringOrNullFromOptional(form.publisher),
    seriesName: normalizeStringOrNullFromOptional(form.series),
    seriesIndex: normalizeSeriesIndex(form.seriesIndex),

    // new (server support required): book_identifiers
    identifiers: normalizeStringOrNullFromOptional(form.identifiers),
  };
}

function validateRequiredFields(payload: ReturnType<typeof buildPayload>) {
  if (String(form.pages).trim() && payload.pages === null) {
    setError('Enter a whole number of pages, or clear the field.');
    return false;
  }
  if (!payload.title) {
    setError('Title is required.');
    return false;
  }

  if (!payload.authors.length) {
    setError('At least one author is required.');
    return false;
  }

  return true;
}

async function createBook(options?: {
  navigateAfter?: boolean;
}): Promise<boolean> {
  const navigateAfter = options?.navigateAfter ?? true;
  saving.value = true;
  errorMessage.value = null;
  successMessage.value = null;

  try {
    if (
      (identifierTypeInput.value.trim() || identifierValueInput.value.trim()) &&
      !addIdentifier()
    )
      return false;
    commitPendingChips();
    const payload = buildPayload();

    if (!validateRequiredFields(payload)) return false;

    const res = await fetch('/api/books', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'application/json',
      },
      body: JSON.stringify(payload),
    });

    if (!res.ok) {
      const text = await res.text().catch(() => '');
      setError(text || `Failed to create (${res.status}).`);
      return false;
    }

    const json = (await res.json()) as {
      success?: boolean;
      data?: { book?: { id?: string; title?: string } };
      message?: string;
    };

    const createdId = json?.data?.book?.id ?? '';
    if (!createdId) {
      setError(json?.message || 'Failed to create book.');
      return false;
    }

    currentBookId.value = createdId;
    book.value = {
      ...makeEmptyBook(),
      id: createdId,
      title: payload.title ?? '',
    };

    await uploadPendingCoverIfAny();

    setSuccess('Created.');
    if (navigateAfter) {
      backToBook({ skipUnsavedWarning: true });
    }
    return true;
  } catch (e: unknown) {
    setError(e instanceof Error ? e.message : 'Failed to create book.');
    return false;
  } finally {
    saving.value = false;
  }
}

async function updateBook(options?: {
  navigateAfter?: boolean;
}): Promise<boolean> {
  if (!book.value) return false;

  const navigateAfter = options?.navigateAfter ?? true;
  saving.value = true;
  errorMessage.value = null;
  successMessage.value = null;

  try {
    if (
      (identifierTypeInput.value.trim() || identifierValueInput.value.trim()) &&
      !addIdentifier()
    )
      return false;
    commitPendingChips();
    const payload = buildPayload();

    if (!validateRequiredFields(payload)) return false;

    const changes = Object.fromEntries(
      Object.entries(payload).filter(
        ([key, value]) =>
          JSON.stringify(value) !== JSON.stringify(originalPayload[key]),
      ),
    );
    if (Object.keys(changes).length) {
      const res = await fetch(
        `/api/books/${encodeURIComponent(book.value.id)}`,
        {
          method: 'PUT',
          headers: {
            'Content-Type': 'application/json',
            Accept: 'application/json',
          },
          body: JSON.stringify(changes),
        },
      );

      if (!res.ok) {
        const text = await res.text().catch(() => '');
        setError(text || `Failed to save (${res.status}).`);
        return false;
      }
      originalPayload = payload;
    }
    // Book, cover, and spine are separate writes; retain a failed spine draft for retry.
    await uploadPendingCoverIfAny();
    try {
      await spineEditor.value?.save();
    } catch (error: unknown) {
      setError(
        `Book details and any cover changes were saved. ${error instanceof Error ? error.message : 'The spine could not be saved.'}`,
      );
      return false;
    }

    setSuccess('Saved.');
    invalidateBookDetail(book.value.id);
    clearDashboardCache();

    // After a successful save, return to the book page
    if (navigateAfter) {
      backToBook({ skipUnsavedWarning: true });
    }
    return true;
  } catch (e: unknown) {
    setError(e instanceof Error ? e.message : 'Failed to save.');
    return false;
  } finally {
    saving.value = false;
  }
}

async function save(options?: { navigateAfter?: boolean }): Promise<boolean> {
  if (saving.value) return false;

  if (isCreateMode.value) {
    return createBook(options);
  }
  return updateBook(options);
}

function resetForm() {
  if (!book.value) return;

  // Global reset should revert ALL pending changes in the edit UI, including cover changes.
  coverResetPending.value = false;
  resetCoverPreview();
  spineEditor.value?.reset();

  bookToForm(book.value);
}

const hasUnsavedChanges = computed(() =>
  hasBookEditorUnsavedChanges({
    baseline: book.value,
    form,
    authorChips: authorChips.value,
    authorInput: authorInput.value,
    tagChips: tagChips.value,
    tagInput: tagInput.value,
    genreChips: genreChips.value,
    genreInput: genreInput.value,
    identifierTypeInput: identifierTypeInput.value,
    identifierValueInput: identifierValueInput.value,
    hasSelectedCoverFile: Boolean(selectedCoverFile.value),
    coverResetPending: coverResetPending.value,
    spineChanged: Boolean(spineEditor.value?.changed),
    spineGenerating: Boolean(spineEditor.value?.generating),
  }),
);

let allowNextRouteLeave = false;

const leaveConfirmOpen = ref(false);
const leaveConfirmSaving = ref(false);
const leavePrompt = ref<BookEditorLeavePrompt | null>(null);
const leaveStayButton = ref<HTMLButtonElement | null>(null);
let pendingLeaveResolve: ((allow: boolean) => void) | null = null;
let previousFocusBeforeLeaveModal: HTMLElement | null = null;

function leavePromptMessage(): string | null {
  return getBookEditorLeavePromptMessage({
    hasUnsavedChanges: hasUnsavedChanges.value,
    spineGenerating: Boolean(spineEditor.value?.generating),
    saving: saving.value,
  });
}

function resolvePendingLeave(allow: boolean) {
  const resolve = pendingLeaveResolve;
  pendingLeaveResolve = null;
  leaveConfirmOpen.value = false;
  leaveConfirmSaving.value = false;
  leavePrompt.value = null;
  if (!allow) {
    previousFocusBeforeLeaveModal?.focus();
  }
  previousFocusBeforeLeaveModal = null;
  resolve?.(allow);
}

function cancelLeaveConfirm() {
  if (!leaveConfirmOpen.value || leaveConfirmSaving.value) return;
  resolvePendingLeave(false);
}

function discardAndLeave() {
  if (!leaveConfirmOpen.value || leaveConfirmSaving.value) return;
  resolvePendingLeave(true);
}

async function saveAndLeave() {
  if (!leaveConfirmOpen.value || leaveConfirmSaving.value) return;
  leaveConfirmSaving.value = true;
  try {
    const saved = await save({ navigateAfter: false });
    resolvePendingLeave(saved);
  } catch {
    resolvePendingLeave(false);
  }
}

function canLeave(): Promise<boolean> {
  const prompt = getBookEditorLeavePrompt({
    hasUnsavedChanges: hasUnsavedChanges.value,
    spineGenerating: Boolean(spineEditor.value?.generating),
    saving: saving.value,
    isCreateMode: isCreateMode.value,
    canSave: !saveDisabled.value,
  });
  if (!prompt) return Promise.resolve(true);

  if (pendingLeaveResolve) {
    pendingLeaveResolve(false);
    pendingLeaveResolve = null;
  }

  previousFocusBeforeLeaveModal =
    typeof document !== 'undefined' &&
    document.activeElement instanceof HTMLElement
      ? document.activeElement
      : null;

  leavePrompt.value = prompt;
  leaveConfirmSaving.value = false;
  leaveConfirmOpen.value = true;
  void nextTick(() => {
    leaveStayButton.value?.focus();
  });

  return new Promise<boolean>((resolve) => {
    pendingLeaveResolve = resolve;
  });
}

function confirmLeaveIfNeeded(): Promise<boolean> {
  if (allowNextRouteLeave) {
    allowNextRouteLeave = false;
    return Promise.resolve(true);
  }
  return canLeave();
}

defineExpose({
  canLeave,
  hasUnsavedChanges,
  leaveConfirmOpen,
  cancelLeaveConfirm,
  discardAndLeave,
  saveAndLeave,
});

onBeforeRouteLeave(() => confirmLeaveIfNeeded());
onBeforeRouteUpdate((to, from) => {
  if (
    to.params.id === from.params.id &&
    (!props.inline || to.query.edit === from.query.edit)
  )
    return true;
  return confirmLeaveIfNeeded();
});

function unloadWarning(event: BeforeUnloadEvent) {
  if (allowNextRouteLeave) return;
  if (leavePromptMessage()) {
    event.preventDefault();
    event.returnValue = '';
  }
}

function backToBook(options?: { skipUnsavedWarning?: boolean }) {
  if (options?.skipUnsavedWarning) {
    allowNextRouteLeave = true;
  }
  if (props.inline) {
    const query = { ...router.currentRoute.value.query };
    delete query.edit;
    void router.replace({ query });
    return;
  }
  if (activeBookId.value) {
    const targetPath = `/books/${encodeURIComponent(activeBookId.value)}`;

    // If the previous history entry is already the book page, going "back"
    // avoids duplicating the book route (book -> edit -> replace-to-book =>
    // book twice in history).
    if (typeof window !== 'undefined') {
      const back = (window.history.state as { back?: unknown } | null)?.back;
      if (typeof back === 'string') {
        try {
          const backUrl = new URL(back, window.location.origin);
          if (backUrl.pathname === targetPath) {
            router.back();
            return;
          }
        } catch {
          // Ignore invalid URLs and fall back to replace.
        }
      }
    }

    router.replace(targetPath);
    return;
  }

  router.replace('/books');
}

// Metadata search modal
const metadataSearchOpen = ref(false);
const metadataSearchQuery = computed(() => {
  const formTitle = form.title.trim();
  if (formTitle) return formTitle;
  return book.value?.title || '';
});

/**
 * Auto-fetch (top result) state
 */
const autoFetchingMetadata = ref(false);

function openMetadataSearch() {
  metadataSearchOpen.value = true;
}

function closeMetadataSearch() {
  metadataSearchOpen.value = false;
}

const globalSettingsStore = useGlobalSettingsStore();

// In the inline editor, one Find metadata menu offers a manual search and an
// automatic fill from the default provider.
const metadataMenuOpen = ref(false);
const metadataMenuRef = ref<HTMLElement | null>(null);
onClickOutside(metadataMenuRef, () => {
  metadataMenuOpen.value = false;
});
const metadataProviderLabel = computed(() => {
  const provider =
    globalSettingsStore.settings.metadataProvider ?? 'googleBooks';
  if (provider === 'googleBooks') return 'Google Books';
  if (provider === 'hardcover') return 'Hardcover';
  return provider;
});
function chooseMetadataSearch() {
  metadataMenuOpen.value = false;
  openMetadataSearch();
}
function chooseAutoFetch() {
  metadataMenuOpen.value = false;
  void handleAutoFetchMetadata();
}

async function handleAutoFetchMetadata() {
  if (autoFetchingMetadata.value) return;

  // Use the default provider from global settings, falling back to Google Books.

  errorMessage.value = null;
  successMessage.value = null;

  autoFetchingMetadata.value = true;
  try {
    // Ensure provider choice + capability flags are current
    await globalSettingsStore.pullLatest();
    const provider =
      globalSettingsStore.settings.metadataProvider ?? 'googleBooks';

    const q = (metadataSearchQuery.value || '').trim();
    if (!q) {
      throw new Error('No title available to search.');
    }

    let item: GoogleBookItem | null = null;

    if (provider === 'hardcover') {
      // Use the same server endpoint shape as the modal, then map into a Google-like item.
      const resp = await $fetch<{
        success: boolean;
        data?: {
          results: Array<{
            id: number | string | null;
            title: string;
            authors: string[];
            cover: string | null;
            description: string;
            hardcover_slug: string;
            genres?: string[];
            identifiers?: Array<{ type: 'hardcover'; value: string }>;
            published?: string | null;
            pages?: number | null;
            series?: string | null;
            seriesIndex?: number | null;
            publisher?: string | null;
            language?: string | null;
          }>;
        };
        message?: string;
      }>('/api/books/metadata/hardcover/search', {
        method: 'GET',
        params: { q },
      });

      const top = resp?.data?.results?.[0];
      if (!top) {
        throw new Error('No results found.');
      }

      // Inline mapping (kept minimal/specific to current server response)
      const categories = Array.isArray(top.genres) ? top.genres : undefined;
      const industryIdentifiers = Array.isArray(top.identifiers)
        ? top.identifiers
            .map((x) => {
              if (!x || x.type !== 'hardcover') return null;
              const v = normalizeIdentifierValue(x.value ?? '', x.type);
              if (!v) return null;
              return { type: 'HARDCOVER', identifier: v };
            })
            .filter(
              (x): x is { type: string; identifier: string } => x !== null,
            )
        : undefined;

      item = {
        id: String(top.id ?? ''),
        volumeInfo: {
          title: top.title || undefined,
          authors: Array.isArray(top.authors) ? top.authors : undefined,
          publisher:
            typeof top.publisher === 'string' && top.publisher.trim()
              ? top.publisher.trim()
              : undefined,
          publishedDate:
            typeof top.published === 'string' && top.published.trim()
              ? top.published.trim()
              : undefined,
          description: top.description || undefined,
          industryIdentifiers:
            industryIdentifiers && industryIdentifiers.length
              ? industryIdentifiers
              : undefined,
          categories: categories && categories.length ? categories : undefined,
          series:
            typeof top.series === 'string' && top.series.trim()
              ? top.series.trim()
              : undefined,
          seriesIndex:
            typeof top.seriesIndex === 'number' &&
            !Number.isNaN(top.seriesIndex)
              ? top.seriesIndex
              : undefined,
          pageCount:
            typeof top.pages === 'number' && !Number.isNaN(top.pages)
              ? top.pages
              : undefined,
          imageLinks: top.cover
            ? {
                thumbnail: top.cover,
              }
            : undefined,
          language:
            typeof top.language === 'string' && top.language.trim()
              ? top.language.trim()
              : undefined,
        },
      };
    } else {
      // Default: Google Books
      const response = await $fetch<GoogleBooksSearchResponse>(
        '/api/books/metadata/search',
        {
          method: 'GET',
          params: { q },
        },
      );

      const items = response.items ?? [];
      if (!items.length) {
        throw new Error('No results found.');
      }

      item = items[0] ?? null;
    }

    if (!item) {
      throw new Error('No results found.');
    }

    // Import everything (all fields true) from top hit
    await handleMetadataSelect({
      item,
      fields: {
        title: true,
        authors: true,
        description: true,
        publisher: true,
        published: true,
        language: true,
        genres: true,
        cover: true,
        identifiers: true,
        series: true,
        seriesIndex: true,
        pages: true,
      },
    });
  } catch (e: unknown) {
    setError(
      extractFetchErrorMessage(e) ||
        (e instanceof Error ? e.message : 'Failed to auto-fetch metadata.'),
    );
  } finally {
    autoFetchingMetadata.value = false;
  }
}

async function handleMetadataSelect(selection: MetadataImportSelection) {
  // Keep this lean: apply selected fields directly to the edit form / chips.
  // Note: Hardcover results are mapped by the modal into a Google-Books-shaped `item`,
  // so we can treat both sources the same here.
  const item = selection.item;
  const fields = selection.fields;

  try {
    // Title
    if (fields.title && item.volumeInfo.title) {
      form.title = item.volumeInfo.title;
    }

    // Authors (chips by name; server resolves on save)
    // Hardcover proxy filters out non-author contributions (e.g. cover artists) before it reaches here.
    if (fields.authors && item.volumeInfo.authors?.length) {
      const names = uniqByLower(item.volumeInfo.authors);
      authorChips.value = names.map((name) => ({ name }));
      authorInput.value = '';
      authorSuggestions.value = [];
      authorSuggestOpen.value = false;
    }

    // Description
    if (fields.description && item.volumeInfo.description) {
      form.description = item.volumeInfo.description;
    }

    // Publisher (by name; server resolves on save)
    if (fields.publisher && item.volumeInfo.publisher) {
      const nm = normalizeNameFromExternal(item.volumeInfo.publisher);
      form.publisher = nm;
      publisherInput.value = nm;
      publisherSuggestions.value = [];
      publisherSuggestOpen.value = false;
    }

    // Series / Series Index
    // Hardcover mapping can provide these via `volumeInfo.series` / `volumeInfo.seriesIndex`.
    if (fields.series && item.volumeInfo.series) {
      const nm = normalizeNameFromExternal(item.volumeInfo.series);
      form.series = nm;
      seriesInput.value = nm;
      seriesSuggestions.value = [];
      seriesSuggestOpen.value = false;
    }
    if (
      fields.seriesIndex &&
      typeof item.volumeInfo.seriesIndex === 'number' &&
      !Number.isNaN(item.volumeInfo.seriesIndex)
    ) {
      // keep as string for input
      form.seriesIndex = String(item.volumeInfo.seriesIndex);
    }

    // Published (normalize to date-only when possible)
    if (fields.published && item.volumeInfo.publishedDate) {
      const normalized = normalizeGooglePublishedDateToDateOnlyOrRaw(
        item.volumeInfo.publishedDate,
      );
      form.published = normalized ?? '';
    }

    // Language
    if (fields.language && item.volumeInfo.language) {
      form.language = item.volumeInfo.language;
    }

    // Pages
    if (fields.pages && typeof item.volumeInfo.pageCount === 'number') {
      form.pages = String(item.volumeInfo.pageCount);
    }

    // Genres (provider categories -> genre chips by name; server resolves on save)
    if (fields.genres && item.volumeInfo.categories?.length) {
      const genresFromCategories = uniqByLower(item.volumeInfo.categories);
      genreChips.value = genresFromCategories.map((name) => ({ name }));
      genreInput.value = '';
      genreSuggestions.value = [];
      genreSuggestOpen.value = false;
    }

    // Identifiers (supports ISBN + non-ISBN identifiers like Hardcover id)
    if (fields.identifiers) {
      const existing = parseIdentifierRows(form.identifiers);
      const next = [...existing];

      // Google Books ISBNs (when present)
      const { isbn10, isbn13 } = extractIsbnsFromGoogle(item);
      if (isbn13) next.push({ type: 'isbn13', value: isbn13 });
      if (isbn10) next.push({ type: 'isbn10', value: isbn10 });

      // Non-ISBN identifiers:
      // The metadata modal maps provider-specific IDs into `industryIdentifiers` too.
      // For Hardcover, it uses type "HARDCOVER" with the Hardcover book id as the identifier.
      const ids = item.volumeInfo.industryIdentifiers ?? [];
      for (const id of ids) {
        const tRaw = (id?.type ?? '').toString().trim().toLowerCase();
        const vRaw = (id?.identifier ?? '').toString().trim();
        if (!tRaw || !vRaw) continue;

        if (tRaw === 'hardcover') {
          next.push({ type: 'hardcover', value: vRaw });
        }
      }

      form.identifiers = serializeIdentifierRows(next);
    }

    // Cover (preview only — do NOT upload automatically)
    // This matches the "Fetch cover from URL" flow where you can clear/reset before saving.
    if (fields.cover) {
      const coverUrl = getGoogleCoverUrl(item);
      if (!coverUrl) {
        throw new Error('No cover URL available for this result.');
      }

      // Reuse the existing URL preview flow, but stop short of uploading.
      // This will populate `selectedCoverFile` + `coverPreviewUrl` and show the preview.
      errorMessage.value = null;
      successMessage.value = null;

      const proxied = `/api/books/metadata/cover?url=${encodeURIComponent(coverUrl)}`;
      coverUrlInput.value = proxied;

      await previewCoverFromUrl();
    }

    setSuccess('Imported selected fields.');
  } catch (e: unknown) {
    setError(e instanceof Error ? e.message : 'Failed to import metadata.');
  } finally {
    closeMetadataSearch();
  }
}

function editorShortcut(event: KeyboardEvent) {
  if (
    !props.inline ||
    !(event.target instanceof Element) ||
    !event.target.closest('.book-detail') ||
    event.defaultPrevented ||
    leaveConfirmOpen.value ||
    spineModalOpen.value ||
    metadataSearchOpen.value
  )
    return;
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 's') {
    event.preventDefault();
    if (!saveDisabled.value && hasUnsavedChanges.value) void save();
  } else if (
    event.key === 'Escape' &&
    !saving.value &&
    ![
      authorSuggestOpen,
      genreSuggestOpen,
      tagSuggestOpen,
      seriesSuggestOpen,
      publisherSuggestOpen,
    ].some((open) => open.value)
  ) {
    backToBook();
  }
}
onMounted(() => {
  window.addEventListener('keydown', editorShortcut);
  window.addEventListener('beforeunload', unloadWarning);

  if (isCreateMode.value) {
    const blank = makeEmptyBook();
    book.value = blank;
    bookToForm(blank);
    return;
  }

  loadBook();
});

onBeforeUnmount(() => {
  window.removeEventListener('keydown', editorShortcut);
  window.removeEventListener('beforeunload', unloadWarning);
  if (pendingLeaveResolve) {
    resolvePendingLeave(false);
  }
});

watch(
  () => activeBookId.value,
  (next) => {
    if (!next) return;
    loadBook();
  },
);
</script>

<template>
  <div
    :class="inline ? 'contents' : 'flex flex-col w-full h-full overflow-hidden'"
  >
    <!-- Header -->
    <AppHeader v-if="!inline" class="w-full" />

    <!-- View selector -->
    <div
      v-if="!inline"
      class="px-2 shrink-0 border-b border-(--contrast-border-color)"
    >
      <ViewSelectorDropdown />
    </div>

    <!-- Content -->
    <div :class="inline ? 'contents' : 'w-full h-full p-4 overflow-auto'">
      <Teleport
        defer
        :disabled="!inline"
        :to="inline ? '#edit-controls' : 'body'"
      >
        <div
          class="flex flex-wrap items-center justify-between gap-2 mb-4 text-(--contrast-main-color)"
        >
          <!-- Back button -->
          <Icon
            v-if="!inline"
            v-tooltip="backTooltip"
            name="lucide:arrow-left"
            class="text-3xl opacity-80 hover:opacity-100 cursor-pointer self-start"
            @click="backToBook()"
          />

          <!-- Metadata header -->
          <span v-if="inline" class="text-sm font-semibold">
            {{
              saving
                ? 'Saving book details…'
                : hasUnsavedChanges
                  ? 'Unsaved changes'
                  : 'Editing book details'
            }}
          </span>
          <div v-if="book" class="flex items-center justify-between gap-4">
            <div v-if="!inline" class="min-w-0">
              <div v-if="book.id" class="text-sm opacity-70">
                ID: <span class="font-mono">{{ book.id }}</span>
              </div>
              <div v-else class="text-sm opacity-70">New book</div>
            </div>

            <div class="flex flex-wrap items-center gap-2">
              <div
                v-if="inline"
                ref="metadataMenuRef"
                class="relative"
                @keydown.esc="metadataMenuOpen = false"
              >
                <button
                  type="button"
                  class="bd-btn quiet small"
                  aria-haspopup="menu"
                  :aria-expanded="metadataMenuOpen"
                  :disabled="autoFetchingMetadata"
                  @click="metadataMenuOpen = !metadataMenuOpen"
                >
                  <Icon
                    :name="
                      autoFetchingMetadata
                        ? 'lucide:loader-circle'
                        : 'lucide:search'
                    "
                    :class="
                      autoFetchingMetadata ? 'motion-safe:animate-spin' : ''
                    "
                    aria-hidden="true"
                  />
                  {{ autoFetchingMetadata ? 'Filling…' : 'Find metadata' }}
                  <Icon
                    name="lucide:chevron-down"
                    aria-hidden="true"
                    class="opacity-70"
                  />
                </button>
                <div
                  v-if="metadataMenuOpen"
                  role="menu"
                  aria-label="Find metadata"
                  class="metadata-menu absolute right-0 top-full z-50 mt-1 w-64 overflow-hidden rounded-md border border-(--contrast-border-color) bg-(--bg-color) shadow-lg"
                >
                  <button
                    type="button"
                    role="menuitem"
                    class="metadata-menu-item"
                    @click="chooseMetadataSearch"
                  >
                    <Icon name="lucide:search" aria-hidden="true" />
                    <span
                      ><b>Search manually</b
                      ><small
                        >Compare matches and choose which fields to
                        import.</small
                      ></span
                    >
                  </button>
                  <button
                    type="button"
                    role="menuitem"
                    class="metadata-menu-item"
                    @click="chooseAutoFetch"
                  >
                    <Icon name="lucide:wand-sparkles" aria-hidden="true" />
                    <span
                      ><b>Fill automatically</b
                      ><small
                        >Use the best match from
                        {{ metadataProviderLabel }}.</small
                      ></span
                    >
                  </button>
                </div>
              </div>
              <button
                v-if="inline"
                type="button"
                class="px-3 py-2 rounded-md border border-(--contrast-border-color) hover:bg-(--sub-color)/10 text-sm"
                :disabled="saving"
                @click="backToBook()"
              >
                Cancel
              </button>
              <button
                v-if="!inline"
                class="px-3 py-2 rounded-md border border-(--contrast-border-color) hover:bg-(--sub-color)/10 text-sm"
                type="button"
                :disabled="saving || spineEditor?.busy"
                @click="resetForm"
              >
                Reset
              </button>

              <button
                class="px-3 py-2 rounded-md bg-(--main-color) text-(--contrast-inverse-color) hover:bg-(--main-color)/90! text-sm disabled:opacity-60 disabled:cursor-not-allowed"
                type="button"
                :disabled="saveDisabled || (inline && !hasUnsavedChanges)"
                @click="save()"
              >
                <span v-if="saving">Saving...</span>
                <span v-else>{{ saveLabel }}</span>
              </button>
            </div>
          </div>
        </div>
        <button v-if="inline && !book" @click="backToBook()">Cancel</button>
      </Teleport>

      <div v-if="loading" class="text-sm opacity-80">Loading...</div>

      <div
        v-else-if="errorMessage && !book"
        class="text-sm text-(--contrast-error-color) mb-4"
      >
        {{ errorMessage }}
      </div>

      <div v-else-if="!book" class="text-sm opacity-80">No book loaded.</div>

      <div
        v-else
        class="flex flex-col md:flex-row gap-6 items-start justify-center"
      >
        <!-- Left column: cover preview + upload -->
        <Teleport
          defer
          :disabled="!inline"
          :to="inline ? '#edit-jacket' : 'body'"
        >
          <div
            class="edit-cover-tools flex flex-col justify-center items-center w-full sm:w-80 shrink-0 self-center md:self-start"
          >
            <div
              class="edit-jacket-images relative w-50 sm:w-full flex items-stretch gap-1"
            >
              <div
                v-if="
                  !isCreateMode &&
                  activeBookId &&
                  (!inline || spineEditor?.source || spineEditor?.changed)
                "
                class="edit-spine-preview relative shrink-0 overflow-hidden rounded-sm bg-(--sub-alt-color) shadow-md"
                :class="{
                  'spine-gloss':
                    !!spineEditor?.source &&
                    userSettingsStore.activeSettings.coverStyle
                      .detailSpineGloss,
                }"
                :style="{
                  width: `${Math.max(10, Math.min(45, ((spineEditor?.aspect ?? 1 / 3) / ((spineEditor?.aspect ?? 1 / 3) + 2 / 3)) * 100))}%`,
                }"
                :aria-label="
                  spineEditor?.source
                    ? `Spine for ${displayTitle}`
                    : 'No spine artwork'
                "
              >
                <img
                  v-if="spineEditor?.source"
                  :src="spineEditor.source"
                  :style="spineEditor.previewStyle"
                  alt=""
                  class="absolute max-w-none!"
                  @load="spineEditor?.imageLoaded($event)"
                />
                <div
                  v-else
                  class="absolute inset-0 flex items-center justify-center text-xs opacity-60 [writing-mode:vertical-rl] p-2"
                >
                  {{ displayTitle || 'Spine' }}
                </div>
              </div>
              <div class="relative min-w-0 flex-1">
                <BookCover
                  :src="coverPreviewUrl ?? coverSourceUrl"
                  :fallback-src="coverPreviewUrl ? null : coverThumbUrl"
                  :show-resolution="!inline"
                  :alt="`Cover for ${displayTitle}`"
                  :title="displayTitle"
                  class="w-full!"
                />
                <button
                  v-if="inline"
                  class="absolute bottom-3 left-1/2 -translate-x-1/2 whitespace-nowrap rounded-full bg-black/75 px-3 py-2 text-xs text-white"
                  type="button"
                  :aria-expanded="coverToolsOpen"
                  @click="coverToolsOpen = !coverToolsOpen"
                >
                  <Icon name="lucide:image-up" aria-hidden="true" /> Change
                  cover
                </button>
                <div
                  v-if="spineEditor?.generating"
                  aria-hidden="true"
                  class="absolute inset-0 z-10 flex flex-col items-center justify-center gap-2 rounded-sm bg-black/65 text-sm font-medium text-white"
                >
                  <Icon
                    name="lucide:loader-circle"
                    class="text-3xl motion-safe:animate-spin"
                    aria-hidden="true"
                  />
                  <span>Generating spine…</span>
                </div>
              </div>
            </div>

            <input
              ref="coverFileInput"
              class="hidden"
              type="file"
              accept="image/*"
              @change="onCoverFileChange"
            />

            <div class="flex flex-wrap gap-1 pt-2 justify-center">
              <button
                v-if="!isCreateMode && activeBookId"
                class="px-3 py-2 rounded-md border border-(--contrast-border-color) hover:bg-(--sub-color)/10 text-sm gap-2! disabled:opacity-60"
                type="button"
                :disabled="saving"
                @click="spineModalOpen = true"
              >
                <Icon name="lucide:book-open" class="scale-125" />
                Edit spine
              </button>
            </div>
            <div v-show="!inline || coverToolsOpen" class="w-full">
              <div class="flex flex-wrap gap-1 pt-2 justify-center">
                <button
                  v-tooltip="'Upload cover from computer'"
                  class="px-3 py-2 rounded-md border border-(--contrast-border-color) hover:bg-(--sub-color)/10 text-sm gap-2! disabled:opacity-60 disabled:cursor-not-allowed"
                  type="button"
                  :disabled="saving || coverUrlLoading"
                  @click="pickCoverFile"
                >
                  <Icon name="lucide:image-up" class="scale-135" />
                  Upload
                </button>

                <button
                  v-if="selectedCoverFile || coverResetPending"
                  v-tooltip="'Reset cover to original'"
                  class="px-3 py-2 rounded-md border border-(--contrast-border-color) hover:bg-(--sub-color)/10 text-sm gap-2!"
                  type="button"
                  :disabled="saving"
                  @click="resetCoverPreview"
                >
                  <Icon name="ri:reset-left-line" class="scale-135" />
                  Reset
                </button>

                <button
                  v-tooltip="'Clear current cover'"
                  class="px-3 py-2 rounded-md border border-(--error-color) text-(--contrast-error-color) hover:bg-(--sub-color)/10 text-sm gap-2! disabled:opacity-60 disabled:cursor-not-allowed!"
                  type="button"
                  :disabled="
                    saving ||
                    coverUploading ||
                    coverUrlLoading ||
                    !coverThumbUrl
                  "
                  @click="resetSavedCover"
                >
                  <Icon name="lucide:x" class="scale-135" />
                  Clear
                </button>
              </div>

              <div class="w-full pt-3">
                <div class="text-xs opacity-70 mb-1 text-left">
                  Or fetch cover from URL
                </div>
                <div class="flex gap-2">
                  <input
                    v-model="coverUrlInput"
                    class="min-w-0 flex-1 px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color) text-sm"
                    type="url"
                    placeholder="https://example.com/cover.jpg"
                    :disabled="saving || coverUploading"
                    @keydown.enter.prevent="previewCoverFromUrl"
                  />
                  <button
                    class="px-3 py-2 rounded-md border border-(--contrast-border-color) hover:bg-(--sub-color)/10 text-sm gap-2! disabled:opacity-60 disabled:cursor-not-allowed"
                    type="button"
                    :disabled="
                      saving ||
                      coverUploading ||
                      coverUrlLoading ||
                      !coverUrlInput.trim()
                    "
                    @click="previewCoverFromUrl"
                  >
                    <Icon
                      :name="
                        coverUrlLoading
                          ? 'lucide:loader-circle'
                          : 'lucide:download'
                      "
                      :class="[
                        coverUrlLoading ? 'animate-spin' : '',
                        'scale-135',
                      ]"
                    />
                    {{ coverUrlLoading ? 'Fetching...' : 'Fetch' }}
                  </button>
                </div>

                <div
                  v-if="coverUrlInput.trim()"
                  class="text-xs opacity-60 mt-1 text-left"
                >
                  This only previews until you click Save.
                </div>
              </div>

              <div
                v-if="selectedCoverFile"
                class="text-xs opacity-70 pt-2 text-center break-all"
              >
                Selected: {{ selectedCoverFile.name }}
              </div>

              <div class="text-xs opacity-60 pt-2 text-center">
                The original and thumbnail are stored next to the book. New
                covers are also embedded in every EPUB file.
              </div>
            </div>
            <SpineArtworkEditor
              v-if="!isCreateMode && activeBookId"
              :key="activeBookId"
              ref="spineEditor"
              :book-id="activeBookId"
              :has-cover="!!book?.coverImagePath"
              :cover-pending="!!selectedCoverFile || coverResetPending"
              :disabled="saving"
              :open="spineModalOpen"
              @close="if (!leaveConfirmOpen) spineModalOpen = false;"
            />
          </div>
        </Teleport>

        <!-- Right column: metadata fields -->
        <div class="min-w-0 flex flex-col gap-4 grow max-w-3xl">
          <Teleport
            defer
            :disabled="!inline"
            :to="inline ? '#edit-controls' : 'body'"
          >
            <div
              v-if="errorMessage"
              role="alert"
              class="text-sm text-(--contrast-error-color)"
            >
              {{ errorMessage }}
            </div>
            <div
              v-if="successMessage"
              class="text-sm [--contrast-status-color:var(--color-green-600)] contrast-status"
            >
              {{ successMessage }}
            </div>
          </Teleport>

          <!-- Metadata form -->
          <div class="grid gap-4">
            <Teleport
              defer
              :disabled="!inline"
              :to="inline ? '#edit-title' : 'body'"
            >
              <!-- Title -->
              <div class="grid gap-2">
                <div class="flex items-center gap-1">
                  <label
                    class="text-sm opacity-70"
                    :class="
                      titleMissing ||
                      form.title.trim() !== (book.title ?? '').trim()
                        ? 'text-(--contrast-error-color)'
                        : ''
                    "
                    >Title</label
                  >
                  <span
                    v-if="titleMissing"
                    class="text-[10px] uppercase tracking-wide px-1.5 py-0.5 rounded border border-(--error-color) text-(--contrast-error-color)"
                  >
                    Required
                  </span>
                  <Icon
                    v-if="form.title.trim() !== (book.title ?? '').trim()"
                    v-tooltip="'Reset title'"
                    name="ri:reset-left-line"
                    class="text-(--contrast-error-color) cursor-pointer text-sm"
                    @click="form.title = (book.title ?? '').trim()"
                  />
                </div>
                <input
                  v-model="form.title"
                  class="w-full px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
                  aria-label="Title"
                  type="text"
                  placeholder="Title"
                />
              </div>
            </Teleport>
            <Teleport
              defer
              :disabled="!inline"
              :to="inline ? '#edit-byline' : 'body'"
            >
              <!-- Authors -->
              <div class="grid gap-2">
                <div class="flex items-center gap-1">
                  <label
                    class="text-sm opacity-70"
                    :class="
                      authorsMissing ||
                      authorChips
                        .map((c) => c.name)
                        .join(', ')
                        .trim() !==
                        (book.authors ?? [])
                          .map((a) => a.name)
                          .join(', ')
                          .trim()
                        ? 'text-(--contrast-error-color)'
                        : ''
                    "
                    >Authors</label
                  >
                  <span
                    v-if="authorsMissing"
                    class="text-[10px] uppercase tracking-wide px-1.5 py-0.5 rounded border border-(--error-color) text-(--contrast-error-color)"
                  >
                    Required
                  </span>
                  <Icon
                    v-if="
                      authorChips
                        .map((c) => c.name)
                        .join(', ')
                        .trim() !==
                      (book.authors ?? [])
                        .map((a) => a.name)
                        .join(', ')
                        .trim()
                    "
                    v-tooltip="'Reset authors'"
                    name="ri:reset-left-line"
                    class="text-(--contrast-error-color) cursor-pointer text-sm"
                    @click="
                      authorChips = (book.authors ?? []).map((a) => ({
                        id: a.id,
                        name: a.name,
                      }));
                      authorInput = '';
                      authorSuggestions = [];
                      authorSuggestOpen = false;
                    "
                  />
                </div>

                <!-- Selected author chips -->
                <div v-if="authorChips.length" class="flex flex-wrap gap-2">
                  <span
                    v-for="(c, i) in authorChips"
                    :key="(c.id ?? c.name) + ':' + i"
                    class="inline-flex items-center"
                  >
                    <button
                      v-if="i"
                      type="button"
                      :aria-label="'Move ' + c.name + ' earlier'"
                      @click="moveAuthorEarlier(i)"
                    >
                      <Icon name="lucide:arrow-left" />
                    </button>
                    <UiChip
                      :label="c.name"
                      @remove="authorChips = chipRemove(authorChips, i)"
                  /></span>
                </div>

                <!-- Author input + suggestions -->
                <div class="relative">
                  <input
                    v-model="authorInput"
                    class="w-full px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
                    aria-label="Add an author"
                    type="text"
                    placeholder="Type an author name… (comma to create chips)"
                    @keydown.enter.prevent="
                      (() => {
                        const committed = chipCommitOnEnter(
                          authorChips,
                          authorInput,
                        );
                        if (committed.committed) {
                          authorChips = committed.chips;
                          authorInput = committed.input;
                          authorSuggestOpen = false;
                        }
                      })()
                    "
                    @keydown.esc="
                      (() => {
                        authorSuggestions = [];
                        authorSuggestOpen = false;
                      })()
                    "
                    @focus="authorSuggestOpen = !!authorSuggestions.length"
                  />

                  <div
                    v-if="
                      authorSuggestOpen &&
                      (authorSearching || authorSuggestions.length)
                    "
                    class="absolute z-50 mt-1 w-full rounded-md border border-(--contrast-border-color) bg-(--bg-color) shadow-lg overflow-hidden"
                  >
                    <div
                      v-if="authorSearching"
                      class="px-3 py-2 text-sm opacity-70"
                    >
                      Searching…
                    </div>

                    <div
                      v-for="s in authorSuggestions"
                      :key="s.id"
                      type="button"
                      class="w-full px-3 py-2 text-left text-sm hover:bg-(--sub-color)/10 cursor-pointer"
                      @click="
                        authorChips = chipAddFromSuggestion(authorChips, s);
                        authorInput = '';
                        authorSuggestOpen = false;
                      "
                    >
                      {{ s.name }}
                    </div>
                  </div>
                </div>
              </div>
            </Teleport>
            <Teleport
              defer
              :disabled="!inline"
              :to="inline ? '#edit-description' : 'body'"
            >
              <!-- Description -->
              <div class="grid gap-2">
                <div class="flex items-center gap-1">
                  <label
                    class="text-sm opacity-70"
                    :class="
                      form.description.trim() !==
                      (book.description ?? '').trim()
                        ? 'text-(--contrast-error-color)'
                        : ''
                    "
                    >Description</label
                  >
                  <Icon
                    v-if="
                      form.description.trim() !==
                      (book.description ?? '').trim()
                    "
                    v-tooltip="'Reset description'"
                    name="ri:reset-left-line"
                    class="text-(--contrast-error-color) cursor-pointer text-sm"
                    @click="form.description = (book.description ?? '').trim()"
                  />
                </div>
                <BookDescriptionEditor
                  v-model="form.description"
                  placeholder="Description"
                />
              </div>
            </Teleport>
            <Teleport
              defer
              :disabled="!inline"
              :to="inline ? '#edit-byline' : 'body'"
            >
              <!-- Series Details -->
              <div
                class="grid gap-4"
                :class="inline ? 'edit-series-row' : 'sm:grid-cols-2'"
              >
                <!-- Series -->
                <div class="grid gap-2">
                  <div class="flex items-center gap-1">
                    <label
                      class="text-sm opacity-70"
                      :class="
                        form.series.trim() !== (book.series?.name ?? '').trim()
                          ? 'text-(--contrast-error-color)'
                          : ''
                      "
                      >Series</label
                    >
                    <Icon
                      v-if="
                        form.series.trim() !== (book.series?.name ?? '').trim()
                      "
                      v-tooltip="'Reset series'"
                      name="ri:reset-left-line"
                      class="text-(--contrast-error-color) cursor-pointer text-sm"
                      @click="
                        form.series = (book.series?.name ?? '').trim();
                        seriesInput = form.series;
                      "
                    />
                  </div>

                  <div class="relative">
                    <input
                      v-model="form.series"
                      class="w-full px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
                      aria-label="Series"
                      type="text"
                      placeholder="Series name"
                      @input="seriesInput = form.series"
                      @keydown.esc="
                        (() => {
                          seriesSuggestions = [];
                          seriesSuggestOpen = false;
                        })()
                      "
                      @focus="
                        (() => {
                          seriesFocused = true;
                          seriesSuggestOpen = !!seriesSuggestions.length;
                        })()
                      "
                      @blur="
                        (() => {
                          seriesFocused = false;
                          seriesSuggestOpen = false;
                        })()
                      "
                    />

                    <div
                      v-if="
                        seriesSuggestOpen &&
                        (seriesSearching || seriesSuggestions.length)
                      "
                      class="absolute z-50 mt-1 w-full rounded-md border border-(--contrast-border-color) bg-(--bg-color) shadow-lg overflow-hidden"
                    >
                      <div
                        v-if="seriesSearching"
                        class="px-3 py-2 text-sm opacity-70"
                      >
                        Searching…
                      </div>

                      <div
                        v-for="s in seriesSuggestions"
                        :key="s.id"
                        class="w-full px-3 py-2 text-left text-sm hover:bg-(--sub-color)/10 cursor-pointer"
                        @pointerdown.prevent="
                          form.series = s.name;
                          seriesSuggestOpen = false;
                        "
                      >
                        {{ s.name }}
                      </div>
                    </div>
                  </div>
                </div>

                <!-- Series Index -->
                <div class="grid gap-2">
                  <div class="flex items-center gap-1">
                    <label
                      class="text-sm opacity-70"
                      :class="
                        form.seriesIndex.trim() !==
                        ((book.series?.index ?? '') + '').trim()
                          ? 'text-(--contrast-error-color)'
                          : ''
                      "
                    >
                      Series Index
                      <span class="opacity-60">(number)</span>
                    </label>
                    <Icon
                      v-if="
                        form.seriesIndex.trim() !==
                        ((book.series?.index ?? '') + '').trim()
                      "
                      v-tooltip="'Reset series index'"
                      name="ri:reset-left-line"
                      class="text-(--contrast-error-color) cursor-pointer text-sm"
                      @click="
                        form.seriesIndex = (
                          (book.series?.index ?? '') + ''
                        ).trim()
                      "
                    />
                  </div>
                  <input
                    v-model="form.seriesIndex"
                    class="w-full px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
                    aria-label="Series number"
                    type="text"
                    inputmode="decimal"
                    :placeholder="inline ? '#' : '(blank to clear)'"
                  />
                </div>
              </div>
            </Teleport>
            <Teleport
              defer
              :disabled="!inline"
              :to="inline ? '#edit-description' : 'body'"
            >
              <!-- Genres -->
              <div class="grid gap-2">
                <div class="flex items-center gap-1">
                  <label
                    class="text-sm opacity-70"
                    :class="
                      genreChips
                        .map((c) => c.name)
                        .join(', ')
                        .trim() !==
                      (book.genres ?? [])
                        .map((g) => g.name)
                        .join(', ')
                        .trim()
                        ? 'text-(--contrast-error-color)'
                        : ''
                    "
                    >Genres</label
                  >
                  <Icon
                    v-if="
                      genreChips
                        .map((c) => c.name)
                        .join(', ')
                        .trim() !==
                      (book.genres ?? [])
                        .map((g) => g.name)
                        .join(', ')
                        .trim()
                    "
                    v-tooltip="'Reset genres'"
                    name="ri:reset-left-line"
                    class="text-(--contrast-error-color) cursor-pointer text-sm"
                    @click="
                      genreChips = (book.genres ?? []).map((g) => ({
                        id: g.id,
                        name: g.name,
                      }));
                      genreInput = '';
                      genreSuggestions = [];
                      genreSuggestOpen = false;
                    "
                  />
                </div>

                <!-- Selected genre chips -->
                <div v-if="genreChips.length" class="flex flex-wrap gap-2">
                  <UiChip
                    v-for="(c, i) in genreChips"
                    :key="(c.id ?? c.name) + ':' + i"
                    :label="c.name"
                    @remove="genreChips = chipRemove(genreChips, i)"
                  />
                </div>

                <!-- Genre input + suggestions -->
                <div class="relative">
                  <input
                    v-model="genreInput"
                    class="w-full px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
                    type="text"
                    placeholder="Type genres… (comma to create chips)"
                    @keydown.enter.prevent="
                      (() => {
                        const committed = chipCommitOnEnter(
                          genreChips,
                          genreInput,
                        );
                        if (committed.committed) {
                          genreChips = committed.chips;
                          genreInput = committed.input;
                          genreSuggestOpen = false;
                        }
                      })()
                    "
                    @keydown.esc="
                      (() => {
                        genreSuggestions = [];
                        genreSuggestOpen = false;
                      })()
                    "
                    @focus="genreSuggestOpen = !!genreSuggestions.length"
                  />

                  <div
                    v-if="
                      genreSuggestOpen &&
                      (genreSearching || genreSuggestions.length)
                    "
                    class="absolute z-50 mt-1 w-full rounded-md border border-(--contrast-border-color) bg-(--bg-color) shadow-lg overflow-hidden"
                  >
                    <div
                      v-if="genreSearching"
                      class="px-3 py-2 text-sm opacity-70"
                    >
                      Searching…
                    </div>

                    <div
                      v-for="s in genreSuggestions"
                      :key="s.id"
                      class="w-full px-3 py-2 text-left text-sm hover:bg-(--sub-color)/10 cursor-pointer"
                      @click="
                        genreChips = chipAddFromSuggestion(genreChips, s);
                        genreInput = '';
                        genreSuggestOpen = false;
                      "
                    >
                      {{ s.name }}
                    </div>
                  </div>
                </div>
              </div>

              <!-- Tags -->
              <div class="grid gap-2">
                <div class="flex items-center gap-1">
                  <label
                    class="text-sm opacity-70"
                    :class="
                      tagChips
                        .map((c) => c.name)
                        .join(', ')
                        .trim() !==
                      (book.tags ?? [])
                        .map((t) => t.name)
                        .join(', ')
                        .trim()
                        ? 'text-(--contrast-error-color)'
                        : ''
                    "
                    >Tags</label
                  >
                  <Icon
                    v-if="
                      tagChips
                        .map((c) => c.name)
                        .join(', ')
                        .trim() !==
                      (book.tags ?? [])
                        .map((t) => t.name)
                        .join(', ')
                        .trim()
                    "
                    v-tooltip="'Reset tags'"
                    name="ri:reset-left-line"
                    class="text-(--contrast-error-color) cursor-pointer text-sm"
                    @click="
                      tagChips = (book.tags ?? []).map((t) => ({
                        id: t.id,
                        name: t.name,
                      }));
                      tagInput = '';
                      tagSuggestions = [];
                      tagSuggestOpen = false;
                    "
                  />
                </div>

                <!-- Selected tag chips -->
                <div v-if="tagChips.length" class="flex flex-wrap gap-2">
                  <UiChip
                    v-for="(c, i) in tagChips"
                    :key="(c.id ?? c.name) + ':' + i"
                    :label="c.name"
                    @remove="tagChips = chipRemove(tagChips, i)"
                  />
                </div>

                <!-- Tag input + suggestions -->
                <div class="relative">
                  <input
                    v-model="tagInput"
                    class="w-full px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
                    type="text"
                    placeholder="Type tags… (comma to create chips)"
                    @keydown.enter.prevent="
                      (() => {
                        const committed = chipCommitOnEnter(tagChips, tagInput);
                        if (committed.committed) {
                          tagChips = committed.chips;
                          tagInput = committed.input;
                          tagSuggestOpen = false;
                        }
                      })()
                    "
                    @keydown.esc="
                      (() => {
                        tagSuggestions = [];
                        tagSuggestOpen = false;
                      })()
                    "
                    @focus="tagSuggestOpen = !!tagSuggestions.length"
                  />

                  <div
                    v-if="
                      tagSuggestOpen && (tagSearching || tagSuggestions.length)
                    "
                    class="absolute z-50 mt-1 w-full rounded-md border border-(--contrast-border-color) bg-(--bg-color) shadow-lg overflow-hidden"
                  >
                    <div
                      v-if="tagSearching"
                      class="px-3 py-2 text-sm opacity-70"
                    >
                      Searching…
                    </div>

                    <div
                      v-for="s in tagSuggestions"
                      :key="s.id"
                      class="w-full px-3 py-2 text-left text-sm hover:bg-(--sub-color)/10 cursor-pointer"
                      @click="
                        tagChips = chipAddFromSuggestion(tagChips, s);
                        tagInput = '';
                        tagSuggestOpen = false;
                      "
                    >
                      {{ s.name }}
                    </div>
                  </div>
                </div>
              </div>
            </Teleport>
            <Teleport
              defer
              :disabled="!inline"
              :to="inline ? '#edit-edition' : 'body'"
            >
              <!-- Publishing details -->
              <div class="grid gap-4" :class="{ 'sm:grid-cols-2': !inline }">
                <!-- Publisher -->
                <div class="grid gap-2">
                  <div class="flex items-center gap-1">
                    <label
                      class="text-sm opacity-70"
                      :class="
                        form.publisher.trim() !==
                        (book.publisher?.name ?? '').trim()
                          ? 'text-(--contrast-error-color)'
                          : ''
                      "
                      >Publisher</label
                    >
                    <Icon
                      v-if="
                        form.publisher.trim() !==
                        (book.publisher?.name ?? '').trim()
                      "
                      v-tooltip="'Reset publisher'"
                      name="ri:reset-left-line"
                      class="text-(--contrast-error-color) cursor-pointer text-sm"
                      @click="
                        form.publisher = (book.publisher?.name ?? '').trim();
                        publisherInput = form.publisher;
                      "
                    />
                  </div>

                  <div class="relative">
                    <input
                      v-model="form.publisher"
                      class="w-full px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
                      type="text"
                      placeholder="Publisher name"
                      @input="publisherInput = form.publisher"
                      @keydown.esc="
                        (() => {
                          publisherSuggestions = [];
                          publisherSuggestOpen = false;
                        })()
                      "
                      @focus="
                        (() => {
                          publisherFocused = true;
                          publisherSuggestOpen = !!publisherSuggestions.length;
                        })()
                      "
                      @blur="
                        (() => {
                          publisherFocused = false;
                          publisherSuggestOpen = false;
                        })()
                      "
                    />

                    <div
                      v-if="
                        publisherSuggestOpen &&
                        (publisherSearching || publisherSuggestions.length)
                      "
                      class="absolute z-50 mt-1 w-full rounded-md border border-(--contrast-border-color) bg-(--bg-color) shadow-lg overflow-hidden"
                    >
                      <div
                        v-if="publisherSearching"
                        class="px-3 py-2 text-sm opacity-70"
                      >
                        Searching…
                      </div>

                      <div
                        v-for="s in publisherSuggestions"
                        :key="s.id"
                        class="w-full px-3 py-2 text-left text-sm hover:bg-(--sub-color)/10 cursor-pointer"
                        @pointerdown.prevent="
                          form.publisher = s.name;
                          publisherSuggestOpen = false;
                        "
                      >
                        {{ s.name }}
                      </div>
                    </div>
                  </div>
                </div>

                <!-- Published -->
                <div class="grid gap-2">
                  <div class="flex items-center gap-1">
                    <label
                      class="text-sm opacity-70"
                      :class="
                        form.published.trim() !==
                        (formatDateOnly(book.published ?? '') || '').trim()
                          ? 'text-(--contrast-error-color)'
                          : ''
                      "
                      >Published</label
                    >
                    <Icon
                      v-if="
                        form.published.trim() !==
                        (formatDateOnly(book.published ?? '') || '').trim()
                      "
                      v-tooltip="'Reset published date'"
                      name="ri:reset-left-line"
                      class="text-(--contrast-error-color) cursor-pointer text-sm"
                      @click="
                        form.published = (
                          formatDateOnly(book.published ?? '') || ''
                        ).trim()
                      "
                    />
                  </div>
                  <input
                    v-model="form.published"
                    class="w-full px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
                    type="text"
                    placeholder="YYYY, YYYY-MM, or YYYY-MM-DD"
                  />
                </div>
              </div>

              <!-- Identifiers (structured editor) -->
              <div class="grid gap-2">
                <div class="flex items-center gap-1">
                  <label
                    class="text-sm opacity-70"
                    :class="
                      form.identifiers.trim() !==
                      (
                        serializeIdentifierRows(book.identifiers ?? []) || ''
                      ).trim()
                        ? 'text-(--contrast-error-color)'
                        : ''
                    "
                    >Identifiers</label
                  >
                  <Icon
                    v-if="
                      form.identifiers.trim() !==
                      (
                        serializeIdentifierRows(book.identifiers ?? []) || ''
                      ).trim()
                    "
                    v-tooltip="'Reset identifiers'"
                    name="ri:reset-left-line"
                    class="text-(--contrast-error-color) cursor-pointer text-sm"
                    @click="
                      form.identifiers = (
                        serializeIdentifierRows(book.identifiers ?? []) || ''
                      ).trim();
                      identifierTypeInput = '';
                      identifierValueInput = '';
                    "
                  />
                </div>

                <div
                  v-if="parseIdentifierRows(form.identifiers).length"
                  class="grid gap-2"
                >
                  <div
                    v-for="(row, idx) in parseIdentifierRows(form.identifiers)"
                    :key="row.type + ':' + row.value + ':' + idx"
                    class="flex items-center gap-2"
                  >
                    <div
                      class="px-2 py-1 rounded border border-(--contrast-border-color) text-xs font-mono opacity-80"
                    >
                      {{ row.type }}
                    </div>
                    <div
                      class="flex-1 min-w-0 px-2 py-1 rounded border border-(--contrast-border-color) text-xs font-mono opacity-90 truncate"
                    >
                      {{ row.value }}
                    </div>
                    <button
                      type="button"
                      class="px-2 py-1 rounded border border-(--contrast-border-color) hover:bg-(--sub-color)/10 text-xs"
                      title="Remove"
                      @click="
                        (() => {
                          const rows = parseIdentifierRows(form.identifiers);
                          rows.splice(idx, 1);
                          form.identifiers = serializeIdentifierRows(rows);
                        })()
                      "
                    >
                      <Icon name="lucide:x" class="scale-110" />
                    </button>
                  </div>
                </div>

                <div class="flex gap-2">
                  <input
                    v-model="identifierTypeInput"
                    class="w-28 px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color) text-sm font-mono"
                    type="text"
                    placeholder="type"
                  />
                  <input
                    v-model="identifierValueInput"
                    class="flex-1 min-w-0 px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color) text-sm font-mono"
                    type="text"
                    placeholder="value"
                    @keydown.enter.prevent="addIdentifier()"
                  />
                  <button
                    type="button"
                    class="px-3 py-2 rounded-md border border-(--contrast-border-color) hover:bg-(--sub-color)/10 text-sm"
                    @click="addIdentifier()"
                  >
                    Add
                  </button>
                </div>
              </div>

              <!-- Pages -->
              <div class="grid gap-2">
                <div class="flex items-center gap-1">
                  <label
                    class="text-sm opacity-70"
                    :class="
                      form.pages.trim() !== ((book.pages ?? '') + '').trim()
                        ? 'text-(--contrast-error-color)'
                        : ''
                    "
                    >Pages</label
                  >
                  <Icon
                    v-if="
                      form.pages.trim() !== ((book.pages ?? '') + '').trim()
                    "
                    v-tooltip="'Reset pages'"
                    name="ri:reset-left-line"
                    class="text-(--contrast-error-color) cursor-pointer text-sm"
                    @click="form.pages = ((book.pages ?? '') + '').trim()"
                  />
                </div>
                <input
                  :value="form.pages"
                  class="w-full px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
                  type="number"
                  min="0"
                  step="1"
                  inputmode="numeric"
                  placeholder="e.g. 465"
                  @input="
                    (() => {
                      const el = $event.target as HTMLInputElement | null;
                      if (!el) return;

                      // Keep pages as a string in `form`, but only allow digits.
                      // This avoids Vue/DOM number-input quirks where v-model may not update as expected.
                      const next = (el.value ?? '').replace(/[^\d]/g, '');
                      form.pages = next;
                    })()
                  "
                />
              </div>

              <!-- Language -->
              <div class="grid gap-2">
                <div class="flex items-center gap-1">
                  <label
                    class="text-sm opacity-70"
                    :class="
                      form.language.trim() !== (book.language ?? '').trim()
                        ? 'text-(--contrast-error-color)'
                        : ''
                    "
                    >Language</label
                  >
                  <Icon
                    v-if="form.language.trim() !== (book.language ?? '').trim()"
                    v-tooltip="'Reset language'"
                    name="ri:reset-left-line"
                    class="text-(--contrast-error-color) cursor-pointer text-sm"
                    @click="form.language = (book.language ?? '').trim()"
                  />
                </div>
                <input
                  v-model="form.language"
                  class="w-full px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
                  type="text"
                  placeholder="e.g. en"
                />
              </div>
            </Teleport>
            <Teleport
              defer
              :disabled="!inline"
              :to="inline ? '#edit-tools' : 'body'"
            >
              <!-- Metadata Search Buttons -->
              <div class="flex gap-2">
                <!-- Metadata Search Button -->
                <button
                  v-if="!inline"
                  type="button"
                  class="w-full border border-(--contrast-border-color) p-2 gap-2"
                  @click="openMetadataSearch"
                >
                  <Icon name="lucide:search" class="text-xl" />
                  <span>Search for Metadata</span>
                </button>

                <!-- Auto-fetch Metadata Button (inline mode uses the Find metadata menu) -->
                <button
                  v-if="!inline"
                  type="button"
                  class="w-full border border-(--contrast-border-color) p-2 gap-2 flex-col"
                  :disabled="autoFetchingMetadata"
                  @click="handleAutoFetchMetadata"
                >
                  <div class="flex items-center gap-2">
                    <Icon name="lucide:dices" class="text-xl" />
                    <span>{{
                      autoFetchingMetadata ? 'Auto-fetching…' : 'Auto-fetch'
                    }}</span>
                  </div>
                  <span class="flex gap-1 text-xs opacity-70"
                    >From
                    {{ globalSettingsStore.settings.metadataProvider }}
                    (default)</span
                  >
                </button>
              </div>
            </Teleport>
          </div>
        </div>
      </div>
    </div>

    <!-- Metadata Search Modal -->
    <BookMetadataSearchModal
      :open="metadataSearchOpen"
      :initial-query="metadataSearchQuery"
      @close="if (!leaveConfirmOpen) closeMetadataSearch();"
      @select="handleMetadataSelect"
    />

    <!-- Unsaved Changes Confirmation Modal -->
    <ModalWindow :open="leaveConfirmOpen" @close="cancelLeaveConfirm">
      <div
        v-if="leavePrompt"
        role="alertdialog"
        aria-modal="true"
        aria-labelledby="book-editor-leave-title"
        aria-describedby="book-editor-leave-message"
        class="flex flex-col gap-4 max-w-md w-full"
      >
        <div class="flex items-start gap-3">
          <Icon
            name="lucide:triangle-alert"
            class="text-xl text-(--contrast-error-color) shrink-0 mt-0.5"
            aria-hidden="true"
          />
          <div class="flex flex-col gap-1 min-w-0">
            <h2
              id="book-editor-leave-title"
              class="text-base font-semibold text-(--contrast-main-color)"
            >
              {{ leavePrompt.title }}
            </h2>
            <p
              id="book-editor-leave-message"
              class="text-sm text-(--contrast-text-color) opacity-85"
            >
              {{ leavePrompt.message }}
            </p>
          </div>
        </div>

        <div class="flex flex-wrap items-center justify-end gap-2 pt-1">
          <button
            ref="leaveStayButton"
            type="button"
            class="px-3 py-2 rounded-md border border-(--contrast-border-color) hover:bg-(--sub-color)/10 text-sm cursor-pointer disabled:opacity-60 disabled:cursor-not-allowed"
            :disabled="leaveConfirmSaving"
            @click="cancelLeaveConfirm"
          >
            {{ leavePrompt.stayLabel }}
          </button>

          <button
            type="button"
            class="px-3 py-2 rounded-md border border-(--error-color) text-(--contrast-error-color) hover:bg-(--error-color)/10 text-sm cursor-pointer disabled:opacity-60 disabled:cursor-not-allowed"
            :disabled="leaveConfirmSaving"
            @click="discardAndLeave"
          >
            {{ leavePrompt.discardLabel }}
          </button>

          <button
            v-if="leavePrompt.canSaveAndLeave"
            type="button"
            class="px-3 py-2 rounded-md bg-(--main-color) text-(--contrast-inverse-color) hover:bg-(--main-color)/90! text-sm cursor-pointer disabled:opacity-60 disabled:cursor-not-allowed"
            :disabled="leaveConfirmSaving || saveDisabled"
            @click="saveAndLeave"
          >
            <span v-if="leaveConfirmSaving">Saving...</span>
            <span v-else>{{ leavePrompt.saveAndLeaveLabel }}</span>
          </button>
        </div>
      </div>
    </ModalWindow>
  </div>
</template>

<style scoped>
.metadata-menu-item {
  display: flex;
  width: 100%;
  align-items: flex-start;
  justify-content: flex-start;
  gap: 10px;
  padding: 10px 12px;
  border-radius: 0;
  text-align: left;
  color: var(--contrast-text-color);
  font-size: 0.875rem;
}
.metadata-menu-item + .metadata-menu-item {
  border-top: 1px solid var(--contrast-sub-alt-border-color);
}
.metadata-menu-item:hover,
.metadata-menu-item:focus-visible {
  background: color-mix(in oklab, var(--sub-alt-color) 45%, var(--bg-color));
}
.metadata-menu-item > svg {
  flex: none;
  margin-top: 2px;
  opacity: 0.75;
}
.metadata-menu-item span {
  display: grid;
  gap: 2px;
}
.metadata-menu-item b {
  font-weight: 600;
}
.metadata-menu-item small {
  font-size: 0.78rem;
  color: var(--contrast-sub-color);
  line-height: 1.35;
}
</style>
