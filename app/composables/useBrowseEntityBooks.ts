import { useUiStore } from '~/stores/ui';
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';

export function useBrowseEntityBooks(
  kind: 'author' | 'publisher' | 'tag' | 'genre',
  refreshHeader: () => Promise<void>,
  resetHeader?: () => void,
) {
  const route = useRoute();
  const uiStore = useUiStore();
  const entityId = computed(() =>
    decodeURIComponent(String(route.params.id || '').trim()),
  );
  const endpoint = computed(() =>
    entityId.value
      ? `/api/${kind}s/${encodeURIComponent(entityId.value)}/books`
      : '/api/books',
  );

  const errorMessage = ref<string | null>(null);
  const bookCount = ref(0);
  const gridKey = ref(0);
  const mounted = ref(false);
  const effectiveBooksViewMode = computed(() =>
    mounted.value ? uiStore.booksViewMode : 'grid',
  );

  watch(entityId, async () => {
    errorMessage.value = null;
    resetHeader?.();
    bookCount.value = 0;
    gridKey.value++;
    await refreshHeader();
  });

  onMounted(async () => {
    mounted.value = true;
    await refreshHeader();
  });

  return {
    entityId,
    endpoint,
    errorMessage,
    bookCount,
    gridKey,
    effectiveBooksViewMode,
  };
}
