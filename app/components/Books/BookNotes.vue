<script setup lang="ts">
import { ref } from 'vue';
import {
  formatEntryDate as formatDate,
  useReadingEntries,
} from '~/components/Books/useReadingEntries';

type Note = {
  id: string;
  text: string;
  createdAt: string;
  updatedAt: string;
};

const props = defineProps<{ bookId: string; currentPage?: number | null }>();

const {
  entries: notes,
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
} = useReadingEntries<Note>(() => props.bookId, 'note');
const newText = ref('');
const notePage = ref<number | null>(null);
const editText = ref('');
const newInput = ref<HTMLTextAreaElement | null>(null);

// Notes saved with a page are stored as "p. 41 — text".
function splitPage(text: string) {
  const match = /^p\. (\d+) — ([\s\S]*)$/.exec(text);
  return match ? { page: match[1], body: match[2] } : { page: '', body: text };
}

function startAdd() {
  return startEntry(() => {
    notePage.value = props.currentPage ?? null;
    newText.value = '';
  }, newInput);
}

async function add() {
  if (busy.value || !newText.value.trim()) return;
  const text = notePage.value
    ? `p. ${notePage.value} — ${newText.value}`
    : newText.value;
  if (await create({ text })) newText.value = '';
}

function startEdit(note: Note) {
  editEntry(note);
  editText.value = note.text;
}

async function saveEdit(note: Note) {
  if (busy.value || !editText.value.trim()) return;
  await update(note, { text: editText.value });
}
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
