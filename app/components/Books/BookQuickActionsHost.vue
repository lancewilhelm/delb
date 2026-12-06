<script setup lang="ts">
import { FetchError } from 'ofetch';
import { computed, nextTick, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import ModalWindow from '~/components/ModalWindow.vue';
import UiCheckbox from '~/components/ui/UiCheckbox.vue';
import { useBookQuickActionsState } from '~/composables/useBookQuickActions';
import { useUserSettingsStore } from '~/stores/userSettings';
import { $fetch } from '~/utils/apiFetch';
import { invalidateBookDetail } from '~/utils/bookPreviewCache';
import { clearDashboardCache } from '~/utils/dashboardCache';
import { extractFetchErrorMessage } from '~/utils/responseError';

type Shelf = { id: string; name: string; containsBook: boolean };

const { activeAction, close } = useBookQuickActionsState();
const userSettingsStore = useUserSettingsStore();

const shelves = ref<Shelf[]>([]);
const shelvesLoading = ref(false);
const shelvesSaving = ref(false);
const shelvesError = ref('');
const shelvesDirty = ref(false);
const creatingShelf = ref(false);
const newShelfName = ref('');
const newShelfInput = ref<HTMLInputElement | null>(null);

const kindleFileId = ref('');
const kindleEmail = ref('');
const kindleSending = ref(false);
const kindleError = ref('');
const kindleConfirmation = ref('');

const deleteMode = ref<'db_only' | 'everything'>('db_only');
const rememberDeleteChoice = ref(false);
const deleting = ref(false);
const deleteError = ref('');
const deleteCancelButton = ref<HTMLButtonElement | null>(null);

const isShelvesOpen = computed(() => activeAction.value?.kind === 'shelves');
const isKindleOpen = computed(() => activeAction.value?.kind === 'kindle');
const isDeleteOpen = computed(() => activeAction.value?.kind === 'delete');

const kindleFiles = computed(() => {
  if (activeAction.value?.kind !== 'kindle') return [];
  return [...activeAction.value.files]
    .map((file) => ({ id: file.id, format: file.format.trim().toLowerCase() }))
    .filter((file) => file.format === 'epub' || file.format === 'pdf')
    .sort((a, b) => a.format.localeCompare(b.format));
});

let shelvesLoadToken = 0;

watch(
  () => activeAction.value,
  (action) => {
    if (!action) return;

    if (action.kind === 'shelves') {
      shelves.value = [];
      shelvesError.value = '';
      shelvesDirty.value = false;
      creatingShelf.value = false;
      newShelfName.value = '';
      void loadShelves(action.bookId);
      return;
    }

    if (action.kind === 'kindle') {
      kindleFileId.value = kindleFiles.value[0]?.id ?? '';
      kindleEmail.value = userSettingsStore.settings.kindleEmail;
      kindleError.value = '';
      kindleConfirmation.value = '';
      kindleSending.value = false;
      return;
    }

    if (action.kind === 'delete') {
      deleteMode.value =
        userSettingsStore.activeSettings.bookDelete?.defaultMode ?? 'db_only';
      rememberDeleteChoice.value = false;
      deleting.value = false;
      deleteError.value = '';
    }
  },
);

async function loadShelves(bookId: string) {
  const token = ++shelvesLoadToken;
  shelvesLoading.value = true;
  shelvesError.value = '';
  try {
    const result = await $fetch<Shelf[]>(
      `/api/books/${encodeURIComponent(bookId)}/shelves`,
    );
    if (token !== shelvesLoadToken) return;
    shelves.value = result;
  } catch {
    if (token !== shelvesLoadToken) return;
    shelvesError.value = 'Could not load your Shelves.';
  } finally {
    if (token === shelvesLoadToken) shelvesLoading.value = false;
  }
}

async function setShelfMembership(bookId: string, shelf: Shelf, add: boolean) {
  await $fetch(`/api/shelves/${encodeURIComponent(shelf.id)}/books`, {
    method: 'POST',
    body: { bookIds: [bookId], action: add ? 'add' : 'remove' },
  });
  shelf.containsBook = add;
  shelvesDirty.value = true;
  clearDashboardCache();
}

async function toggleShelf(shelf: Shelf, checked: boolean) {
  if (activeAction.value?.kind !== 'shelves' || shelvesSaving.value) return;
  shelvesSaving.value = true;
  shelvesError.value = '';
  try {
    await setShelfMembership(activeAction.value.bookId, shelf, checked);
  } catch {
    shelvesError.value = 'Could not update this Shelf. Try again.';
  } finally {
    shelvesSaving.value = false;
  }
}

async function toggleCreateShelf() {
  creatingShelf.value = !creatingShelf.value;
  newShelfName.value = '';
  shelvesError.value = '';
  if (creatingShelf.value) {
    await nextTick();
    newShelfInput.value?.focus();
  }
}

async function createAndAddShelf() {
  if (activeAction.value?.kind !== 'shelves') return;
  const name = newShelfName.value.trim();
  if (!name || shelvesSaving.value) return;
  shelvesSaving.value = true;
  shelvesError.value = '';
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
    if (!shelf.containsBook) {
      await setShelfMembership(activeAction.value.bookId, shelf, true);
    }
    creatingShelf.value = false;
    newShelfName.value = '';
  } catch (err) {
    shelvesError.value =
      extractFetchErrorMessage(err) ?? 'Could not create the Shelf. Try again.';
  } finally {
    shelvesSaving.value = false;
  }
}

