<script setup lang="ts">
import { $fetch } from '~/utils/apiFetch';
import { extractFetchErrorMessage } from '~/utils/responseError';
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue';

type Review = {
  text: string;
  containsSpoilers: boolean;
  createdAt: string | null;
  updatedAt: string | null;
};

const props = defineProps<{ bookId: string }>();

const review = ref<Review>({
  text: '',
  containsSpoilers: false,
  createdAt: null,
  updatedAt: null,
});
const draft = ref('');
const draftSpoilers = ref(false);
const editing = ref(false);
const loading = ref(true);
const saving = ref(false);
const revealed = ref(false);
const error = ref('');
const input = ref<HTMLTextAreaElement | null>(null);
let controller: AbortController | null = null;

const updatedLabel = computed(() => {
  if (!review.value.updatedAt) return '';
  return new Date(review.value.updatedAt).toLocaleDateString();
});

async function load() {
  loading.value = true;
  error.value = '';
  controller = new AbortController();
  try {
    const response = await $fetch<{ data: Review }>(
      `/api/books/${encodeURIComponent(props.bookId)}/review`,
      { signal: controller.signal },
    );
    review.value = response.data;
  } catch {
    if (!controller.signal.aborted)
      error.value = 'Could not load your review. Try again.';
  } finally {
    loading.value = false;
  }
}

async function edit() {
  draft.value = review.value.text;
  draftSpoilers.value = review.value.containsSpoilers;
  editing.value = true;
  error.value = '';
  await nextTick();
  input.value?.focus();
}

function cancel() {
  editing.value = false;
  error.value = '';
}

async function save() {
  if (saving.value) return;
  saving.value = true;
  error.value = '';
  controller = new AbortController();
  try {
    const response = await $fetch<{ data: Review }>(
      `/api/books/${encodeURIComponent(props.bookId)}/review`,
      {
        method: 'PUT',
        body: { text: draft.value, containsSpoilers: draftSpoilers.value },
        signal: controller.signal,
      },
    );
    review.value = response.data;
    revealed.value = true;
    editing.value = false;
  } catch (err) {
    if (!controller.signal.aborted)
      error.value =
        extractFetchErrorMessage(err) ??
        'Could not save your review. Your draft is kept. Try again.';
  } finally {
    saving.value = false;
  }
}

onMounted(load);
onBeforeUnmount(() => controller?.abort());
</script>

<template>
  <div class="book-review">
    <p v-if="loading" role="status" class="bd-sub">Loading review…</p>
    <form v-else-if="editing" class="compose" @submit.prevent="save">
      <label
        >Review
        <textarea
          ref="input"
          v-model="draft"
          class="bd-input"
          maxlength="50000"
          rows="6"
          placeholder="Only you can see your review."
          :disabled="saving"
          @keydown.esc.prevent="!saving && cancel()"
          @keydown.ctrl.enter.prevent="save"
          @keydown.meta.enter.prevent="save"
        />
      </label>
      <label class="bd-check">
        <input v-model="draftSpoilers" type="checkbox" :disabled="saving" />
        Contains spoilers
      </label>
      <div class="bd-row">
        <button type="submit" class="bd-btn primary small" :disabled="saving">
          {{ saving ? 'Saving…' : error ? 'Retry save' : 'Save review' }}
        </button>
        <button
          type="button"
          class="bd-btn quiet small"
          :disabled="saving"
          @click="cancel"
        >
          Cancel
        </button>
      </div>
    </form>
    <template v-else-if="!error">
      <template v-if="review.text">
        <button
          v-if="review.containsSpoilers && !revealed"
          type="button"
          class="bd-btn line small spoiler"
          @click="revealed = true"
        >
          <Icon name="lucide:eye-off" aria-hidden="true" />Show review with
          spoilers
        </button>
        <p v-else class="review-text">{{ review.text }}</p>
        <p class="review-meta">
          <span v-if="review.containsSpoilers">Contains spoilers</span>
          <span v-if="updatedLabel">Updated {{ updatedLabel }}</span>
        </p>
      </template>
      <button type="button" class="bd-btn quiet small write" @click="edit">
        <Icon name="lucide:pencil" aria-hidden="true" />{{
          review.text ? 'Edit review' : 'Write a review'
        }}
      </button>
    </template>
    <p v-if="error" role="alert" class="bd-error">{{ error }}</p>
    <button
      v-if="error && !editing && !loading"
      type="button"
      class="bd-btn line small"
      @click="load"
    >
      Retry
    </button>
  </div>
</template>

<style scoped>
.book-review {
  display: grid;
  justify-items: start;
}
.compose {
  display: grid;
  gap: 10px;
  margin-top: 12px;
  width: 100%;
  max-width: 36rem;
}
.compose > label:first-child {
  display: grid;
  gap: 5px;
  font-size: 0.86rem;
  color: var(--bd-sub);
  font-weight: 550;
}
.review-text {
  max-width: 62ch;
  margin-top: 10px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.review-meta {
  display: flex;
  gap: 12px;
  font-size: 0.82rem;
  color: var(--bd-sub);
}
.review-meta:empty {
  display: none;
}
.spoiler {
  margin-top: 10px;
}
.write {
  margin: 6px 0 0 -10px;
}
</style>
