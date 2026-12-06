<script lang="ts">
type SavedSmtp = {
  host: string;
  port: number;
  from: string;
  username: string;
  maxAttachmentMiB: number;
  passwordSaved: boolean;
  needsPassword: boolean;
};

export type KindleSmtpStatus = {
  available: boolean;
  smtp: SavedSmtp | null;
  environmentAddress: string;
  activeSender: '' | 'gmail' | 'smtp';
  activeAddress: string;
};
</script>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue';
import { confirmDialog } from '~/composables/useConfirmDialog';
import { $fetch } from '~/utils/apiFetch';
import { extractFetchErrorMessage } from '~/utils/responseError';

defineOptions({ name: 'SettingsAdminKindleSmtp' });

const props = defineProps<{ status: KindleSmtpStatus }>();
const busy = defineModel<boolean>('busy', { required: true });
const emit = defineEmits<{ updated: [status: KindleSmtpStatus] }>();

const smtpUrl = '/api/settings/admin/kindle-smtp';
const gmailHost = 'smtp.gmail.com';
const initialForm = (saved: SavedSmtp | null) => ({
  host: saved?.host ?? '',
  port: saved?.port ?? 587,
  from: saved?.from ?? '',
  username: saved?.username ?? '',
  password: '',
  maxAttachmentMiB: saved?.maxAttachmentMiB ?? 17,
});
const form = reactive(initialForm(props.status.smtp));
const message = ref('');
const error = ref('');

const isGmail = computed(() => form.host.toLowerCase() === gmailHost);
const savedPassword = computed(() => {
  const saved = props.status.smtp;
  return !!(
    saved?.passwordSaved &&
    !saved.needsPassword &&
    saved.host === form.host.toLowerCase() &&
    saved.port === form.port &&
    saved.username === form.username
  );
});

function useGmailSettings() {
  form.host = gmailHost;
  form.port = 465;
  form.username ||= form.from;
}

function applySmtpStatus(status: KindleSmtpStatus) {
  Object.assign(form, initialForm(status.smtp));
  emit('updated', status);
}

async function save() {
  busy.value = true;
  message.value = '';
  error.value = '';
  try {
    const status = await $fetch<KindleSmtpStatus>(smtpUrl, {
      method: 'PUT',
      body: {
        ...form,
        password: isGmail.value
          ? form.password.replace(/\s/g, '')
          : form.password,
      },
    });
    applySmtpStatus(status);
    message.value = 'SMTP settings saved. Send to Kindle now uses this relay.';
  } catch (cause) {
    error.value =
      extractFetchErrorMessage(cause) || 'Could not save the SMTP settings.';
  } finally {
    busy.value = false;
  }
}

