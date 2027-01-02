<script setup lang="ts">
import { useAuth } from '~/composables/useAuth';
import { computed, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import DelbLogo from '~/components/DelbLogo.vue';
import ModalWindow from '~/components/ModalWindow.vue';
import SettingsUIGroup from '~/components/Settings/UI/SettingsUIGroup.vue';
import SettingsUIToggle from '~/components/Settings/UI/SettingsUIToggle.vue';
import { useToastStore } from '~/stores/toast';
import { useUserSettingsStore } from '~/stores/userSettings';
import { appVersion } from '~/utils/appVersion';

const userSettingsStore = useUserSettingsStore();
const toastStore = useToastStore();
const shareCardPrompt = userSettingsStore.settingRef<boolean>(
  'shareCard.promptOnFinish',
  { immediate: true },
);
const shareReading = userSettingsStore.settingRef<boolean>(
  'tabletDisplay.shareReading',
  { immediate: true },
);
const allowRemoteUpdates = userSettingsStore.settingRef<boolean>(
  'tabletDisplay.allowRemoteUpdates',
  { immediate: true },
);

const changePasswordModalVisible = ref(false);
const changePasswordSaving = ref(false);
const changePasswordError = ref('');
const currentPassword = ref('');
const newPassword = ref('');
const confirmPassword = ref('');
const { changePassword, changeEmail, updateUser, fetchSession, user, signOut } =
  useAuth();
const signingOut = ref(false);

function openPasswordModal() {
  changePasswordError.value = '';
  changePasswordModalVisible.value = true;
}

function resetPasswordModal() {
  changePasswordModalVisible.value = false;
  changePasswordError.value = '';
  currentPassword.value = '';
  newPassword.value = '';
  confirmPassword.value = '';
}

function closePasswordModal() {
  if (changePasswordSaving.value) return;
  resetPasswordModal();
}

async function handleSignOut() {
  if (signingOut.value) return;
  signingOut.value = true;
  try {
    await signOut();
  } finally {
    signingOut.value = false;
  }
}

async function handleUpdatePassword() {
  if (changePasswordSaving.value) return;
  changePasswordError.value = '';

  if (newPassword.value !== confirmPassword.value) {
    changePasswordError.value = 'New password and confirmation do not match.';
    return;
  }

  changePasswordSaving.value = true;
  try {
    const { error } = await changePassword({
      currentPassword: currentPassword.value,
      newPassword: newPassword.value,
    });

    if (error) {
      changePasswordError.value = error.message || 'Could not update password.';
      return;
    }

    resetPasswordModal();
    toastStore.show('Password updated. Other devices are signed out.', {
      tone: 'success',
    });
  } finally {
    changePasswordSaving.value = false;
  }
}

const profileName = ref('');
const profileEmail = ref('');
const profileError = ref('');
const profileUpdating = ref(false);

watch(
  () => user.value,
  (currentUser) => {
    profileName.value = currentUser?.name ?? '';
    profileEmail.value = currentUser?.email ?? '';
  },
  { immediate: true },
);

const profileDirty = computed(() => {
  const currentName = user.value?.name ?? '';
  const currentEmail = user.value?.email ?? '';
  return (
    profileName.value.trim() !== currentName ||
    profileEmail.value.trim() !== currentEmail
  );
});

async function handleUpdateProfile() {
  if (!user.value || profileUpdating.value) return;
  profileError.value = '';

  const trimmedName = profileName.value.trim();
  const trimmedEmail = profileEmail.value.trim();

  if (!trimmedName) {
    profileError.value = 'Please enter your name.';
    return;
  }

  if (!trimmedEmail) {
    profileError.value = 'Please enter your email.';
    return;
  }

  profileUpdating.value = true;

  try {
    if (trimmedName !== (user.value.name ?? '')) {
      const { error } = await updateUser({ name: trimmedName });
      if (error) {
        throw error;
      }
    }

    if (trimmedEmail !== (user.value.email ?? '')) {
      const { error } = await changeEmail({ newEmail: trimmedEmail });
      if (error) {
        throw error;
      }
    }

    await fetchSession();
    toastStore.show('Profile updated', { tone: 'success' });
  } catch (error: unknown) {
    const message =
      error && typeof error === 'object' && 'message' in error
        ? String((error as { message?: unknown }).message ?? 'Unknown error')
        : 'Unknown error';
    profileError.value = `Could not update profile: ${message}`;
  } finally {
    profileUpdating.value = false;
  }
}
</script>

<template>
  <div class="w-full">
    <SettingsUIGroup title="Credentials" icon="lucide:lock">
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="ui-btn ui-btn--secondary"
          @click="openPasswordModal"
        >
          Update password
        </button>
        <button
          type="button"
          class="ui-btn ui-btn--secondary"
          :disabled="signingOut"
          @click="handleSignOut"
        >
          <Icon name="lucide:log-out" class="w-4 h-4" aria-hidden="true" />
          Sign out
        </button>
      </div>
    </SettingsUIGroup>
    <SettingsUIGroup title="Profile" icon="lucide:user" class="flex flex-col">
      <form
        class="flex flex-col gap-2.5 max-w-80"
        @submit.prevent="handleUpdateProfile"
      >
        <input
          v-model="profileName"
          type="text"
          autocomplete="name"
          placeholder="Name"
          aria-label="Name"
          class="ui-input"
          :disabled="profileUpdating"
        />
        <input
          v-model="profileEmail"
          type="email"
          autocomplete="email"
          placeholder="Email"
          aria-label="Email"
          class="ui-input"
          :disabled="profileUpdating"
        />
        <p
          v-if="profileError"
          role="alert"
          class="text-sm text-(--ui-error-ink)"
        >
          {{ profileError }}
        </p>
        <div class="flex items-center gap-2">
          <button
            type="submit"
            class="ui-btn ui-btn--primary"
            :disabled="!profileDirty || profileUpdating"
          >
            {{ profileUpdating ? 'Saving…' : 'Save changes' }}
          </button>
        </div>
      </form>
    </SettingsUIGroup>
    <SettingsUIGroup title="Share cards" icon="lucide:share-2">
      <SettingsUIToggle
        v-model="shareCardPrompt"
        title="Offer a share card when I finish a book"
      />
    </SettingsUIGroup>
    <SettingsUIGroup
      title="Tablet display"
      icon="lucide:tablet"
      anchor="tablet-display"
    >
      <p class="mb-4 text-sm text-(--contrast-sub-color)">
        The tablet display shows what people on this server are reading on a
        shared screen, such as a tablet on a shelf. Each person controls only
        their own sharing. Books that tag visibility rules hide stay hidden.
      </p>
      <SettingsUIToggle
        v-model="shareReading"
        title="Show my reading on the tablet display"
      />
      <SettingsUIToggle
        v-model="allowRemoteUpdates"
        title="Allow updating my reading from the tablet display"
        :disabled="!shareReading"
      />
      <p class="mb-4 text-sm text-(--contrast-sub-color)">
        When updates are on, anyone who uses the tablet can change your reading
        status, progress, and ratings.
      </p>
      <RouterLink to="/tablet" class="ui-btn ui-btn--secondary">
        Open tablet display
      </RouterLink>
    </SettingsUIGroup>
    <SettingsUIGroup
      title="About"
      icon="lucide:info"
      class="flex flex-col gap-2"
    >
      <DelbLogo fill="var(--main-color)" />
      <div class="logo text-2xl">Delb</div>
      <div class="italic text-(--contrast-sub-color) font-light text-sm">
        Donde está la biblioteca
      </div>
      <div class="text-(--contrast-sub-color) italic">
        version: {{ appVersion }}
      </div>
      <a
        href="https://github.com/lancewilhelm/delb"
        target="_blank"
        rel="noopener noreferrer"
        class="flex items-center gap-1"
      >
        <Icon
          name="simple-icons:github"
          class="w-4 h-4 text-(--contrast-main-color)"
        />
        <span class="text-(--contrast-main-color)"
          ><span class="logo">Delb</span> on GitHub</span
        >
      </a>
    </SettingsUIGroup>

    <ModalWindow
      :open="changePasswordModalVisible"
      :padded="false"
      aria-labelledby="change-password-title"
      @close="closePasswordModal"
    >
      <form
        class="w-[min(24rem,calc(100vw-2rem))]"
        @submit.prevent="handleUpdatePassword"
      >
        <div class="ui-dialog-head">
          <h2 id="change-password-title" class="ui-dialog-title">
            Update password
          </h2>
          <button
            type="button"
            class="ui-btn ui-btn--quiet ui-btn--sm"
            aria-label="Close"
            :disabled="changePasswordSaving"
            @click="closePasswordModal"
          >
            <Icon name="lucide:x" />
          </button>
        </div>

        <div class="px-5 pb-4 flex flex-col gap-2.5">
          <input
            v-model="currentPassword"
            type="password"
            autocomplete="current-password"
            placeholder="Current password"
            aria-label="Current password"
            class="ui-input"
            :disabled="changePasswordSaving"
          />
          <input
            v-model="newPassword"
            type="password"
            autocomplete="new-password"
            placeholder="New password"
            aria-label="New password"
            class="ui-input"
            :disabled="changePasswordSaving"
          />
          <input
            v-model="confirmPassword"
            type="password"
            autocomplete="new-password"
            placeholder="Confirm new password"
            aria-label="Confirm new password"
            class="ui-input"
            :disabled="changePasswordSaving"
          />
          <p
            v-if="changePasswordError"
            role="alert"
            class="text-sm text-(--ui-error-ink)"
          >
            {{ changePasswordError }}
          </p>
        </div>

        <div class="ui-dialog-foot">
          <button
            type="button"
            class="ui-btn ui-btn--secondary"
            :disabled="changePasswordSaving"
            @click="closePasswordModal"
          >
            Cancel
          </button>
          <button
            type="submit"
            class="ui-btn ui-btn--primary"
            :disabled="changePasswordSaving"
          >
            {{ changePasswordSaving ? 'Updating…' : 'Update password' }}
          </button>
        </div>
      </form>
    </ModalWindow>
  </div>
</template>
