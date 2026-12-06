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
  <ModalWindow
    :open="true"
    :padded="false"
    aria-labelledby="temporary-link-title"
    @close="emit('close')"
  >
    <section class="w-[min(28rem,calc(100vw-2rem))]">
      <div class="ui-dialog-head">
        <div class="min-w-0 flex-1">
          <h2 id="temporary-link-title" class="ui-dialog-title">
            Temporary link
          </h2>
          <p class="ui-dialog-body">
            Anyone with the link can view, read, and download this book until it
            expires, even without an account. They cannot change anything.
          </p>
        </div>
        <button
          type="button"
          class="ui-btn ui-btn--quiet ui-btn--sm"
          aria-label="Close"
          @click="emit('close')"
        >
          <Icon name="lucide:x" />
        </button>
      </div>

      <div class="px-5 pb-4 flex flex-col gap-4">
        <form
          class="flex flex-wrap items-end gap-2"
          @submit.prevent="createLink"
        >
          <label class="flex flex-col gap-1 text-sm grow">
            Expires after
            <select
              v-model.number="expiresInMinutes"
              aria-label="Link expiry"
              :disabled="creating"
              class="ui-select"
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
            class="ui-btn ui-btn--primary"
          >
            {{ creating ? 'Creating…' : 'Create link' }}
          </button>
        </form>

        <div v-if="created" class="flex flex-col gap-1.5">
          <div class="flex gap-2">
            <input
              ref="createdInputRef"
              type="text"
              readonly
              :value="created.url"
              aria-label="Temporary link"
              class="ui-input min-w-0 grow text-xs font-mono"
              @focus="($event.target as HTMLInputElement).select()"
            />
            <button
              type="button"
              aria-label="Copy temporary link"
              class="ui-btn ui-btn--secondary"
              @click="copyCreated"
            >
              <Icon
                :name="copied ? 'lucide:check' : 'lucide:copy'"
                aria-hidden="true"
              />
              {{ copied ? 'Copied' : 'Copy' }}
            </button>
          </div>
          <p class="text-xs text-(--ui-muted)" role="status">
            {{ copied ? 'Link copied. ' : '' }}Expires
            {{ expiryLabel(created.expiresAt) }}. This is the only time Delb
            shows the full link.
          </p>
        </div>

        <p v-if="error" role="alert" class="text-sm text-(--ui-error-ink)">
          {{ error }}
        </p>

        <div class="flex flex-col gap-2">
          <p id="live-links-label" class="text-sm font-semibold">Live links</p>
          <p v-if="!links.length" class="text-sm text-(--ui-muted)">
            No live links for this book.
          </p>
          <ul
            v-else
            class="live-links flex flex-col divide-y divide-(--ui-rule)"
            aria-labelledby="live-links-label"
          >
            <li
              v-for="link in links"
              :key="link.id"
              class="flex items-center justify-between gap-3 py-2"
            >
              <span class="flex flex-col text-sm min-w-0">
                <span>Expires {{ expiryLabel(link.expiresAt) }}</span>
                <span class="text-xs text-(--ui-muted)">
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
                class="ui-btn ui-btn--secondary ui-btn--sm"
                @click="revoke(link)"
              >
                Revoke
              </button>
            </li>
          </ul>
        </div>
      </div>

      <div class="ui-dialog-foot">
        <button
          type="button"
          class="ui-btn ui-btn--primary"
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
