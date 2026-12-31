<script setup lang="ts" generic="V extends BookPageView">
import type { BookPageView } from '~/stores/ui';
import BooksViewSettings from '~/components/Books/BooksViewSettings.vue';
defineOptions({ name: 'BooksViewToggle' });

const VIEWS = {
  details: { label: 'Details View', icon: 'lucide:layout-list' },
  grid: { label: 'Grid View', icon: 'lucide:layout-grid' },
  list: { label: 'List View', icon: 'lucide:list' },
  bookshelf: { label: 'Bookshelf View', icon: 'lucide:library-big' },
  pile: { label: 'Pile View', icon: 'lucide:layers' },
} satisfies Record<BookPageView, { label: string; icon: string }>;

/** The views that a page offers, and the one that it shows. */
defineProps<{ views: readonly V[]; mode: V }>();
const emit = defineEmits<{ select: [view: V] }>();
</script>

<template>
  <div
    class="flex items-center gap-1 border-(--contrast-border-color) rounded-md p-0.5 bg-(--bg-color)"
    role="group"
    aria-label="Books view mode"
  >
    <button
      v-for="view in views"
      :key="view"
      v-tooltip="VIEWS[view].label"
      :aria-label="VIEWS[view].label"
      type="button"
      class="flex items-center gap-1 px-2 py-1 rounded text-sm transition text-(--contrast-main-color)"
      :class="
        mode === view ? 'bg-(--sub-color)/25' : 'opacity-70 hover:opacity-100'
      "
      :aria-pressed="mode === view"
      @click="mode !== view && emit('select', view)"
    >
      <Icon :name="VIEWS[view].icon" class="text-base" />
    </button>
    <BooksViewSettings v-if="mode === 'grid' || mode === 'list'" :mode="mode">
      <slot name="settings" />
    </BooksViewSettings>
  </div>
</template>
