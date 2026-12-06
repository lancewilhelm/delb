<script setup lang="ts">
import { confirmDialog } from '~/composables/useConfirmDialog';
import { $fetch } from '~/utils/apiFetch';
import { extractFetchErrorMessage } from '~/utils/responseError';
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue';

type Quote = {
  id: string;
  text: string;
  location: string;
  createdAt: string;
  updatedAt: string;
};

const props = defineProps<{ bookId: string; currentPage?: number | null }>();

const quotes = ref<Quote[]>([]);
const loading = ref(true);
const busy = ref(false);
const error = ref('');
const adding = ref(false);
const newText = ref('');
const newLocation = ref('');
const editingId = ref<string | null>(null);
const editText = ref('');
const editLocation = ref('');
const newInput = ref<HTMLTextAreaElement | null>(null);
let controller: AbortController | null = null;

const base = () => `/api/books/${encodeURIComponent(props.bookId)}/quotes`;

function formatDate(iso: string) {
  return new Date(iso).toLocaleDateString(undefined, {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
  });
}

async function load() {
  loading.value = true;
  error.value = '';
  controller = new AbortController();
  try {
    const response = await $fetch<{ data: Quote[] }>(base(), {
      signal: controller.signal,
    });
    quotes.value = response.data;
  } catch {
    if (!controller.signal.aborted)
      error.value = 'Could not load your quotes. Try again.';
  } finally {
    loading.value = false;
  }
}

async function startAdd() {
  if (adding.value) {
    adding.value = false;
    return;
  }
  adding.value = true;
  newText.value = '';
  newLocation.value = props.currentPage ? `p. ${props.currentPage}` : '';
  error.value = '';
  await nextTick();
  newInput.value?.focus();
}

async function add() {
  if (busy.value || !newText.value.trim()) return;
  busy.value = true;
  error.value = '';
  try {
    const response = await $fetch<{ data: Quote }>(base(), {
      method: 'POST',
      body: { text: newText.value, location: newLocation.value },
    });
    quotes.value.push(response.data);
    adding.value = false;
    newText.value = '';
    newLocation.value = '';
  } catch (err) {
    error.value =
      extractFetchErrorMessage(err) ??
      'Could not save the quote. Your draft is kept.';
  } finally {
    busy.value = false;
  }
}

function startEdit(quote: Quote) {
  editingId.value = quote.id;
  editText.value = quote.text;
  editLocation.value = quote.location;
  error.value = '';
}

async function saveEdit(quote: Quote) {
  if (busy.value || !editText.value.trim()) return;
  busy.value = true;
  error.value = '';
  try {
    const response = await $fetch<{ data: Quote }>(
      `${base()}/${encodeURIComponent(quote.id)}`,
      {
        method: 'PUT',
        body: { text: editText.value, location: editLocation.value },
      },
    );
    Object.assign(quote, response.data);
    editingId.value = null;
  } catch (err) {
    error.value =
      extractFetchErrorMessage(err) ??
      'Could not save the quote. Your draft is kept.';
  } finally {
    busy.value = false;
  }
}

async function remove(quote: Quote) {
  if (busy.value) return;
  const confirmed = await confirmDialog({
    title: 'Delete quote?',
    message: 'This quote will be permanently removed from your reading notes.',
    confirmLabel: 'Delete quote',
    tone: 'danger',
  });
  if (!confirmed) return;
  busy.value = true;
  error.value = '';
  try {
    await $fetch(`${base()}/${encodeURIComponent(quote.id)}`, {
      method: 'DELETE',
    });
    quotes.value = quotes.value.filter((q) => q.id !== quote.id);
  } catch {
    error.value = 'Could not delete the quote.';
  } finally {
    busy.value = false;
  }
}

onMounted(load);
onBeforeUnmount(() => controller?.abort());
</script>

