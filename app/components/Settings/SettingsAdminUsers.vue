<script setup lang="ts">
import { useAuth } from '~/composables/useAuth';
import { confirmDialog } from '~/composables/useConfirmDialog';
import { useGlobalSettingsStore } from '~/stores/globalSettings';
import { useToastStore } from '~/stores/toast';
import { logger } from '~/utils/logger';
import { computed, nextTick, onMounted, ref } from 'vue';
import ModalWindow from '~/components/ModalWindow.vue';
import SettingsUIGroup from '~/components/Settings/UI/SettingsUIGroup.vue';
import SettingsUIToggle from '~/components/Settings/UI/SettingsUIToggle.vue';
import SettingsAdminUserTagRules from '~/components/Settings/SettingsAdminUserTagRules.vue';
import type { User as UserWithRole } from '~/utils/authClient';
import {
  ASSIGNABLE_ROLES,
  DEFAULT_ASSIGNABLE_ROLE,
  editableRole,
  roleLabel,
  roleUsesTagRules,
  type AssignableRole,
} from '~/utils/roles';

const users = ref<UserWithRole[]>([]);
const sortedUsers = ref<UserWithRole[]>([]);
const usersError = ref('');

const globalSettingsStore = useGlobalSettingsStore();
const toastStore = useToastStore();

type EditableRole = AssignableRole;

