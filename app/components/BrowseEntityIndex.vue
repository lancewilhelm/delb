<script setup lang="ts">
import { ref } from 'vue';
import AppHeader from '~/components/AppHeader.vue';
import BrowseCardArtSelect from '~/components/BrowseCardArtSelect.vue';
import BrowseCardGrid from '~/components/BrowseCardGrid.vue';
import BrowseEntityActions from '~/components/BrowseEntityActions.vue';
import EntityPaginationControl from '~/components/EntityPaginationControl.vue';
import AppViewBar from '~/components/AppViewBar.vue';
import { useAuth } from '~/composables/useAuth';
import {
  fetchBrowseEntityPage,
  useEntityPagination,
} from '~/composables/useEntityPagination';
import { useHead } from '~/composables/useHead';
import { useUserSettingsStore } from '~/stores/userSettings';
import {
  BROWSE_ENTITY_KINDS,
  browseCardPreviewLimit,
  type BrowseCardPage,
  type BrowseCardRow,
  type BrowseEntityKind,
} from '~/utils/browseCards';
import type { CardArtStyle } from '~/utils/dashboardArt';

const props = defineProps<{ page: Exclude<BrowseCardPage, 'shelves'> }>();
const page = props.page;
const kind = (Object.keys(BROWSE_ENTITY_KINDS) as BrowseEntityKind[]).find(
  (key) => BROWSE_ENTITY_KINDS[key].plural === page,
)!;

useHead({ title: page === 'genres' ? 'Genres' : 'Home' });

const { isAdmin } = useAuth();
// Tag and genre cards have only the context menu.
const hasActionsButton = page !== 'tags' && page !== 'genres';
const actions = ref<InstanceType<typeof BrowseEntityActions> | null>(null);
const filterInput = ref<HTMLInputElement | null>(null);
function onCardContextMenu(event: MouseEvent, row: BrowseCardRow) {
  if (!isAdmin.value) return;
  event.preventDefault();
  const card = event.currentTarget;
  const link = card instanceof HTMLElement ? card.querySelector('a') : null;
  actions.value?.openFor(row, {
    kind: 'pointer',
    x: event.clientX,
    y: event.clientY,
    returnFocus: link,
  });
}

function onCardKey(event: KeyboardEvent, row: BrowseCardRow) {
  if (
    !isAdmin.value ||
    !(event.key === 'ContextMenu' || (event.shiftKey && event.key === 'F10'))
  )
    return;
  const anchor = event.target;
  if (!(anchor instanceof HTMLElement)) return;
  event.preventDefault();
  actions.value?.openFor(row, { kind: 'anchor', anchor, returnFocus: anchor });
}

function onCardActions(anchor: HTMLElement, row: BrowseCardRow) {
  actions.value?.openFor(row, { kind: 'anchor', anchor, returnFocus: anchor });
}

function focusFilter() {
  filterInput.value?.focus();
}

const search = ref('');
const userSettingsStore = useUserSettingsStore();
const cardArt = userSettingsStore.settingRef<CardArtStyle>(
  `browseCardArt.${page}`,
);
const coverLimitPage = page === 'genres' ? 'tags' : page;
const maxCovers = userSettingsStore.settingRef<number>(
  `coverStyle.${coverLimitPage}MaxCovers`,
);
const { rows, hasMore, loading, error, scrollRoot, reset, loadMore, retry } =
  useEntityPagination({
    inputs: () => ({
      search: search.value,
      previewLimit: browseCardPreviewLimit(maxCovers.value),
    }),
    fetchPage: (query) => fetchBrowseEntityPage(page, query),
    failureMessage: `Failed to load ${page}`,
  });
</script>

<template>
  <div class="flex flex-col w-full h-full overflow-hidden">
    <AppHeader class="w-full" />
    <BrowseEntityActions
      ref="actions"
      :kind="kind"
      :show-trigger="false"
      :focus-fallback="focusFilter"
      @changed="reset()"
    />

    <div class="flex w-full h-full overflow-hidden">
      <div class="flex-1 overflow-hidden flex flex-col min-h-0">
        <AppViewBar />

        <div class="flex-1 min-h-0 overflow-hidden flex flex-col">
          <div
            ref="scrollRoot"
            class="flex-1 min-h-0 overflow-auto p-4 space-y-6"
          >
            <div class="flex flex-wrap items-center justify-between gap-3">
              <input
                ref="filterInput"
                v-model="search"
                class="px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color) text-sm w-56"
                :placeholder="`Filter ${page}...`"
                type="text"
              />
              <BrowseCardArtSelect v-model="cardArt" />
            </div>

            <div v-if="loading && !rows.length" class="text-sm opacity-80">
              Loading...
            </div>

            <div v-else-if="!rows.length && !error" class="text-sm opacity-80">
              No {{ page }} found in the library.
            </div>

            <BrowseCardGrid
              v-else
              :page="page"
              :rows="rows"
              :art-style="cardArt"
              :show-actions="isAdmin && hasActionsButton"
              @card-contextmenu="onCardContextMenu"
              @card-keydown="onCardKey"
              @card-actions="onCardActions"
            />
            <EntityPaginationControl
              :root="scrollRoot"
              :row-count="rows.length"
              :has-more="hasMore"
              :loading="loading"
              :error="error"
              @load="loadMore"
              @retry="retry"
            />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
