<script setup lang="ts">
import { computed, nextTick, onMounted, ref, useId, watch } from 'vue';

const props = defineProps<{
  bookId: string;
  pages?: number | null;
  latestPage?: number | null;
  /** The masthead tray shows a heading and Cancel; the reading panel is one line. */
  tray?: boolean;
  entry?: {
    id: string;
    pageNumber: number | null;
    progressPercent: number;
    occurredDate: string;
  };
}>();
const emit = defineEmits<{ logged: []; cancel: [] }>();

function today() {
  const d = new Date();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${d.getFullYear()}-${m}-${day}`;
}

const mode = ref<'page' | 'percent'>(
  props.pages &&
    (!props.entry ||
      (props.entry.pageNumber != null && props.entry.pageNumber <= props.pages))
    ? 'page'
    : 'percent',
);
const value = ref(
  props.entry
    ? String(
        mode.value === 'page'
          ? props.entry.pageNumber
          : props.entry.progressPercent,
      )
    : props.tray && props.latestPage
      ? String(props.latestPage)
      : '',
);
const date = ref(props.entry?.occurredDate ?? today());
const saving = ref(false);
const error = ref('');
const input = ref<HTMLInputElement | null>(null);
const inputId = useId();

watch(
  () => props.pages,
  (pages) => {
    if (!pages) mode.value = 'percent';
  },
);

const label = computed(() =>
  props.entry
    ? mode.value === 'page'
      ? 'Page'
      : 'Percent read'
    : mode.value === 'page'
      ? 'Log your page'
      : 'Log your progress',
);

async function submit() {
  if (saving.value) return;
  error.value = '';
  const raw = value.value.toString().trim();
  const parsed = Number(raw);
  const payload: {
    progressPercent?: number;
    pageNumber?: number;
    occurredAt?: string;
  } = {};
  if (!raw) {
    error.value =
      mode.value === 'page' ? 'Enter a page number.' : 'Enter a percent.';
    return;
  }
  if (mode.value === 'page') {
    if (!Number.isInteger(parsed) || parsed < 0) {
      error.value = 'Use a whole page number.';
      return;
    }
    payload.pageNumber = parsed;
  } else {
    if (!Number.isFinite(parsed) || parsed < 0 || parsed > 100) {
      error.value = 'Use a percent from 0 to 100.';
      return;
    }
    payload.progressPercent = parsed;
  }
  if (date.value.trim()) payload.occurredAt = date.value.trim();
  saving.value = true;
  try {
    const url = `/api/books/${encodeURIComponent(props.bookId)}/progress-logs`;
    const res = await fetch(
      props.entry ? `${url}/${encodeURIComponent(props.entry.id)}` : url,
      {
        method: props.entry ? 'PUT' : 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      },
    );
    const text = await res.text().catch(() => '');
    const json = (text ? JSON.parse(text) : null) as {
      success?: boolean;
      message?: string;
    } | null;
    if (!res.ok || json?.success === false)
      throw new Error(
        json?.message || `Could not save progress (${res.status}).`,
      );
    value.value = '';
    emit('logged');
  } catch (err) {
    error.value =
      err instanceof Error ? err.message : 'Could not save progress.';
  } finally {
    saving.value = false;
  }
}

onMounted(async () => {
  if (!props.tray && !props.entry) return;
  await nextTick();
  input.value?.focus();
});
</script>

<template>
  <form
    class="progress-log"
    :class="{ tray, 'edit-entry': entry }"
    :aria-label="entry ? 'Edit progress entry' : 'Log progress'"
    @submit.prevent="submit"
    @keydown.esc.stop="(tray || entry) && !saving && emit('cancel')"
  >
    <b v-if="tray" class="tray-title">{{ label }}</b>
    <div class="bd-row">
      <label v-if="!tray && !entry" class="lead" :for="inputId">{{
        label
      }}</label>
      <label v-else class="sr-only" :for="inputId">{{
        mode === 'page' ? 'Page' : 'Percent read'
      }}</label>
      <input
        :id="inputId"
        ref="input"
        v-model="value"
        class="bd-input num"
        type="number"
        min="0"
        :max="mode === 'page' ? (pages ?? undefined) : 100"
        :step="mode === 'page' ? 1 : entry ? 'any' : 0.1"
        :placeholder="
          mode === 'page'
            ? latestPage != null
              ? String(latestPage)
              : 'Page'
            : '0–100'
        "
        :disabled="saving"
      />
      <select
        v-if="pages"
        v-model="mode"
        class="bd-select unit"
        aria-label="Progress unit"
        :disabled="saving"
      >
        <option value="page">of {{ pages }}</option>
        <option value="percent">%</option>
      </select>
      <span v-else class="bd-sub">%</span>
      <label class="sr-only" :for="inputId + '-date'">Date</label>
      <input
        :id="inputId + '-date'"
        v-model="date"
        class="bd-input date"
        type="date"
        :required="Boolean(entry)"
        :disabled="saving"
      />
      <button
        v-if="!entry"
        type="submit"
        class="bd-btn small"
        :class="tray ? 'primary' : 'line'"
        :disabled="saving"
      >
        {{
          saving
            ? 'Saving…'
            : tray
              ? `Save ${mode === 'page' ? 'page' : 'progress'}`
              : 'Save'
        }}
      </button>
      <button
        v-if="tray"
        type="button"
        class="bd-btn quiet small"
        :disabled="saving"
        @click="emit('cancel')"
      >
        Cancel
      </button>
      <div v-if="entry" class="entry-actions">
        <button
          type="button"
          class="history-action"
          title="Cancel edit"
          aria-label="Cancel edit"
          :disabled="saving"
          @click="emit('cancel')"
        >
          <Icon name="lucide:x" aria-hidden="true" />
        </button>
        <button
          type="submit"
          class="history-action"
          title="Save changes"
          :aria-label="saving ? 'Saving changes' : 'Save changes'"
          :disabled="saving"
        >
          <Icon
            :name="saving ? 'lucide:loader-circle' : 'lucide:check'"
            :class="{ 'animate-spin': saving }"
            aria-hidden="true"
          />
        </button>
      </div>
    </div>
    <p v-if="error" role="alert" class="bd-error">{{ error }}</p>
    <p v-else-if="tray" class="bd-note">
      Your reading saves on its own. It is never part of a catalog edit.
    </p>
  </form>
</template>

<style scoped>
.progress-log {
  display: grid;
  gap: 10px;
  margin-top: 20px;
}
.progress-log.tray {
  margin-top: 0;
  padding: 16px 0;
  border-bottom: 1px solid var(--bd-line);
}
.progress-log.edit-entry {
  gap: 4px;
  margin-top: 0;
}
.edit-entry .bd-row {
  gap: 6px;
  min-height: 42px;
  padding-block: 3px;
}
.edit-entry .bd-input.num {
  width: 4rem;
}
.entry-actions {
  display: flex;
  gap: 6px;
  margin-inline-start: auto;
}
.tray-title {
  font-weight: 650;
}
.lead {
  font-weight: 600;
  font-size: 0.92rem;
  margin-right: 4px;
}
.bd-input.num {
  width: 6.5rem;
}
.bd-input.date {
  width: auto;
  min-width: 0;
}
.unit {
  min-height: 36px;
  font-size: 0.86rem;
}
@media (max-width: 430px) {
  .edit-entry .bd-row {
    gap: 4px;
  }
  .edit-entry .bd-input.num {
    width: 3.5rem;
    padding-inline: 6px;
  }
  .edit-entry .bd-input.date {
    width: 8.25rem;
    padding-inline: 6px;
  }
  .edit-entry .unit {
    padding-inline: 6px;
  }
  .entry-actions {
    gap: 2px;
  }
}
</style>
