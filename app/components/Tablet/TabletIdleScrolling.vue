<script setup lang="ts">
import { computed, ref } from 'vue';
import TabletIdleCoverFrame from '~/components/Tablet/TabletIdleCoverFrame.vue';
import { useMinuteClock } from '~/composables/useMinuteClock';
import type { TabletBook, TabletCoverItem } from '~/types/tablet';
import { appearanceContrastTarget } from '~/utils/appearanceContrast';
import { normalizeHex } from '~/utils/customTheme';
import {
  buildScrollingRows,
  MAX_COVERS_PER_ROW,
  shuffleCoversMixed,
  sortCoversByColorTide,
  tabletCoverUrl,
} from '~/utils/tabletDisplay';

const props = defineProps<{
  covers: TabletCoverItem[];
  order: 'color' | 'mixed';
  night: boolean;
  featuredBook?: TabletBook | null;
  featuredReaderName?: string | null;
}>();
const emit = defineEmits<{ wake: [] }>();

const ROWS = 3;
const SECONDS_PER_COVER = 24;

const { clock, nudge } = useMinuteClock();

// A new seed for each idle period shows other books from a large library.
const seed = Math.floor(Math.random() * 2 ** 31);
const phase = Math.random();
const failedUrls = ref(new Set<string>());

const lanes = computed(() => {
  const picked = shuffleCoversMixed(props.covers, seed).slice(
    0,
    ROWS * MAX_COVERS_PER_ROW,
  );
  const rows = buildScrollingRows(
    props.order === 'color' ? sortCoversByColorTide(picked) : picked,
    ROWS,
  );
  const longest = Math.max(0, ...rows.map((row) => row.length / 2));
  return rows.map((row, index) => {
    const loop = row.length / 2;
    // One shared speed keeps the same hues above each other in the color tide.
    const pace = props.order === 'color' ? longest : loop * (1 + index * 0.12);
    const seconds = Math.round(
      pace * SECONDS_PER_COVER * (props.night ? 2 : 1),
    );
    // Each row starts a third of a cover further, like courses of brick.
    const progress = (phase + index / ROWS / loop) % 1;
    return {
      style: {
        animationDuration: `${seconds}s`,
        animationDelay: `${(-progress * seconds).toFixed(2)}s`,
        transform: `translate3d(${(-progress * 50).toFixed(3)}%, 0, 0)`,
      },
      covers: row.map((cover) => ({
        ...cover,
        src: tabletCoverUrl(cover),
        cardStyle: cardStyle(cover.coverColor),
      })),
    };
  });
});

function cardStyle(color: string) {
  const background = normalizeHex(color) ?? '#3b4a58';
  return {
    background,
    color:
      appearanceContrastTarget(background) === 'black' ? '#1b1815' : '#fbf5e8',
  };
}
</script>

<template>
  <TabletIdleCoverFrame
    v-if="!lanes.length"
    :book="props.featuredBook ?? null"
    :reader-name="props.featuredReaderName"
    :night="props.night"
    @wake="emit('wake')"
  />
  <button
    v-else
    type="button"
    class="idle-scroll"
    :class="[`is-${props.order}`, { 'is-night': props.night }]"
    :style="nudge"
    aria-label="Wake the display"
    @click="emit('wake')"
  >
    <span class="wall" aria-hidden="true">
      <span
        v-for="(lane, row) in lanes"
        :key="row"
        class="lane"
        :style="lane.style"
      >
        <span
          v-for="(cover, index) in lane.covers"
          :key="index"
          class="cover"
          :style="cover.cardStyle"
        >
          <img
            v-if="cover.src && !failedUrls.has(cover.src)"
            :src="cover.src"
            alt=""
            decoding="async"
            draggable="false"
            @error="failedUrls.add(cover.src)"
          />
          <span v-else class="card">
            <span class="card-title">{{ cover.title }}</span>
            <span class="card-author">{{ cover.authors.join(', ') }}</span>
          </span>
        </span>
      </span>
    </span>
    <span v-if="props.night" class="shade">
      <span class="clock">{{ clock }}</span>
    </span>
  </button>
