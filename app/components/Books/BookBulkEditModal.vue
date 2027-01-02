<script setup lang="ts">
import { computed, reactive, ref, useId } from 'vue';
import { FetchError } from 'ofetch';
import BookBulkEditChips from '~/components/Books/BookBulkEditChips.vue';
import ModalWindow from '~/components/ModalWindow.vue';
import UiCheckbox from '~/components/ui/UiCheckbox.vue';
import UiCombobox from '~/components/ui/UiCombobox.vue';
import {
  createNameSuggestionField,
  normalizeName,
} from '~/composables/useBookEditorSuggestions';
import { $fetch } from '~/utils/apiFetch';

type ListMode = 'keep' | 'add_remove' | 'replace';
type ValueMode = 'keep' | 'set' | 'clear';

type BulkMetadataResult = {
  updated: number;
  skipped: number;
  syncQueued: number;
  preservedLastAuthorCount: number;
};

const props = defineProps<{ bookIds: readonly string[] }>();
const emit = defineEmits<{
  close: [];
  saved: [result: BulkMetadataResult];
}>();

const titleId = useId();
const submitting = ref(false);
const error = ref('');
const syncFileMetadata = ref(true);

function listField(label: string, endpoint: string) {
  const initial: {
    label: string;
    endpoint: string;
    mode: ListMode;
    add: string[];
    remove: string[];
    replace: string[];
  } = { label, endpoint, mode: 'keep', add: [], remove: [], replace: [] };
  return reactive(initial);
}

const tags = listField('Tags', '/api/tags/search');
const genres = listField('Genres', '/api/genres/search');
const authors = listField('Authors', '/api/authors/search');
const lists = [tags, genres, authors];

function valueField(label: string) {
  return reactive<{ label: string; mode: ValueMode; value: string }>({
    label,
    mode: 'keep',
    value: '',
  });
}

const series = valueField('Series');
const publisher = valueField('Publisher');
const language = valueField('Language');
const entities = [
  { field: series, search: createNameSuggestionField('/api/series/search') },
  {
    field: publisher,
    search: createNameSuggestionField('/api/publishers/search'),
  },
];
const values = [series, publisher, language];

const canSubmit = computed(() => {
  const hasChange =
    lists.some((field) => field.mode !== 'keep') ||
    values.some((field) => field.mode !== 'keep');
  return (
    props.bookIds.length > 0 &&
    hasChange &&
    lists.every(
      (field) =>
        field.mode !== 'add_remove' || field.add.length + field.remove.length,
    ) &&
    (authors.mode !== 'replace' || authors.replace.length > 0) &&
    values.every((field) => field.mode !== 'set' || field.value.trim())
  );
});

function listChange({
  mode,
  add,
  remove,
  replace,
}: ReturnType<typeof listField>) {
  switch (mode) {
    case 'keep':
      return { mode };
    case 'add_remove':
      return { mode, add, remove };
    case 'replace':
      return { mode, replace };
  }
}

function close() {
  if (!submitting.value) emit('close');
}

