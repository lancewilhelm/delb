<script setup lang="ts">
import { $fetch } from '~/utils/apiFetch';
import { extractFetchErrorMessage } from '~/utils/responseError';
import { nextTick, onMounted, ref } from 'vue';
import { RouterLink } from 'vue-router';
const props = defineProps<{ bookId: string }>();
type Shelf = { id: string; name: string; containsBook: boolean };
const shelves = ref<Shelf[]>([]);
const loading = ref(true);
const saving = ref(false);
const error = ref('');
const creating = ref(false);
const newName = ref('');
const nameInput = ref<HTMLInputElement | null>(null);

async function load() {
  loading.value = true;
  error.value = '';
  try {
    shelves.value = await $fetch<Shelf[]>(
      `/api/books/${encodeURIComponent(props.bookId)}/shelves`,
    );
  } catch {
    error.value = 'Could not load your Shelves.';
  } finally {
    loading.value = false;
  }
}
async function setMembership(shelf: Shelf, add: boolean) {
  await $fetch(`/api/shelves/${encodeURIComponent(shelf.id)}/books`, {
    method: 'POST',
    body: { bookIds: [props.bookId], action: add ? 'add' : 'remove' },
  });
  shelf.containsBook = add;
}
async function toggle(shelf: Shelf) {
  if (saving.value) return;
  saving.value = true;
  error.value = '';
  try {
    await setMembership(shelf, !shelf.containsBook);
  } catch {
    error.value = 'Could not update this Shelf. Try again.';
  } finally {
    saving.value = false;
  }
}
async function openCreate() {
  creating.value = !creating.value;
  newName.value = '';
  error.value = '';
  if (creating.value) {
    await nextTick();
    nameInput.value?.focus();
  }
}
async function create() {
  const name = newName.value.trim();
  if (!name || saving.value) return;
  saving.value = true;
  error.value = '';
  try {
    const existing = shelves.value.find(
      (shelf) => shelf.name.toLowerCase() === name.toLowerCase(),
    );
    let shelf = existing;
    if (!shelf) {
      const created = await $fetch<{ data: { id: string; name: string } }>(
        '/api/shelves',
        { method: 'POST', body: { name } },
      );
      shelf = { ...created.data, containsBook: false };
      shelves.value.push(shelf);
    }
    if (!shelf.containsBook) await setMembership(shelf, true);
    creating.value = false;
    newName.value = '';
  } catch (err) {
    error.value =
      extractFetchErrorMessage(err) ?? 'Could not create the Shelf. Try again.';
  } finally {
    saving.value = false;
  }
}
onMounted(load);
</script>

<template>
  <section class="book-shelves">
    <div class="bd-headrow">
      <h2 class="bd-h2">Shelves</h2>
      <RouterLink to="/shelves" class="bd-link">Manage</RouterLink>
    </div>
    <p v-if="loading" role="status" class="bd-sub">Loading…</p>
    <template v-else>
      <p v-if="!shelves.length && !creating && !error" class="bd-sub">
        No Shelves yet.
      </p>
      <p
        v-else-if="
          !shelves.some((shelf) => shelf.containsBook) && !creating && !error
        "
        class="bd-sub"
      >
        Not on any Shelves.
      </p>
      <div
        class="bd-chips"
        role="group"
        aria-label="Your Shelves for this book"
      >
        <button
          v-for="shelf in shelves"
          :key="shelf.id"
          type="button"
          class="bd-chip"
          :aria-pressed="shelf.containsBook"
          :disabled="saving"
          @click="toggle(shelf)"
        >
          <Icon
            v-if="shelf.containsBook"
            name="lucide:check"
            aria-hidden="true"
          />{{ shelf.name }}
        </button>
        <button
          type="button"
          class="bd-chip add"
          :aria-expanded="creating"
          :disabled="saving"
          @click="openCreate"
        >
          <Icon name="lucide:plus" aria-hidden="true" />New shelf
        </button>
      </div>
      <form v-if="creating" class="bd-row new-shelf" @submit.prevent="create">
        <label class="sr-only" for="new-shelf-name">Shelf name</label>
        <input
          id="new-shelf-name"
          ref="nameInput"
          v-model="newName"
          class="bd-input"
          maxlength="120"
          placeholder="Shelf name"
          required
          :disabled="saving"
          @keydown.esc.prevent="creating = false"
        />
        <button
          type="submit"
          class="bd-btn line small"
          :disabled="saving || !newName.trim()"
        >
          {{ saving ? 'Adding…' : 'Add shelf' }}
        </button>
        <button
          type="button"
          class="bd-btn quiet small"
          :disabled="saving"
          @click="creating = false"
        >
          Cancel
        </button>
      </form>
      <p v-if="error" role="alert" class="bd-error">
        {{ error }}
        <button
          v-if="!shelves.length"
          type="button"
          class="bd-link"
          @click="load"
        >
          Retry
        </button>
      </p>
    </template>
    <slot />
  </section>
</template>

<style scoped>
.new-shelf {
  margin-top: 10px;
}
.new-shelf input {
  max-width: 16rem;
}
</style>
