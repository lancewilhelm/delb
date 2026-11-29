<script setup lang="ts">
import { onMounted, ref, watch } from 'vue';
import SettingsUIGroup from '~/components/Settings/UI/SettingsUIGroup.vue';
import { useUserSettingsStore } from '~/stores/userSettings';
import { $fetch } from '~/utils/apiFetch';

const userSettings = useUserSettingsStore();
const email = ref(userSettings.settings.kindleEmail);
const availability = ref<'loading' | 'enabled' | 'disabled' | 'failed'>(
  'loading',
);
const saving = ref(false);
const error = ref('');
const saved = ref(false);

watch(
  () => userSettings.settings.kindleEmail,
  (address, previous) => {
    if (email.value === previous) email.value = address;
  },
);

onMounted(async () => {
  try {
    const result = await $fetch<{ maxAttachmentBytes: number }>('/api/kindle');
    availability.value = result.maxAttachmentBytes > 0 ? 'enabled' : 'disabled';
  } catch {
    availability.value = 'failed';
  }
});

async function save() {
  error.value = '';
  saved.value = false;
  if (email.value && !email.value.toLowerCase().endsWith('@kindle.com')) {
    error.value = 'Enter your @kindle.com address.';
    return;
  }
  saving.value = true;
  try {
    await userSettings.saveKindleEmail(email.value);
    saved.value = true;
  } catch {
    error.value = 'Could not save the Kindle email. Try again.';
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <SettingsUIGroup title="Kindle" icon="lucide:book-open">
    <div class="flex flex-col gap-3">
      <p>
        <a href="/kindle" class="underline">Open the Kindle browser view</a>
      </p>
      <p v-if="availability === 'disabled'">
        Your Delb host can enable Send to Kindle by configuring an SMTP relay.
      </p>
      <p v-else-if="availability === 'failed'" role="alert">
        Delb could not check Send to Kindle availability.
      </p>
      <form
        v-if="availability === 'enabled'"
        class="flex flex-col gap-3"
        @submit.prevent="save"
      >
        <p>
          Find your Kindle address in Amazon’s Personal Document Settings. Add
          the Delb host’s sender address to your approved list there.
        </p>
        <label class="flex flex-col gap-1">
          Kindle email
          <input
            v-model.trim="email"
            type="email"
            maxlength="254"
            placeholder="name@kindle.com"
            :disabled="saving"
            class="max-w-96 px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
            @input="saved = false"
          />
        </label>
        <button
          type="submit"
          :disabled="saving"
          class="self-start px-3 py-2 rounded-md bg-(--sub-alt-color) disabled:opacity-50"
        >
          {{ saving ? 'Saving…' : 'Save Kindle email' }}
        </button>
        <p v-if="saved" role="status">Kindle email saved.</p>
        <p v-if="error" role="alert">{{ error }}</p>
      </form>
    </div>
  </SettingsUIGroup>
</template>
