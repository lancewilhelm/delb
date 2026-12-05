<script setup lang="ts">
import AppToast from '~/components/AppToast.vue';
import { useShareCardStore } from '~/stores/shareCard';

const store = useShareCardStore();
</script>

<template>
  <AppToast
    :toast-key="store.toast?.id ?? null"
    @hold="store.holdToast()"
    @release="store.releaseToast()"
  >
    <template v-if="store.toast">
      <Icon
        name="lucide:party-popper"
        class="w-4 h-4 shrink-0 text-(--contrast-main-color)"
      />
      <span class="min-w-0 truncate">
        Finished <em class="font-semibold">{{ store.toast.title }}</em>
      </span>
      <button
        type="button"
        class="flex items-center gap-1 font-semibold text-(--contrast-main-color) hover:underline"
        @click="store.open(store.toast.bookId)"
      >
        <Icon name="lucide:share-2" class="w-4 h-4" />
        Share card
      </button>
      <button
        type="button"
        class="text-xs opacity-70 underline hover:opacity-100"
        @click="store.stopAsking()"
      >
        Don't ask again
      </button>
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
