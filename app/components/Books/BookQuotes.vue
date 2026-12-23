<script setup lang="ts">
import { computed, ref } from 'vue';
import {
  formatEntryDate as formatDate,
  useReadingEntries,
} from '~/components/Books/useReadingEntries';
import {
  HIGHLIGHT_COLORS,
  highlightsAsMarkdown,
  type Highlight,
} from '~/utils/readerMarks';

type Quote = Highlight & { updatedAt: string };

const props = defineProps<{
  bookId: string;
  title: string;
  currentPage?: number | null;
}>();

const {
  entries: quotes,
  loading,
  busy,
  error,
  adding,
  editingId,
  load,
  create,
  update,
  remove,
  startAdd: startEntry,
  startEdit: editEntry,
} = useReadingEntries<Quote>(() => props.bookId, 'quote');
const newText = ref('');
const newLocation = ref('');
const editText = ref('');
const editLocation = ref('');
const editNote = ref('');
const copied = ref(false);
const newInput = ref<HTMLTextAreaElement | null>(null);

function startAdd() {
  return startEntry(() => {
    newText.value = '';
    newLocation.value = props.currentPage ? `p. ${props.currentPage}` : '';
  }, newInput);
}

async function add() {
  if (busy.value || !newText.value.trim()) return;
  if (await create({ text: newText.value, location: newLocation.value })) {
    newText.value = '';
    newLocation.value = '';
  }
}

function startEdit(quote: Quote) {
  editEntry(quote);
  editText.value = quote.text;
  editLocation.value = quote.location;
  editNote.value = quote.note;
}

async function saveEdit(quote: Quote) {
  if (busy.value || !editText.value.trim()) return;
  await update(quote, {
    text: editText.value,
    location: editLocation.value,
    note: editNote.value,
  });
}

/** Where the reader opens a passage that was highlighted in it. */
function readerLink(quote: Quote) {
  const format = quote.anchor.startsWith('pdf:') ? 'pdf' : 'epub';
  return {
    path: `/books/${props.bookId}/read`,
    query: { format, quote: quote.id },
  };
}

const canCopy = computed(() => quotes.value.length > 0 && !loading.value);
async function copyAll() {
  try {
    await navigator.clipboard.writeText(
      highlightsAsMarkdown(props.title, quotes.value),
    );
    copied.value = true;
    setTimeout(() => (copied.value = false), 2500);
  } catch {
    error.value = 'Your browser did not allow copying.';
  }
}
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
        v-if="canCopy"
        type="button"
        class="bd-btn quiet small copy-all"
        @click="copyAll"
      >
        <Icon name="lucide:copy" aria-hidden="true" />{{
          copied ? 'Copied' : 'Copy all'
        }}
      </button>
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
            <blockquote v-if="quote.anchor">{{ quote.text }}</blockquote>
            <label v-else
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
            <label
              >Note
              <textarea
                v-model="editNote"
                class="bd-input"
                maxlength="10000"
                rows="2"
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
            <blockquote
              :style="
                quote.color
                  ? {
                      borderColor: `rgb(${HIGHLIGHT_COLORS[quote.color].rgb})`,
                    }
                  : undefined
              "
            >
              {{ quote.text }}
            </blockquote>
            <p v-if="quote.note" class="quote-note">{{ quote.note }}</p>
            <div class="quote-meta">
              <span v-if="quote.location" class="location-label">{{
                quote.location
              }}</span>
              <time :datetime="quote.createdAt">{{
                formatDate(quote.createdAt)
              }}</time>
              <RouterLink
                v-if="quote.anchor"
                class="bd-link"
                :to="readerLink(quote)"
                >Open in reader</RouterLink
              >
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
.copy-all {
  margin-left: auto;
}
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
.quote-note {
  margin: 6px 0 0;
  max-width: 62ch;
  padding-left: calc(0.9rem + 3px);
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
