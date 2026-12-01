<script setup lang="ts">
import { onMounted, ref, watch } from 'vue';
import SettingsUIGroup from '~/components/Settings/UI/SettingsUIGroup.vue';
import { useUserSettingsStore } from '~/stores/userSettings';
import { $fetch } from '~/utils/apiFetch';

type KindleAvailability = {
  available: boolean;
  maxAttachmentBytes: number;
  sender: '' | 'gmail' | 'smtp';
  senderAddress: string;
};

const amazonSettings =
  'https://digprjsurvey.amazon.com/csad/help/node/GX9XLEVV8G4DB28H';

const userSettings = useUserSettingsStore();
const email = ref(userSettings.settings.kindleEmail);
const kindle = ref<KindleAvailability | null>(null);
const loadFailed = ref(false);
const saving = ref(false);
const error = ref('');
const saved = ref(false);
const copied = ref(false);

watch(
  () => userSettings.settings.kindleEmail,
  (address, previous) => {
    if (email.value === previous) email.value = address;
  },
);

async function load() {
  try {
    kindle.value = await $fetch<KindleAvailability>('/api/kindle');
    loadFailed.value = false;
  } catch {
    loadFailed.value = true;
  }
}

onMounted(load);

async function copySender() {
  if (!kindle.value) return;
  try {
    await navigator.clipboard.writeText(kindle.value.senderAddress);
    copied.value = true;
  } catch {
    error.value = 'Select and copy the sender address.';
  }
}

async function save() {
  error.value = '';
  saved.value = false;
  if (email.value && !email.value.toLowerCase().endsWith('@kindle.com')) {
    error.value = 'Enter your @kindle.com address.';
    return;
  }
  saving.value = true;
  try {
    await userSettings.saveKindleEmail(email.value);
    saved.value = true;
  } catch {
    error.value = 'Could not save the Kindle email. Try again.';
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <SettingsUIGroup title="Kindle" icon="lucide:book-open">
    <div class="flex flex-col gap-3 w-full">
      <p>
        <a href="/kindle" class="underline">Open the Kindle view</a>
      </p>
      <p v-if="loadFailed" role="alert">
        Delb could not check Send to Kindle availability.
      </p>
      <template v-else-if="kindle">
        <p v-if="kindle.available" class="flex flex-wrap items-center gap-2">
          <span>
            Approve <strong>{{ kindle.senderAddress }}</strong> in
            <a
              :href="amazonSettings"
              target="_blank"
              rel="noopener noreferrer"
              class="underline"
              >Amazon’s Personal Document Settings</a
            >. Delb sends your books from that address.
          </span>
          <button
            type="button"
            class="px-3 py-1 rounded-md border border-(--contrast-border-color)"
            @click="copySender"
          >
            {{ copied ? 'Copied' : 'Copy' }}
          </button>
        </p>
        <p v-else>Ask a Delb admin to set up Send to Kindle.</p>
        <form class="flex flex-col gap-3" @submit.prevent="save">
          <p>
            Find your Kindle address in Amazon’s Personal Document Settings.
          </p>
          <label class="flex flex-col gap-1">
            Kindle email
            <input
              v-model.trim="email"
              type="email"
              maxlength="254"
              placeholder="name@kindle.com"
              :disabled="saving"
              class="max-w-96 px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
              @input="saved = false"
            />
          </label>
          <button
            type="submit"
            :disabled="saving"
            class="self-start px-3 py-2 rounded-md bg-(--sub-alt-color) disabled:opacity-50"
          >
            {{ saving ? 'Saving…' : 'Save Kindle email' }}
          </button>
          <p v-if="saved" role="status">Kindle email saved.</p>
          <p v-if="error" role="alert">{{ error }}</p>
        </form>
      </template>
    </div>
  </SettingsUIGroup>
</template>
