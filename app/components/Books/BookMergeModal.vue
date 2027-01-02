<script setup lang="ts">
import { ref, useId, watch } from 'vue';
import BookCover from '~/components/BookCover.vue';
import ModalWindow from '~/components/ModalWindow.vue';
import { $fetch } from '~/utils/apiFetch';
import {
  invalidateBookDetail,
  type CachedBookDetail,
} from '~/utils/bookPreviewCache';
import { buildSavedBookCoverUrl } from '~/utils/covers';
import { clearDashboardCache } from '~/utils/dashboardCache';
import { extractFetchErrorMessage } from '~/utils/responseError';

const props = defineProps<{ open: boolean; bookIds: string[] }>();
type MergeResult = { primaryBookId: string; mergedBookIds: string[] };
const emit = defineEmits<{
  close: [];
  merged: [payload: MergeResult];
}>();

type Candidate = {
  book: CachedBookDetail;
  authors: string[];
  formats: string[];
};
type BookDetails = {
  book: CachedBookDetail;
  authors: NonNullable<CachedBookDetail['authors']>;
  files: NonNullable<CachedBookDetail['files']>;
};

const id = useId();
const cancelButton = ref<HTMLButtonElement | null>(null);
const candidates = ref<Candidate[]>([]);
const primaryBookId = ref('');
const loading = ref(false);
const submitting = ref(false);
const error = ref('');

watch(
  [() => props.open, () => props.bookIds],
  async ([open, ids], _, onCleanup) => {
    if (!open) return;
    const controller = new AbortController();
    onCleanup(() => controller.abort());
    loading.value = true;
    candidates.value = [];
    primaryBookId.value = '';
    error.value = '';
    try {
      const loaded = await Promise.all(
        [...new Set(ids)].map(async (bookId) => {
          const { data } = await $fetch<{ data: BookDetails }>(
            `/api/books/${encodeURIComponent(bookId)}`,
            { signal: controller.signal },
          );
          return {
            book: data.book,
            authors: data.authors.map((author) => author.name),
            formats: [
              ...new Set(data.files.map((file) => file.format.toUpperCase())),
            ],
          };
        }),
      );
      if (controller.signal.aborted) return;
      candidates.value = loaded;
      const preferred = [...loaded].sort(
        (a, b) =>
          b.formats.length - a.formats.length ||
          Number(b.formats.includes('EPUB')) -
            Number(a.formats.includes('EPUB')),
      )[0];
      primaryBookId.value = preferred?.book.id ?? '';
    } catch (cause) {
      if (!controller.signal.aborted) {
        error.value =
          extractFetchErrorMessage(cause) ??
          'Could not load the selected books.';
      }
    } finally {
      if (!controller.signal.aborted) loading.value = false;
    }
  },
  { immediate: true },
);

function close() {
  if (!submitting.value) emit('close');
}

