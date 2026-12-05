<script setup lang="ts">
import BooksViewFieldsSettings from '~/components/Books/BooksViewFieldsSettings.vue';
import UiPopover from '~/components/ui/UiPopover.vue';
import type { BookViewMode } from '~/utils/bookFields';

defineProps<{ mode: BookViewMode }>();
</script>

<template>
  <UiPopover
    :label="`${mode === 'grid' ? 'Grid' : 'List'} view settings`"
    focus-selector="input"
    panel-class="absolute right-0 mt-2 w-80 max-w-[calc(100vw-2rem)] max-h-[70vh] overflow-y-auto border border-(--contrast-border-color) bg-(--bg-color) rounded-md shadow-lg z-50 p-3"
  >
    <template #trigger="{ open, toggle, panelId }">
      <button
        type="button"
        class="flex items-center px-2 py-1 text-(--contrast-main-color)"
        :aria-label="`${mode === 'grid' ? 'Grid' : 'List'} view settings`"
        :aria-expanded="open"
        :aria-controls="open ? panelId : undefined"
        aria-haspopup="dialog"
        @click="toggle"
      >
        <Icon name="lucide:sliders-horizontal" />
      </button>
    </template>

    <template #default="{ close }">
      <div class="flex items-center justify-between mb-2">
        <div class="text-sm font-semibold">
          {{ mode === 'grid' ? 'Grid' : 'List' }} view settings
        </div>
        <button
          type="button"
          aria-label="Close view settings"
          @click="close(true)"
        >
          <Icon name="lucide:x" />
        </button>
      </div>
      <BooksViewFieldsSettings :key="mode" :mode="mode" />
    </template>
  </UiPopover>
</template>
