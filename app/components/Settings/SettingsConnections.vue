<script setup lang="ts">
import { $fetch } from '~/utils/apiFetch';
import { onMounted, ref } from 'vue';
import { confirmDialog } from '~/composables/useConfirmDialog';
import SettingsReaderConnections from '~/components/Settings/SettingsReaderConnections.vue';
import SettingsKindle from '~/components/Settings/SettingsKindle.vue';
import SettingsUIGroup from '~/components/Settings/UI/SettingsUIGroup.vue';
import UiCheckbox from '~/components/ui/UiCheckbox.vue';
type Connection = {
  id: string;
  name: string;
  canWrite: boolean;
  canEditMetadata: boolean;
  canReadText: boolean;
  createdAt: string;
  expiresAt: string;
};
const serverURL = `${window.location.origin}/api/mcp`;
const connections = ref<Connection[]>([]);
const name = ref('Hermes');
const canWrite = ref(false);
const canEditMetadata = ref(false);
const canReadText = ref(false);
const token = ref('');
const error = ref('');
const busy = ref(false);
const copied = ref<'server URL' | 'token' | null>(null);

async function refresh() {
  connections.value = await $fetch<Connection[]>('/api/mcp-connections');
}
async function create() {
  busy.value = true;
  error.value = '';
  token.value = '';
  copied.value = null;
  try {
    const created = await $fetch<Connection & { token: string }>(
      '/api/mcp-connections',
      {
        method: 'POST',
        body: {
          name: name.value,
          canWrite: canWrite.value,
          canEditMetadata: canEditMetadata.value,
          canReadText: canReadText.value,
        },
      },
    );
    token.value = created.token;
    await refresh().catch(() => {
      error.value =
        'Connection created, but the list could not be refreshed. Copy the token before reloading.';
    });
  } catch {
    error.value =
      'Could not create the connection. Check its name and try again.';
  } finally {
    busy.value = false;
  }
}
async function changePermission(
  connection: Connection,
  permission: 'canEditMetadata' | 'canReadText',
  next: boolean,
) {
  const previous = connection[permission];
  connection[permission] = next;
  busy.value = true;
  error.value = '';
  try {
    await $fetch('/api/mcp-connections', {
      method: 'PATCH',
      body: { id: connection.id, [permission]: next },
    });
  } catch {
    connection[permission] = previous;
    error.value = 'Could not change the permission.';
  } finally {
    busy.value = false;
  }
}
async function revoke(id: string) {
  const confirmed = await confirmDialog({
    title: 'Revoke connection?',
    message: 'The connected agent will lose access to your library.',
    confirmLabel: 'Revoke connection',
    tone: 'danger',
  });
  if (!confirmed) return;
  busy.value = true;
  error.value = '';
  try {
    await $fetch('/api/mcp-connections', { method: 'DELETE', body: { id } });
    connections.value = connections.value.filter(
      (connection) => connection.id !== id,
    );
  } catch {
    error.value = 'Could not revoke the connection.';
  } finally {
    busy.value = false;
  }
}
async function copy(field: 'server URL' | 'token', value: string) {
  error.value = '';
  try {
    await navigator.clipboard.writeText(value);
    copied.value = field;
  } catch {
    copied.value = null;
    error.value = `Select and copy the ${field} from its field.`;
  }
}
onMounted(() => {
  refresh().catch(() => {
    error.value = 'Could not load connections.';
  });
});
</script>

