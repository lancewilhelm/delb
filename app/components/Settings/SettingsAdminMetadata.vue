<script setup lang="ts">
import { useAuth } from '~/composables/useAuth';
import { useGlobalSettingsStore } from '~/stores/globalSettings';
import { $fetch } from '~/utils/apiFetch';
import { extractFetchErrorMessage } from '~/utils/responseError';
import { computed, reactive } from 'vue';
import SettingsUIGroup from '~/components/Settings/UI/SettingsUIGroup.vue';
defineOptions({ name: 'SettingsAdminMetadata' });

const { isAdmin } = useAuth();
const globalSettingsStore = useGlobalSettingsStore();

const providerOptions = [
  { value: 'googleBooks', label: 'Google Books' },
  { value: 'hardcover', label: 'Hardcover' },
] as const;

const provider = computed({
  get: () => globalSettingsStore.settings.metadataProvider ?? 'googleBooks',
  set: async (v: 'googleBooks' | 'hardcover') => {
    await globalSettingsStore.updateSettings({ metadataProvider: v });
  },
});

type CredentialResponse = { success?: boolean; data?: { cleared?: boolean } };

const hardcover = createCredentialForm({
  submit: (token) =>
    $fetch<CredentialResponse>('/api/settings/admin/hardcover-token', {
      method: 'PUT',
      body: { token },
    }),
  permissionError: 'You must be an admin to update Hardcover settings.',
  failureMessage: 'Failed to update Hardcover token.',
  clearedMessage: 'Hardcover token cleared.',
  updatedMessage: 'Hardcover token updated.',
});

const googleBooks = createCredentialForm({
  submit: (apiKey) =>
    $fetch<CredentialResponse>('/api/settings/admin/google-books-api-key', {
      method: 'PUT',
      body: { apiKey },
    }),
  permissionError: 'You must be an admin to update Google Books settings.',
  failureMessage: 'Failed to update Google Books API key.',
  clearedMessage: 'Google Books API key cleared.',
  updatedMessage: 'Google Books API key updated.',
});

function createCredentialForm({
  submit,
  permissionError,
  failureMessage,
  clearedMessage,
  updatedMessage,
}: {
  submit: (input: string) => Promise<CredentialResponse>;
  permissionError: string;
  failureMessage: string;
  clearedMessage: string;
  updatedMessage: string;
}) {
  const form = reactive({
    input: '',
    saving: false,
    error: '',
    ok: '',
    save,
    clear,
  });

  async function save(): Promise<void> {
    form.error = '';
    form.ok = '';

    if (!isAdmin.value) {
      form.error = permissionError;
      return;
    }

    form.saving = true;
    try {
      const response = await submit(form.input);
      await globalSettingsStore.pullLatest();

      form.input = '';
      form.ok = response?.data?.cleared ? clearedMessage : updatedMessage;
    } catch (error) {
      form.error = extractFetchErrorMessage(error) || failureMessage;
    } finally {
      form.saving = false;
    }
  }

  async function clear(): Promise<void> {
    form.input = '';
    await save();
  }

  return form;
}
</script>

