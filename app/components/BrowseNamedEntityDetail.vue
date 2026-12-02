<script setup lang="ts">
import { useHead } from '~/composables/useHead';
import { useUiStore } from '~/stores/ui';
import { $fetch } from '~/utils/apiFetch';
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import BrowseEntityDetailFrame from '~/components/BrowseEntityDetailFrame.vue';
type FetchErrorLike = {
  data?: { message?: string };
  statusMessage?: string;
  message?: string;
};

const props = defineProps<{ kind: 'author' | 'publisher' }>();
const kind = props.kind;
const label = kind === 'author' ? 'Author' : 'Publisher';

const route = useRoute();
const uiStore = useUiStore();

const entityParam = computed(() => String(route.params.id || '').trim());
const entityId = computed(() => decodeURIComponent(entityParam.value));

const errorMessage = ref<string | null>(null);
const entityName = ref(label);
const bookCount = ref<number>(0);

const gridKey = ref(0);

const booksViewMode = computed(() => uiStore.booksViewMode);
const hydrated = ref(false);
onMounted(() => {
  hydrated.value = true;
});
const effectiveBooksViewMode = computed(() =>
  hydrated.value ? booksViewMode.value : 'grid',
);

const endpoint = computed(() => {
  if (!entityId.value) return '/api/books';
  return `/api/${kind}s/${encodeURIComponent(entityId.value)}/books`;
});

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

function handleGridError(message: string) {
  errorMessage.value = message;
}

watch(entityId, async () => {
  errorMessage.value = null;
  bookCount.value = 0;
  gridKey.value++;
  await refreshHeaderName();
});

onMounted(async () => {
  await refreshHeaderName();
});
</script>

<template>
  <BrowseEntityDetailFrame
    :mode="effectiveBooksViewMode"
    :scope-key="gridKey"
    :endpoint="endpoint"
    :error-message="errorMessage"
    :fill-height="kind === 'publisher'"
    @error="handleGridError"
    @update:count="(n: number) => (bookCount = n)"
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
