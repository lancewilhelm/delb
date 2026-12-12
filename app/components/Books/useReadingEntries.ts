import { confirmDialog } from '~/composables/useConfirmDialog';
import { $fetch } from '~/utils/apiFetch';
import { extractFetchErrorMessage } from '~/utils/responseError';
import { nextTick, onBeforeUnmount, onMounted, ref, type Ref } from 'vue';

type ReadingEntry = { id: string; text: string; createdAt: string };

export function formatEntryDate(iso: string) {
  return new Date(iso).toLocaleDateString(undefined, {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
  });
}

/** Loads, adds, edits, and deletes a reader's private notes or quotes for a book. */
export function useReadingEntries<T extends ReadingEntry>(
  bookId: () => string,
  kind: 'note' | 'quote',
) {
  const entries = ref([]) as Ref<T[]>;
  const loading = ref(true);
  const busy = ref(false);
  const error = ref('');
  const adding = ref(false);
  const editingId = ref<string | null>(null);
  let controller: AbortController | null = null;

  const base = () => `/api/books/${encodeURIComponent(bookId())}/${kind}s`;
  const entryUrl = (entry: T) => `${base()}/${encodeURIComponent(entry.id)}`;
  const saveFailure = (err: unknown) =>
    extractFetchErrorMessage(err) ??
    `Could not save the ${kind}. Your draft is kept.`;

  async function load() {
    loading.value = true;
    error.value = '';
    controller = new AbortController();
    try {
      const response = await $fetch<{ data: T[] }>(base(), {
        signal: controller.signal,
      });
      entries.value = response.data;
    } catch {
      if (!controller.signal.aborted)
        error.value = `Could not load your ${kind}s. Try again.`;
    } finally {
      loading.value = false;
    }
  }

  // Runs one write at a time; resolves false after showing the failure.
  async function write(
    task: () => Promise<void>,
    failure: (err: unknown) => string,
  ) {
    busy.value = true;
    error.value = '';
    try {
      await task();
      return true;
    } catch (err) {
      error.value = failure(err);
      return false;
    } finally {
      busy.value = false;
    }
  }

  async function startAdd(
    resetDraft: () => void,
    input: Ref<HTMLElement | null>,
  ) {
    if (adding.value) {
      adding.value = false;
      return;
    }
    adding.value = true;
    resetDraft();
    error.value = '';
    await nextTick();
    input.value?.focus();
  }

  function create(body: Record<string, unknown>) {
    return write(async () => {
      const response = await $fetch<{ data: T }>(base(), {
        method: 'POST',
        body,
      });
      entries.value.push(response.data);
      adding.value = false;
    }, saveFailure);
  }

  function startEdit(entry: T) {
    editingId.value = entry.id;
    error.value = '';
  }

  function update(entry: T, body: Record<string, unknown>) {
    return write(async () => {
      const response = await $fetch<{ data: T }>(entryUrl(entry), {
        method: 'PUT',
        body,
      });
      Object.assign(entry, response.data);
      editingId.value = null;
    }, saveFailure);
  }

  async function remove(entry: T) {
    if (busy.value) return;
    const confirmed = await confirmDialog({
      title: `Delete ${kind}?`,
      message: `This ${kind} will be permanently removed from your reading notes.`,
      confirmLabel: `Delete ${kind}`,
      tone: 'danger',
    });
    if (!confirmed) return;
    await write(
      async () => {
        await $fetch(entryUrl(entry), { method: 'DELETE' });
        entries.value = entries.value.filter((item) => item.id !== entry.id);
      },
      () => `Could not delete the ${kind}.`,
    );
  }

  onMounted(load);
  onBeforeUnmount(() => controller?.abort());

  return {
    entries,
    loading,
    busy,
    error,
    adding,
    editingId,
    load,
    startAdd,
    create,
    startEdit,
    update,
    remove,
  };
}
