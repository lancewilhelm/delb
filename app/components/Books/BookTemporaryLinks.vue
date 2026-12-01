<script setup lang="ts">
import { FetchError } from 'ofetch';
import { nextTick, onMounted, ref } from 'vue';
import ModalWindow from '~/components/ModalWindow.vue';
import { $fetch } from '~/utils/apiFetch';

const props = defineProps<{ bookId: string }>();
const emit = defineEmits<{ close: [] }>();

type LiveLink = {
  id: string;
  createdAt: string;
  expiresAt: string;
  createdByName: string;
  createdByYou: boolean;
};

const EXPIRY_OPTIONS = [
  { minutes: 15, label: '15 minutes' },
  { minutes: 60, label: '1 hour' },
  { minutes: 6 * 60, label: '6 hours' },
  { minutes: 12 * 60, label: '12 hours' },
  { minutes: 24 * 60, label: '24 hours' },
] as const;

const apiBase = `/api/books/${encodeURIComponent(props.bookId)}/share-links`;
const expiresInMinutes = ref<number>(24 * 60);
const creating = ref(false);
const created = ref<{ url: string; expiresAt: string } | null>(null);
const copied = ref(false);
const links = ref<LiveLink[]>([]);
const error = ref('');
const createdInputRef = ref<HTMLInputElement | null>(null);

function errorMessage(cause: unknown, fallback: string) {
  return cause instanceof FetchError && typeof cause.data?.message === 'string'
    ? cause.data.message
    : fallback;
}

function expiryLabel(iso: string) {
  return new Date(iso).toLocaleString(undefined, {
    dateStyle: 'medium',
    timeStyle: 'short',
  });
}

async function loadLinks() {
  try {
    const res = await $fetch<{ data: { links: LiveLink[] } }>(apiBase);
    links.value = res.data.links;
  } catch (cause) {
    error.value = errorMessage(cause, 'Could not load the live links.');
  }
}

async function createLink() {
  if (creating.value) return;
  creating.value = true;
  error.value = '';
  copied.value = false;
  try {
    const res = await $fetch<{ data: { url: string; expiresAt: string } }>(
      apiBase,
      { method: 'POST', body: { expiresInMinutes: expiresInMinutes.value } },
    );
    created.value = {
      url: new URL(res.data.url, window.location.origin).href,
      expiresAt: res.data.expiresAt,
    };
    await loadLinks();
    await nextTick();
    createdInputRef.value?.select();
  } catch (cause) {
    error.value = errorMessage(cause, 'Could not create a link.');
  } finally {
    creating.value = false;
  }
}

async function copyCreated() {
  if (!created.value) return;
  try {
    await navigator.clipboard.writeText(created.value.url);
    copied.value = true;
  } catch {
    createdInputRef.value?.focus();
    createdInputRef.value?.select();
  }
}

async function revoke(link: LiveLink) {
  error.value = '';
  try {
    await $fetch(`${apiBase}/${encodeURIComponent(link.id)}`, {
      method: 'DELETE',
    });
    links.value = links.value.filter((l) => l.id !== link.id);
  } catch (cause) {
    error.value = errorMessage(cause, 'Could not revoke the link.');
  }
}

onMounted(loadLinks);
</script>

<template>
  <ModalWindow :open="true" @close="emit('close')">
    <section
      class="flex flex-col gap-4 w-[min(28rem,calc(100vw-4rem))]"
      role="dialog"
      aria-modal="true"
      aria-labelledby="temporary-link-title"
    >
      <div class="flex flex-col gap-1">
        <h2 id="temporary-link-title" class="text-lg font-semibold">
          Temporary link
        </h2>
        <p class="text-sm opacity-75">
          Anyone with the link can view, read, and download this book until it
          expires, even without an account. They cannot change anything.
        </p>
      </div>

      <form class="flex flex-wrap items-end gap-2" @submit.prevent="createLink">
        <label class="flex flex-col gap-1 text-sm grow">
          Expires after
          <select
            v-model.number="expiresInMinutes"
            aria-label="Link expiry"
            :disabled="creating"
            class="px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
          >
            <option
              v-for="option in EXPIRY_OPTIONS"
              :key="option.minutes"
              :value="option.minutes"
            >
              {{ option.label }}
            </option>
          </select>
        </label>
        <button
          type="submit"
          aria-label="Create temporary link"
          :disabled="creating"
          class="px-3 py-2 rounded-md bg-(--main-color) text-(--contrast-inverse-color) font-semibold disabled:opacity-50"
        >
          {{ creating ? 'Creating…' : 'Create link' }}
        </button>
      </form>

      <div v-if="created" class="flex flex-col gap-1">
        <div class="flex gap-2">
          <input
            ref="createdInputRef"
            type="text"
            readonly
            :value="created.url"
            aria-label="Temporary link"
            class="min-w-0 grow px-2 py-1.5 text-xs font-mono rounded border border-(--contrast-border-color) bg-(--sub-alt-color) text-(--contrast-text-color)"
            @focus="($event.target as HTMLInputElement).select()"
          />
          <button
            type="button"
            aria-label="Copy temporary link"
            class="flex items-center gap-1.5 px-3 py-1.5 rounded-md border border-(--contrast-border-color) text-sm hover:bg-(--sub-color)/15"
            @click="copyCreated"
          >
            <Icon
              :name="copied ? 'lucide:check' : 'lucide:copy'"
              aria-hidden="true"
            />
            {{ copied ? 'Copied' : 'Copy' }}
          </button>
        </div>
        <p class="text-xs opacity-75" role="status">
          {{ copied ? 'Link copied. ' : '' }}Expires
          {{ expiryLabel(created.expiresAt) }}. This is the only time Delb shows
          the full link.
        </p>
      </div>

      <p
        v-if="error"
        role="alert"
        class="text-sm text-(--contrast-error-color)"
      >
        {{ error }}
      </p>

      <div class="flex flex-col gap-2">
        <p id="live-links-label" class="text-sm font-semibold">Live links</p>
        <p v-if="!links.length" class="text-sm opacity-70">
          No live links for this book.
        </p>
        <ul
          v-else
          class="live-links flex flex-col divide-y divide-(--contrast-border-color)/40"
          aria-labelledby="live-links-label"
        >
          <li
            v-for="link in links"
            :key="link.id"
            class="flex items-center justify-between gap-3 py-2"
          >
            <span class="flex flex-col text-sm min-w-0">
              <span>Expires {{ expiryLabel(link.expiresAt) }}</span>
              <span class="text-xs opacity-70">
                {{
                  link.createdByYou
                    ? 'Created by you'
                    : `Created by ${link.createdByName}`
                }}
              </span>
            </span>
            <button
              type="button"
              aria-label="Revoke link"
              class="px-2.5 py-1 rounded-md border border-(--contrast-border-color) text-sm hover:bg-(--sub-color)/15"
              @click="revoke(link)"
            >
              Revoke
            </button>
          </li>
        </ul>
      </div>

      <div class="flex justify-end">
        <button
          type="button"
          class="px-3 py-2 rounded-md"
          @click="emit('close')"
        >
          Done
        </button>
      </div>
    </section>
  </ModalWindow>
</template>

<style scoped>
.live-links {
  padding-left: 0;
}
</style>
