<script setup lang="ts">
import { FetchError } from 'ofetch';
import { onMounted, ref } from 'vue';
import SettingsUIGroup from '~/components/Settings/UI/SettingsUIGroup.vue';
import { confirmDialog } from '~/composables/useConfirmDialog';
import { $fetch } from '~/utils/apiFetch';

type Connection = {
  id: string;
  name: string;
  username: string;
  createdAt: string;
};

type ListedConnection = Connection & { lastUsedAt: string | null };
type CreatedConnection = Connection & { password: string };
type CopyField = 'catalog URL' | 'sync server URL' | 'username' | 'password';

const connectionURLs = [
  {
    id: 'reader-catalog-url',
    label: 'OPDS catalog URL',
    field: 'catalog URL',
    url: `${window.location.origin}/opds`,
  },
  {
    id: 'reader-sync-url',
    label: 'KOReader sync server URL',
    field: 'sync server URL',
    url: `${window.location.origin}/api/kosync`,
  },
] satisfies { id: string; label: string; field: CopyField; url: string }[];
const connections = ref<ListedConnection[]>([]);
const name = ref('');
const username = ref('');
const created = ref<CreatedConnection | null>(null);
const busy = ref(true);
const error = ref('');
const copied = ref<CopyField | null>(null);

async function create() {
  busy.value = true;
  error.value = '';
  copied.value = null;
  try {
    const connection = await $fetch<CreatedConnection>(
      '/api/reader-connections',
      {
        method: 'POST',
        body: {
          name: name.value,
          ...(username.value ? { username: username.value } : {}),
        },
      },
    );
    const { id, name: label, username: handle, createdAt } = connection;
    connections.value.unshift({
      id,
      name: label,
      username: handle,
      createdAt,
      lastUsedAt: null,
    });
    created.value = connection;
    name.value = '';
    username.value = '';
  } catch (cause) {
    error.value =
      cause instanceof FetchError && cause.status === 409
        ? 'That username is already in use. Try another or leave it blank.'
        : 'Could not create the e-reader connection.';
  } finally {
    busy.value = false;
  }
}

async function revoke(connection: Connection) {
  const confirmed = await confirmDialog({
    title: 'Revoke e-reader connection?',
    message: `${connection.name} will lose access to OPDS and KOReader Progress Sync.`,
    confirmLabel: 'Revoke connection',
    tone: 'danger',
  });
  if (!confirmed) return;
  busy.value = true;
  error.value = '';
  try {
    await $fetch('/api/reader-connections', {
      method: 'DELETE',
      body: { id: connection.id },
    });
    connections.value = connections.value.filter(
      ({ id }) => id !== connection.id,
    );
    if (created.value?.id === connection.id) created.value = null;
  } catch {
    error.value = 'Could not revoke the e-reader connection.';
  } finally {
    busy.value = false;
  }
}

async function copy(field: CopyField, value: string) {
  error.value = '';
  try {
    await navigator.clipboard.writeText(value);
    copied.value = field;
  } catch {
    copied.value = null;
    error.value = `Select and copy the ${field} from its field.`;
  }
}

onMounted(async () => {
  try {
    connections.value = await $fetch<ListedConnection[]>(
      '/api/reader-connections',
    );
  } catch {
    error.value = 'Could not load e-reader connections.';
  } finally {
    busy.value = false;
  }
});
</script>

