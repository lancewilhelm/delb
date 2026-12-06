<script setup lang="ts">
import AppToast from '~/components/AppToast.vue';
import { useToastStore } from '~/stores/toast';

const toastStore = useToastStore();
</script>

<template>
  <AppToast
    :toast-key="toastStore.active?.id ?? null"
    @hold="toastStore.hold"
    @release="toastStore.release"
  >
    <template v-if="toastStore.active">
      <Icon
        v-if="toastStore.active.tone === 'success'"
        name="lucide:check-circle-2"
        class="text-base text-(--ui-main) shrink-0"
        aria-hidden="true"
      />
      <Icon
        v-else-if="toastStore.active.tone === 'error'"
        name="lucide:alert-circle"
        class="text-base text-(--ui-error-ink) shrink-0"
        aria-hidden="true"
      />
      <span
        class="text-sm"
        :class="
          toastStore.active.tone === 'error'
            ? 'text-(--ui-error-ink)'
            : 'text-(--ui-text)'
        "
      >
        {{ toastStore.active.message }}
      </span>
      <button
        type="button"
        class="ui-btn ui-btn--quiet ui-btn--sm ml-auto"
        aria-label="Dismiss notification"
        @click="toastStore.dismiss"
      >
        <Icon name="lucide:x" class="text-sm" aria-hidden="true" />
      </button>
    </template>
  </AppToast>
</template>
