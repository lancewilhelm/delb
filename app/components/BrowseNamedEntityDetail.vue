<script setup lang="ts">
import { useHead } from '~/composables/useHead';
import { useUiStore } from '~/stores/ui';
import { $fetch } from '~/utils/apiFetch';
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import AppHeader from '~/components/AppHeader.vue';
import BooksInfiniteGrid from '~/components/Books/BooksInfiniteGrid.vue';
import BooksInfiniteList from '~/components/Books/BooksInfiniteList.vue';
import BooksSortDropdown from '~/components/Books/SortDropdown.vue';
import BooksViewToggle from '~/components/Books/BooksViewToggle.vue';
import ViewSelectorDropdown from '~/components/ViewSelectorDropdown.vue';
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
  <div class="flex flex-col w-full h-full overflow-hidden">
    <AppHeader class="w-full" />

    <div class="px-2 shrink-0 border-b border-(--contrast-border-color)">
      <div class="flex items-center justify-between gap-2">
        <ViewSelectorDropdown />
        <div class="flex items-center gap-3">
          <BooksSortDropdown /><BooksViewToggle />
        </div>
      </div>
    </div>

    <div
      class="overflow-hidden flex flex-col min-h-0"
      :class="kind === 'author' ? 'flex-1' : 'w-full h-full'"
    >
      <div class="p-4 shrink-0">
        <div class="flex items-center gap-2 text-(--contrast-main-color)">
          <Icon
            v-tooltip="'Go back'"
            name="lucide:arrow-left"
            class="opacity-80 hover:opacity-100 cursor-pointer text-3xl"
            @click="$router.back()"
          />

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
        </div>

        <div
          v-if="errorMessage"
          class="text-sm [--contrast-status-color:var(--color-red-600)] mt-2 contrast-status"
        >
          {{ errorMessage }}
        </div>
      </div>

      <BooksInfiniteGrid
        v-if="effectiveBooksViewMode === 'grid'"
        :key="`${gridKey}-${effectiveBooksViewMode}`"
        :endpoint="endpoint"
        :sort="uiStore.booksSortKey"
        :sort-dir="uiStore.booksSortDirection"
        class="flex-1 min-h-0"
        @error="handleGridError"
        @update:count="(n: number) => (bookCount = n)"
      />
      <BooksInfiniteList
        v-else
        :key="`${gridKey}-${effectiveBooksViewMode}`"
        :endpoint="endpoint"
        :sort="uiStore.booksSortKey"
        :sort-dir="uiStore.booksSortDirection"
        class="flex-1 min-h-0"
        @error="handleGridError"
        @update:count="(n: number) => (bookCount = n)"
      />
    </div>
  </div>
</template>