function closeShelves() {
  if (shelvesSaving.value) return;
  const action = activeAction.value;
  const changed = shelvesDirty.value;
  close();
  if (changed && action?.kind === 'shelves') {
    action.onChanged?.();
  }
}

function closeKindle() {
  if (kindleSending.value) return;
  close();
}

async function sendToKindle() {
  if (
    activeAction.value?.kind !== 'kindle' ||
    kindleSending.value ||
    !kindleFileId.value
  ) {
    return;
  }
  kindleSending.value = true;
  kindleError.value = '';
  try {
    const result = await $fetch<{ message: string }>(
      `/api/books/${encodeURIComponent(activeAction.value.bookId)}/send-to-kindle`,
      {
        method: 'POST',
        body: { fileId: kindleFileId.value, email: kindleEmail.value },
      },
    );
    kindleConfirmation.value = result.message;
  } catch (cause) {
    kindleError.value =
      cause instanceof FetchError && typeof cause.data?.message === 'string'
        ? cause.data.message
        : 'Could not confirm the send. Check your Kindle library before trying again.';
  } finally {
    kindleSending.value = false;
  }
}

function closeDelete() {
  if (deleting.value) return;
  close();
}

async function confirmDeleteBook() {
  if (activeAction.value?.kind !== 'delete' || deleting.value) return;
  const { bookId, onDeleted } = activeAction.value;
  deleting.value = true;
  deleteError.value = '';
  try {
    if (rememberDeleteChoice.value) {
      await userSettingsStore.updateSettings({
        bookDelete: {
          ...userSettingsStore.activeSettings.bookDelete,
          defaultMode: deleteMode.value,
        },
      });
    }

    await $fetch(`/api/books/${encodeURIComponent(bookId)}`, {
      method: 'DELETE',
      query: { mode: deleteMode.value },
    });

    invalidateBookDetail(bookId);
    clearDashboardCache();
    close();
    onDeleted?.(bookId);
  } catch (err) {
    deleteError.value =
      extractFetchErrorMessage(err) ??
      (err instanceof Error ? err.message : 'Could not delete this book.');
  } finally {
    deleting.value = false;
  }
}
</script>

