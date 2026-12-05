<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';
import SettingsUIGroup from '~/components/Settings/UI/SettingsUIGroup.vue';
import SettingsUIToggle from '~/components/Settings/UI/SettingsUIToggle.vue';
import SegmentedOptions from '~/components/ui/SegmentedOptions.vue';
import {
  type BackupSettings,
  type BackupStatus,
  backupFrequencies,
  browserTimeZone,
  describeSchedule,
  formatBackupTime,
  sameSettings,
  timeZoneOptions,
  weekdays,
} from '~/utils/adminBackups';
import { formatByteSize } from '~/utils/adminLogs';
import { $fetch } from '~/utils/apiFetch';
import { extractFetchErrorMessage } from '~/utils/responseError';

defineOptions({ name: 'SettingsAdminBackups' });

const url = '/api/settings/admin/backups';
const pollMs = 1500;

const status = ref<BackupStatus | null>(null);
const form = reactive<BackupSettings>({
  enabled: false,
  frequency: 'daily',
  timeOfDay: '03:00',
  weekday: 0,
  intervalHours: 24,
  timeZone: 'UTC',
  directory: '',
  keep: 7,
});
const loading = ref(true);
const loadError = ref('');
const saving = ref(false);
const saveError = ref('');
const saved = ref(false);
const starting = ref(false);
const runError = ref('');
let pollTimer: ReturnType<typeof setTimeout> | undefined;
let disposed = false;

const zones = computed(() => timeZoneOptions(form.timeZone));
const dirty = computed(
  () => !!status.value && !sameSettings(form, status.value.settings),
);
const savedSchedule = computed(() =>
  status.value ? describeSchedule(status.value.settings) : '',
);
const savedZone = computed(() => status.value?.settings.timeZone || 'UTC');
const lastFailed = computed(() =>
  status.value?.lastRun?.status === 'failed' ? status.value.lastRun : null,
);
const busy = computed(() => saving.value || starting.value);

function applyStatus(next: BackupStatus, resetForm: boolean) {
  status.value = next;
  if (resetForm) {
    Object.assign(form, next.settings);
    // A schedule that was never saved starts in the administrator's time zone.
    if (
      !next.lastRun &&
      !next.settings.enabled &&
      next.settings.timeZone === 'UTC'
    ) {
      form.timeZone = browserTimeZone();
    }
  }
  schedulePoll();
}

function schedulePoll() {
  clearTimeout(pollTimer);
  if (disposed || !status.value?.running) return;
  pollTimer = setTimeout(async () => {
    try {
      applyStatus(await $fetch<BackupStatus>(url), false);
    } catch {
      schedulePoll();
    }
  }, pollMs);
}

async function load() {
  loading.value = true;
  loadError.value = '';
  try {
    applyStatus(await $fetch<BackupStatus>(url), true);
  } catch (cause) {
    loadError.value =
      extractFetchErrorMessage(cause) ||
      'Delb could not read the backup settings.';
  } finally {
    loading.value = false;
  }
}

async function save() {
  saving.value = true;
  saveError.value = '';
  saved.value = false;
  try {
    const next = await $fetch<BackupStatus>(url, {
      method: 'PUT',
      body: { ...form, directory: form.directory.trim() },
    });
    applyStatus(next, true);
    saved.value = true;
  } catch (cause) {
    saveError.value =
      extractFetchErrorMessage(cause) ||
      'Delb could not save the backup settings.';
  } finally {
    saving.value = false;
  }
}

async function runNow() {
  starting.value = true;
  runError.value = '';
  try {
    applyStatus(
      await $fetch<BackupStatus>(`${url}/run`, { method: 'POST' }),
      false,
    );
  } catch (cause) {
    runError.value =
      extractFetchErrorMessage(cause) || 'Delb could not start the backup.';
  } finally {
    starting.value = false;
  }
}

onMounted(load);
onBeforeUnmount(() => {
  disposed = true;
  clearTimeout(pollTimer);
});
</script>

