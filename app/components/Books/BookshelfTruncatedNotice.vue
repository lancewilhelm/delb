<script setup lang="ts">
import { RouterLink } from 'vue-router';

defineOptions({ name: 'BookshelfTruncatedNotice' });
/** How many books the bookshelf shows, and how many the reader can see. */
defineProps<{ shown: number; total: number }>();
const emit = defineEmits<{ showAll: [] }>();
</script>

<template>
  <div class="truncated-notice" role="status">
    <Icon name="lucide:info" aria-hidden="true" />
    <p>
      This bookshelf shows the first {{ shown.toLocaleString('en-US') }} of
      {{ total.toLocaleString('en-US') }} books. Filter your library in
      <button type="button" @click="emit('showAll')">All books</button>, or
      arrange a smaller set in <RouterLink to="/shelves">Shelves</RouterLink>.
    </p>
  </div>
</template>

<style scoped>
.truncated-notice {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 8px;
  padding: 8px 12px;
  border: 1px solid var(--contrast-border-color);
  border-radius: 8px;
  background: var(--sub-alt-color);
  color: var(--contrast-text-color);
  font-size: 13px;
}
.truncated-notice > :first-child {
  flex: 0 0 auto;
}
.truncated-notice :is(a, button) {
  color: var(--contrast-main-color);
  text-decoration: underline;
  cursor: pointer;
}
.truncated-notice :is(a, button):focus-visible {
  outline: 2px solid var(--contrast-main-color);
  outline-offset: 2px;
}
</style>