async function merge() {
  if (
    submitting.value ||
    loading.value ||
    !primaryBookId.value ||
    candidates.value.length < 2
  )
    return;
  submitting.value = true;
  error.value = '';
  try {
    const { data } = await $fetch<{ data: MergeResult }>('/api/books/merge', {
      method: 'POST',
      body: {
        primaryBookId: primaryBookId.value,
        secondaryBookIds: candidates.value
          .map(({ book }) => book.id)
          .filter((id) => id !== primaryBookId.value),
      },
    });
    clearDashboardCache();
    invalidateBookDetail(data.primaryBookId);
    data.mergedBookIds.forEach(invalidateBookDetail);
    emit('merged', data);
  } catch (cause) {
    error.value =
      extractFetchErrorMessage(cause) ?? 'Could not merge the selected books.';
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <ModalWindow
    :open="open"
    :padded="false"
    :aria-labelledby="`${id}-title`"
    :aria-describedby="`${id}-summary`"
    :initial-focus="() => cancelButton"
    @close="close"
  >
    <div
      class="flex max-h-[calc(var(--viewport-height)-2rem)] w-[min(48rem,calc(100vw-2rem-2px))] flex-col"
    >
      <div class="ui-dialog-head">
        <div>
          <h2 :id="`${id}-title`" class="ui-dialog-title">Merge books</h2>
          <p :id="`${id}-summary`" class="ui-dialog-body">
            Delb keeps the primary book, adds missing formats, fills blank
            metadata, combines tags, genres, and identifiers, and deletes the
            duplicate entries. Each reader keeps their notes, quotes, Shelves,
            and progress history. If a reader has a status, rating, review, or
            reading position on both books, the primary book’s record takes
            precedence.
          </p>
        </div>
        <button
          type="button"
          class="ui-btn ui-btn--quiet ui-btn--sm"
          aria-label="Close"
          :disabled="submitting"
          @click="close"
        >
          <Icon name="lucide:x" />
        </button>
      </div>

      <div class="min-h-0 overflow-y-auto px-5 pb-4">
        <p v-if="loading" class="text-sm text-(--ui-muted)" role="status">
          Loading books…
        </p>
        <fieldset v-else-if="candidates.length" :disabled="submitting">
          <legend class="mb-2 text-sm font-semibold">
            Choose the primary book from {{ candidates.length }} entries
          </legend>
          <div class="grid gap-2 sm:grid-cols-2">
            <label
              v-for="{ book, authors, formats } in candidates"
              :key="book.id"
              class="flex min-w-0 cursor-pointer items-start gap-3 rounded-md border border-(--ui-rule) p-3 text-sm has-checked:border-(--contrast-main-color)"
            >
              <input
                v-model="primaryBookId"
                type="radio"
                :name="id"
                :value="book.id"
                class="mt-1 shrink-0 accent-(--contrast-main-color)"
              />
              <BookCover
                :src="buildSavedBookCoverUrl(book, 'thumb')"
                :title="book.title"
                alt=""
                :fill="false"
                class="h-16 w-11 shrink-0"
              >
                <template #placeholder>
                  <div
                    aria-hidden="true"
                    class="flex h-full w-full items-center justify-center bg-black/6 text-(--ui-muted)"
                  >
                    <Icon name="lucide:book" class="size-4" />
                  </div>
                </template>
              </BookCover>
              <div class="min-w-0 flex-1 space-y-1 break-words">
                <p class="font-semibold">{{ book.title }}</p>
                <p v-if="authors.length" class="text-(--ui-muted)">
                  {{ authors.join(', ') }}
                </p>
                <p v-if="formats.length" class="flex flex-wrap gap-1">
                  <span
                    v-for="format in formats"
                    :key="format"
                    class="rounded border border-(--ui-rule) px-1 text-xs font-medium"
                    >{{ format }}</span
                  >
                </p>
                <p v-else class="text-xs text-(--ui-muted)">No book files</p>
                <dl class="space-y-0.5 text-xs">
                  <div v-if="book.publisher">
                    <dt class="inline font-medium">Publisher</dt>
                    <dd class="ml-1 inline text-(--ui-muted)">
                      {{ book.publisher.name }}
                    </dd>
                  </div>
                  <div v-if="book.series">
                    <dt class="inline font-medium">Series</dt>
                    <dd class="ml-1 inline text-(--ui-muted)">
                      {{ book.series.name
                      }}<span v-if="book.series.index != null">
                        #{{ book.series.index }}</span
                      >
                    </dd>
                  </div>
                  <div v-if="book.tags?.length">
                    <dt class="inline font-medium">Tags</dt>
                    <dd class="ml-1 inline text-(--ui-muted)">
                      {{ book.tags.map((tag) => tag.name).join(', ') }}
                    </dd>
                  </div>
                  <div
                    v-for="identifier in book.identifiers"
                    :key="identifier.type"
                  >
                    <dt class="inline font-medium">
                      {{ identifier.type.toUpperCase() }}
                    </dt>
                    <dd class="ml-1 inline text-(--ui-muted)">
                      {{ identifier.value }}
                    </dd>
                  </div>
                </dl>
              </div>
            </label>
          </div>
        </fieldset>
        <p
          v-if="error"
          class="mt-2 text-sm text-(--contrast-error-color)"
          role="alert"
        >
          {{ error }}
        </p>
      </div>

      <div class="ui-dialog-foot">
        <button
          ref="cancelButton"
          type="button"
          class="ui-btn ui-btn--secondary"
          :disabled="submitting"
          @click="close"
        >
          Cancel
        </button>
        <button
          type="button"
          class="ui-btn ui-btn--danger"
          :disabled="
            loading || submitting || candidates.length < 2 || !primaryBookId
          "
          @click="merge"
        >
          {{ submitting ? 'Merging…' : 'Merge books' }}
        </button>
      </div>
    </div>
  </ModalWindow>
</template>
