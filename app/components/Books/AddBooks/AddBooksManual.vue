<script setup lang="ts">
import { reactive, ref } from 'vue';
import AddBookRow from './AddBookRow.vue';
import UiCheckbox from '~/components/ui/UiCheckbox.vue';
import { useAddBooksStore } from '~/stores/addBooks';
import { useUiStore } from '~/stores/ui';
import { navigateTo } from '~/utils/navigation';

const emit = defineEmits<{ close: [] }>();

const store = useAddBooksStore();
const uiStore = useUiStore();
const titleInput = ref<HTMLInputElement | null>(null);
const saving = ref(false);
const error = ref('');
const form = reactive({
  title: '',
  authors: '',
  series: '',
  number: '',
  isbn: '',
  physical: false,
});

const FIELD = 'ui-input mt-1.5 min-h-11.5! text-base! font-normal';

function reset() {
  const slot = uiStore.addBookSeriesSlot;
  Object.assign(form, {
    title: '',
    authors: '',
    series: slot?.seriesName ?? '',
    number: slot ? String(slot.number) : '',
    isbn: '',
    physical: false,
  });
  error.value = '';
}

const authorNames = () =>
  form.authors
    .split(',')
    .map((name) => name.trim())
    .filter(Boolean);

async function submit() {
  const title = form.title.trim();
  const authors = authorNames();
  const number = form.number.trim().replace(',', '.');
  const seriesIndex = number ? Number(number) : null;
  if (!title || !authors.length) {
    error.value = 'Enter a title and an author.';
    return;
  }
  if (seriesIndex !== null && !Number.isFinite(seriesIndex)) {
    error.value = 'Enter the series number as a number.';
    return;
  }
  saving.value = true;
  error.value =
    (await store.addManually({
      title,
      authors,
      series: form.series.trim(),
      seriesIndex,
      isbn: form.isbn.trim(),
      physical: form.physical,
    })) ?? '';
  saving.value = false;
  if (error.value) return;
  reset();
  titleInput.value?.focus();
}

/** Continues in the full editor with what was typed here. */
function openEditor() {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries({
    title: form.title.trim(),
    author: authorNames().join(', '),
    series: form.series.trim(),
    number: form.number.trim(),
    isbn: form.isbn.trim(),
    physical: form.physical ? '1' : '',
  }))
    if (value) query.set(key, value);
  emit('close');
  void navigateTo(query.size ? `/books/new?${query}` : '/books/new');
}

function startPhysical(isbn: string) {
  reset();
  form.isbn = isbn;
  form.physical = true;
}
defineExpose({
  focus: () => titleInput.value?.focus(),
  reset,
  startPhysical,
});
</script>

<template>
  <form class="flex flex-col min-h-0" @submit.prevent="submit">
    <div
      class="flex-1 min-h-0 overflow-y-auto overscroll-contain flex flex-col gap-3.5 p-0.5 text-sm font-semibold"
    >
      <label>
        Title
        <input
          ref="titleInput"
          v-model="form.title"
          type="text"
          :class="FIELD"
        />
      </label>
      <label>
        Author
        <input
          v-model="form.authors"
          type="text"
          placeholder="Separate several with commas"
          :class="FIELD"
        />
      </label>
      <div class="grid grid-cols-[1fr_5.75rem] gap-3">
        <label>
          Series
          <input
            v-model="form.series"
            type="text"
            placeholder="Optional"
            :class="FIELD"
          />
        </label>
        <label>
          Number
          <input
            v-model="form.number"
            type="text"
            inputmode="decimal"
            :class="FIELD"
          />
        </label>
      </div>
      <label>
        ISBN
        <input
          v-model="form.isbn"
          type="text"
          inputmode="numeric"
          placeholder="Optional"
          :class="FIELD"
        />
      </label>
      <UiCheckbox
        v-model="form.physical"
        label="I have a physical copy"
        class="min-h-11 font-normal"
      />
      <p v-if="error" role="alert" class="font-normal text-(--ui-error-ink)">
        {{ error }}
      </p>
      <ul
        v-if="store.manual.length"
        aria-label="Added books"
        class="m-0 list-none p-0 font-normal"
      >
        <AddBookRow
          v-for="row in store.manual"
          :key="row.id"
          :row="row"
          @undo="store.undo(row)"
        />
      </ul>
    </div>

    <div class="add-books-footer">
      <button
        type="button"
        class="ui-btn ui-btn--quiet max-sm:min-h-11 -ml-3"
        @click="openEditor"
      >
        More fields
      </button>
      <button
        type="submit"
        class="ui-btn ui-btn--primary max-sm:min-h-11"
        :disabled="saving"
      >
        {{ saving ? 'Adding…' : 'Add book' }}
      </button>
    </div>
  </form>
</template>
