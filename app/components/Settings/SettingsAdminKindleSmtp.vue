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
      The server's own relay sends from
      <strong class="break-all">{{ status.environmentAddress }}</strong
      >. Settings saved here replace it.
    </p>
    <p v-if="status.smtp?.needsPassword" role="alert">
      Delb could not read the saved SMTP password. Enter the password again to
      use this relay.
    </p>
    <div
      v-if="status.available"
      class="flex flex-wrap items-center gap-x-4 gap-y-2"
    >
      <button
        type="button"
        :disabled="busy"
        class="ui-btn ui-btn--secondary ui-btn--sm"
        @click="useGmailSettings"
      >
        Use Gmail settings
      </button>
      <a
        href="https://myaccount.google.com/apppasswords"
        target="_blank"
        rel="noopener noreferrer"
        class="text-sm underline"
        >Create a Google App Password</a
      >
    </div>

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
            class="ui-input min-w-0"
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
            class="ui-input min-w-0"
          />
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
            class="ui-input min-w-0"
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
            class="ui-input min-w-0"
          />
        </label>
        <label for="kindle-smtp-username" class="flex min-w-0 flex-col gap-1">
          SMTP username{{ isGmail ? '' : ' (optional)' }}
          <input
            id="kindle-smtp-username"
            v-model.trim="form.username"
            type="text"
            maxlength="256"
            :required="isGmail || !!form.password"
            autocomplete="off"
            spellcheck="false"
            class="ui-input min-w-0"
          />
        </label>
        <label for="kindle-smtp-password" class="flex min-w-0 flex-col gap-1">
          SMTP password or App Password
          <input
            id="kindle-smtp-password"
            v-model="form.password"
            type="password"
            maxlength="512"
            :required="!!form.username && !savedPassword"
            :placeholder="savedPassword ? 'Saved (blank keeps it)' : undefined"
            autocomplete="new-password"
            class="ui-input min-w-0"
          />
        </label>
      </fieldset>
    </form>
    <div v-if="status.available || status.smtp" class="flex flex-wrap gap-2">
      <button
        v-if="status.available"
        type="submit"
        form="kindle-smtp-form"
        :disabled="busy"
        class="ui-btn ui-btn--primary"
      >
        Save and use SMTP
      </button>
      <button
        v-if="status.smtp"
        type="button"
        :disabled="busy"
        class="ui-btn ui-btn--secondary"
        @click="remove"
      >
        Remove saved SMTP
      </button>
    </div>
    <p v-if="message" role="status">{{ message }}</p>
    <p v-if="error" role="alert">{{ error }}</p>
  </section>
</template>
