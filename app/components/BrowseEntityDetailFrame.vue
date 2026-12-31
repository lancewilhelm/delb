<script setup lang="ts">
import BooksInfiniteGrid from '~/components/Books/BooksInfiniteGrid.vue';
import BooksInfiniteList from '~/components/Books/BooksInfiniteList.vue';
import AppHeader from '~/components/AppHeader.vue';
import BooksSortDropdown from '~/components/Books/SortDropdown.vue';
import BooksViewToggle from '~/components/Books/BooksViewToggle.vue';
import ViewSelectorDropdown from '~/components/ViewSelectorDropdown.vue';
import { useUiStore, type BooksViewMode } from '~/stores/ui';

defineProps<{
  mode: BooksViewMode;
  scopeKey: number;
  endpoint: string;
  errorMessage: string | null;
  fillHeight?: boolean;
}>();

const uiStore = useUiStore();

const emit = defineEmits<{
  error: [message: string];
  'update:count': [count: number];
}>();
</script>

<template>
  <div class="flex flex-col w-full h-full overflow-hidden">
    <AppHeader class="w-full" />
    <div class="px-2 shrink-0 border-b border-(--contrast-border-color)">
      <div class="flex items-center justify-between gap-2">
        <ViewSelectorDropdown />
        <div class="flex items-center gap-3">
          <BooksSortDropdown /><BooksViewToggle
            :views="['details', 'grid', 'list']"
            :mode="mode"
            @select="uiStore.setBooksViewMode"
          />
        </div>
      </div>
    </div>

    <div
      class="overflow-hidden flex flex-col min-h-0"
      :class="fillHeight ? 'w-full h-full' : 'flex-1'"
    >
      <div class="p-4 shrink-0">
        <div class="flex items-center gap-2 text-(--contrast-main-color)">
          <Icon
            v-tooltip="'Go back'"
            name="lucide:arrow-left"
            class="opacity-80 hover:opacity-100 cursor-pointer text-3xl"
            @click="$router.back()"
          />

          <slot name="heading" />
        </div>

        <div
          v-if="errorMessage"
          class="text-sm [--contrast-status-color:var(--color-red-600)] mt-2 contrast-status"
        >
          {{ errorMessage }}
        </div>
      </div>

      <component
        :is="mode === 'grid' ? BooksInfiniteGrid : BooksInfiniteList"
        :key="`${scopeKey}-${mode}`"
        :details="mode === 'details' || undefined"
        :endpoint="endpoint"
        :sort="uiStore.booksSortKey"
        :sort-dir="uiStore.booksSortDirection"
        class="flex-1 min-h-0"
        @error="emit('error', $event)"
        @update:count="emit('update:count', $event)"
      />
    </div>
  </div>
</template>
