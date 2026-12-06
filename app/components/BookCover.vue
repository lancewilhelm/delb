<script setup lang="ts">
import { computed, ref, useSlots, watch } from 'vue';
import { useUserSettingsStore } from '~/stores/userSettings';

type Props = {
  /**
   * Image URL/path to render (e.g. `/api/books/<id>/cover?variant=thumb`)
   */
  src?: string | null;

  /**
   * Optional fallback URL/path to use if `src` fails to load.
   */
  fallbackSrc?: string | null;

  /**
   * Alt text for the image.
   */
  alt?: string;

  /**
   * Title of the book.
   */
  title?: string;

  /**
   * If `true`, renders a placeholder when `src` is missing.
   * Defaults to `true`.
   */
  showPlaceholder?: boolean;

  /**
   * If `true`, displays the cover resolution (WxH) in the corner after load.
   * Defaults to `false`.
   */
  showResolution?: boolean;

  /**
   * Optional extra classes to apply to the outer wrapper.
   */
  class?: string | undefined;

  /**
   * If `true`, hints the browser to fetch and decode the cover eagerly with
   * high priority (use for above-the-fold hero covers on the detail page).
   * Defaults to `false`.
   */
  priority?: boolean;

  /** Fill the parent. Disable when the caller sizes the cover itself. */
  fill?: boolean;
};

const props = withDefaults(defineProps<Props>(), {
  src: null,
  fallbackSrc: null,
  alt: 'Book cover',
  title: 'Book title',
  showPlaceholder: true,
  showResolution: false,
  priority: false,
  fill: true,
  class: undefined,
});

const userSettingsStore = useUserSettingsStore();
const slots = useSlots();

const activeSrc = ref<string | null>(props.src ?? null);
const dimensions = ref<{ width: number; height: number } | null>(null);

watch(
  () => props.src,
  (next) => {
    activeSrc.value = next ?? null;
    dimensions.value = null;
  },
);

function onImgLoad(e: Event) {
  const img = e.target as HTMLImageElement | null;
  if (!img) return;

  const width = img.naturalWidth || 0;
  const height = img.naturalHeight || 0;
  if (width > 0 && height > 0) {
    dimensions.value = { width, height };
  }
}

function onImgError() {
  if (!activeSrc.value) return;
  if (props.fallbackSrc && activeSrc.value !== props.fallbackSrc) {
    activeSrc.value = props.fallbackSrc;
  } else if (slots.placeholder) {
    activeSrc.value = null;
  } else {
    return;
  }
  dimensions.value = null;
}

const hasSrc = computed(() => !!activeSrc.value);
const coverStyle = computed(() => userSettingsStore.activeSettings.coverStyle);
const resolutionLabel = computed(() => {
  const d = dimensions.value;
  if (!d) return null;
  return `${d.width}×${d.height}`;
});
</script>

<template>
  <div
    class="relative rounded-sm overflow-hidden background-transparent shadow-md cover"
    :class="[
      props.class,
      {
        'w-full h-full': props.fill,
        'is-fallback': !hasSrc,
        'cover-gloss-classic': coverStyle.gloss === 'classic',
        'cover-gloss-rounded': coverStyle.gloss === 'rounded',
        'cover-rounded-right': coverStyle.roundedRight,
        grayscale: coverStyle.grayscale,
      },
    ]"
  >
    <template v-if="hasSrc">
      <img
        :src="activeSrc || undefined"
        :alt="props.alt"
        :loading="props.priority ? 'eager' : 'lazy'"
        :fetchpriority="props.priority ? 'high' : undefined"
        :decoding="props.priority ? 'sync' : 'async'"
        draggable="false"
        class="w-full! h-full! object-cover select-none"
        @load="onImgLoad"
        @error="onImgError"
      />
      <div
        v-if="props.showResolution && resolutionLabel"
        class="absolute bottom-1 right-1 text-[10px] px-1.5 py-0.5 rounded bg-black/70 text-white leading-none z-10 pointer-events-none select-none"
      >
        {{ resolutionLabel }}
      </div>
    </template>

    <slot v-else name="placeholder">
      <div
        v-if="props.showPlaceholder"
        class="flex w-full h-full bg-black/6 justify-center items-center font-serif italic p-4 text-center aspect-2/3"
      >
        {{ props.title }}
      </div>
    </slot>
  </div>
</template>

<style scoped>
.cover.cover-rounded-right {
  border-top-right-radius: var(--radius-2xl);
  border-bottom-right-radius: var(--radius-2xl);
}
.cover-gloss-classic::after,
.cover-gloss-rounded::after {
  content: '';
  position: absolute;
  inset: 0;
  pointer-events: none;
}
.cover-gloss-classic::after {
  border-radius: 3px;
  filter: contrast(310%) brightness(100%);
  box-shadow: rgba(15, 15, 15, 0.1) 0px 0px 0px 1px inset;
  background: linear-gradient(
    90deg,
    rgba(0, 0, 0, 0.118) 0.65%,
    rgba(255, 255, 255, 0.2) 1.53%,
    rgba(255, 255, 255, 0.1) 2.38%,
    rgba(0, 0, 0, 0.05) 3.26%,
    rgba(255, 255, 255, 0.14) 5.68%,
    rgba(244, 244, 244, 0) 6.96%
  );
}
.cover-gloss-rounded::after {
  background: linear-gradient(
    90deg,
    rgb(0 0 0 / 0.28),
    transparent 6%,
    rgb(255 255 255 / 0.08) 8%,
    transparent 13%
  );
}
</style>