async function remove() {
  const confirmed = await confirmDialog({
    title: 'Remove saved SMTP relay?',
    message: 'The saved SMTP relay settings and password will be deleted.',
    confirmLabel: 'Remove SMTP',
    tone: 'danger',
  });
  if (!confirmed) return;
  busy.value = true;
  message.value = '';
  error.value = '';
  try {
    const status = await $fetch<KindleSmtpStatus>(smtpUrl, {
      method: 'DELETE',
    });
    applySmtpStatus(status);
    message.value = 'Saved SMTP relay removed.';
  } catch (cause) {
    error.value =
      extractFetchErrorMessage(cause) || 'Could not remove the SMTP relay.';
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <section
    class="flex min-w-0 flex-col gap-4"
    aria-labelledby="kindle-smtp-heading"
  >
    <div class="flex flex-wrap items-baseline justify-between gap-2">
      <h3 id="kindle-smtp-heading" class="text-lg font-semibold">SMTP relay</h3>
      <span v-if="status.smtp" class="text-sm">Saved in Delb</span>
      <span v-else-if="status.environmentAddress" class="text-sm"
        >Server configured</span
      >
    </div>
    <p v-if="status.environmentAddress" class="text-sm">
      The server provides an SMTP relay that sends from
      <strong class="break-all">{{ status.environmentAddress }}</strong
      >. Delb uses the relay saved here when one is set up.
    </p>
    <p v-if="status.smtp?.needsPassword" role="alert">
      Delb could not read the saved SMTP password. Enter the password again to
      use this relay.
    </p>
    <div class="rounded-lg border border-(--contrast-border-color) p-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h4 class="font-semibold">Gmail with an App Password</h4>
        <button
          v-if="status.available"
          type="button"
          :disabled="busy"
          class="rounded-md border border-(--contrast-border-color) px-3 py-1.5 text-sm hover:bg-(--sub-alt-color) disabled:opacity-50"
          @click="useGmailSettings"
        >
          Use Gmail settings
        </button>
      </div>
      <ol class="mt-2 flex list-decimal flex-col gap-1 pl-5 text-sm">
        <li>
          Turn on
          <a
            href="https://myaccount.google.com/signinoptions/two-step-verification"
            target="_blank"
            rel="noopener noreferrer"
            class="underline"
            >2-Step Verification</a
          >
          for the Gmail account that will send the books.
        </li>
        <li>
          Create an
          <a
            href="https://myaccount.google.com/apppasswords"
            target="_blank"
            rel="noopener noreferrer"
            class="underline"
            >App Password</a
          >
          named Delb.
        </li>
        <li>
          Use <code>smtp.gmail.com</code> on port <code>465</code>. Enter your
          Gmail address as both the sender and username, and paste the App
          Password.
        </li>
      </ol>
    </div>
    <p class="text-sm">
      For another provider, use its SMTP hostname, TLS port, and authorized
      sender address. If the relay requires sign-in, enter its username and
      password.
    </p>

    <p v-if="!status.available" role="alert">
      Set a <code>BETTER_AUTH_SECRET</code> of at least 32 characters on the
      server to save SMTP settings in Delb.
    </p>
    <form
      v-else
      id="kindle-smtp-form"
      class="flex flex-col gap-4"
      @submit.prevent="save"
    >
      <fieldset
        :disabled="busy"
        class="grid min-w-0 grid-cols-1 gap-3 sm:grid-cols-2"
      >
        <label for="kindle-smtp-host" class="flex min-w-0 flex-col gap-1">
          SMTP host
          <input
            id="kindle-smtp-host"
            v-model.trim="form.host"
            type="text"
            required
            maxlength="253"
            autocomplete="off"
            spellcheck="false"
            placeholder="smtp.example.invalid"
            class="min-w-0 rounded-md border border-(--contrast-border-color) bg-(--bg-color) px-3 py-2"
          />
        </label>
        <label for="kindle-smtp-port" class="flex min-w-0 flex-col gap-1">
          SMTP port
          <input
            id="kindle-smtp-port"
            v-model.number="form.port"
            type="number"
            required
            min="1"
            max="65535"
            aria-describedby="kindle-smtp-tls"
            class="min-w-0 rounded-md border border-(--contrast-border-color) bg-(--bg-color) px-3 py-2"
          />
          <span id="kindle-smtp-tls" class="text-sm">
            Port 465 uses implicit TLS. Other ports require STARTTLS.
          </span>
        </label>
        <label for="kindle-smtp-from" class="flex min-w-0 flex-col gap-1">
          Sender email
          <input
            id="kindle-smtp-from"
            v-model.trim="form.from"
            type="email"
            required
            maxlength="254"
            autocomplete="off"
            placeholder="books@example.invalid"
            class="min-w-0 rounded-md border border-(--contrast-border-color) bg-(--bg-color) px-3 py-2"
          />
        </label>
        <label for="kindle-smtp-limit" class="flex min-w-0 flex-col gap-1">
          Attachment limit (MiB)
          <input
            id="kindle-smtp-limit"
            v-model.number="form.maxAttachmentMiB"
            type="number"
            required
            min="1"
            max="34"
            aria-describedby="kindle-smtp-limit-hint"
            class="min-w-0 rounded-md border border-(--contrast-border-color) bg-(--bg-color) px-3 py-2"
          />
          <span id="kindle-smtp-limit-hint" class="text-sm"
            >Original book file size, before email encoding.</span
          >
        </label>
        <label for="kindle-smtp-username" class="flex min-w-0 flex-col gap-1">
          SMTP username
          <input
            id="kindle-smtp-username"
            v-model.trim="form.username"
            type="text"
            maxlength="256"
            :required="isGmail || !!form.password"
            autocomplete="off"
            spellcheck="false"
            class="min-w-0 rounded-md border border-(--contrast-border-color) bg-(--bg-color) px-3 py-2"
          />
          <span class="text-sm"
            >Leave empty if the relay allows sending without signing in.</span
          >
        </label>
        <label for="kindle-smtp-password" class="flex min-w-0 flex-col gap-1">
          SMTP password or App Password
          <input
            id="kindle-smtp-password"
            v-model="form.password"
            type="password"
            maxlength="512"
            :required="!!form.username && !savedPassword"
            :placeholder="savedPassword ? 'Saved' : undefined"
            autocomplete="new-password"
            class="min-w-0 rounded-md border border-(--contrast-border-color) bg-(--bg-color) px-3 py-2"
          />
          <span class="text-sm">
            {{
              savedPassword
                ? 'Leave empty to keep the encrypted password for this host, port, and username.'
                : 'Delb stores the password encrypted.'
            }}
          </span>
        </label>
      </fieldset>
    </form>
    <div v-if="status.available || status.smtp" class="flex flex-wrap gap-2">
      <button
        v-if="status.available"
        type="submit"
        form="kindle-smtp-form"
        :disabled="busy"
        class="rounded-md bg-(--sub-alt-color) px-3 py-2 font-semibold disabled:opacity-50"
      >
        Save and use SMTP
      </button>
      <button
        v-if="status.smtp"
        type="button"
        :disabled="busy"
        class="rounded-md border border-(--contrast-border-color) px-3 py-2 hover:bg-(--sub-alt-color) disabled:opacity-50"
        @click="remove"
      >
        Remove saved SMTP
      </button>
    </div>
    <p class="text-sm">
      Readers add the active sender to their Amazon approved list. They can copy
      the address from <strong>Settings → Connections → Kindle</strong>.
    </p>
    <p v-if="message" role="status">{{ message }}</p>
    <p v-if="error" role="alert">{{ error }}</p>
  </section>
</template>
