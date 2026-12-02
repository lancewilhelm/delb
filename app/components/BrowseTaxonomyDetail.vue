<script setup lang="ts">
import { useHead } from '~/composables/useHead';
import { useBrowseEntityBooks } from '~/composables/useBrowseEntityBooks';
import { $fetch } from '~/utils/apiFetch';
import { navigateTo } from '~/utils/navigation';
import { ref } from 'vue';
import BrowseEntityDetailFrame from '~/components/BrowseEntityDetailFrame.vue';
import BrowseEntityActions from '~/components/BrowseEntityActions.vue';
type TaxonomyKind = 'tag' | 'genre';
type Entity = { id: string; name: string };

type FetchErrorLike = {
  data?: { message?: string };
  statusMessage?: string;
  message?: string;
};

const { kind } = defineProps<{ kind: TaxonomyKind }>();
const kindLabel = kind === 'tag' ? 'Tag' : 'Genre';
const browsePath = `/${kind}s`;

const entityName = ref<string>(kindLabel);
const loadedEntity = ref<Entity | null>(null);
let headerGeneration = 0;
const {
  entityId,
  endpoint,
  errorMessage,
  bookCount,
  gridKey,
  effectiveBooksViewMode,
} = useBrowseEntityBooks(kind, refreshHeaderName, () => {
  loadedEntity.value = null;
});

async function refreshHeaderName() {
  const generation = ++headerGeneration;
  const requestedId = entityId.value;
  const requestedEndpoint = endpoint.value;
  loadedEntity.value = null;
  if (!requestedId) return;

  if (generation !== headerGeneration) return;
  try {
    const query: Record<string, string | number> = { limit: 1 };

    const res = await $fetch<{
      data?: Partial<Record<TaxonomyKind, Entity | null>>;
    }>(requestedEndpoint, {
      method: 'GET',
      query,
    });

    if (generation !== headerGeneration || requestedId !== entityId.value)
      return;
    const entity = res?.data?.[kind];
    if (entity?.id === requestedId) {
      loadedEntity.value = entity;
      entityName.value = entity.name;
    } else if (requestedId.startsWith('name:')) {
      const raw = requestedId.slice('name:'.length);
      entityName.value = raw || kindLabel;
    } else {
      entityName.value = kindLabel;
    }

    useHead({ title: `${entityName.value} · ${kindLabel}` });
  } catch (err) {
    if (generation !== headerGeneration) return;
    const e = err as FetchErrorLike;
    errorMessage.value =
      e?.data?.message ||
      e?.statusMessage ||
      e?.message ||
      `Failed to load ${kind}`;
  }
}

function onEntityChanged(targetId?: string) {
  void navigateTo(
    targetId ? `${browsePath}/${encodeURIComponent(targetId)}` : browsePath,
  );
}
</script>

<template>
  <BrowseEntityDetailFrame
    :mode="effectiveBooksViewMode"
    :scope-key="gridKey"
    :endpoint="endpoint"
    :error-message="errorMessage"
    @error="errorMessage = $event"
    @update:count="bookCount = $event"
  >
    <template #heading>
      <div class="text-2xl sm:text-3xl font-serif truncate">
        {{ entityName }}
      </div>

      <BrowseEntityActions
        v-if="loadedEntity?.id === entityId"
        :kind="kind"
        :entity="loadedEntity"
        @changed="onEntityChanged"
      />
      <div
        class="text-sm sm:text-md opacity-70 italic text-(--contrast-sub-color)"
      >
        {{ bookCount }} book{{ bookCount === 1 ? '' : 's' }}
      </div>
    </template>
  </BrowseEntityDetailFrame>
</template>
