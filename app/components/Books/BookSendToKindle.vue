<script setup lang="ts">
import { FetchError } from 'ofetch';
import { computed, onMounted, ref } from 'vue';
import { RouterLink } from 'vue-router';
import ModalWindow from '~/components/ModalWindow.vue';
import { useUserSettingsStore } from '~/stores/userSettings';
import { $fetch } from '~/utils/apiFetch';

const props = defineProps<{
  bookId: string;
  files: { id: string; format: string }[];
}>();

const userSettings = useUserSettingsStore();
const supported = computed(() =>
  props.files
    .map((file) => ({ id: file.id, format: file.format.trim().toLowerCase() }))
    .filter((file) => file.format === 'epub' || file.format === 'pdf')
    .sort((a, b) => a.format.localeCompare(b.format)),
);
const maxAttachmentBytes = ref(0);
const senderAddress = ref('');
const open = ref(false);
const sending = ref(false);
const fileId = ref('');
const email = ref('');
const error = ref('');
const confirmation = ref('');

onMounted(async () => {
  if (!supported.value.length) return;
  try {
    const result = await $fetch<{
      maxAttachmentBytes: number;
      senderAddress: string;
    }>('/api/kindle');
    maxAttachmentBytes.value = result.maxAttachmentBytes;
    senderAddress.value = result.senderAddress;
  } catch {
    maxAttachmentBytes.value = 0;
  }
});

function showForm() {
  fileId.value = supported.value[0]?.id ?? '';
  email.value = userSettings.settings.kindleEmail;
  error.value = '';
  confirmation.value = '';
  open.value = true;
}

async function send() {
  if (sending.value || !fileId.value) return;
  sending.value = true;
  error.value = '';
  try {
    const result = await $fetch<{ message: string }>(
      `/api/books/${encodeURIComponent(props.bookId)}/send-to-kindle`,
      {
        method: 'POST',
        body: { fileId: fileId.value, email: email.value },
      },
    );
    confirmation.value = result.message;
  } catch (cause) {
    error.value =
      cause instanceof FetchError && typeof cause.data?.message === 'string'
        ? cause.data.message
        : 'Could not confirm the send. Check your Kindle library before trying again.';
  } finally {
    sending.value = false;
  }
}
</script>

<template>
  <button
    v-if="maxAttachmentBytes && supported.length"
    type="button"
    class="bd-btn line"
    @click="showForm"
  >
    <Icon name="lucide:send" class="text-lg" aria-hidden="true" />
    Send to Kindle
  </button>

  <ModalWindow v-if="open" :open="open" @close="open = sending">
    <section
      class="flex flex-col gap-4 w-full max-w-96"
      role="dialog"
      aria-modal="true"
      aria-label="Send to Kindle"
    >
      <h2 class="text-lg font-semibold">Send to Kindle</h2>
      <template v-if="confirmation">
        <p role="status">{{ confirmation }}</p>
        <button
          type="button"
          class="self-end px-3 py-2 rounded-md border border-(--contrast-border-color)"
          @click="open = false"
        >
          Done
        </button>
      </template>
      <form v-else class="flex flex-col gap-3" @submit.prevent="send">
        <label class="flex flex-col gap-1">
          Book file
          <select
            v-model="fileId"
            :disabled="sending"
            class="px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
          >
            <option v-for="file in supported" :key="file.id" :value="file.id">
              {{ file.format.toUpperCase() }}
            </option>
          </select>
        </label>
        <label class="flex flex-col gap-1">
          Kindle email
          <input
            v-model.trim="email"
            type="email"
            required
            maxlength="254"
            placeholder="name@kindle.com"
            :disabled="sending"
            class="px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
          />
        </label>
        <p class="text-sm">
          Sends from {{ senderAddress }}. Email attachment limit
          {{ maxAttachmentBytes / (1024 * 1024) }} MiB.
          <RouterLink to="/settings/connections" class="underline"
            >Kindle settings</RouterLink
          >
        </p>
        <p v-if="error" role="alert">{{ error }}</p>
        <div class="flex justify-end gap-2">
          <button
            type="button"
            :disabled="sending"
            class="px-3 py-2 rounded-md"
            @click="open = false"
          >
            Cancel
          </button>
          <button
            type="submit"
            :disabled="sending"
            class="px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--sub-alt-color) disabled:opacity-50"
          >
            {{ sending ? 'Sending…' : 'Send book' }}
          </button>
        </div>
      </form>
    </section>
  </ModalWindow>
</template>