<template>
  <SettingsUIGroup title="E-reader connections" icon="lucide:book-open">
    <div class="flex w-full min-w-0 max-w-2xl flex-col gap-4">
      <p>
        Use the same e-reader username and password for the OPDS catalog and
        KOReader Progress Sync.
      </p>
      <div
        v-for="connectionURL in connectionURLs"
        :key="connectionURL.id"
        class="flex flex-col gap-1 text-sm"
      >
        <label :for="connectionURL.id">{{ connectionURL.label }}</label>
        <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
          <input
            :id="connectionURL.id"
            :value="connectionURL.url"
            readonly
            class="ui-input min-w-0 flex-1 font-mono text-xs"
          />
          <button
            type="button"
            class="ui-btn ui-btn--secondary ui-btn--sm shrink-0 self-start sm:self-auto"
            :aria-label="`${copied === connectionURL.field ? 'Copied' : 'Copy'} ${connectionURL.label}`"
            @click="copy(connectionURL.field, connectionURL.url)"
          >
            {{ copied === connectionURL.field ? 'Copied' : 'Copy URL' }}
          </button>
        </div>
      </div>

      <form class="flex flex-col gap-3" @submit.prevent="create">
        <label class="flex flex-col gap-1 text-sm">
          E-reader name
          <input
            v-model="name"
            maxlength="80"
            required
            class="ui-input min-w-0 max-w-96"
          />
        </label>
        <label class="flex flex-col gap-1 text-sm">
          Username (optional)
          <input
            v-model="username"
            autocomplete="off"
            autocapitalize="none"
            spellcheck="false"
            minlength="3"
            maxlength="64"
            pattern="[a-z0-9._\-]{3,64}"
            aria-describedby="reader-username-hint"
            class="ui-input min-w-0 max-w-96"
          />
        </label>
        <p id="reader-username-hint" class="text-xs text-(--ui-muted)">
          Use 3–64 lowercase letters, digits, periods, underscores, or hyphens.
          Leave blank to generate a username.
        </p>
        <button
          type="submit"
          :disabled="busy || !name.trim() || !!created"
          class="ui-btn ui-btn--primary self-start"
        >
          Create e-reader connection
        </button>
      </form>

      <div
        v-if="created"
        role="region"
        aria-label="New e-reader credentials"
        class="flex min-w-0 flex-col gap-3 rounded-lg border border-(--ui-edge-soft) bg-(--ui-well) p-3 sm:p-4"
      >
        <p role="status" class="text-sm">
          Copy the password now. Delb shows it only once.
        </p>
        <div class="flex flex-col gap-1 text-sm">
          <label for="reader-created-username">Username</label>
          <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
            <input
              id="reader-created-username"
              :value="created.username"
              readonly
              class="ui-input min-w-0 flex-1 font-mono text-xs"
            />
            <button
              type="button"
              class="ui-btn ui-btn--secondary ui-btn--sm shrink-0 self-start sm:self-auto"
              @click="copy('username', created.username)"
            >
              {{ copied === 'username' ? 'Copied' : 'Copy username' }}
            </button>
          </div>
        </div>
        <div class="flex flex-col gap-1 text-sm">
          <label for="reader-created-password">Password</label>
          <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
            <input
              id="reader-created-password"
              :value="created.password"
              readonly
              class="ui-input min-w-0 flex-1 font-mono text-xs"
            />
            <button
              type="button"
              class="ui-btn ui-btn--secondary ui-btn--sm shrink-0 self-start sm:self-auto"
              @click="copy('password', created.password)"
            >
              {{ copied === 'password' ? 'Copied' : 'Copy password' }}
            </button>
          </div>
        </div>
        <button
          type="button"
          class="ui-btn ui-btn--quiet ui-btn--sm self-start"
          @click="created = null"
        >
          Done
        </button>
      </div>

      <p v-if="error" role="alert" class="text-sm text-(--ui-error-ink)">
        {{ error }}
      </p>

      <div
        v-for="connection in connections"
        :key="connection.id"
        class="flex flex-wrap items-center justify-between gap-2 border-t border-(--ui-rule) pt-3"
      >
        <div class="min-w-0 wrap-anywhere">
          <strong>{{ connection.name }}</strong>
          <p class="text-sm text-(--ui-muted)">{{ connection.username }}</p>
          <p class="text-sm text-(--ui-muted)">
            Created {{ new Date(connection.createdAt).toLocaleDateString() }} ·
            Last used
            {{
              connection.lastUsedAt
                ? new Date(connection.lastUsedAt).toLocaleDateString()
                : 'never'
            }}
          </p>
        </div>
        <button
          type="button"
          :aria-label="`Revoke ${connection.name}`"
          :disabled="busy"
          class="ui-btn ui-btn--secondary ui-btn--sm"
          @click="revoke(connection)"
        >
          Revoke
        </button>
      </div>
    </div>
  </SettingsUIGroup>
</template>
