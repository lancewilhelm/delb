<script setup lang="ts">
import { confirmDialog } from '~/composables/useConfirmDialog';
import { $fetch } from '~/utils/apiFetch';
import { fetchErrorText } from '~/utils/responseError';
import { computed, nextTick, onMounted, ref, watch } from 'vue';

type PastRead = {
  id: string;
  startedDate: string | null;
  finishedDate: string | null;
};

const props = defineProps<{ bookId: string; refreshKey: number }>();
const emit = defineEmits<{ changed: [] }>();

const reads = ref<PastRead[]>([]);
const loaded = ref(false);
const busy = ref(false);
const error = ref('');
/** The read in the form: an ID, `new`, or nothing. */
const editing = ref('');
const startedDate = ref('');
const finishedDate = ref('');
const finishedInput = ref<HTMLInputElement | null>(null);
const addButton = ref<HTMLButtonElement | null>(null);
const url = computed(
  () => `/api/books/${encodeURIComponent(props.bookId)}/reads`,
);

let sequence = 0;
async function load() {
  const request = ++sequence;
  try {
    const { data } = await $fetch<{ data: PastRead[] }>(url.value);
    if (request !== sequence) return;
    reads.value = data;
    loaded.value = true;
    error.value = '';
  } catch {
    if (request === sequence)
      error.value = 'Could not load past reads. Try again.';
  }
}
onMounted(load);
watch(() => props.refreshKey, load);

function day(value: string) {
  return new Date(`${value}T12:00:00`).toLocaleDateString(undefined, {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
  });
}
function dates({ startedDate: from, finishedDate: to }: PastRead) {
  if (from && to) return from === to ? day(to) : `${day(from)} – ${day(to)}`;
  if (to) return `Finished ${day(to)}`;
  return from ? `Started ${day(from)}` : 'Dates unknown';
}

async function openForm(read?: PastRead) {
  editing.value = read?.id ?? 'new';
  startedDate.value = read?.startedDate ?? '';
  finishedDate.value = read?.finishedDate ?? '';
  error.value = '';
  await nextTick();
  finishedInput.value?.focus();
}
async function closeForm() {
  editing.value = '';
  await nextTick();
  addButton.value?.focus();
}

async function run(task: () => Promise<unknown>, failure: string) {
  if (busy.value) return;
  busy.value = true;
  error.value = '';
  try {
    await task();
    await closeForm();
    emit('changed');
  } catch (e) {
    error.value = fetchErrorText(e, failure);
  } finally {
    busy.value = false;
  }
}

function save() {
  const isNew = editing.value === 'new';
  return run(
    () =>
      $fetch(isNew ? url.value : `${url.value}/${editing.value}`, {
        method: isNew ? 'POST' : 'PUT',
        body: {
          startedAt: startedDate.value || null,
          finishedAt: finishedDate.value || null,
        },
      }),
    'Could not save the past read. Try again.',
  );
}

async function remove(read: PastRead) {
  const confirmed = await confirmDialog({
    title: 'Delete past read?',
    message: `${dates(read)}. It no longer counts in your year.`,
    confirmLabel: 'Delete past read',
    tone: 'danger',
  });
  if (confirmed)
    await run(
      () => $fetch(`${url.value}/${read.id}`, { method: 'DELETE' }),
      'Could not delete the past read. Try again.',
    );
}
</script>

<template>
  <section class="past-reads">
    <div class="bd-headrow">
      <h2 class="bd-h2">
        Past reads<span v-if="reads.length" class="bd-count">
          {{ reads.length }}</span
        >
      </h2>
      <button
        v-if="loaded && editing !== 'new'"
        ref="addButton"
        type="button"
        class="bd-btn quiet small"
        aria-label="Add past read"
        @click="openForm()"
      >
        <Icon name="lucide:plus" aria-hidden="true" />Add
      </button>
    </div>
    <template
      v-for="read in editing === 'new'
        ? [{ id: 'new', startedDate: null, finishedDate: null }, ...reads]
        : reads"
      :key="read.id"
    >
      <form
        v-if="editing === read.id"
        class="past-read-form"
        @submit.prevent="save"
        @keydown.esc.prevent="!busy && closeForm()"
      >
        <label
          >Started
          <input
            v-model="startedDate"
            type="date"
            class="bd-input"
            :max="finishedDate || undefined"
            :disabled="busy"
        /></label>
        <label
          >Finished
          <input
            ref="finishedInput"
            v-model="finishedDate"
            type="date"
            class="bd-input"
            :min="startedDate || undefined"
            :disabled="busy"
        /></label>
        <div class="bd-row">
          <button type="submit" class="bd-btn primary small" :disabled="busy">
            {{ busy ? 'Saving…' : 'Save' }}
          </button>
          <button
            type="button"
            class="bd-btn quiet small"
            :disabled="busy"
            @click="closeForm"
          >
            Cancel
          </button>
        </div>
      </form>
      <div v-else class="past-read">
        <span>{{ dates(read) }}</span>
        <span class="past-read-actions">
          <button
            type="button"
            class="bd-link"
            :aria-label="`Edit past read, ${dates(read)}`"
            :disabled="busy"
            @click="openForm(read)"
          >
            Edit
          </button>
          <button
            type="button"
            class="bd-link"
            :aria-label="`Delete past read, ${dates(read)}`"
            :disabled="busy"
            @click="remove(read)"
          >
            Delete
          </button>
        </span>
      </div>
    </template>
    <p v-if="error" role="alert" class="bd-error">
      {{ error }}
      <button v-if="!loaded" type="button" class="bd-link" @click="load">
        Retry
      </button>
    </p>
  </section>
</template>

<style scoped>
.past-read {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 2px 12px;
  padding: 4px 0;
  font-size: 0.9rem;
}
.past-read-actions {
  display: flex;
  gap: 12px;
  font-size: 0.82rem;
  color: var(--bd-sub);
}
.past-read-form {
  display: flex;
  flex-wrap: wrap;
  align-items: end;
  gap: 10px;
  padding: 4px 0 12px;
}
.past-read-form label {
  display: grid;
  gap: 5px;
  font-size: 0.86rem;
  font-weight: 550;
  color: var(--bd-sub);
}
</style>
