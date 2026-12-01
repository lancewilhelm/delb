<script setup lang="ts">
import { FetchError } from 'ofetch';
import { computed, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import SettingsUIGroup from '~/components/Settings/UI/SettingsUIGroup.vue';
import { $fetch } from '~/utils/apiFetch';
defineOptions({ name: 'SettingsAdminKindle' });

type GmailStatus = {
  available: boolean;
  connected: boolean;
  address: string;
  clientId: string;
  redirectUri: string;
  smtpConfigured: boolean;
};

const statusUrl = '/api/settings/admin/kindle-gmail';

const sendScope = 'https://www.googleapis.com/auth/gmail.send';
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

const route = useRoute();
const router = useRouter();
const status = ref<GmailStatus | null>(null);
const loadFailed = ref(false);
const address = ref('');
const clientId = ref('');
const clientSecret = ref('');
const busy = ref(false);
const message = ref('');
const error = ref('');
const copied = ref(false);
const heading = ref<HTMLElement | null>(null);
const outcome = ref<{ text: string; error: boolean } | null>(null);
const secretSaved = computed(
  () => !!status.value?.connected && clientId.value === status.value.clientId,
);

async function load() {
  try {
    status.value = await $fetch<GmailStatus>(statusUrl);
    address.value = status.value.address;
    clientId.value = status.value.clientId;
    loadFailed.value = false;
  } catch {
    loadFailed.value = true;
  }
}

onMounted(async () => {
  outcome.value = outcomes[String(route.query.gmail ?? '')] ?? null;
  if (outcome.value) {
    const { gmail: _, ...query } = route.query;
    void router.replace({ query });
  }
  await load();
  if (outcome.value) heading.value?.scrollIntoView({ block: 'start' });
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
  if (
    !confirm(
      'Disconnect Gmail? Readers can’t use Send to Kindle through this account until an admin connects Gmail again.',
    )
  )
    return;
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
    await load();
  } catch (cause) {
    error.value = failure(cause, 'Could not disconnect Gmail.');
  } finally {
    busy.value = false;
  }
}

async function copyRedirect() {
  if (!status.value) return;
  try {
    await navigator.clipboard.writeText(status.value.redirectUri);
    copied.value = true;
  } catch {
    error.value = 'Select and copy the redirect URI.';
  }
}
</script>

<template>
  <SettingsUIGroup
    title="Send to Kindle"
    icon="lucide:send"
    description="send readers’ books to their Kindles from one Gmail account"
  >
    <p v-if="loadFailed" role="alert">
      Delb could not read the Gmail connection.
    </p>
    <section
      v-else-if="status"
      class="flex flex-col gap-4 max-w-2xl"
      aria-labelledby="kindle-gmail-heading"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h3
          id="kindle-gmail-heading"
          ref="heading"
          class="text-lg font-semibold"
        >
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
      <p>
        Connect one Gmail account, and Delb sends every reader’s Kindle
        deliveries from it. Readers enter only their Kindle address, and Delb
        shows them this Gmail address to approve in Amazon. You create the
        Google sign-in yourself, so you need a free Google Cloud project. It
        takes about ten minutes.
      </p>
      <p v-if="status.smtpConfigured">
        This server also has an SMTP relay for Send to Kindle. While Gmail is
        connected, Delb sends through Gmail. If you disconnect Gmail, Delb uses
        the SMTP relay again.
      </p>

      <div
        role="note"
        aria-label="Before you connect"
        class="flex flex-col gap-2 p-4 rounded-lg border border-(--contrast-border-color) bg-(--sub-alt-color)"
      >
        <p class="font-semibold">Before you connect</p>
        <ul class="flex flex-col gap-1 list-disc pl-5">
          <li>
            Google’s <code>gmail.send</code> permission lets an app send any
            email as the account that you connect. Delb asks for that permission
            and nothing else, so it can’t read the account’s mail.
          </li>
          <li>
            Delb uses the account only to send books that readers choose to
            their own Kindle addresses.
          </li>
          <li>
            Every reader’s deliveries come from this one address. Use a Gmail
            account that you create just for Delb deliveries, not your personal
            account.
          </li>
          <li>
            A personal Gmail account can send about 500 emails a day. Each book
            that Delb sends counts as one email.
          </li>
          <li>
            Delb stores the client secret and the Gmail token encrypted on this
            server. Anyone who runs this server and holds its secret key could
            use them.
          </li>
          <li>
            To revoke access, select Disconnect Gmail here, or remove Delb on
            <a
              href="https://myaccount.google.com/connections"
              target="_blank"
              rel="noopener noreferrer"
              class="underline"
              >Google’s third-party apps and services page</a
            >
            while you are signed in to the connected account.
          </li>
          <li>Delb isn’t affiliated with Google or Amazon.</li>
        </ul>
      </div>
      <ol
        aria-label="Set up Gmail sending"
        class="flex flex-col gap-3 list-decimal pl-5"
      >
        <li>
          <a
            href="https://console.cloud.google.com/projectcreate"
            target="_blank"
            rel="noopener noreferrer"
            class="underline"
            >Create a Google Cloud project</a
          >. Any name works.
        </li>
        <li>
          In that project,
          <a
            href="https://console.cloud.google.com/apis/library/gmail.googleapis.com"
            target="_blank"
            rel="noopener noreferrer"
            class="underline"
            >enable the Gmail API</a
          >.
        </li>
        <li>
          Open
          <a
            href="https://console.cloud.google.com/auth/overview"
            target="_blank"
            rel="noopener noreferrer"
            class="underline"
            >Google Auth Platform</a
          >
          and set up the consent screen. Choose the user type
          <strong>External</strong>, and add the Gmail address that you will
          connect as a test user. While the app’s publishing status is
          <strong>Testing</strong>, Google ends the connection after 7 days. To
          keep it, select <strong>Publish app</strong> on the
          <a
            href="https://console.cloud.google.com/auth/audience"
            target="_blank"
            rel="noopener noreferrer"
            class="underline"
            >Audience page</a
          >
          so that the status is <strong>In production</strong>. Google then
          shows an “unverified app” warning when you connect. That is expected
          for an app that only this server uses. Select
          <strong>Advanced</strong> and continue.
        </li>
        <li>
          On the
          <a
            href="https://console.cloud.google.com/auth/scopes"
            target="_blank"
            rel="noopener noreferrer"
            class="underline"
            >Data access page</a
          >, add only this scope:
          <code class="break-all">{{ sendScope }}</code>
        </li>
        <li>
          On the
          <a
            href="https://console.cloud.google.com/auth/clients"
            target="_blank"
            rel="noopener noreferrer"
            class="underline"
            >Clients page</a
          >, create a client with the application type
          <strong>Web application</strong>. Under
          <strong>Authorized redirect URIs</strong>, add this exact address:
          <span class="flex flex-wrap items-center gap-2 mt-2">
            <code
              class="px-2 py-1 rounded bg-(--sub-alt-color) break-all"
              aria-label="Redirect URI"
              >{{ status.redirectUri }}</code
            >
            <button
              type="button"
              class="px-3 py-1 rounded-md border border-(--contrast-border-color)"
              @click="copyRedirect"
            >
              {{ copied ? 'Copied' : 'Copy' }}
            </button>
          </span>
        </li>
        <li>
          Copy the client ID and client secret into the form below. Enter the
          Gmail address of the account that you will sign in with, then select
          <strong>Connect Gmail</strong>. Sign in to Google with that same
          account. Gmail sends from the account that you sign in with.
        </li>
        <li>
          Ask each reader to add that Gmail address to the
          <strong>Approved Personal Document E-mail List</strong> in Amazon’s
          Personal Document Settings. Delb shows them the address under Settings
          → Connections → Kindle. See
          <a
            href="https://digprjsurvey.amazon.com/csad/help/node/GX9XLEVV8G4DB28H"
            target="_blank"
            rel="noopener noreferrer"
            class="underline"
            >Amazon’s instructions</a
          >.
        </li>
      </ol>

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
            class="max-w-96 px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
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
            class="max-w-xl px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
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
            :placeholder="secretSaved ? 'Saved' : 'GOCSPX-…'"
            :disabled="busy"
            class="max-w-96 px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
          />
          <span v-if="secretSaved" class="text-sm"
            >Saved. Leave it empty to keep the saved secret.</span
          >
        </label>
        <div class="flex flex-wrap gap-2">
          <button
            type="submit"
            :disabled="busy"
            class="px-3 py-2 rounded-md bg-(--sub-alt-color) disabled:opacity-50"
          >
            {{ status.connected ? 'Reconnect Gmail' : 'Connect Gmail' }}
          </button>
          <button
            v-if="status.connected"
            type="button"
            :disabled="busy"
            class="px-3 py-2 rounded-md border border-(--contrast-border-color) disabled:opacity-50"
            @click="disconnect"
          >
            Disconnect Gmail
          </button>
        </div>
      </form>
      <p v-if="message" role="status">{{ message }}</p>
      <p v-if="error" role="alert">{{ error }}</p>
    </section>
  </SettingsUIGroup>
</template>