<template>
  <SettingsUIGroup
    title="Database backups"
    icon="lucide:database-backup"
    description="scheduled copies of the catalog, accounts, and reading data"
  >
    <p v-if="loading" role="status">Loading backup settings…</p>
    <p v-else-if="loadError" role="alert">{{ loadError }}</p>
    <p v-else-if="status && !status.available" role="status">
      This server uses an in-memory database, so there is nothing to back up.
    </p>
    <div
      v-else-if="status"
      class="flex w-full max-w-2xl min-w-0 flex-col gap-6"
    >
      <section
        aria-labelledby="backup-status-heading"
        class="flex flex-col gap-3 rounded-lg border border-(--contrast-border-color) p-4"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h3 id="backup-status-heading" class="text-lg font-semibold">
            Status
          </h3>
          <button
            type="button"
            :disabled="busy || status.running"
            class="flex items-center gap-2 rounded-md border border-(--contrast-border-color) px-3 py-1.5 text-sm hover:bg-(--sub-alt-color) disabled:opacity-50"
            @click="runNow"
          >
            <Icon
              :name="
                status.running
                  ? 'lucide:loader-circle'
                  : 'lucide:hard-drive-download'
              "
              :class="status.running ? 'animate-spin' : ''"
            />
            {{ status.running ? 'Backing up…' : 'Back up now' }}
          </button>
        </div>
        <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-sm">
          <dt class="font-semibold">Schedule</dt>
          <dd>
            {{ status.settings.enabled ? savedSchedule : 'Paused' }}
          </dd>
          <dt class="font-semibold">Next backup</dt>
          <dd>
            {{
              status.nextRunAt
                ? formatBackupTime(status.nextRunAt, savedZone)
                : 'None scheduled'
            }}
          </dd>
          <dt class="font-semibold">Last success</dt>
          <dd class="min-w-0">
            <template v-if="status.lastSuccess">
              {{ formatBackupTime(status.lastSuccess.startedAt, savedZone) }}
              <span class="break-all opacity-70">
                · {{ status.lastSuccess.fileName }} ·
                {{ formatByteSize(status.lastSuccess.sizeBytes ?? 0) }}</span
              >
            </template>
            <template v-else>No backup yet</template>
          </dd>
          <dt class="font-semibold">Folder</dt>
          <dd class="break-all">
            <code>{{ status.directory }}</code>
          </dd>
        </dl>
        <p v-if="lastFailed" role="alert" class="flex gap-2 text-sm">
          <Icon name="lucide:circle-x" class="mt-0.5 shrink-0" />
          <span>
            The {{ lastFailed.trigger }} backup at
            {{ formatBackupTime(lastFailed.startedAt, savedZone) }} failed:
            {{ lastFailed.error }}
          </span>
        </p>
        <p v-if="runError" role="alert" class="text-sm">{{ runError }}</p>
        <p
          v-if="status.insideDataFolder"
          role="status"
          class="flex gap-2 rounded-md bg-(--sub-alt-color) p-3 text-sm"
        >
          <Icon name="lucide:triangle-alert" class="mt-0.5 shrink-0" />
          <span>
            Backups are on the same volume as the database. They help you
            recover from a bad upgrade or an accidental change, but not from a
            lost disk or a deleted volume. Mount a separate volume for backups
            and enter its path below.
          </span>
        </p>
      </section>

      <form
        aria-labelledby="backup-schedule-heading"
        class="flex flex-col gap-4"
        @submit.prevent="save"
      >
        <h3 id="backup-schedule-heading" class="text-lg font-semibold">
          Schedule
        </h3>
        <fieldset :disabled="busy" class="flex min-w-0 flex-col gap-4">
          <SettingsUIToggle
            v-model="form.enabled"
            title="Scheduled backups"
            description="Pause the schedule without losing its settings."
          />
          <div class="flex flex-col gap-1">
            <span class="text-sm font-semibold">Frequency</span>
            <SegmentedOptions
              label="Backup frequency"
              :selected="form.frequency"
              :options="backupFrequencies"
              class="self-start"
              @select="form.frequency = $event"
            />
          </div>
          <div class="grid min-w-0 grid-cols-1 gap-3 sm:grid-cols-2">
            <label
              v-if="form.frequency === 'weekly'"
              for="backup-weekday"
              class="flex min-w-0 flex-col gap-1"
            >
              Day
              <select
                id="backup-weekday"
                v-model.number="form.weekday"
                class="min-w-0 rounded-md border border-(--contrast-border-color) bg-(--bg-color) px-3 py-2"
              >
                <option v-for="(day, i) in weekdays" :key="day" :value="i">
                  {{ day }}
                </option>
              </select>
            </label>
            <label
              v-if="form.frequency !== 'interval'"
              for="backup-time"
              class="flex min-w-0 flex-col gap-1"
            >
              Time
              <input
                id="backup-time"
                v-model="form.timeOfDay"
                type="time"
                required
                class="min-w-0 rounded-md border border-(--contrast-border-color) bg-(--bg-color) px-3 py-2"
              />
            </label>
            <label
              v-else
              for="backup-interval"
              class="flex min-w-0 flex-col gap-1"
            >
              Hours between backups
              <input
                id="backup-interval"
                v-model.number="form.intervalHours"
                type="number"
                required
                min="1"
                max="168"
                class="min-w-0 rounded-md border border-(--contrast-border-color) bg-(--bg-color) px-3 py-2"
              />
            </label>
            <label
              v-if="form.frequency !== 'interval'"
              for="backup-zone"
              class="flex min-w-0 flex-col gap-1"
            >
              Time zone
              <select
                id="backup-zone"
                v-model="form.timeZone"
                class="min-w-0 rounded-md border border-(--contrast-border-color) bg-(--bg-color) px-3 py-2"
              >
                <option v-for="zone in zones" :key="zone" :value="zone">
                  {{ zone }}
                </option>
              </select>
            </label>
            <label for="backup-keep" class="flex min-w-0 flex-col gap-1">
              Backups to keep
              <input
                id="backup-keep"
                v-model.number="form.keep"
                type="number"
                required
                min="1"
                max="365"
                aria-describedby="backup-keep-hint"
                class="min-w-0 rounded-md border border-(--contrast-border-color) bg-(--bg-color) px-3 py-2"
              />
              <span id="backup-keep-hint" class="text-sm">
                Delb removes the oldest backups after a new one is verified.
              </span>
            </label>
          </div>
          <label for="backup-directory" class="flex min-w-0 flex-col gap-1">
            Backup folder
            <input
              id="backup-directory"
              v-model="form.directory"
              type="text"
              autocomplete="off"
              spellcheck="false"
              :placeholder="status.defaultDirectory"
              aria-describedby="backup-directory-hint"
              class="min-w-0 rounded-md border border-(--contrast-border-color) bg-(--bg-color) px-3 py-2 font-mono text-sm"
            />
            <span id="backup-directory-hint" class="text-sm">
              An absolute path on the server. Leave it blank to use
              <code class="break-all">{{ status.defaultDirectory }}</code
              >. In Docker, mount a volume such as
              <code>-v /srv/delb-backups:/backups</code> and enter
              <code>/backups</code>.
            </span>
          </label>
        </fieldset>
        <div class="flex flex-wrap items-center gap-3">
          <button
            type="submit"
            :disabled="busy || !dirty"
            class="rounded-md bg-(--main-color) px-4 py-2 text-(--contrast-inverse-color) disabled:cursor-not-allowed disabled:opacity-50"
          >
            {{ saving ? 'Saving…' : 'Save' }}
          </button>
          <span v-if="saved && !dirty" role="status" class="text-sm"
            >Saved.</span
          >
        </div>
        <p v-if="saveError" role="alert">{{ saveError }}</p>
      </form>

      <section
        aria-labelledby="backup-files-heading"
        class="flex flex-col gap-2"
      >
        <h3 id="backup-files-heading" class="text-lg font-semibold">
          Backups in this folder
        </h3>
        <p v-if="status.backupsError" role="alert" class="text-sm">
          {{ status.backupsError }}
        </p>
        <p v-else-if="!status.backups.length" class="text-sm">
          No backups yet.
        </p>
        <ul
          v-else
          class="flex flex-col divide-y divide-(--contrast-border-color) text-sm"
        >
          <li
            v-for="file in status.backups"
            :key="file.name"
            class="flex flex-wrap justify-between gap-x-4 gap-y-1 py-2"
          >
            <code class="break-all">{{ file.name }}</code>
            <span class="opacity-70">
              {{ formatBackupTime(file.createdAt, savedZone) }} ·
              {{ formatByteSize(file.sizeBytes) }}
            </span>
          </li>
        </ul>
        <p class="text-sm">
          A backup holds account data and may hold encrypted integration
          credentials, so store it as carefully as the server itself. Book files
          and covers are not included; back up the library folder too.
        </p>
      </section>
    </div>
  </SettingsUIGroup>
</template>
