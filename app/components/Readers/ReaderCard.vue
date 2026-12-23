<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import type { ViewBox } from '~/utils/epub/view';

// A card over the page, beside the words that it is about. The parent places
// it in the reading area, whose corner is the origin of `box`. A passive card
// leaves the page and its selection usable.
defineOptions({ inheritAttrs: false });
const props = defineProps<{
  box: ViewBox;
  label: string;
  passive?: boolean;
}>();
const emit = defineEmits<{ close: [] }>();

const MARGIN = 12;
const GAP = 8;
const card = ref<HTMLElement | null>(null);
const style = ref<Record<string, string>>({ visibility: 'hidden' });
let observer: ResizeObserver | null = null;

function place() {
  const el = card.value;
  const area = el?.offsetParent;
  if (!el || !area) return;
  const { box } = props;
  const above = box.top - GAP - MARGIN;
  const below = area.clientHeight - box.bottom - GAP - MARGIN;
  // Below the words, unless only the space above has room for the card.
  const under = el.scrollHeight <= below || below >= above;
  const height = Math.max(96, Math.min(under ? below : above, 360));
  const center = (box.left + box.right) / 2 - el.offsetWidth / 2;
  const left = Math.max(
    MARGIN,
    Math.min(center, area.clientWidth - el.offsetWidth - MARGIN),
  );
  // A long selection can fill the area, so the card stays inside it.
  const most = area.clientHeight - Math.min(el.scrollHeight, height) - MARGIN;
  style.value = {
    left: `${left}px`,
    maxHeight: `${height}px`,
    ...(under
      ? { top: `${Math.min(box.bottom + GAP, most)}px` }
      : {
          bottom: `${Math.min(area.clientHeight - box.top + GAP, most)}px`,
        }),
  };
}

watch(
  () => props.box,
  () => void nextTick(place),
);
onMounted(() => {
  place();
  if (!props.passive) card.value?.focus({ preventScroll: true });
  observer = new ResizeObserver(place);
  if (card.value) observer.observe(card.value);
  if (card.value?.offsetParent) observer.observe(card.value.offsetParent);
});
onUnmounted(() => observer?.disconnect());
</script>

<template>
  <!-- The book's iframe would otherwise receive clicks outside the card. -->
  <div
    v-if="!passive"
    class="absolute inset-0 z-20"
    @pointerdown="emit('close')"
  />
  <div
    v-bind="$attrs"
    ref="card"
    role="dialog"
    :aria-label="label"
    tabindex="-1"
    class="reader-card absolute z-20 flex flex-col"
    :style="style"
  >
    <slot />
  </div>
</template>
