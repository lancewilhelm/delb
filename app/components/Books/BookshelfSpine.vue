<script setup lang="ts">
import { useUserSettingsStore } from '~/stores/userSettings';
import { computed, onMounted, ref, watch } from 'vue';
import type { BookViewBook } from '~/utils/bookFields';
import {
  coverSpineInk,
  coverSpineSrc,
  type SpineInk,
} from '~/utils/coverSpine';
import { fitSpineText } from '~/utils/spineText';
import { verticalTextOrientation } from '~/utils/verticalText';
import type { ShelfBook } from '~~/shared/bookshelf';

const loadedSpineSrcs = new Set<string>();
const MAX_LOADED_SPINE_SRCS = 1000;

function rememberLoadedSpine(src: string) {
  if (loadedSpineSrcs.has(src)) return;
  loadedSpineSrcs.add(src);
  if (loadedSpineSrcs.size > MAX_LOADED_SPINE_SRCS) {
    const oldest = loadedSpineSrcs.values().next().value;
    if (oldest !== undefined) loadedSpineSrcs.delete(oldest);
  }
}

// The text color of each cover spine that this session has loaded.
const loadedCoverSpines = new Map<string, SpineInk>();

const userSettingsStore = useUserSettingsStore();
const props = defineProps<{
  placement: ShelfBook;
  book: BookViewBook;
  horizontal: boolean;
  dimmed?: boolean;
}>();
// White text stays above 4.5:1 even under the lightest spine gloss.
const colors = [
  '#425d49',
  '#7c5041',
  '#735630',
  '#4d5d63',
  '#7f4f3e',
  '#555d48',
  '#455d72',
  '#66584a',
];
const color = computed(() => {
  let hash = 0;
  for (const char of props.book.id)
    hash = (hash * 31 + char.charCodeAt(0)) >>> 0;
  return colors[hash % colors.length];
});
const spineSrc = computed(() =>
  props.book.spineRevision
    ? `/api/books/${encodeURIComponent(props.book.id)}/spine?v=${encodeURIComponent(props.book.spineRevision)}`
    : null,
);
const imgEl = ref<HTMLImageElement | null>(null);
const failed = ref(false);
const loaded = ref(
  Boolean(spineSrc.value && loadedSpineSrcs.has(spineSrc.value)),
);

function onSpineLoad() {
  if (spineSrc.value) rememberLoadedSpine(spineSrc.value);
  loaded.value = true;
}

function onSpineError() {
  if (spineSrc.value) loadedSpineSrcs.delete(spineSrc.value);
  failed.value = true;
}

function syncCompleteState() {
  const el = imgEl.value;
  if (el && el.complete && el.naturalWidth > 0) {
    onSpineLoad();
  }
}

watch(spineSrc, (next) => {
  failed.value = false;
  loaded.value = Boolean(next && loadedSpineSrcs.has(next));
});

onMounted(syncCompleteState);

// Without spine artwork, the book's cover wraps around the spine.
const jacketSrc = computed(() =>
  spineSrc.value && !failed.value ? null : coverSpineSrc(props.book),
);
const jacketInk = ref<SpineInk | null>(null);
watch(
  jacketSrc,
  (src) => {
    jacketInk.value = (src && loadedCoverSpines.get(src)) || null;
  },
  { immediate: true },
);

function onJacketLoad(event: Event) {
  if (!jacketSrc.value) return;
  const ink = coverSpineInk(event.target as HTMLImageElement);
  loadedCoverSpines.set(jacketSrc.value, ink);
  if (loadedCoverSpines.size > MAX_LOADED_SPINE_SRCS) {
    const oldest = loadedCoverSpines.keys().next().value;
    if (oldest !== undefined) loadedCoverSpines.delete(oldest);
  }
  jacketInk.value = ink;
}

const author = computed(
  () =>
    props.book.authorNames?.join(', ') ||
    props.book.authors?.map((a) => a.name).join(', ') ||
    props.book.author ||
    '',
);

