<script setup lang="ts">
import { confirmDialog } from '~/composables/useConfirmDialog';
import { $fetch } from '~/utils/apiFetch';
import { extractFetchErrorMessage } from '~/utils/responseError';
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue';

type Note = {
  id: string;
  text: string;
  createdAt: string;
  updatedAt: string;
};

const props = defineProps<{ bookId: string; currentPage?: number | null }>();

const notes = ref<Note[]>([]);
const loading = ref(true);
const busy = ref(false);
const error = ref('');
const adding = ref(false);
const newText = ref('');
const notePage = ref<number | null>(null);
const editingId = ref<string | null>(null);
const editText = ref('');
const newInput = ref<HTMLTextAreaElement | null>(null);
let controller: AbortController | null = null;

const base = () => `/api/books/${encodeURIComponent(props.bookId)}/notes`;

function formatDate(iso: string) {
  return new Date(iso).toLocaleDateString(undefined, {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
  });
}

// Notes saved with a page are stored as "p. 41 — text".
function splitPage(text: string) {
  const match = /^p\. (\d+) — ([\s\S]*)$/.exec(text);
  return match ? { page: match[1], body: match[2] } : { page: '', body: text };
}

async function load() {
  loading.value = true;
  error.value = '';
  controller = new AbortController();
  try {
    const response = await $fetch<{ data: Note[] }>(base(), {
      signal: controller.signal,
    });
    notes.value = response.data;
  } catch {
    if (!controller.signal.aborted)
      error.value = 'Could not load your notes. Try again.';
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
  notePage.value = props.currentPage ?? null;
  newText.value = '';
  error.value = '';
  await nextTick();
  newInput.value?.focus();
}

async function add() {
  if (busy.value || !newText.value.trim()) return;
  busy.value = true;
  error.value = '';
  try {
    const response = await $fetch<{ data: Note }>(base(), {
      method: 'POST',
      body: {
        text: notePage.value
          ? `p. ${notePage.value} — ${newText.value}`
          : newText.value,
      },
    });
    notes.value.push(response.data);
    adding.value = false;
    newText.value = '';
  } catch (err) {
    error.value =
      extractFetchErrorMessage(err) ??
      'Could not save the note. Your draft is kept.';
  } finally {
    busy.value = false;
  }
}

function startEdit(note: Note) {
  editingId.value = note.id;
  editText.value = note.text;
  error.value = '';
}

async function saveEdit(note: Note) {
  if (busy.value || !editText.value.trim()) return;
  busy.value = true;
  error.value = '';
  try {
    const response = await $fetch<{ data: Note }>(
      `${base()}/${encodeURIComponent(note.id)}`,
      { method: 'PUT', body: { text: editText.value } },
    );
    Object.assign(note, response.data);
    editingId.value = null;
  } catch (err) {
    error.value =
      extractFetchErrorMessage(err) ??
      'Could not save the note. Your draft is kept.';
  } finally {
    busy.value = false;
  }
}

async function remove(note: Note) {
  if (busy.value) return;
  const confirmed = await confirmDialog({
    title: 'Delete note?',
    message: 'This note will be permanently removed from your reading notes.',
    confirmLabel: 'Delete note',
    tone: 'danger',
  });
  if (!confirmed) return;
  busy.value = true;
  error.value = '';
  try {
    await $fetch(`${base()}/${encodeURIComponent(note.id)}`, {
      method: 'DELETE',
    });
    notes.value = notes.value.filter((n) => n.id !== note.id);
  } catch {
    error.value = 'Could not delete the note.';
  } finally {
    busy.value = false;
  }
}

onMounted(load);
onBeforeUnmount(() => controller?.abort());
</script>

<template>
  <section class="book-notes">
    <div class="bd-headrow">
      <h2 class="bd-h2">
        Notes<span v-if="notes.length" class="bd-count">
          {{ notes.length }}</span
        >
      </h2>
      <button
        v-if="!loading && (!error || notes.length)"
        type="button"
        class="bd-btn quiet small"
        :aria-expanded="adding"
        @click="startAdd"
      >
        <Icon name="lucide:plus" aria-hidden="true" />Add note
      </button>
    </div>
    <p v-if="loading" role="status" class="bd-sub">Loading notes…</p>
    <template v-else>
      <form v-if="adding" class="compose" @submit.prevent="add">
        <label
          >Note
          <textarea
            ref="newInput"
            v-model="newText"
            class="bd-input"
            maxlength="10000"
            rows="3"
            placeholder="Only you can see your notes."
            :disabled="busy"
            @keydown.esc.prevent="!busy && (adding = false)"
            @keydown.ctrl.enter.prevent="add"
            @keydown.meta.enter.prevent="add"
          />
        </label>
        <div class="bd-row">
          <label class="page-field"
            >Page
            <input
              v-model.number="notePage"
              class="bd-input"
              type="number"
              min="1"
              step="1"
              :disabled="busy"
          /></label>
          <button
            type="submit"
            class="bd-btn primary small"
            :disabled="busy || !newText.trim()"
          >
            {{ busy ? 'Saving…' : 'Save note' }}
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
      <div v-if="notes.length" class="notes">
        <div v-for="note in notes" :key="note.id" class="note">
          <span class="pg">{{
            splitPage(note.text).page ? 'p. ' + splitPage(note.text).page : ''
          }}</span>
          <form
            v-if="editingId === note.id"
            class="compose"
            @submit.prevent="saveEdit(note)"
          >
            <textarea
              v-model="editText"
              class="bd-input"
              aria-label="Edit note"
              maxlength="10000"
              rows="3"
              :disabled="busy"
              @keydown.esc.prevent="!busy && (editingId = null)"
              @keydown.ctrl.enter.prevent="saveEdit(note)"
              @keydown.meta.enter.prevent="saveEdit(note)"
            />
            <div class="bd-row">
              <button
                type="submit"
                class="bd-btn primary small"
                :disabled="busy || !editText.trim()"
              >
                Save note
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
          <div v-else class="note-body">
            <p>{{ splitPage(note.text).body }}</p>
            <div class="note-meta">
              <time :datetime="note.createdAt">{{
                formatDate(note.createdAt)
              }}</time>
              <button
                type="button"
                class="bd-link"
                :disabled="busy"
                @click="startEdit(note)"
              >
                Edit
              </button>
              <button
                type="button"
                class="bd-link"
                :disabled="busy"
                @click="remove(note)"
              >
                Delete
              </button>
            </div>
          </div>
        </div>
      </div>
      <p v-else-if="!adding && !error" class="bd-sub">
        Notes are private to you. Add one with a page number to find the passage
        again.
      </p>
    </template>
    <p v-if="error" role="alert" class="bd-error">{{ error }}</p>
    <button
      v-if="error && !loading && !notes.length && !adding"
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
.page-field {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 0.86rem;
  color: var(--bd-sub);
  font-weight: 550;
}
.page-field input {
  width: 6rem;
}
.notes {
  display: grid;
  gap: 18px;
}
.note {
  display: grid;
  grid-template-columns: 3.4rem minmax(0, 1fr);
  gap: 12px;
}
.note .pg {
  font-size: 0.82rem;
  color: var(--bd-sub);
  padding-top: 3px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.note .compose {
  margin: 0;
}
.note-body p {
  max-width: 62ch;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.note-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 12px;
  margin-top: 3px;
  font-size: 0.82rem;
  color: var(--bd-sub);
}
@media (max-width: 560px) {
  .note {
    grid-template-columns: 2.9rem minmax(0, 1fr);
  }
}
</style>
