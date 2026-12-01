<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import SettingsAdminKindleGmail, {
  type KindleGmailStatus,
} from '~/components/Settings/SettingsAdminKindleGmail.vue';
import SettingsAdminKindleSmtp, {
  type KindleSmtpStatus,
} from '~/components/Settings/SettingsAdminKindleSmtp.vue';
import SettingsUIGroup from '~/components/Settings/UI/SettingsUIGroup.vue';
import { $fetch } from '~/utils/apiFetch';
import { extractFetchErrorMessage } from '~/utils/responseError';

defineOptions({ name: 'SettingsAdminKindle' });

const smtpUrl = '/api/settings/admin/kindle-smtp';
const gmailUrl = '/api/settings/admin/kindle-gmail';
const methods = [
  { id: 'smtp', label: 'SMTP' },
  { id: 'gmail', label: 'Gmail OAuth' },
] as const;
type DeliveryMethod = (typeof methods)[number]['id'];

const route = useRoute();
const router = useRouter();
const method = ref<DeliveryMethod>('smtp');
const gmail = ref<KindleGmailStatus | null>(null);
const smtp = ref<KindleSmtpStatus | null>(null);
const loading = ref(true);
const busy = ref(false);
const error = ref('');
const callback = ref('');

const activeLabel = computed(
  () => methods.find(({ id }) => id === smtp.value?.activeSender)?.label,
);
const selectedLabel = computed(
  () => methods.find(({ id }) => id === method.value)?.label,
);
const canSwitch = computed(() => {
  if (!smtp.value || smtp.value.activeSender === method.value) return false;
  if (method.value === 'gmail') return !!gmail.value?.connected;
  const { smtp: saved, environmentAddress } = smtp.value;
  return (saved !== null && !saved.needsPassword) || !!environmentAddress;
});

async function loadStatus() {
  const [smtpResult, gmailResult] = await Promise.allSettled([
    $fetch<KindleSmtpStatus>(smtpUrl),
    $fetch<KindleGmailStatus>(gmailUrl),
  ]);
  smtp.value = smtpResult.status === 'fulfilled' ? smtpResult.value : null;
  gmail.value = gmailResult.status === 'fulfilled' ? gmailResult.value : null;
}

onMounted(async () => {
  const { gmail: result, ...query } = route.query;
  if (typeof result === 'string' && result) {
    callback.value = result;
    void router.replace({ query });
  }
  await loadStatus();
  if (callback.value || smtp.value?.activeSender === 'gmail')
    method.value = 'gmail';
  loading.value = false;
});

function selectMethod(next: DeliveryMethod) {
  method.value = next;
  error.value = '';
}

function updateSmtp(status: KindleSmtpStatus) {
  smtp.value = status;
  error.value = '';
}

async function useSelectedMethod() {
  busy.value = true;
  error.value = '';
  try {
    updateSmtp(
      await $fetch<KindleSmtpStatus>(smtpUrl + '/preference', {
        method: 'PUT',
        body: { preferSMTP: method.value === 'smtp' },
      }),
    );
  } catch (cause) {
    error.value =
      extractFetchErrorMessage(cause) || 'Could not switch the sender.';
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <SettingsUIGroup title="Send to Kindle" icon="lucide:send">
    <p v-if="loading" role="status">Loading delivery settings…</p>
    <div v-else class="flex w-full max-w-2xl min-w-0 flex-col gap-4">
      <div
        role="status"
        aria-label="Active sender"
        class="flex flex-wrap items-baseline gap-x-3 gap-y-1 rounded-lg border border-(--contrast-border-color) px-4 py-3"
      >
        <span class="text-sm font-semibold">Active sender</span>
        <span v-if="activeLabel && smtp" class="min-w-0 text-sm">
          {{ activeLabel }} ·
          <span class="break-all">{{ smtp.activeAddress }}</span>
        </span>
        <span v-else-if="smtp" class="text-sm"
          >Set up a sender to enable deliveries.</span
        >
        <span v-else class="text-sm"
          >Delb could not read the active sender.</span
        >
      </div>

      <div
        class="flex flex-wrap gap-2"
        role="group"
        aria-label="Delivery setup methods"
      >
        <button
          v-for="option in methods"
          :key="option.id"
          type="button"
          :aria-pressed="method === option.id"
          :disabled="busy"
          :class="
            method === option.id ? 'bg-(--sub-alt-color) font-semibold' : ''
          "
          class="rounded-md border border-(--contrast-border-color) px-4 py-2 hover:bg-(--sub-alt-color) disabled:opacity-50"
          @click="selectMethod(option.id)"
        >
          {{ option.label }}
        </button>
      </div>
      <div v-if="canSwitch" class="flex">
        <button
          type="button"
          :disabled="busy"
          class="rounded-md border border-(--contrast-border-color) px-3 py-2 hover:bg-(--sub-alt-color) disabled:opacity-50"
          @click="useSelectedMethod"
        >
          Use {{ selectedLabel }} for deliveries
        </button>
      </div>
      <p v-if="error" role="alert">{{ error }}</p>

      <template v-if="method === 'smtp'">
        <SettingsAdminKindleSmtp
          v-if="smtp"
          v-model:busy="busy"
          :status="smtp"
          @updated="updateSmtp"
        />
        <p v-else role="alert">Delb could not read the SMTP settings.</p>
      </template>
      <template v-else>
        <SettingsAdminKindleGmail
          v-if="gmail"
          v-model:busy="busy"
          :status="gmail"
          :callback="callback"
          :refresh-status="loadStatus"
          @callback-shown="callback = ''"
        />
        <p v-else role="alert">Delb could not read the Gmail connection.</p>
      </template>
    </div>
  </SettingsUIGroup>
</template>
