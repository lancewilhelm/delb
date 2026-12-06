<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { openSendToKindleModal } from '~/composables/useBookQuickActions';
import {
  getKindleAvailability,
  type KindleAvailability,
} from '~/composables/useKindleAvailability';

const props = withDefaults(
  defineProps<{
    bookId: string;
    bookTitle?: string;
    files: { id: string; format: string }[];
  }>(),
  { bookTitle: 'Book' },
);

const supported = computed(() =>
  props.files
    .map((file) => ({ id: file.id, format: file.format.trim().toLowerCase() }))
    .filter((file) => file.format === 'epub' || file.format === 'pdf')
    .sort((a, b) => a.format.localeCompare(b.format)),
);

const availability = ref<KindleAvailability | null>(null);

onMounted(async () => {
  if (!supported.value.length) return;
  availability.value = await getKindleAvailability();
});

function showForm() {
  if (!availability.value?.available || !supported.value.length) return;
  openSendToKindleModal({
    bookId: props.bookId,
    bookTitle: props.bookTitle,
    files: supported.value,
    maxAttachmentBytes: availability.value.maxAttachmentBytes,
    senderAddress: availability.value.senderAddress,
  });
}
</script>

<template>
  <button
    v-if="availability?.available && supported.length"
    type="button"
    class="bd-btn line"
    @click="showForm"
  >
    <Icon name="lucide:send" class="text-lg" aria-hidden="true" />
    Send to Kindle
  </button>
</template>
