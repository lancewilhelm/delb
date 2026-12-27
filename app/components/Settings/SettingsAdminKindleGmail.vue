<script lang="ts">
export type KindleGmailStatus = {
  available: boolean;
  connected: boolean;
  address: string;
  clientId: string;
  redirectUri: string;
};
</script>

<script setup lang="ts">
import { FetchError } from 'ofetch';
import { computed, onMounted, ref, watch } from 'vue';
import { confirmDialog } from '~/composables/useConfirmDialog';
import { $fetch } from '~/utils/apiFetch';
defineOptions({ name: 'SettingsAdminKindleGmail' });

const props = defineProps<{
  status: KindleGmailStatus;
  callback: string;
  refreshStatus: () => Promise<void>;
}>();
const busy = defineModel<boolean>('busy', { required: true });
const emit = defineEmits<{ callbackShown: [] }>();

const statusUrl = '/api/settings/admin/kindle-gmail';

const outcomes: Record<string, { text: string; error: boolean }> = {
  connected: { text: 'Gmail is connected.', error: false },
  denied: {
    text: 'Google did not grant access. Connect again and allow Delb to send email.',
    error: true,
  },
  scope: {
    text: 'Google granted more than permission to send email, so Delb refused the connection and asked Google to revoke it. Remove every scope except gmail.send from your Google Cloud project, then connect again.',
    error: true,
  },
  expired: {
    text: 'The Google sign-in expired or was already used. Connect again.',
    error: true,
  },
  failed: {
    text: 'Google did not complete the sign-in. Check the client ID, client secret, and redirect URI, then connect again.',
    error: true,
  },
};

const address = ref(props.status.address);
const clientId = ref(props.status.clientId);
const clientSecret = ref('');
const message = ref('');
const error = ref('');
const copied = ref(false);
const heading = ref<HTMLElement | null>(null);
const outcome = ref(
  Object.hasOwn(outcomes, props.callback) ? outcomes[props.callback] : null,
);
const secretSaved = computed(
  () => props.status.connected && clientId.value === props.status.clientId,
);

watch(
  () => props.status,
  ({ address: savedAddress, clientId: savedClientId }) => {
    address.value = savedAddress;
    clientId.value = savedClientId;
  },
);

onMounted(() => {
  if (outcome.value) {
    heading.value?.scrollIntoView({ block: 'start' });
    emit('callbackShown');
  }
});

function failure(cause: unknown, fallback: string) {
  return cause instanceof FetchError && typeof cause.data?.message === 'string'
    ? `${cause.data.message}.`
    : fallback;
}

async function connect() {
  busy.value = true;
  outcome.value = null;
  message.value = '';
  error.value = '';
  try {
    const started = await $fetch<{ url: string }>(statusUrl, {
      method: 'POST',
      body: {
        address: address.value,
        clientId: clientId.value,
        clientSecret: clientSecret.value,
      },
    });
    window.location.assign(started.url);
  } catch (cause) {
    error.value = failure(cause, 'Could not start the Google sign-in.');
    busy.value = false;
  }
}

async function disconnect() {
  const confirmed = await confirmDialog({
    title: 'Disconnect Gmail?',
    message:
      'Readers can’t use Send to Kindle through this account until an admin connects Gmail again.',
    confirmLabel: 'Disconnect Gmail',
    tone: 'danger',
  });
  if (!confirmed) return;
  busy.value = true;
  outcome.value = null;
  message.value = '';
  error.value = '';
  try {
    const result = await $fetch<{ revoked: boolean }>(statusUrl, {
      method: 'DELETE',
    });
    clientSecret.value = '';
    message.value = result.revoked
      ? 'Gmail is disconnected, and Google revoked Delb’s access.'
      : 'Gmail is disconnected. Google did not confirm the revoke, so remove Delb on Google’s third-party access page.';
    await props.refreshStatus();
  } catch (cause) {
    error.value = failure(cause, 'Could not disconnect Gmail.');
  } finally {
    busy.value = false;
  }
}

