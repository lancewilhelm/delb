<script setup lang="ts">
import SettingsUIGroup from '~/components/Settings/UI/SettingsUIGroup.vue';
import { useToastStore } from '~/stores/toast';
import { $fetch } from '~/utils/apiFetch';
import { fetchErrorText } from '~/utils/responseError';
import { onMounted, ref } from 'vue';
defineOptions({ name: 'SettingsAdminNames' });

type SimilarName = { id: string; name: string; bookCount: number };
type SimilarNameGroup = {
  kind: 'authors' | 'series' | 'publishers';
  names: SimilarName[];
};
/** One group on the page, with the name to keep. */
type Row = SimilarNameGroup & { key: string; keep: string };

const KIND_LABELS = {
  authors: 'Authors',
  series: 'Series',
  publishers: 'Publishers',
} as const;
const ENDPOINT = '/api/settings/admin/similar-names';

const toastStore = useToastStore();
const rows = ref<Row[] | null>(null);
const loadError = ref('');
const pendingKey = ref('');

async function load() {
  loadError.value = '';
  try {
    const { data } = await $fetch<{ data: { groups: SimilarNameGroup[] } }>(
      ENDPOINT,
    );
    // Keep the choices in groups that the last change did not touch.
    const choices = new Map(rows.value?.map((row) => [row.key, row.keep]));
    rows.value = data.groups.map((group) => {
      const key = group.names.map((name) => name.id).join(' ');
      return { ...group, key, keep: choices.get(key) ?? group.names[0]!.id };
    });
  } catch (e) {
    loadError.value = fetchErrorText(e, 'Could not load similar names.');
  }
}
onMounted(load);

/** Runs one change, then reloads, because each change can alter other groups. */
async function change(row: Row, run: () => Promise<string>) {
  if (pendingKey.value) return;
  pendingKey.value = row.key;
  try {
    toastStore.show(await run(), { tone: 'success' });
  } catch (e) {
    toastStore.show(fetchErrorText(e, 'Could not save. Try again.'), {
      tone: 'error',
    });
  }
  await load();
  pendingKey.value = '';
}

function merge(row: Row) {
  return change(row, async () => {
    const target = row.names.find((name) => name.id === row.keep)!;
    for (const source of row.names) {
      if (source.id === target.id) continue;
      await $fetch(`/api/${row.kind}/${encodeURIComponent(source.id)}/merge`, {
        method: 'POST',
        body: { targetId: target.id },
      });
    }
    return `Merged into ${target.name}`;
  });
}

/** Without `name`, every name in the group is different from the others. */
function dismiss(row: Row, name?: SimilarName) {
  return change(row, async () => {
    await $fetch(`${ENDPOINT}/dismiss`, {
      method: 'POST',
      body: {
        kind: row.kind,
        ids: row.names.map(({ id }) => id),
        id: name?.id ?? '',
      },
    });
    return name
      ? `${name.name} is not the same`
      : 'Delb will not suggest these again';
  });
}
</script>

<template>
  <SettingsUIGroup title="Similar names" icon="lucide:combine">
    <div class="flex w-full flex-col gap-4">
      <p class="m-0 text-sm text-(--ui-muted)">
        Choose the name to keep. Delb moves the books and deletes the other
        names.
      </p>

      <div v-if="loadError" role="alert" class="flex items-center gap-3">
        <span class="text-sm text-(--ui-error-ink)">{{ loadError }}</span>
        <button
          type="button"
          class="ui-btn ui-btn--secondary ui-btn--sm"
          @click="load"
        >
          Try again
        </button>
      </div>
      <p v-else-if="!rows" class="text-sm text-(--ui-muted)">Loading…</p>
      <p v-else-if="rows.length === 0" class="text-sm">
        No similar names found.
      </p>

      <fieldset
        v-for="row in rows ?? []"
        :key="row.key"
        class="m-0 min-w-0 rounded-lg border border-(--ui-border) p-4"
        :disabled="pendingKey !== ''"
        :aria-label="`${KIND_LABELS[row.kind]}: ${row.names.map((n) => n.name).join(', ')}`"
        data-similar-names
      >
        <div class="mb-2 text-sm text-(--ui-muted)">
          {{ KIND_LABELS[row.kind] }}
        </div>
        <div
          v-for="name in row.names"
          :key="name.id"
          class="flex items-center gap-2"
        >
          <label
            class="flex min-w-0 flex-1 cursor-pointer items-center gap-2.5 py-2"
          >
            <input
              v-model="row.keep"
              type="radio"
              class="sr-only ui-checkbox-input"
              :name="row.key"
              :value="name.id"
            />
            <span class="ui-checkbox-box rounded-full!" aria-hidden="true">
              <Icon
                v-if="row.keep === name.id"
                name="lucide:check"
                class="text-xs"
              />
            </span>
            <span class="min-w-0 flex-1 wrap-anywhere">{{ name.name }}</span>
            <span class="shrink-0 text-sm text-(--ui-muted)">
              {{ name.bookCount }}
              {{ name.bookCount === 1 ? 'book' : 'books' }}
            </span>
          </label>
          <button
            v-if="row.names.length > 2"
            type="button"
            class="ui-btn ui-btn--quiet ui-btn--sm shrink-0"
            :aria-label="`${name.name} is not the same`"
            title="Not the same"
            @click="dismiss(row, name)"
          >
            <Icon name="lucide:x" />
          </button>
        </div>
        <div class="mt-3 flex justify-end gap-2">
          <button
            type="button"
            class="ui-btn ui-btn--secondary"
            @click="dismiss(row)"
          >
            Not the same
          </button>
          <button
            type="button"
            class="ui-btn ui-btn--primary"
            @click="merge(row)"
          >
            {{ pendingKey === row.key ? 'Saving…' : 'Merge' }}
          </button>
        </div>
      </fieldset>
    </div>
  </SettingsUIGroup>
</template>
