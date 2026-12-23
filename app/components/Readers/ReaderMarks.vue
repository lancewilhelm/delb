<script setup lang="ts">
import { computed } from 'vue';
import {
  HIGHLIGHT_COLORS,
  type Bookmark,
  type Highlight,
} from '~/utils/readerMarks';

// The panel with everything that the reader marked, in reading order.
const props = defineProps<{
  highlights: Highlight[];
  bookmarks: Bookmark[];
  failed: boolean;
}>();
defineEmits<{
  highlight: [highlight: Highlight];
  bookmark: [bookmark: Bookmark];
  removeBookmark: [bookmark: Bookmark];
  copy: [];
  retry: [];
}>();

type Mark = { key: string; progress: number } & (
  | { highlight: Highlight; bookmark?: undefined }
  | { bookmark: Bookmark; highlight?: undefined }
);

const marks = computed<Mark[]>(() =>
  [
    ...props.bookmarks.map((bookmark) => ({
      key: `b-${bookmark.id}`,
      progress: bookmark.progress,
      bookmark,
    })),
    ...props.highlights.map((highlight) => ({
      key: `h-${highlight.id}`,
      progress: highlight.progress ?? 100,
      highlight,
    })),
  ].sort((a, b) => a.progress - b.progress),
);
</script>

<template>
  <div class="min-h-0 flex-1 overflow-y-auto pb-4">
    <p v-if="failed" role="alert" class="px-4 py-2 text-sm">
      Your highlights could not be loaded.
      <button type="button" class="underline" @click="$emit('retry')">
        Try again
      </button>
    </p>
    <p v-else-if="!marks.length" class="px-4 py-2 text-sm reader-muted">
      Select text in the book to highlight it or add a note. Bookmark a page
      with the bookmark button, or press B.
    </p>
    <ol class="m-0 list-none p-0" aria-label="Highlights and bookmarks">
      <li v-for="mark in marks" :key="mark.key" class="relative">
        <button
          v-if="mark.highlight"
          type="button"
          class="reader-row reader-result"
          @click="$emit('highlight', mark.highlight)"
        >
          <span
            v-if="mark.highlight.location"
            class="mb-1 block truncate text-xs reader-muted"
            >{{ mark.highlight.location }}</span
          >
          <span
            class="reader-marked"
            :style="{
              borderColor: `rgb(${HIGHLIGHT_COLORS[mark.highlight.color || 'yellow'].rgb})`,
            }"
            >{{ mark.highlight.text }}</span
          >
          <span v-if="mark.highlight.note" class="reader-marked-note">{{
            mark.highlight.note
          }}</span>
        </button>
        <template v-else>
          <button
            type="button"
            class="reader-row reader-row--split"
            @click="$emit('bookmark', mark.bookmark)"
          >
            <Icon name="lucide:bookmark" class="shrink-0 text-base" />
            <span class="min-w-0 flex-1 truncate pr-8">{{
              mark.bookmark.label
            }}</span>
          </button>
          <button
            type="button"
            class="reader-icon-btn absolute top-0 right-2"
            :aria-label="`Delete bookmark ${mark.bookmark.label}`"
            @click="$emit('removeBookmark', mark.bookmark)"
          >
            <Icon name="lucide:x" class="text-base" />
          </button>
        </template>
      </li>
    </ol>
    <button
      v-if="highlights.length"
      type="button"
      class="reader-card-action mx-1.5 mt-2"
      @click="$emit('copy')"
    >
      Copy highlights as Markdown
    </button>
  </div>
</template>
