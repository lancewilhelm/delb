<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue';
import { useBarcodeCamera } from '~/composables/useBarcodeCamera';

/** The phone's camera, which reads one barcode after another. */
const props = defineProps<{ active: boolean }>();
const emit = defineEmits<{ scan: [isbn: string] }>();

const video = ref<HTMLVideoElement | null>(null);
const hit = ref(false);
let timer: ReturnType<typeof setTimeout> | undefined;

const { state, error, notABook, start } = useBarcodeCamera(
  video,
  () => props.active,
  (isbn) => {
    emit('scan', isbn);
    hit.value = true;
    clearTimeout(timer);
    timer = setTimeout(() => (hit.value = false), 900);
  },
);
onBeforeUnmount(() => clearTimeout(timer));

const hint = computed(() => {
  if (state.value === 'starting') return 'Starting the camera…';
  if (hit.value) return 'Got it. Next book';
  if (notABook.value) return 'Not an ISBN. Look for one that starts with 978';
  return 'Point at the barcode';
});
</script>

<template>
  <div
    class="relative shrink-0 h-37.5 rounded-lg overflow-hidden"
    :class="state === 'off' ? 'bg-(--ui-well)' : 'bg-black'"
  >
    <video
      ref="video"
      playsinline
      muted
      aria-label="Camera"
      class="size-full object-cover"
      :class="{ invisible: state !== 'on' }"
    />
    <div
      v-if="state === 'off'"
      class="absolute inset-0 flex flex-col items-center justify-center gap-2.5 p-4 text-center"
    >
      <Icon name="lucide:camera" class="text-2xl text-(--ui-main)" />
      <p v-if="error" role="alert" class="text-sm text-(--ui-error-ink)">
        {{ error }}
      </p>
      <p v-else class="text-sm text-(--ui-muted)">
        Scan the barcode on the back of each book.
      </p>
      <button
        type="button"
        class="ui-btn ui-btn--primary min-h-11"
        @click="start"
      >
        Start camera
      </button>
    </div>
    <template v-else>
      <div
        class="absolute left-1/2 top-1/2 -translate-x-1/2 -translate-y-1/2 w-3/5 h-22 -mt-2 rounded-xl border-3 shadow-[0_0_0_999px_#0006] transition-colors"
        :class="hit ? 'border-green-400' : 'border-white'"
        aria-hidden="true"
      />
      <p
        class="absolute inset-x-2 bottom-2 text-center text-sm font-semibold text-white [text-shadow:0_1px_3px_#000]"
        role="status"
      >
        {{ hint }}
      </p>
    </template>
  </div>
</template>