const fetchUsers = async () => {
  const { admin } = useAuth();
  const { data, error } = await admin.listUsers({ query: { limit: 100 } });

  if (error) {
    const msg =
      error && typeof error === 'object' && 'message' in error
        ? String((error as { message?: unknown }).message ?? 'Unknown error')
        : String(error ?? 'Unknown error');
    logger.error(`Error fetching users: ${msg}`);
    usersError.value = `Could not load users: ${msg}`;
    return;
  }

  usersError.value = '';
  users.value = data?.users || [];
  sortedUsers.value = [...users.value].sort(
    (a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime(),
  );
};

onMounted(fetchUsers);

const allowRegistration = computed({
  get: () => globalSettingsStore.settings.allowRegistration,
  set: async (value) => {
    await globalSettingsStore.updateSettings({
      allowRegistration: value,
    });
    await globalSettingsStore.pullLatest();
  },
});

const createUserModalVisible = ref(false);
const createUserError = ref('');
const createUserSaving = ref(false);
const newUserName = ref('');
const newUserEmail = ref('');
const newUserPassword = ref('');
const newUserRole = ref<EditableRole>(DEFAULT_ASSIGNABLE_ROLE);
const createUserEmailInput = ref<HTMLInputElement | null>(null);

function openCreateUserModal() {
  createUserError.value = '';
  createUserModalVisible.value = true;
  void nextTick(() => {
    createUserEmailInput.value?.focus();
  });
}

function closeCreateUserModal() {
  if (createUserSaving.value) return;
  createUserModalVisible.value = false;
  createUserError.value = '';
}

async function createUser() {
  if (createUserSaving.value) return;
  createUserError.value = '';

  if (
    !newUserName.value.trim() ||
    !newUserEmail.value.trim() ||
    !newUserPassword.value
  ) {
    createUserError.value = 'Please fill in all fields.';
    return;
  }

  createUserSaving.value = true;
  try {
    const { admin } = useAuth();
    const { error } = await admin.createUser({
      email: newUserEmail.value.trim(),
      password: newUserPassword.value,
      role: newUserRole.value,
      name: newUserName.value.trim(),
    });

    if (error) {
      createUserError.value = `Error creating user: ${error.message}`;
      return;
    }

    newUserName.value = '';
    newUserEmail.value = '';
    newUserPassword.value = '';
    newUserRole.value = DEFAULT_ASSIGNABLE_ROLE;
    createUserModalVisible.value = false;
    toastStore.show('User created', { tone: 'success' });
    await fetchUsers();
  } finally {
    createUserSaving.value = false;
  }
}

const deleteUserModalVisible = ref(false);
const deleteUserError = ref('');
const deleteUserSaving = ref(false);
const deleteUserEmail = ref('');
const deleteUserEmailConfirmation = ref('');
const deleteUserEmailConfirmationRef = ref<HTMLInputElement | null>(null);
const deleteUserId = ref('');

function openDeleteUserModal(u: UserWithRole) {
  deleteUserError.value = '';
  deleteUserEmailConfirmation.value = '';
  deleteUserEmail.value = u.email;
  deleteUserId.value = u.id;
  deleteUserModalVisible.value = true;
  void nextTick(() => {
    deleteUserEmailConfirmationRef.value?.focus();
  });
}

function closeDeleteUserModal() {
  if (deleteUserSaving.value) return;
  deleteUserModalVisible.value = false;
  deleteUserError.value = '';
  deleteUserEmailConfirmation.value = '';
}

async function deleteUser() {
  if (deleteUserSaving.value) return;
  deleteUserError.value = '';

  if (deleteUserEmailConfirmation.value !== deleteUserEmail.value) {
    deleteUserError.value = 'Email confirmation does not match.';
    return;
  }

  deleteUserSaving.value = true;
  try {
    const { admin } = useAuth();
    const { error } = await admin.removeUser({
      userId: deleteUserId.value,
    });

    if (error) {
      deleteUserError.value = `Error deleting user: ${error.message}`;
      return;
    }

    const removedEmail = deleteUserEmail.value;
    deleteUserModalVisible.value = false;
    deleteUserEmailConfirmation.value = '';
    deleteUserEmail.value = '';
    deleteUserId.value = '';
    toastStore.show(`Deleted ${removedEmail}`, { tone: 'success' });
    await fetchUsers();
  } finally {
    deleteUserSaving.value = false;
  }
}

async function banUser(u: UserWithRole) {
  const confirmed = await confirmDialog({
    title: 'Ban user?',
    message: `Are you sure you want to ban ${u.email}? They will not be able to sign in until unbanned.`,
    confirmLabel: 'Ban user',
    tone: 'danger',
  });
  if (!confirmed) return;

  const { admin } = useAuth();
  const { error } = await admin.banUser({
    userId: u.id,
  });
  if (error) {
    toastStore.show(`Error banning user: ${error.message}`, { tone: 'error' });
    return;
  }

  toastStore.show(`Banned ${u.email}`, { tone: 'success' });
  await fetchUsers();
}

async function unbanUser(u: UserWithRole) {
  const { admin } = useAuth();
  const { error } = await admin.unbanUser({
    userId: u.id,
  });
  if (error) {
    toastStore.show(`Error unbanning user: ${error.message}`, {
      tone: 'error',
    });
    return;
  }

  toastStore.show(`Unbanned ${u.email}`, { tone: 'success' });
  await fetchUsers();
}

function canEditUser(user: UserWithRole) {
  const { user: currentUser } = useAuth();
  if (!currentUser.value) return false;
  if (user.id === currentUser.value.id) return false;
  if (user.role === 'admin' && currentUser.value.role !== 'owner') return false;
  if (user.role === 'owner') return false;
  return true;
}

const editUserModalVisible = ref(false);
const editUserOriginal = ref<UserWithRole | null>(null);
const editUserId = ref('');
const editUserName = ref('');
const editUserEmail = ref('');
const editUserRole = ref<EditableRole>(DEFAULT_ASSIGNABLE_ROLE);
const editUserNewPassword = ref('');
const editUserError = ref('');
const editUserPasswordError = ref('');
const editUserSaving = ref(false);
const editUserPasswordSaving = ref(false);
const editUserEmailInput = ref<HTMLInputElement | null>(null);

function openEditUser(user: UserWithRole) {
  if (!canEditUser(user)) return;
  editUserOriginal.value = user;
  editUserId.value = user.id;
  editUserName.value = (user.name ?? '').toString();
  editUserEmail.value = (user.email ?? '').toString();
  editUserRole.value = editableRole(user.role);
  editUserNewPassword.value = '';
  editUserError.value = '';
  editUserPasswordError.value = '';
  editUserModalVisible.value = true;
  void nextTick(() => {
    editUserEmailInput.value?.focus();
  });
}

function closeEditUser() {
  if (editUserSaving.value || editUserPasswordSaving.value) return;
  editUserModalVisible.value = false;
  editUserOriginal.value = null;
  editUserId.value = '';
  editUserName.value = '';
  editUserEmail.value = '';
  editUserRole.value = DEFAULT_ASSIGNABLE_ROLE;
  editUserNewPassword.value = '';
  editUserError.value = '';
  editUserPasswordError.value = '';
  editUserSaving.value = false;
  editUserPasswordSaving.value = false;
}

function generatePassword(length = 16) {
  const charset =
    'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789!@#$%^&*-_=+';
  const bytes = new Uint8Array(length);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (b) => charset[b % charset.length]).join('');
}