<template>
  <div class="w-full">
    <SettingsKindle />
    <SettingsReaderConnections />
    <SettingsUIGroup title="MCP connections" icon="lucide:plug">
      <div class="flex flex-col gap-4 max-w-2xl">
        <p>
          Connect an agent to the books you can access. Each connection has its
          own token and expires after one year.
        </p>
        <div class="flex flex-col gap-1 text-sm">
          <label for="mcp-server-url">MCP server URL</label>
          <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
            <input
              id="mcp-server-url"
              :value="serverURL"
              readonly
              aria-describedby="mcp-server-url-hint"
              class="ui-input min-w-0 flex-1 font-mono text-xs"
            />
            <button
              type="button"
              class="ui-btn ui-btn--secondary ui-btn--sm shrink-0 self-start sm:self-auto"
              :aria-label="`${copied === 'server URL' ? 'Copied' : 'Copy'} MCP server URL`"
              @click="copy('server URL', serverURL)"
            >
              {{ copied === 'server URL' ? 'Copied' : 'Copy URL' }}
            </button>
          </div>
          <p id="mcp-server-url-hint" class="text-xs text-(--ui-muted)">
            Add this URL to your agent as a Streamable HTTP server, and send the
            token as an <code>Authorization: Bearer</code> header. Your agent's
            machine must be able to reach this address. Agents that only support
            OAuth sign-in cannot connect.
            <a
              href="https://github.com/lancewilhelm/delb/blob/main/docs/using/connect-an-agent.md"
              target="_blank"
              rel="noopener noreferrer"
              class="underline"
              >Setup guide</a
            >
          </p>
        </div>
        <label class="flex flex-col gap-1 text-sm"
          >Connection name
          <input v-model="name" maxlength="80" class="ui-input max-w-96" />
        </label>
        <UiCheckbox
          v-model="canWrite"
          label="Allow changes to my reading status, TBR notes, and personal shelves"
        />
        <UiCheckbox
          v-model="canEditMetadata"
          label="Allow editing shared book metadata when my role permits it"
        />
        <UiCheckbox v-model="canReadText">
          Allow reading the text of my EPUB books
          <span class="block text-xs text-(--ui-muted)">
            The passages that the agent reads go to the AI service it uses.
          </span>
        </UiCheckbox>
        <button
          type="button"
          :disabled="busy || !name.trim()"
          class="ui-btn ui-btn--primary self-start"
          @click="create"
        >
          Create connection
        </button>
        <div
          v-if="token"
          class="flex flex-col gap-2.5 p-4 rounded-lg border border-(--ui-edge-soft) bg-(--ui-well)"
        >
          <p class="text-sm">
            Copy this token now. Delb cannot show it again. Store it in your
            agent's secrets.
          </p>
          <textarea
            :value="token"
            readonly
            rows="3"
            aria-label="Connection token"
            class="ui-textarea break-all font-mono text-xs"
          />
          <div class="flex gap-2">
            <button
              type="button"
              class="ui-btn ui-btn--secondary ui-btn--sm"
              @click="copy('token', token)"
            >
              {{ copied === 'token' ? 'Copied' : 'Copy token' }}
            </button>
            <button
              type="button"
              class="ui-btn ui-btn--quiet ui-btn--sm"
              @click="token = ''"
            >
              Done
            </button>
          </div>
        </div>
        <p v-if="error" role="alert" class="text-sm text-(--ui-error-ink)">
          {{ error }}
        </p>
        <div
          v-for="connection in connections"
          :key="connection.id"
          class="flex flex-wrap items-center justify-between gap-2 border-t border-(--ui-rule) pt-3"
        >
          <div>
            <strong>{{ connection.name }}</strong>
            <p class="text-sm text-(--ui-muted)">
              {{
                connection.canWrite
                  ? 'Read and personal changes'
                  : connection.canEditMetadata
                    ? 'Read and metadata changes'
                    : 'Read only'
              }}
              · Expires
              {{ new Date(connection.expiresAt).toLocaleDateString() }}
            </p>
          </div>
          <div class="flex flex-col gap-1">
            <UiCheckbox
              :model-value="connection.canEditMetadata"
              :disabled="busy"
              label="Allow shared metadata edits"
              @update:model-value="
                (checked) =>
                  changePermission(connection, 'canEditMetadata', checked)
              "
            />
            <UiCheckbox
              :model-value="connection.canReadText"
              :disabled="busy"
              label="Allow reading book text"
              @update:model-value="
                (checked) =>
                  changePermission(connection, 'canReadText', checked)
              "
            />
          </div>
          <button
            type="button"
            :disabled="busy"
            class="ui-btn ui-btn--secondary ui-btn--sm"
            @click="revoke(connection.id)"
          >
            Revoke
          </button>
        </div>
      </div>
    </SettingsUIGroup>
  </div>
</template>