<template>
  <SettingsUIGroup
    title="Metadata Providers"
    icon="lucide:book-open"
    description="configure external metadata sources (Hardcover, Google Books, etc.)"
  >
    <div class="flex flex-col gap-4">
      <div class="flex flex-col gap-2">
        <div class="text-sm font-semibold">Default provider</div>

        <select
          v-model="provider"
          class="w-full p-2 border border-(--contrast-border-color) rounded-lg"
          :disabled="!isAdmin"
        >
          <option
            v-for="opt in providerOptions"
            :key="opt.value"
            :value="opt.value"
          >
            {{ opt.label }}
          </option>
        </select>

        <div class="text-xs opacity-70">
          This selects which provider the UI should prefer by default. (Actual
          usage depends on the metadata search modal implementation.)
        </div>
      </div>

      <div class="border-t border-(--contrast-border-color) pt-4">
        <div class="flex flex-col gap-2">
          <div class="text-sm font-semibold">Hardcover API token</div>

          <div class="text-xs opacity-70">
            Enter your Hardcover bearer token. You can paste either the raw
            token or
            <span class="font-mono">Bearer &lt;token&gt;</span>. The token is
            stored server-side and is never returned to the client.
          </div>

          <input
            v-model="hardcover.input"
            type="password"
            autocomplete="off"
            spellcheck="false"
            placeholder="Hardcover token (stored server-side)"
            class="w-full p-2 border border-(--contrast-border-color) rounded-lg"
            :disabled="!isAdmin || hardcover.saving"
            @keyup.enter="hardcover.save"
          />

          <div class="flex items-center justify-between gap-3">
            <div class="flex gap-1 text-xs opacity-70 min-w-0">
              <span class="font-semibold">Status:</span>
              <span
                v-if="globalSettingsStore.capabilities?.hardcoverAvailable"
                class="opacity-80"
              >
                configured
              </span>
              <span v-else class="opacity-60">not configured</span>
            </div>

            <div class="flex items-center gap-2 shrink-0">
              <button
                type="button"
                class="px-3 py-2 rounded-lg bg-(--main-color) text-(--contrast-inverse-color) disabled:opacity-50 disabled:cursor-not-allowed"
                :disabled="!isAdmin || hardcover.saving"
                @click="hardcover.save"
              >
                {{ hardcover.saving ? 'saving...' : 'save' }}
              </button>

              <button
                type="button"
                class="px-3 py-2 rounded-lg border border-(--contrast-border-color) disabled:opacity-50 disabled:cursor-not-allowed"
                :disabled="!isAdmin || hardcover.saving"
                @click="hardcover.clear"
              >
                clear
              </button>
            </div>
          </div>

          <div
            v-if="hardcover.error"
            class="text-sm text-(--contrast-error-color)"
          >
            {{ hardcover.error }}
          </div>
          <div v-else-if="hardcover.ok" class="text-sm opacity-80">
            {{ hardcover.ok }}
          </div>

          <div class="mt-2 text-xs opacity-70">
            <div class="font-semibold">Security note</div>
            <div>
              This token is stored server-side and is never included in
              <span class="font-mono">/api/settings</span> responses. The client
              only receives a non-secret capability flag indicating whether
              Hardcover is available.
            </div>
          </div>
        </div>
      </div>

      <div class="border-t border-(--contrast-border-color) pt-4">
        <div class="flex flex-col gap-2">
          <div class="text-sm font-semibold">Google Books API key</div>

          <div class="text-xs opacity-70">
            Optional Google Cloud API key with the Books API enabled.
            Unauthenticated Google Books requests share an anonymous quota that
            can fail with HTTP 429 errors. The API key is stored server-side and
            is never returned to the client.
          </div>

          <input
            v-model="googleBooks.input"
            type="password"
            autocomplete="off"
            spellcheck="false"
            placeholder="Google Books API key (stored server-side)"
            class="w-full p-2 border border-(--contrast-border-color) rounded-lg"
            :disabled="!isAdmin || googleBooks.saving"
            @keyup.enter="googleBooks.save"
          />

          <div class="flex items-center justify-between gap-3">
            <div class="flex gap-1 text-xs opacity-70 min-w-0">
              <span class="font-semibold">Status:</span>
              <span
                v-if="
                  globalSettingsStore.capabilities?.googleBooksApiKeyConfigured
                "
                class="opacity-80"
              >
                configured
              </span>
              <span v-else class="opacity-60">not configured</span>
            </div>

            <div class="flex items-center gap-2 shrink-0">
              <button
                type="button"
                class="px-3 py-2 rounded-lg bg-(--main-color) text-(--contrast-inverse-color) disabled:opacity-50 disabled:cursor-not-allowed"
                :disabled="!isAdmin || googleBooks.saving"
                @click="googleBooks.save"
              >
                {{ googleBooks.saving ? 'saving...' : 'save' }}
              </button>

              <button
                type="button"
                class="px-3 py-2 rounded-lg border border-(--contrast-border-color) disabled:opacity-50 disabled:cursor-not-allowed"
                :disabled="!isAdmin || googleBooks.saving"
                @click="googleBooks.clear"
              >
                clear
              </button>
            </div>
          </div>

          <div
            v-if="googleBooks.error"
            class="text-sm text-(--contrast-error-color)"
          >
            {{ googleBooks.error }}
          </div>
          <div v-else-if="googleBooks.ok" class="text-sm opacity-80">
            {{ googleBooks.ok }}
          </div>

          <div class="mt-2 text-xs opacity-70">
            <div class="font-semibold">Security note</div>
            <div>
              This API key is stored server-side and is never included in
              <span class="font-mono">/api/settings</span> responses. The client
              only receives a non-secret capability flag indicating whether a
              Google Books API key is configured.
            </div>
          </div>
        </div>
      </div>
    </div>
  </SettingsUIGroup>
</template>