async function copyPasswordToClipboard() {
  if (!editUserNewPassword.value) return;
  try {
    await navigator.clipboard.writeText(editUserNewPassword.value);
    toastStore.show('Password copied to clipboard', { tone: 'success' });
  } catch {
    editUserPasswordError.value = 'Could not copy password to clipboard.';
  }
}

async function saveUserEdits() {
  if (!editUserOriginal.value || !editUserId.value || editUserSaving.value)
    return;
  editUserError.value = '';

  const name = editUserName.value.trim();
  const email = editUserEmail.value.trim().toLowerCase();

  if (!name) {
    editUserError.value = 'Please provide a name.';
    return;
  }
  if (!email) {
    editUserError.value = 'Please provide an email.';
    return;
  }

  const data: Record<string, unknown> = {};
  if ((editUserOriginal.value.name ?? '') !== name) data.name = name;
  if ((editUserOriginal.value.email ?? '') !== email) data.email = email;
  if (editableRole(editUserOriginal.value.role) !== editUserRole.value)
    data.role = editUserRole.value;

  if (Object.keys(data).length === 0) {
    editUserError.value = 'No changes to save.';
    return;
  }

  editUserSaving.value = true;
  try {
    const { admin } = useAuth();
    const { error } = await admin.updateUser({
      userId: editUserId.value,
      data,
    });
    if (error) {
      editUserError.value = `Error updating user: ${error.message}`;
      return;
    }
    editUserSaving.value = false;
    closeEditUser();
    toastStore.show('User updated', { tone: 'success' });
    await fetchUsers();
  } finally {
    editUserSaving.value = false;
  }
}

async function setUserPassword() {
  if (!editUserId.value || editUserPasswordSaving.value) return;
  editUserPasswordError.value = '';
  const newPassword = editUserNewPassword.value;
  if (!newPassword) {
    editUserPasswordError.value = 'Please provide a new password.';
    return;
  }

  editUserPasswordSaving.value = true;
  try {
    const { admin } = useAuth();
    const { error } = await admin.setUserPassword({
      userId: editUserId.value,
      newPassword,
    });
    if (error) {
      editUserPasswordError.value = `Error setting password: ${error.message}`;
      return;
    }
    editUserNewPassword.value = '';
    toastStore.show(
      'Password updated. Be sure to share it securely with the user.',
      { tone: 'success', durationMs: 6500 },
    );
  } finally {
    editUserPasswordSaving.value = false;
  }
}
</script>