async function submit() {
  if (!canSubmit.value || submitting.value) return;
  submitting.value = true;
  error.value = '';
  try {
    const response = await $fetch<{ data: BulkMetadataResult }>(
      '/api/books/bulk/metadata',
      {
        method: 'POST',
        body: {
          bookIds: props.bookIds,
          tags: listChange(tags),
          genres: listChange(genres),
          authors: listChange(authors),
          series: { mode: series.mode, name: normalizeName(series.value) },
          publisher: {
            mode: publisher.mode,
            name: normalizeName(publisher.value),
          },
          language: { mode: language.mode, value: language.value.trim() },
          syncEpubMetadata: syncFileMetadata.value,
        },
      },
    );
    emit('saved', response.data);
  } catch (cause) {
    error.value =
      (cause instanceof FetchError && cause.data?.message) ||
      'Could not update metadata. Try again.';
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <ModalWindow
    :open="true"
    :padded="false"
    :aria-labelledby="titleId"
    @close="close"
  >
    <form
      class="flex max-h-[calc(var(--viewport-height)-2rem)] w-[min(35rem,calc(100vw-2rem))] flex-col"
      @submit.prevent="submit"
    >
      <header class="ui-dialog-head shrink-0">
        <div>
          <h2 :id="titleId" class="ui-dialog-title">Edit metadata</h2>
          <p class="ui-dialog-body">
            {{ bookIds.length }} selected
            {{ bookIds.length === 1 ? 'book' : 'books' }}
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
      </header>

      <div class="min-h-0 overflow-y-auto px-4">
        <fieldset
          :disabled="submitting"
          class="min-w-0 divide-y divide-(--contrast-border-color)"
        >
          <div
            v-for="field in lists"
            :key="field.label"
            class="grid gap-2 py-3"
          >
            <label class="flex flex-wrap items-center justify-between gap-2">
              <span class="text-sm font-medium">{{ field.label }}</span>
              <select v-model="field.mode" class="ui-select sm:w-44">
                <option value="keep">Leave unchanged</option>
                <option value="add_remove">Add or remove</option>
                <option value="replace">Replace all</option>
              </select>
            </label>
            <div
              v-if="field.mode === 'add_remove'"
              class="grid gap-3 sm:grid-cols-2"
            >
              <BookBulkEditChips
                v-model="field.add"
                :label="`Add ${field.label.toLowerCase()}`"
                :endpoint="field.endpoint"
              />
              <BookBulkEditChips
                v-model="field.remove"
                :label="`Remove ${field.label.toLowerCase()}`"
                :endpoint="field.endpoint"
              />
            </div>
            <template v-if="field.mode === 'replace'">
              <BookBulkEditChips
                v-model="field.replace"
                :label="`Replacement ${field.label.toLowerCase()}`"
                :endpoint="field.endpoint"
              />
              <p class="text-xs text-(--ui-muted)">
                {{
                  field === authors
                    ? 'Enter at least one author.'
                    : `Leave this list empty to remove all ${field.label.toLowerCase()}.`
                }}
              </p>
            </template>
          </div>

          <div
            v-for="{ field, search } in entities"
            :key="field.label"
            class="grid gap-2 py-3"
          >
            <label class="flex flex-wrap items-center justify-between gap-2">
              <span class="text-sm font-medium">{{ field.label }}</span>
              <select v-model="field.mode" class="ui-select sm:w-44">
                <option value="keep">Leave unchanged</option>
                <option value="set">Set</option>
                <option value="clear">Clear</option>
              </select>
            </label>
            <UiCombobox
              v-if="field.mode === 'set'"
              v-model="field.value"
              :aria-label="`${field.label} name`"
              :options="search.suggestions"
              :open="search.open"
              :loading="search.searching"
              prevent-enter-submit
              @input="search.setQuery(field.value)"
              @select="
                field.value = $event.name;
                search.clear();
              "
              @open="search.focus()"
              @close="search.clear()"
              @focus="search.focus()"
              @blur="search.blur()"
            />
          </div>

          <div class="grid gap-2 py-3">
            <label class="flex flex-wrap items-center justify-between gap-2">
              <span class="text-sm font-medium">Language</span>
              <select v-model="language.mode" class="ui-select sm:w-44">
                <option value="keep">Leave unchanged</option>
                <option value="set">Set</option>
                <option value="clear">Clear</option>
              </select>
            </label>
            <input
              v-if="language.mode === 'set'"
              v-model="language.value"
              type="text"
              class="ui-input"
              aria-label="Language code"
              placeholder="e.g. en"
            />
          </div>

          <div class="py-3">
            <UiCheckbox
              v-model="syncFileMetadata"
              label="Sync updated metadata to book files in the background"
            />
          </div>
        </fieldset>
      </div>

      <p
        v-if="error"
        class="px-4 pb-2 text-sm text-(--contrast-error-color)"
        role="alert"
      >
        {{ error }}
      </p>
      <footer class="ui-dialog-foot shrink-0">
        <button
          type="button"
          class="ui-btn ui-btn--secondary"
          :disabled="submitting"
          @click="close"
        >
          Cancel
        </button>
        <button
          type="submit"
          class="ui-btn ui-btn--primary"
          :disabled="!canSubmit || submitting"
        >
          {{ submitting ? 'Saving…' : 'Save changes' }}
        </button>
      </footer>
    </form>
  </ModalWindow>
</template>
