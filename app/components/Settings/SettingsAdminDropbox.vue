<script setup lang="ts">
import UiCheckbox from '~/components/ui/UiCheckbox.vue';
import { useAuth } from '~/composables/useAuth';
import { useGlobalSettingsStore } from '~/stores/globalSettings';
import { listAllUsers } from '~/utils/listAllUsers';
import { logger } from '~/utils/logger';
import { roleCanEditCatalog } from '~/utils/roles';
import { computed, onMounted, ref, watch } from 'vue';
import SettingsUIGroup from '~/components/Settings/UI/SettingsUIGroup.vue';
defineOptions({ name: 'SettingsAdminDropbox' });

type UserOption = { id: string; email: string; role?: string };

const { isAdmin } = useAuth();
const globalSettingsStore = useGlobalSettingsStore();

const usersLoading = ref(false);
const users = ref<UserOption[]>([]);
const usersTruncated = ref(false);

async function fetchUsers() {
  usersLoading.value = true;
  try {
    const { admin } = useAuth();
    const {
      users: all,
      truncated,
      error,
    } = await listAllUsers(admin.listUsers);
    usersTruncated.value = truncated;

    if (error) {
      logger.error(`dropbox settings: failed to fetch users: ${error.message}`);
      users.value = [];
      return;
    }

    users.value = all
      .map((u) => ({
        id: u.id,
        email: u.email,
        role: u.role ? String(u.role) : undefined,
      }))
      .filter((u) => u.id && u.email);
  } finally {
    usersLoading.value = false;
  }
}

onMounted(fetchUsers);

// Readers cannot add books, so only editors and administrators can import.
const importingUsers = computed(() =>
  users.value.filter((u) => roleCanEditCatalog(u.role)),
);

function getDropboxSettings() {
  return globalSettingsStore.settings.dropbox ?? {};
}

async function updateDropbox(partial: Record<string, unknown>) {
  await globalSettingsStore.updateSettings({
    dropbox: { ...getDropboxSettings(), ...partial },
  });
  await globalSettingsStore.pullLatest();
}

const enabled = computed({
  get: () => Boolean(getDropboxSettings().enabled),
  set: async (v: boolean) => updateDropbox({ enabled: v }),
});

const dir = computed({
  get: () => (getDropboxSettings().dir ?? 'dropbox').toString(),
  set: async (v: string) => updateDropbox({ dir: v }),
});

function extensionsToString(v: unknown): string {
  if (Array.isArray(v))
    return v
      .map((s) => String(s).trim())
      .filter(Boolean)
      .join(', ');
  return (v ?? '').toString();
}

const extensionsInput = ref<string>('');
watch(
  () => globalSettingsStore.settings.dropbox?.extensions,
  (v) => {
    extensionsInput.value =
      extensionsToString(v) ||
      '.epub, .pdf, .mobi, .azw3, .cbz, .cbr, .cb7, .cbt';
  },
  { immediate: true },
);

async function saveExtensions() {
  const parts = extensionsInput.value
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
    .map((s) => (s.startsWith('.') ? s : `.${s}`));
  await updateDropbox({ extensions: parts });
}

const pollIntervalMs = computed({
  get: () => Number(getDropboxSettings().pollIntervalMs ?? 2500),
  set: async (v: number) => updateDropbox({ pollIntervalMs: v }),
});

const stablePassesRequired = computed({
  get: () => Number(getDropboxSettings().stablePassesRequired ?? 2),
  set: async (v: number) => updateDropbox({ stablePassesRequired: v }),
});

const stableMaxAgeMs = computed({
  get: () => Number(getDropboxSettings().stableMaxAgeMs ?? 5 * 60 * 1000),
  set: async (v: number) => updateDropbox({ stableMaxAgeMs: v }),
});

const targetUserId = computed({
  get: () => (getDropboxSettings().targetUserId ?? '').toString(),
  set: async (v: string) =>
    updateDropbox({
      targetUserId: v,
      // Avoid ambiguous configs; prefer userId once chosen.
      targetUserEmail: '',
    }),
});
</script>

<template>
  <SettingsUIGroup title="Dropbox Folder" icon="lucide:inbox">
    <div class="space-y-4 w-full">
      <UiCheckbox
        v-model="enabled"
        :disabled="!isAdmin"
        label="Import books from this folder automatically"
      />

      <div class="space-y-1">
        <div class="text-sm font-semibold">
          Folder (relative to the Delb directory)
        </div>
        <input
          v-model="dir"
          class="ui-input"
          placeholder="dropbox"
          :disabled="!isAdmin"
        />
      </div>

      <div class="space-y-2">
        <div class="text-sm font-semibold">
          Allowed extensions (comma-separated)
        </div>
        <div class="flex gap-2">
          <input
            v-model="extensionsInput"
            class="ui-input"
            :disabled="!isAdmin"
            @keyup.enter="saveExtensions"
          />
          <button
            type="button"
            class="ui-btn ui-btn--primary"
            :disabled="!isAdmin"
            @click="saveExtensions"
          >
            Save
          </button>
        </div>
      </div>

      <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <div class="space-y-1">
          <div class="text-sm font-semibold">Check every (ms)</div>
          <input
            v-model.number="pollIntervalMs"
            type="number"
            min="250"
            class="ui-input"
            :disabled="!isAdmin"
          />
        </div>
        <div class="space-y-1">
          <div class="text-sm font-semibold">
            Unchanged checks before import
          </div>
          <input
            v-model.number="stablePassesRequired"
            type="number"
            min="1"
            class="ui-input"
            :disabled="!isAdmin"
          />
        </div>
        <div class="space-y-1">
          <div class="text-sm font-semibold">
            Forget missing files after (ms)
          </div>
          <input
            v-model.number="stableMaxAgeMs"
            type="number"
            min="1000"
            class="ui-input"
            :disabled="!isAdmin"
          />
        </div>
      </div>

      <div class="space-y-2">
        <div class="text-sm font-semibold">Importing user</div>
        <select
          v-model="targetUserId"
          class="ui-select"
          :disabled="!isAdmin || usersLoading"
        >
          <option value="">Owner (default)</option>
          <option v-for="u in importingUsers" :key="u.id" :value="u.id">
            {{ u.email }}{{ u.role ? ` (${u.role})` : '' }}
          </option>
        </select>
        <p v-if="usersTruncated" class="text-xs" role="status">
          Delb could not list every user. Only the newest are shown.
        </p>
      </div>
    </div>
  </SettingsUIGroup>
</template>
