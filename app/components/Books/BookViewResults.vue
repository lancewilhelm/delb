<script setup lang="ts">
defineProps<{
  hasLoadedBooks: boolean;
  loading: boolean;
  hasMore: boolean;
  errorMessage: string | null;
  emptyMessage: string;
  footerClass: string;
}>();
</script>

<template>
  <div v-if="errorMessage" class="text-sm text-(--contrast-error-color) mb-3">
    {{ errorMessage }}
  </div>

  <slot name="debug" />

  <div v-if="loading && !hasLoadedBooks" class="text-sm opacity-80">
    Loading...
  </div>
  <div v-else-if="!hasLoadedBooks && !hasMore" class="text-sm opacity-80">
    {{ emptyMessage }}
  </div>
  <div v-else class="w-full">
    <slot />
  </div>

  <div v-if="hasLoadedBooks || hasMore" :class="footerClass">
    <slot name="sentinel" />
    <div class="text-sm opacity-70">
      <span v-if="loading">Loading…</span>
      <span v-else-if="!hasMore">No more results</span>
      <span v-else>Scroll to load more…</span>
    </div>
  </div>
</template>
