<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useMinuteClock } from '~/composables/useMinuteClock';
import type { TabletCoverItem, TabletReader } from '~/types/tablet';
import {
  pickOtherCover,
  selectFeaturedBook,
  tabletCoverUrl,
} from '~/utils/tabletDisplay';

/**
 * The night screens with still covers. `bedside` shows each book that someone
 * reads in turn, and `lamplight` lights one random book after another.
 */
const props = defineProps<{
  screen: 'bedside' | 'lamplight';
  readers: TabletReader[];
  activeReaderId: string;
  covers: TabletCoverItem[];
}>();
const emit = defineEmits<{ wake: [] }>();

const BEDSIDE_MS = 60_000;
const LAMP_MS = 9_000;
const LAMP_SLOTS = 6;

const { clock, nudge } = useMinuteClock();
const step = ref(0);
const featured = computed(() =>
  selectFeaturedBook(props.readers, props.activeReaderId, step.value),
);
const caption = computed(() => {
  const { book, readerName } = featured.value;
  if (!book) return '';
  const percent =
    book.status === 'reading' && book.progressPercent != null
      ? `${Math.round(book.progressPercent)}%`
      : '';
  return [readerName, book.title, percent].filter(Boolean).join(' · ');
});

const slots = ref<TabletCoverItem[]>([]);
const lit = ref(0);
watch(
  () => props.covers,
  (covers) => {
    // Covers that are on the screen stay. Only missing ones are added.
    const next = [...slots.value];
    while (next.length < LAMP_SLOTS) {
      const cover = pickOtherCover(covers, next);
      if (!cover) break;
      next.push(cover);
    }
    slots.value = next;
  },
  { immediate: true },
);

function moveLamp() {
  const count = slots.value.length;
  if (count < 2) return;
  const next =
    (lit.value + 1 + Math.floor(Math.random() * (count - 1))) % count;
  // The book changes while it is dark, just before the light reaches it.
  const cover = pickOtherCover(props.covers, slots.value);
  if (cover) slots.value.splice(next, 1, cover);
  lit.value = next;
}

const timer = setInterval(
  () => {
    if (props.screen === 'bedside') step.value += 1;
    else moveLamp();
  },
  props.screen === 'bedside' ? BEDSIDE_MS : LAMP_MS,
);
onBeforeUnmount(() => clearInterval(timer));

const failed = ref(new Set<string>());
const shown = computed(() =>
  (props.screen === 'bedside'
    ? featured.value.book
      ? [featured.value.book]
      : []
    : slots.value
  ).map((cover) => {
    const src = tabletCoverUrl(
      cover,
      props.screen === 'bedside' ? 'source' : 'thumb',
    );
    return {
      id: cover.id,
      title: cover.title,
      author: cover.authors.join(', '),
      color: cover.coverColor,
      src: src && !failed.value.has(src) ? src : null,
    };
  }),
);
</script>

<template>
  <button
    type="button"
    class="night"
    :class="`is-${props.screen}`"
    :style="nudge"
    aria-label="Wake the display"
    @click="emit('wake')"
  >
    <span class="night-face">
      <span v-if="props.screen === 'bedside'" class="night-stage">
        <Transition name="night-fade">
          <span
            v-for="cover in shown"
            :key="cover.id"
            class="night-cover"
            :style="{ background: cover.color }"
          >
            <img
              v-if="cover.src"
              :src="cover.src"
              alt=""
              decoding="async"
              draggable="false"
              @error="failed.add(cover.src)"
            />
            <span v-else class="night-card"
              ><span>{{ cover.title }}</span
              ><small>{{ cover.author }}</small></span
            >
          </span>
        </Transition>
      </span>
      <span class="night-text">
        <span class="night-clock">{{ clock }}</span>
        <span
          v-if="props.screen === 'bedside' && caption"
          class="night-caption"
        >
          {{ caption }}
        </span>
      </span>
      <span v-if="props.screen === 'lamplight'" class="night-row">
        <span
          v-for="(cover, index) in shown"
          :key="index"
          class="night-cover"
          :class="{ 'is-lit': index === lit }"
          :style="{ background: cover.color }"
        >
          <img
            v-if="cover.src"
            :key="cover.src"
            :src="cover.src"
            alt=""
            decoding="async"
            draggable="false"
            @error="failed.add(cover.src)"
          />
          <span v-else class="night-card"
            ><span>{{ cover.title }}</span
            ><small>{{ cover.author }}</small></span
          >
        </span>
      </span>
    </span>
  </button>