</template>

<style scoped>
/* Old tablet WebViews run this screen: use only CSS that Chrome 99 supports. */
.idle-scroll {
  --cover: 35vh;
  --gap: 2.75vh;
  position: relative;
  display: block;
  width: 100%;
  height: var(--viewport-height);
  margin: 0;
  padding: 0;
  border: 0;
  border-radius: 0;
  overflow: hidden;
  background: #c3c8c6;
  cursor: pointer;
  user-select: none;
  -webkit-tap-highlight-color: transparent;
}
.idle-scroll.is-mixed {
  --cover: 30vh;
  background: #292526;
}
.idle-scroll:focus-visible {
  outline: 3px solid #fff;
  outline-offset: -3px;
}
.wall {
  position: absolute;
  left: -12vh;
  right: -12vh;
  top: 50%;
  height: calc(var(--cover) * 4.5 + var(--gap) * 2);
  margin-top: calc(var(--cover) * -2.25 - var(--gap));
}
.is-color .wall {
  transform: rotate(-6deg);
}
.idle-scroll.is-night {
  background: #000;
}
/* One still layer dims the wall. A filter would redraw every moving cover. */
.shade {
  position: absolute;
  top: 0;
  right: 0;
  bottom: 0;
  left: 0;
  background: rgba(10, 4, 0, 0.78);
}
.clock {
  position: absolute;
  right: 5vw;
  bottom: 5vh;
  padding: 1vh 2vw;
  border-radius: 2vh;
  background: rgba(0, 0, 0, 0.6);
  color: #a37c54;
  font-size: min(15vh, 14vw);
  font-weight: 300;
  line-height: 1;
  font-variant-numeric: tabular-nums;
  transform: translate3d(var(--nudge-x), var(--nudge-y), 0);
}
.lane {
  display: flex;
  width: max-content;
  margin-bottom: var(--gap);
  animation: lane 300s linear infinite;
  will-change: transform;
}
.is-mixed .lane:nth-child(2) {
  animation-direction: reverse;
}
/* The gap is a margin on every cover, so half of the row is exactly one loop. */
.cover {
  position: relative;
  display: block;
  flex: none;
  width: var(--cover);
  height: calc(var(--cover) * 1.5);
  margin-right: var(--gap);
  overflow: hidden;
  border-radius: 3px 6px 6px 3px;
  box-shadow: 0 5px 12px rgba(0, 0, 0, 0.34);
}
.cover::after {
  content: '';
  position: absolute;
  top: 0;
  right: 0;
  bottom: 0;
  left: 0;
  border-radius: inherit;
  background: linear-gradient(
    90deg,
    rgba(0, 0, 0, 0.16),
    rgba(255, 255, 255, 0.2) 2.5%,
    rgba(0, 0, 0, 0.13) 4.5%,
    rgba(0, 0, 0, 0) 7%
  );
  box-shadow: inset 0 0 0 1px rgba(0, 0, 0, 0.14);
}
.cover img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.card {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  width: 100%;
  height: 100%;
  padding: 13% 10% 11% 14%;
  text-align: left;
  font-family: 'PT Serif', Georgia, serif;
}
.card-title,
.card-author {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  overflow-wrap: break-word;
}
.card-title {
  -webkit-line-clamp: 6;
  font-size: calc(var(--cover) * 0.125);
  line-height: 1.12;
}
.card-author {
  -webkit-line-clamp: 2;
  font-size: calc(var(--cover) * 0.062);
  line-height: 1.3;
}
@keyframes lane {
  from {
    transform: translate3d(0, 0, 0);
  }
  to {
    transform: translate3d(-50%, 0, 0);
  }
}
@media (prefers-reduced-motion: reduce) {
  .lane {
    animation: none;
  }
}
</style>