<template>
  <section class="book-quotes">
    <div class="bd-headrow">
      <h2 class="bd-h2">
        Quotes<span v-if="quotes.length" class="bd-count">
          {{ quotes.length }}</span
        >
      </h2>
      <button
        v-if="!loading && (!error || quotes.length)"
        type="button"
        class="bd-btn quiet small"
        :aria-expanded="adding"
        @click="startAdd"
      >
        <Icon name="lucide:plus" aria-hidden="true" />Add quote
      </button>
    </div>
    <p v-if="loading" role="status" class="bd-sub">Loading quotes…</p>
    <template v-else>
      <form
        v-if="adding"
        class="compose"
        @submit.prevent="add"
        @keydown.esc.prevent="!busy && (adding = false)"
        @keydown.ctrl.enter.prevent="add"
        @keydown.meta.enter.prevent="add"
      >
        <label
          >Quote
          <textarea
            ref="newInput"
            v-model="newText"
            class="bd-input"
            maxlength="10000"
            rows="3"
            :disabled="busy"
          />
        </label>
        <label
          >Location
          <input
            v-model="newLocation"
            class="bd-input location"
            type="text"
            maxlength="100"
            placeholder="p. 41 or Chapter 3"
            :disabled="busy"
          />
        </label>
        <div class="bd-row">
          <button
            type="submit"
            class="bd-btn primary small"
            :disabled="busy || !newText.trim()"
          >
            {{ busy ? 'Saving…' : 'Save quote' }}
          </button>
          <button
            type="button"
            class="bd-btn quiet small"
            :disabled="busy"
            @click="adding = false"
          >
            Cancel
          </button>
        </div>
      </form>
      <div v-if="quotes.length" class="quotes">
        <div v-for="quote in quotes" :key="quote.id" class="quote">
          <form
            v-if="editingId === quote.id"
            class="compose"
            @submit.prevent="saveEdit(quote)"
            @keydown.esc.prevent="!busy && (editingId = null)"
            @keydown.ctrl.enter.prevent="saveEdit(quote)"
            @keydown.meta.enter.prevent="saveEdit(quote)"
          >
            <label
              >Quote
              <textarea
                v-model="editText"
                class="bd-input"
                maxlength="10000"
                rows="3"
                :disabled="busy"
              />
            </label>
            <label
              >Location
              <input
                v-model="editLocation"
                class="bd-input location"
                type="text"
                maxlength="100"
                placeholder="p. 41 or Chapter 3"
                :disabled="busy"
              />
            </label>
            <div class="bd-row">
              <button
                type="submit"
                class="bd-btn primary small"
                :disabled="busy || !editText.trim()"
              >
                Save quote
              </button>
              <button
                type="button"
                class="bd-btn quiet small"
                :disabled="busy"
                @click="editingId = null"
              >
                Cancel
              </button>
            </div>
          </form>
          <template v-else>
            <blockquote>{{ quote.text }}</blockquote>
            <div class="quote-meta">
              <span v-if="quote.location" class="location-label">{{
                quote.location
              }}</span>
              <time :datetime="quote.createdAt">{{
                formatDate(quote.createdAt)
              }}</time>
              <button
                type="button"
                class="bd-link"
                :disabled="busy"
                @click="startEdit(quote)"
              >
                Edit
              </button>
              <button
                type="button"
                class="bd-link"
                :disabled="busy"
                @click="remove(quote)"
              >
                Delete
              </button>
            </div>
          </template>
        </div>
      </div>
      <p v-else-if="!adding && !error" class="bd-sub">
        Save passages you want to remember. Only you can see your quotes.
      </p>
    </template>
    <p v-if="error" role="alert" class="bd-error">{{ error }}</p>
    <button
      v-if="error && !loading && !quotes.length && !adding"
      type="button"
      class="bd-btn line small"
      @click="load"
    >
      Retry
    </button>
  </section>
</template>

<style scoped>
.compose {
  display: grid;
  gap: 10px;
  margin: 4px 0 22px;
  max-width: 36rem;
}
.compose > label {
  display: grid;
  gap: 5px;
  font-size: 0.86rem;
  color: var(--bd-sub);
  font-weight: 550;
}
.compose .location {
  max-width: 16rem;
}
.quotes {
  display: grid;
  gap: 20px;
}
.quote .compose {
  margin: 0;
}
blockquote {
  margin: 0;
  max-width: 62ch;
  padding-left: 0.9rem;
  border-left: 3px solid
    color-mix(in srgb, var(--main-color) 40%, var(--contrast-border-color));
  line-height: 1.55;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.quote-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 12px;
  margin-top: 5px;
  padding-left: calc(0.9rem + 3px);
  font-size: 0.82rem;
  color: var(--bd-sub);
}
.location-label {
  font-weight: 600;
  overflow-wrap: anywhere;
}
</style>