<template>
  <div class="w-full">
    <SettingsUIGroup title="Users" icon="lucide:users">
      <p
        v-if="usersError"
        role="alert"
        class="mt-2 text-sm text-(--ui-error-ink)"
      >
        {{ usersError }}
      </p>
      <div class="w-full mt-4 overflow-x-auto">
        <table class="min-w-full">
          <thead class="bg-(--sub-color) text-(--contrast-main-color)">
            <tr>
              <th scope="col" class="px-6 py-1 text-left font-medium">email</th>
              <th scope="col" class="px-6 py-1 text-left font-medium">name</th>
              <th scope="col" class="px-6 py-1 text-left font-medium">role</th>
              <th scope="col" class="px-6 py-1 text-left font-medium">
                date created
              </th>
              <th scope="col" class="px-6 py-1 text-left font-medium w-37.5">
                actions
              </th>
            </tr>
          </thead>
          <tbody
            class="divide-y divide-(--contrast-border-color) text-(--contrast-text-color)"
          >
            <template v-if="sortedUsers.length > 0">
              <tr v-for="u in sortedUsers" :key="u.id" class="h-10">
                <td class="px-6 py-1 whitespace-nowrap text-sm">
                  {{ u.email }}
                </td>
                <td class="px-6 py-1 whitespace-nowrap text-sm">
                  {{ u.name }}
                </td>
                <td class="px-6 py-1 whitespace-nowrap text-sm">
                  {{ roleLabel(u.role) }}
                </td>
                <td class="px-6 py-1 whitespace-nowrap text-sm">
                  {{ new Date(u.createdAt).toLocaleDateString() }}
                </td>
                <td class="px-6 py-1 whitespace-nowrap text-sm">
                  <div v-if="canEditUser(u)" class="flex gap-1.5">
                    <button
                      type="button"
                      class="ui-btn ui-btn--secondary ui-btn--sm"
                      :aria-label="`Edit ${u.email}`"
                      @click="openEditUser(u)"
                    >
                      <Icon name="lucide:user-pen" class="text-base" />
                    </button>
                    <button
                      type="button"
                      class="ui-btn ui-btn--sm"
                      :class="u.banned ? 'ui-btn--primary' : 'ui-btn--danger'"
                      :aria-label="
                        u.banned ? `Unban ${u.email}` : `Ban ${u.email}`
                      "
                      @click="u.banned ? unbanUser(u) : banUser(u)"
                    >
                      <Icon
                        :name="u.banned ? 'lucide:play' : 'lucide:pause'"
                        class="text-base"
                      />
                    </button>
                    <button
                      type="button"
                      class="ui-btn ui-btn--danger ui-btn--sm"
                      :aria-label="`Delete ${u.email}`"
                      @click="openDeleteUserModal(u)"
                    >
                      <Icon name="lucide:trash-2" class="text-base" />
                    </button>
                  </div>
                </td>
              </tr>
            </template>
            <tr v-else>
              <td colspan="5" class="px-6 py-4 text-center text-sm">
                Loading users...
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div class="w-full flex justify-center mt-4">
        <button
          type="button"
          class="ui-btn ui-btn--primary"
          @click="openCreateUserModal"
        >
          <Icon name="lucide:user-plus" class="text-base" aria-hidden="true" />
          Add user
        </button>
      </div>
    </SettingsUIGroup>
    <SettingsUIGroup title="Allow Registration" icon="lucide:lock">
      <SettingsUIToggle
        v-model="allowRegistration"
        description="allow users to register themselves at /register"
      />
    </SettingsUIGroup>

    <ModalWindow
      :open="createUserModalVisible"
      :padded="false"
      aria-labelledby="create-user-title"
      @close="closeCreateUserModal"
    >
      <form
        class="w-[min(24rem,calc(100vw-2rem))]"
        @submit.prevent="createUser"
      >
        <div class="ui-dialog-head">
          <h2 id="create-user-title" class="ui-dialog-title">Create user</h2>
          <button
            type="button"
            class="ui-btn ui-btn--quiet ui-btn--sm"
            aria-label="Close"
            :disabled="createUserSaving"
            @click="closeCreateUserModal"
          >
            <Icon name="lucide:x" />
          </button>
        </div>

        <div class="px-5 pb-4 flex flex-col gap-2.5">
          <input
            v-model="newUserName"
            type="text"
            placeholder="Name"
            aria-label="Name"
            class="ui-input"
            :disabled="createUserSaving"
          />
          <input
            ref="createUserEmailInput"
            v-model="newUserEmail"
            type="email"
            placeholder="Email"
            aria-label="Email"
            class="ui-input"
            :disabled="createUserSaving"
          />
          <input
            v-model="newUserPassword"
            type="password"
            placeholder="Password"
            aria-label="Password"
            class="ui-input"
            :disabled="createUserSaving"
          />
          <select
            v-model="newUserRole"
            aria-label="Role"
            class="ui-select"
            :disabled="createUserSaving"
          >
            <option
              v-for="option in ASSIGNABLE_ROLES"
              :key="option.value"
              :value="option.value"
            >
              {{ option.label }}
            </option>
          </select>
          <p
            v-if="createUserError"
            role="alert"
            class="text-sm text-(--ui-error-ink)"
          >
            {{ createUserError }}
          </p>
        </div>

        <div class="ui-dialog-foot">
          <button
            type="button"
            class="ui-btn ui-btn--secondary"
            :disabled="createUserSaving"
            @click="closeCreateUserModal"
          >
            Cancel
          </button>
          <button
            type="submit"
            class="ui-btn ui-btn--primary"
            :disabled="createUserSaving"
          >
            {{ createUserSaving ? 'Creating…' : 'Create user' }}
          </button>
        </div>
      </form>
    </ModalWindow>

    <ModalWindow
      :open="deleteUserModalVisible"
      :padded="false"
      role="alertdialog"
      aria-labelledby="delete-user-title"
      aria-describedby="delete-user-desc"
      @close="closeDeleteUserModal"
    >
      <form
        class="w-[min(26rem,calc(100vw-2rem))]"
        @submit.prevent="deleteUser"
      >
        <div class="ui-dialog-head">
          <div class="flex items-start gap-3 min-w-0 flex-1">
            <div class="ui-dialog-glyph" aria-hidden="true">
              <Icon name="lucide:triangle-alert" class="text-lg" />
            </div>
            <div class="min-w-0 flex-1">
              <h2 id="delete-user-title" class="ui-dialog-title pt-0.5">
                Delete account?
              </h2>
              <p id="delete-user-desc" class="ui-dialog-body">
                Are you sure you want to delete
                <span class="font-medium text-(--ui-text)">{{
                  deleteUserEmail
                }}</span
                >? This action cannot be undone. Type their email below to
                confirm.
              </p>
            </div>
          </div>
          <button
            type="button"
            class="ui-btn ui-btn--quiet ui-btn--sm"
            aria-label="Close"
            :disabled="deleteUserSaving"
            @click="closeDeleteUserModal"
          >
            <Icon name="lucide:x" />
          </button>
        </div>

        <div class="px-5 pb-4 flex flex-col gap-2">
          <input
            ref="deleteUserEmailConfirmationRef"
            v-model="deleteUserEmailConfirmation"
            type="email"
            placeholder="Type user email to confirm"
            aria-label="Confirm user email"
            class="ui-input"
            :disabled="deleteUserSaving"
          />
          <p
            v-if="deleteUserError"
            role="alert"
            class="text-sm text-(--ui-error-ink)"
          >
            {{ deleteUserError }}
          </p>
        </div>

        <div class="ui-dialog-foot">
          <button
            type="button"
            class="ui-btn ui-btn--secondary"
            :disabled="deleteUserSaving"
            @click="closeDeleteUserModal"
          >
            Cancel
          </button>
          <button
            type="submit"
            class="ui-btn ui-btn--danger"
            :disabled="
              deleteUserSaving ||
              deleteUserEmailConfirmation !== deleteUserEmail
            "
          >
            {{ deleteUserSaving ? 'Deleting…' : 'Delete account' }}
          </button>
        </div>
      </form>
    </ModalWindow>

    <ModalWindow
      :open="editUserModalVisible"
      :padded="false"
      aria-labelledby="edit-user-title"
      @close="closeEditUser"
    >
      <div class="w-[min(28rem,calc(100vw-2rem))]">
        <div class="ui-dialog-head">
          <h2 id="edit-user-title" class="ui-dialog-title">Edit user</h2>
          <button
            type="button"
            class="ui-btn ui-btn--quiet ui-btn--sm"
            aria-label="Close"
            :disabled="editUserSaving || editUserPasswordSaving"
            @click="closeEditUser"
          >
            <Icon name="lucide:x" />
          </button>
        </div>

        <div
          class="px-5 pb-4 flex flex-col gap-4 max-h-[75dvh] overflow-y-auto"
        >
          <div class="flex flex-col gap-2.5">
            <input
              v-model="editUserName"
              type="text"
              placeholder="Name"
              aria-label="Name"
              class="ui-input"
              :disabled="editUserSaving"
              @keyup.enter="saveUserEdits"
            />
            <input
              ref="editUserEmailInput"
              v-model="editUserEmail"
              type="email"
              placeholder="Email"
              aria-label="Email"
              class="ui-input"
              :disabled="editUserSaving"
              @keyup.enter="saveUserEdits"
            />
            <select
              v-model="editUserRole"
              aria-label="Role"
              class="ui-select"
              :disabled="editUserSaving"
            >
              <option
                v-for="option in ASSIGNABLE_ROLES"
                :key="option.value"
                :value="option.value"
              >
                {{ option.label }}
              </option>
            </select>
            <p class="text-(--ui-muted) text-xs">
              Admins manage users and settings. Editors add and change books.
              Readers browse and keep their own reading data.
            </p>
            <p
              v-if="editUserError"
              role="alert"
              class="text-sm text-(--ui-error-ink)"
            >
              {{ editUserError }}
            </p>
          </div>

          <div
            v-if="editUserId && roleUsesTagRules(editUserOriginal?.role)"
            class="border-t border-(--ui-rule) pt-4"
          >
            <SettingsAdminUserTagRules :user-id="editUserId" />
          </div>

          <div class="border-t border-(--ui-rule) pt-4 flex flex-col gap-2.5">
            <div class="text-sm font-medium text-(--ui-text)">
              Password reset
            </div>
            <input
              v-model="editUserNewPassword"
              type="text"
              placeholder="New password"
              aria-label="New password"
              class="ui-input"
              :disabled="editUserPasswordSaving"
              @keyup.enter="setUserPassword"
            />
            <div class="flex gap-2">
              <button
                type="button"
                class="ui-btn ui-btn--secondary ui-btn--sm flex-1"
                :disabled="editUserPasswordSaving"
                @click="editUserNewPassword = generatePassword(18)"
              >
                Generate
              </button>
              <button
                type="button"
                class="ui-btn ui-btn--secondary ui-btn--sm flex-1"
                :disabled="!editUserNewPassword || editUserPasswordSaving"
                @click="copyPasswordToClipboard"
              >
                Copy
              </button>
              <button
                type="button"
                class="ui-btn ui-btn--danger ui-btn--sm"
                :disabled="!editUserNewPassword || editUserPasswordSaving"
                @click="setUserPassword"
              >
                {{ editUserPasswordSaving ? 'Setting…' : 'Set password' }}
              </button>
            </div>
            <p
              v-if="editUserPasswordError"
              role="alert"
              class="text-sm text-(--ui-error-ink)"
            >
              {{ editUserPasswordError }}
            </p>
            <p class="text-(--ui-muted) text-xs">
              No email provider is configured. This sets the user&apos;s
              password directly; share it with them securely.
            </p>
          </div>
        </div>

        <div class="ui-dialog-foot">
          <button
            type="button"
            class="ui-btn ui-btn--secondary"
            :disabled="editUserSaving || editUserPasswordSaving"
            @click="closeEditUser"
          >
            Cancel
          </button>
          <button
            type="button"
            class="ui-btn ui-btn--primary"
            :disabled="editUserSaving"
            @click="saveUserEdits"
          >
            {{ editUserSaving ? 'Saving…' : 'Save' }}
          </button>
        </div>
      </div>
    </ModalWindow>
  </div>
</template>