<template>
  <ModalWindow
    :open="isShelvesOpen"
    :padded="false"
    aria-labelledby="quick-shelves-title"
    @close="closeShelves"
  >
    <div
      v-if="activeAction?.kind === 'shelves'"
      class="w-[min(26rem,calc(100vw-2rem))]"
    >
      <div class="ui-dialog-head">
        <div class="min-w-0 flex-1">
          <h2 id="quick-shelves-title" class="ui-dialog-title">Add to shelf</h2>
          <p class="ui-dialog-body truncate">
            {{ activeAction.bookTitle }}
          </p>
        </div>
        <button
          type="button"
          class="ui-btn ui-btn--quiet ui-btn--sm"
          aria-label="Close"
          :disabled="shelvesSaving"
          @click="closeShelves"
        >
          <Icon name="lucide:x" />
        </button>
      </div>

      <div class="px-5 pb-4 flex flex-col gap-3">
        <p
          v-if="shelvesLoading"
          role="status"
          class="text-sm text-(--ui-muted)"
        >
          Loading Shelves…
        </p>
        <template v-else>
          <div
            v-if="shelves.length"
            class="max-h-60 overflow-y-auto flex flex-col gap-2 py-0.5"
            role="group"
            aria-label="Your Shelves"
          >
            <UiCheckbox
              v-for="shelf in shelves"
              :key="shelf.id"
              :model-value="shelf.containsBook"
              :disabled="shelvesSaving"
              :label="shelf.name"
              @update:model-value="(checked) => toggleShelf(shelf, checked)"
            />
          </div>
          <p
            v-else-if="!creatingShelf && !shelvesError"
            class="text-sm text-(--ui-muted)"
          >
            No Shelves yet. Create one below.
          </p>

          <form
            v-if="creatingShelf"
            class="flex items-center gap-2 pt-1"
            @submit.prevent="createAndAddShelf"
          >
            <label class="sr-only" for="quick-new-shelf-name">Shelf name</label>
            <input
              id="quick-new-shelf-name"
              ref="newShelfInput"
              v-model="newShelfName"
              class="ui-input flex-1 min-w-0"
              maxlength="120"
              placeholder="Shelf name"
              required
              :disabled="shelvesSaving"
              @keydown.esc.stop.prevent="creatingShelf = false"
            />
            <button
              type="submit"
              class="ui-btn ui-btn--primary ui-btn--sm"
              :disabled="shelvesSaving || !newShelfName.trim()"
            >
              {{ shelvesSaving ? 'Adding…' : 'Add' }}
            </button>
          </form>

          <button
            v-else
            type="button"
            class="ui-btn ui-btn--secondary ui-btn--sm self-start"
            :disabled="shelvesSaving"
            @click="toggleCreateShelf"
          >
            <Icon name="lucide:plus" aria-hidden="true" />
            New shelf
          </button>

          <p
            v-if="shelvesError"
            role="alert"
            class="text-sm text-(--ui-error-ink)"
          >
            {{ shelvesError }}
          </p>
        </template>
      </div>

      <div class="ui-dialog-foot justify-between">
        <RouterLink
          to="/shelves"
          class="text-xs text-(--ui-muted) hover:text-(--ui-text) underline"
          @click="closeShelves"
        >
          Manage shelves
        </RouterLink>
        <button
          type="button"
          class="ui-btn ui-btn--primary"
          :disabled="shelvesSaving"
          @click="closeShelves"
        >
          Done
        </button>
      </div>
    </div>
  </ModalWindow>

  <ModalWindow
    :open="isKindleOpen"
    :padded="false"
    aria-labelledby="quick-kindle-title"
    @close="closeKindle"
  >
    <div
      v-if="activeAction?.kind === 'kindle'"
      class="w-[min(26rem,calc(100vw-2rem))]"
    >
      <div class="ui-dialog-head">
        <div class="min-w-0 flex-1">
          <h2 id="quick-kindle-title" class="ui-dialog-title">
            Send to Kindle
          </h2>
          <p class="ui-dialog-body truncate">
            {{ activeAction.bookTitle }}
          </p>
        </div>
        <button
          type="button"
          class="ui-btn ui-btn--quiet ui-btn--sm"
          aria-label="Close"
          :disabled="kindleSending"
          @click="closeKindle"
        >
          <Icon name="lucide:x" />
        </button>
      </div>

      <template v-if="kindleConfirmation">
        <p role="status" class="px-5 pb-4 text-sm text-(--ui-text)">
          {{ kindleConfirmation }}
        </p>
        <div class="ui-dialog-foot">
          <button
            type="button"
            class="ui-btn ui-btn--primary"
            @click="closeKindle"
          >
            Done
          </button>
        </div>
      </template>

      <form v-else @submit.prevent="sendToKindle">
        <div class="px-5 pb-4 flex flex-col gap-3">
          <label class="flex flex-col gap-1 text-sm">
            <span class="text-(--ui-text) font-medium">Book file</span>
            <select
              v-model="kindleFileId"
              :disabled="kindleSending"
              class="ui-select"
            >
              <option
                v-for="file in kindleFiles"
                :key="file.id"
                :value="file.id"
              >
                {{ file.format.toUpperCase() }}
              </option>
            </select>
          </label>

          <label class="flex flex-col gap-1 text-sm">
            <span class="text-(--ui-text) font-medium">Kindle email</span>
            <input
              v-model.trim="kindleEmail"
              type="email"
              required
              maxlength="254"
              placeholder="name@kindle.com"
              :disabled="kindleSending"
              class="ui-input"
            />
          </label>

          <p class="text-xs text-(--ui-muted) leading-relaxed">
            Sends from {{ activeAction.senderAddress }}. Email attachment limit
            {{ activeAction.maxAttachmentBytes / (1024 * 1024) }} MiB.
            <RouterLink
              to="/settings/connections"
              class="underline text-(--ui-text)"
              @click="closeKindle"
            >
              Kindle settings
            </RouterLink>
          </p>

          <p
            v-if="kindleError"
            role="alert"
            class="text-sm text-(--ui-error-ink)"
          >
            {{ kindleError }}
          </p>
        </div>

        <div class="ui-dialog-foot">
          <button
            type="button"
            class="ui-btn ui-btn--secondary"
            :disabled="kindleSending"
            @click="closeKindle"
          >
            Cancel
          </button>
          <button
            type="submit"
            class="ui-btn ui-btn--primary"
            :disabled="kindleSending"
          >
            {{ kindleSending ? 'Sending…' : 'Send book' }}
          </button>
        </div>
      </form>
    </div>
  </ModalWindow>

  <ModalWindow
    :open="isDeleteOpen"
    :padded="false"
    role="alertdialog"
    aria-labelledby="quick-delete-title"
    aria-describedby="quick-delete-desc"
    :initial-focus="() => deleteCancelButton"
    @close="closeDelete"
  >
    <div
      v-if="activeAction?.kind === 'delete'"
      class="w-[min(28rem,calc(100vw-2rem))]"
    >
      <div class="ui-dialog-head">
        <div class="flex items-start gap-3 min-w-0 flex-1">
          <div class="ui-dialog-glyph" aria-hidden="true">
            <Icon name="lucide:triangle-alert" class="text-lg" />
          </div>
          <div class="min-w-0 flex-1">
            <h2 id="quick-delete-title" class="ui-dialog-title pt-0.5">
              Delete book?
            </h2>
            <p id="quick-delete-desc" class="ui-dialog-body">
              Choose what to delete for
              <span class="font-medium text-(--ui-text)">{{
                activeAction.bookTitle
              }}</span
              ><template v-if="activeAction.bookAuthors">
                by {{ activeAction.bookAuthors }}</template
              >. This action cannot be undone.
            </p>
          </div>
        </div>
        <button
          type="button"
          class="ui-btn ui-btn--quiet ui-btn--sm"
          aria-label="Close"
          :disabled="deleting"
          @click="closeDelete"
        >
          <Icon name="lucide:x" />
        </button>
      </div>

      <div class="px-5 pb-4 flex flex-col gap-3 text-sm">
        <label
          class="flex items-start gap-2.5 p-2.5 rounded-lg border cursor-pointer transition"
          :class="
            deleteMode === 'db_only'
              ? 'border-(--ui-main) bg-(--ui-well)'
              : 'border-(--ui-edge-soft)'
          "
        >
          <input
            v-model="deleteMode"
            type="radio"
            name="quick-delete-mode"
            value="db_only"
            class="peer sr-only"
            :disabled="deleting"
          />
          <span
            aria-hidden="true"
            class="mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded-full border transition peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-(--ui-main)"
            :class="
              deleteMode === 'db_only'
                ? 'border-(--ui-main) bg-(--ui-well)'
                : 'border-(--ui-edge-strong) bg-(--ui-well)'
            "
          >
            <span
              v-if="deleteMode === 'db_only'"
              class="h-2 w-2 rounded-full bg-(--ui-main)"
            />
          </span>
          <span class="min-w-0">
            <span class="block font-medium text-(--ui-text)">
              Database only
            </span>
            <span class="block text-xs text-(--ui-muted)">
              Deletes the database record only. The library folder and files
              remain on disk.
            </span>
          </span>
        </label>

        <label
          class="flex items-start gap-2.5 p-2.5 rounded-lg border cursor-pointer transition"
          :class="
            deleteMode === 'everything'
              ? 'border-(--ui-error) bg-(--ui-well)'
              : 'border-(--ui-edge-soft)'
          "
        >
          <input
            v-model="deleteMode"
            type="radio"
            name="quick-delete-mode"
            value="everything"
            class="peer sr-only"
            :disabled="deleting"
          />
          <span
            aria-hidden="true"
            class="mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded-full border transition peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-(--ui-main)"
            :class="
              deleteMode === 'everything'
                ? 'border-(--ui-error) bg-(--ui-well)'
                : 'border-(--ui-edge-strong) bg-(--ui-well)'
            "
          >
            <span
              v-if="deleteMode === 'everything'"
              class="h-2 w-2 rounded-full bg-(--ui-error)"
            />
          </span>
          <span class="min-w-0">
            <span class="block font-medium text-(--ui-error-ink)">
              Everything (remove folder)
            </span>
            <span class="block text-xs text-(--ui-muted)">
              Deletes the database record and removes the book’s folder under
              <span class="font-mono">library/</span>.
            </span>
          </span>
        </label>

        <UiCheckbox
          v-model="rememberDeleteChoice"
          :disabled="deleting"
          label="Remember my selection"
        />

        <p
          v-if="deleteError"
          role="alert"
          class="text-sm text-(--ui-error-ink)"
        >
          {{ deleteError }}
        </p>
      </div>

      <div class="ui-dialog-foot">
        <button
          ref="deleteCancelButton"
          type="button"
          class="ui-btn ui-btn--secondary"
          :disabled="deleting"
          @click="closeDelete"
        >
          Cancel
        </button>
        <button
          type="button"
          class="ui-btn ui-btn--danger"
          :disabled="deleting"
          @click="confirmDeleteBook"
        >
          {{
            deleting
              ? 'Deleting…'
              : deleteMode === 'db_only'
                ? 'Delete (DB only)'
                : 'Delete (Everything)'
          }}
        </button>
      </div>
    </div>
  </ModalWindow>
</template>
