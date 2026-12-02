<script setup lang="ts">
import { useHead } from '~/composables/useHead';
import { useBrowseEntityBooks } from '~/composables/useBrowseEntityBooks';
import { $fetch } from '~/utils/apiFetch';
import { ref } from 'vue';
import BrowseEntityDetailFrame from '~/components/BrowseEntityDetailFrame.vue';
type FetchErrorLike = {
  data?: { message?: string };
  statusMessage?: string;
  message?: string;
};

const props = defineProps<{ kind: 'author' | 'publisher' }>();
const kind = props.kind;
const label = kind === 'author' ? 'Author' : 'Publisher';

const entityName = ref(label);
const {
  entityId,
  endpoint,
  errorMessage,
  bookCount,
  gridKey,
  effectiveBooksViewMode,
} = useBrowseEntityBooks(kind, refreshHeaderName);

if (kind === 'publisher') {
  useHead({ title: `${label} · ${label}` });
}

async function refreshHeaderName() {
  if (!entityId.value) return;

  try {
    const query: Record<string, string | number> = { limit: 1 };

    const res = await $fetch<{
      data?: Partial<Record<typeof kind, { id: string; name: string } | null>>;
    }>(endpoint.value, {
      method: 'GET',
      query,
    });

    const name = res?.data?.[kind]?.name;
    if (name) {
      entityName.value = name;
    } else if (entityId.value.startsWith('name:')) {
      const raw = entityId.value.slice('name:'.length);
      entityName.value = raw || label;
    } else {
      entityName.value = label;
    }

    useHead({ title: `${entityName.value} · ${label}` });
  } catch (err) {
    const e = err as FetchErrorLike;
    errorMessage.value =
      e?.data?.message ||
      e?.statusMessage ||
      e?.message ||
      `Failed to load ${kind}`;
  }
}
</script>

<template>
  <BrowseEntityDetailFrame
    :mode="effectiveBooksViewMode"
    :scope-key="gridKey"
    :endpoint="endpoint"
    :error-message="errorMessage"
    :fill-height="kind === 'publisher'"
    @error="errorMessage = $event"
    @update:count="bookCount = $event"
  >
    <template #heading>
      <div class="flex flex-col">
        <div class="text-2xl sm:text-3xl font-serif truncate">
          {{ entityName }}
        </div>

        <div
          class="text-sm sm:text-md opacity-70 italic text-(--contrast-sub-color)"
        >
          {{ bookCount }} book{{ bookCount === 1 ? '' : 's' }}
        </div>
      </div>
    </template>
  </BrowseEntityDetailFrame>
</template>