const text = computed(() =>
  fitSpineText({
    title: props.book.title,
    author: author.value,
    authorSort: props.book.authorSort,
    length: props.placement.height - (jacketInk.value ? 32 : 16),
    thickness: props.placement.width,
  }),
);
</script>

<template>
  <span
    class="shelf-spine"
    :class="{
      horizontal,
      dimmed,
      jacketed: jacketInk,
      'dark-ink': jacketInk === 'dark',
      grayscale: userSettingsStore.activeSettings.coverStyle.grayscale,
      'spine-gloss':
        userSettingsStore.activeSettings.coverStyle.detailSpineGloss,
      'spine-gloss-horizontal': horizontal,
    }"
    :style="{ background: color }"
  >
    <img
      v-if="jacketSrc"
      :key="jacketSrc"
      class="spine-jacket"
      :class="{ sideways: horizontal, pending: !jacketInk }"
      decoding="async"
      :style="
        horizontal
          ? { width: `${placement.width}px`, height: `${placement.height}px` }
          : undefined
      "
      :src="jacketSrc"
      alt=""
      @load="onJacketLoad"
    />
    <img
      v-if="spineSrc && !failed"
      ref="imgEl"
      class="spine-art"
      :class="{ sideways: horizontal, pending: !loaded }"
      decoding="async"
      :style="
        horizontal
          ? { width: `${placement.width}px`, height: `${placement.height}px` }
          : undefined
      "
      :src="spineSrc"
      :alt="`Spine for ${book.title}`"
      @load="onSpineLoad"
      @error="onSpineError"
    />
    <template v-if="!spineSrc || failed || !loaded"
      ><span
        class="spine-title"
        :class="{ wrapped: text.wrap }"
        :style="{
          fontSize: `${text.size}px`,
          textOrientation: verticalTextOrientation(book.title),
        }"
        >{{ book.title }}</span
      ><span
        v-if="text.author"
        class="spine-author"
        :style="{ textOrientation: verticalTextOrientation(text.author) }"
        >{{ text.author }}</span
      ></template
    >
  </span>
</template>

<style scoped>
.shelf-spine {
  position: relative;
  width: 100%;
  height: 100%;
  border-radius: 3px 3px 1px 1px;
  box-shadow: 1px 2px 3px #0003;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 5px;
  padding: 8px 3px;
  color: white;
  overflow: hidden;
  writing-mode: vertical-rl;
  text-align: center;
}
.shelf-spine.horizontal {
  writing-mode: horizontal-tb;
  padding: 2px 7px;
  white-space: nowrap;
}
.shelf-spine.jacketed {
  padding-block: 3px;
  padding-inline: 16px;
}
.shelf-spine.dark-ink {
  color: #1f1c18;
}
/* Double rules at the head and tail, in the text color. */
.jacketed::before {
  content: '';
  position: absolute;
  z-index: 1;
  inset-block: 0;
  inset-inline: 9px;
  border: double currentColor;
  border-width: 0;
  border-inline-width: 3px;
  opacity: 0.55;
}
.spine-title,
.spine-author {
  position: relative;
}
.spine-jacket {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: left top;
}
.spine-art {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: fill;
}
.spine-jacket.pending,
.spine-art.pending {
  visibility: hidden;
}
.spine-jacket.sideways,
.spine-art.sideways {
  inset: auto;
  left: 0;
  top: 100%;
  transform-origin: top left;
  transform: rotate(-90deg);
}
.spine-title {
  font:
    bold 12px Georgia,
    serif;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-inline-size: 0;
}
.spine-title.wrapped {
  white-space: normal;
  line-height: 1.15;
}
.spine-author {
  flex: none;
  white-space: nowrap;
  font-size: 8px;
  letter-spacing: 0.05em;
  overflow: hidden;
}
.dimmed {
  filter: grayscale(1);
  opacity: 0.24;
}
</style>