</template>

<style scoped>
/* Old tablet WebViews run this screen: use only CSS that Chrome 99 supports. */
.night {
  display: block;
  width: 100%;
  height: var(--viewport-height);
  margin: 0;
  padding: 0;
  border: 0;
  border-radius: 0;
  overflow: hidden;
  background: #000;
  color: #a37c54;
  cursor: pointer;
  user-select: none;
  -webkit-tap-highlight-color: transparent;
}
.night:focus-visible {
  outline: 3px solid currentColor;
  outline-offset: -3px;
}
.night-face {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 100%;
  padding: 5vh 5vw;
  box-sizing: border-box;
  transform: translate3d(var(--nudge-x), var(--nudge-y), 0);
}
.is-lamplight .night-face {
  flex-direction: column;
}
.night-stage {
  --cover: min(40vh, 27vw);
  position: relative;
  flex: none;
  width: var(--cover);
  height: calc(var(--cover) * 1.5);
  margin-right: 6vw;
}
.night-cover {
  position: relative;
  display: block;
  flex: none;
  overflow: hidden;
  border-radius: 3px 6px 6px 3px;
}
.night-stage .night-cover {
  position: absolute;
  top: 0;
  left: 0;
  width: 100%;
  height: 100%;
  opacity: 0.42;
}
.night-cover img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.night-card {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  width: 100%;
  height: 100%;
  padding: 12%;
  box-sizing: border-box;
  overflow: hidden;
  color: #fbf5e8;
  font-family: 'PT Serif', Georgia, serif;
  font-size: calc(var(--cover) * 0.12);
  line-height: 1.12;
  text-align: left;
  overflow-wrap: break-word;
  text-shadow: 0 1px 3px rgba(0, 0, 0, 0.6);
}
.night-card small {
  font-size: 0.6em;
}
.night-text {
  display: block;
  min-width: 0;
  text-align: left;
}
.night-clock {
  display: block;
  font-size: min(32vh, 20vw);
  font-weight: 300;
  line-height: 1;
  font-variant-numeric: tabular-nums;
}
.night-caption {
  display: -webkit-box;
  max-width: 48vw;
  margin-top: 2.5vh;
  overflow: hidden;
  font-size: max(18px, 3vh);
  line-height: 1.3;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}
.is-lamplight .night-clock {
  font-size: min(20vh, 18vw);
}
.night-row {
  --cover: min(26vh, 13vw);
  display: flex;
  margin-top: 8vh;
}
.night-row .night-cover {
  width: var(--cover);
  height: calc(var(--cover) * 1.5);
  margin: 0 0.8vw;
  opacity: 0.1;
  transition: opacity 3.5s ease-in-out;
}
.night-row .is-lit {
  opacity: 0.55;
}
.night-fade-enter-active,
.night-fade-leave-active {
  transition: opacity 3s ease-in-out;
}
.night-stage .night-fade-enter-from,
.night-stage .night-fade-leave-to {
  opacity: 0;
}
@media (orientation: portrait) {
  .is-bedside .night-face {
    flex-direction: column;
  }
  .night-stage {
    --cover: min(34vh, 56vw);
    margin: 0 0 6vh;
  }
  .night-text {
    text-align: center;
  }
  .night-caption {
    max-width: 88vw;
  }
}
</style>