async function copyRedirect() {
  try {
    await navigator.clipboard.writeText(props.status.redirectUri);
    copied.value = true;
  } catch {
    error.value = 'Select and copy the redirect URI.';
  }
}
</script>

<template>
  <section
    class="flex flex-col gap-4 max-w-2xl"
    aria-labelledby="kindle-gmail-heading"
  >
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 id="kindle-gmail-heading" ref="heading" class="text-lg font-semibold">
        Send from Gmail
      </h3>
      <p role="status" class="text-sm">
        <template v-if="status.connected">
          Connected as <strong>{{ status.address }}</strong>
        </template>
        <template v-else>Not connected</template>
      </p>
    </div>
    <p
      v-if="outcome"
      :role="outcome.error ? 'alert' : 'status'"
      class="p-3 rounded-lg border border-(--contrast-border-color)"
    >
      {{ outcome.text }}
    </p>

    <p role="note">
      Google’s permission lets Delb send any email as this account, so use one
      that you create only for Delb.
      <a
        href="https://github.com/lancewilhelm/delb/blob/main/docs/using/reading.md#set-up-gmail-sending-admins"
        target="_blank"
        rel="noopener noreferrer"
        class="underline"
        >Gmail setup guide</a
      >
    </p>
    <div class="flex flex-col gap-1">
      <span>Authorized redirect URI</span>
      <span class="flex flex-wrap items-center gap-2">
        <code
          class="px-2 py-1 rounded bg-(--sub-alt-color) break-all"
          aria-label="Redirect URI"
          >{{ status.redirectUri }}</code
        >
        <button
          type="button"
          class="ui-btn ui-btn--secondary ui-btn--sm"
          @click="copyRedirect"
        >
          {{ copied ? 'Copied' : 'Copy' }}
        </button>
      </span>
    </div>

    <p v-if="!status.available" role="alert">
      This Delb server can’t store Gmail credentials until its host sets a
      BETTER_AUTH_SECRET of at least 32 characters.
    </p>
    <form v-else class="flex flex-col gap-3" @submit.prevent="connect">
      <p v-if="status.connected">
        Disconnect Gmail before changing the Gmail address or client ID.
      </p>
      <label class="flex flex-col gap-1">
        Gmail address
        <input
          v-model.trim="address"
          type="email"
          required
          maxlength="254"
          autocomplete="email"
          placeholder="delb-books@gmail.com"
          :readonly="status.connected"
          :disabled="busy"
          class="ui-input max-w-96"
        />
      </label>
      <label class="flex flex-col gap-1">
        Client ID
        <input
          v-model.trim="clientId"
          required
          maxlength="256"
          autocomplete="off"
          spellcheck="false"
          placeholder="1234-abc.apps.googleusercontent.com"
          :readonly="status.connected"
          :disabled="busy"
          class="ui-input max-w-xl"
        />
      </label>
      <label class="flex flex-col gap-1">
        Client secret
        <input
          v-model.trim="clientSecret"
          type="password"
          :required="!secretSaved"
          maxlength="256"
          autocomplete="off"
          :placeholder="secretSaved ? 'Saved (blank keeps it)' : 'GOCSPX-…'"
          :disabled="busy"
          class="ui-input max-w-96"
        />
      </label>
      <div class="flex flex-wrap gap-2">
        <button type="submit" :disabled="busy" class="ui-btn ui-btn--primary">
          {{ status.connected ? 'Reconnect Gmail' : 'Connect Gmail' }}
        </button>
        <button
          v-if="status.connected"
          type="button"
          :disabled="busy"
          class="ui-btn ui-btn--secondary"
          @click="disconnect"
        >
          Disconnect Gmail
        </button>
      </div>
    </form>
    <p v-if="message" role="status">{{ message }}</p>
    <p v-if="error" role="alert">{{ error }}</p>
  </section>
</template>
