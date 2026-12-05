<script setup lang="ts">
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import AppToast from '~/components/AppToast.vue';
import { addedBooksToastText, useAddedBooksStore } from '~/stores/addedBooks';

const store = useAddedBooksStore();
const text = computed(() => store.toast && addedBooksToastText(store.toast));
</script>

<template>
  <AppToast
    :toast-key="store.toast?.id ?? null"
    @hold="store.holdToast()"
    @release="store.releaseToast()"
  >
    <template v-if="store.toast && text">
      <Icon
        name="lucide:book-check"
        class="w-4 h-4 shrink-0 text-(--contrast-main-color)"
      />
      <span class="min-w-0 truncate">
        {{ text.lead }}
        <em v-if="text.title" class="font-semibold">{{ text.title }}</em>
      </span>
      <RouterLink
        v-if="store.toast.count === 1"
        :to="`/books/${encodeURIComponent(store.toast.book.id)}`"
        class="flex items-center gap-1 font-semibold text-(--contrast-main-color) hover:underline"
        @click="store.dismissToast()"
      >
        Open book
      </RouterLink>
      <button
        type="button"
        class="p-0.5 rounded hover:bg-(--sub-alt-color)"
        aria-label="Dismiss"
        @click="store.dismissToast()"
      >
        <Icon name="lucide:x" class="w-4 h-4" />
      </button>
    </template>
  </AppToast>
</template>
