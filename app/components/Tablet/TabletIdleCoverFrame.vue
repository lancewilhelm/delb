<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import type { TabletBook } from '~/types/tablet';
import { appearanceContrastTarget } from '~/utils/appearanceContrast';
import { normalizeHex } from '~/utils/customTheme';
import { tabletCoverUrl } from '~/utils/tabletDisplay';

const props = defineProps<{
  book: TabletBook | null;
  readerName?: string | null;
  night: boolean;
}>();
const emit = defineEmits<{ wake: [] }>();

const now = ref(new Date());
let timer: ReturnType<typeof setTimeout> | undefined;
function scheduleTick() {
  timer = setTimeout(
    () => {
      now.value = new Date();
      scheduleTick();
    },
    60_000 - (Date.now() % 60_000) + 50,
  );
}
scheduleTick();
onBeforeUnmount(() => clearTimeout(timer));

const timeFormat = new Intl.DateTimeFormat(undefined, {
  hour: 'numeric',
  minute: '2-digit',
});
const clock = computed(() =>
  timeFormat
    .formatToParts(now.value)
    .filter(({ type }) => type !== 'dayPeriod')
    .map(({ value }) => value)
    .join('')
    .trim(),
);
const date = computed(() =>
  now.value.toLocaleDateString(undefined, {
    weekday: 'long',
    month: 'long',
    day: 'numeric',
  }),
);

// Without animation, a small step each minute still protects the screen.
const nudge = computed(() => {
  const minute = Math.floor(now.value.getTime() / 60_000);
  return {
    '--nudge-x': `${((minute % 7) - 3) * 0.6}vw`,
    '--nudge-y': `${((minute % 5) - 2) * 0.9}vh`,
  };
});

const percent = computed(() => {
  const book = props.book;
  if (book?.status !== 'reading') return null;
  const value =
    book.progressPercent ??
    (book.progressPage != null && book.pageCount
      ? (book.progressPage / book.pageCount) * 100
      : null);
  return value == null ? null : Math.min(100, Math.max(0, Math.round(value)));
});
const progressLabel = computed(() => {
  const book = props.book;
  if (book?.status !== 'reading') return '';
  const parts: string[] = [];
  if (book.progressPage != null) {
    parts.push(
      book.pageCount
        ? `Page ${book.progressPage} of ${book.pageCount}`
        : `Page ${book.progressPage}`,
    );
  }
  if (percent.value != null) parts.push(`${percent.value}%`);
  return parts.join(' · ');
});

const palette = computed(() => {
  const background = normalizeHex(props.book?.coverColor) ?? '#26372f';
  const fallbackInk =
    appearanceContrastTarget(background) === 'black' ? '#1b1815' : '#fbf5e8';
  return {
    backgroundColor: background,
    color: normalizeHex(props.book?.coverTextColor) ?? fallbackInk,
  };
});

const coverUrls = computed(() => {
  const book = props.book;
  if (!book) return [];
  return [tabletCoverUrl(book, 'source'), tabletCoverUrl(book, 'thumb')].filter(
    (url): url is string => url !== null,
  );
});
const failedCount = ref(0);
watch(
  () => coverUrls.value.join(' '),
  () => (failedCount.value = 0),
);
const coverSrc = computed(() => coverUrls.value[failedCount.value]);

const authors = computed(() => props.book?.authors.join(', ') ?? '');
const titleSize = computed(() => {
  const length = props.book?.title.length ?? 0;
  if (length > 70) return 'is-long';
  return length > 32 ? 'is-medium' : '';
});
const wakeLabel = computed(() =>
  props.book
    ? `Wake the display. ${props.book.title}`
    : 'Wake the display and browse your library',
);
</script>

<template>
  <button
    v-if="props.night"
    type="button"
    class="idle-frame is-night"
    :style="nudge"
    :aria-label="wakeLabel"
    @click="emit('wake')"
  >
    <span class="drift is-wide clock-face">
      <span class="clock">{{ clock }}</span>
      <span v-if="props.book" class="night-book">
        <span class="night-title">{{ props.book.title }}</span>
        <span v-if="percent != null">&nbsp;· {{ percent }}%</span>
      </span>
    </span>
  </button>

  <button
    v-else-if="!props.book"
    type="button"
    class="idle-frame is-ambient"
    :style="[palette, nudge]"
    :aria-label="wakeLabel"
    @click="emit('wake')"
  >
    <span class="drift is-wide clock-face">
      <span class="date">{{ date }}</span>
      <span class="clock">{{ clock }}</span>
      <span class="hint">Tap to browse your library</span>
    </span>
  </button>

  <button
    v-else
    type="button"
    class="idle-frame is-book"
    :style="[palette, nudge]"
    :aria-label="wakeLabel"
    @click="emit('wake')"
  >
    <span class="drift layout">
      <span class="cover">
        <img
          v-if="coverSrc"
          :key="coverSrc"
          :src="coverSrc"
          alt=""
          decoding="async"
          draggable="false"
          @error="failedCount++"
        />
        <span v-else class="card" :style="palette">
          <span class="card-title">{{ props.book.title }}</span>
          <span class="card-author">{{ authors }}</span>
        </span>
      </span>
      <span class="text">
        <span v-if="props.readerName" class="reader">{{
          props.readerName
        }}</span>
        <span class="title" :class="titleSize">{{ props.book.title }}</span>
        <span v-if="authors" class="author">{{ authors }}</span>
        <span v-if="progressLabel" class="progress">{{ progressLabel }}</span>
      </span>
    </span>
    <span v-if="percent != null" class="track" aria-hidden="true">
      <span class="track-fill" :style="{ width: `${percent}%` }" />
    </span>
  </button>
</template>

<style scoped>
/* Old tablet WebViews run this screen: use only CSS that Chrome 99 supports. */
.idle-frame {
  --cover: min(55vh, 36vw);
  position: relative;
  display: block;
  width: 100%;
  height: 100vh;
  margin: 0;
  padding: 0;
  border: 0;
  border-radius: 0;
  overflow: hidden;
  text-align: left;
  cursor: pointer;
  user-select: none;
  -webkit-tap-highlight-color: transparent;
}
/* The build drops a plain `100vh` fallback when `100dvh` follows it. */
@supports (height: 100dvh) {
  .idle-frame {
    height: 100dvh;
  }
}
.idle-frame:focus-visible {
  outline: 3px solid currentColor;
  outline-offset: -3px;
}
.idle-frame.is-night {
  background: #000;
  color: #8a6a4a;
}
/* The shade stays behind the cover, so it does not lower the text contrast. */
.idle-frame.is-book {
  background-image: linear-gradient(
    100deg,
    rgba(0, 0, 0, 0.1),
    rgba(0, 0, 0, 0) 46%
  );
}
.idle-frame.is-ambient {
  background-image: linear-gradient(
    160deg,
    rgba(0, 0, 0, 0),
    rgba(0, 0, 0, 0.35)
  );
}

.drift {
  --drift-x: 1.2vw;
  --drift-y: 1.2vh;
  animation: drift 260s ease-in-out infinite;
  will-change: transform;
}
.drift.is-wide {
  --drift-x: 5vw;
  --drift-y: 9vh;
  animation-duration: 600s;
}
@keyframes drift {
  0%,
  100% {
    transform: translate3d(calc(var(--drift-x) * -1), 0, 0);
  }
  25% {
    transform: translate3d(0, calc(var(--drift-y) * -1), 0);
  }
  50% {
    transform: translate3d(var(--drift-x), 0, 0);
  }
  75% {
    transform: translate3d(0, var(--drift-y), 0);
  }
}

.clock-face {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 100%;
  padding: 0 8vw;
  text-align: center;
}
.clock {
  font-size: min(26vh, 24vw);
  font-weight: 300;
  line-height: 1;
  font-variant-numeric: tabular-nums;
}
.night-book {
  display: flex;
  max-width: 100%;
  margin-top: 2.5vh;
  font-size: max(18px, 3.2vh);
  line-height: 1.3;
  opacity: 0.8;
}
.night-title {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.night-book span:last-child {
  flex-shrink: 0;
}
.night-book .night-title {
  flex-shrink: 1;
}
.date,
.hint {
  font-size: max(18px, 3.6vh);
  line-height: 1.3;
}
.date {
  margin-bottom: 2vh;
}
.hint {
  margin-top: 4vh;
}

.layout {
  display: flex;
  align-items: center;
  width: 100%;
  height: 100%;
  padding: 5vh 6vw 6.5vh 7vw;
}
.cover {
  position: relative;
  display: block;
  flex: none;
  width: var(--cover);
  height: calc(var(--cover) * 1.5);
  overflow: hidden;
  border-radius: 4px 9px 9px 4px;
  background: rgba(0, 0, 0, 0.1);
  box-shadow:
    0 0 0 1px rgba(0, 0, 0, 0.22),
    0 2.2vh 5vh rgba(0, 0, 0, 0.38);
}
.cover img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.text {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  margin-left: 6vw;
}
.reader {
  margin-bottom: 2.4vh;
  font-size: max(18px, 3.4vh);
  font-weight: 600;
  line-height: 1.2;
}
.title,
.card-title,
.card-author {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  overflow-wrap: break-word;
  font-family: 'PT Serif', Georgia, serif;
}
.title {
  -webkit-line-clamp: 5;
  padding-bottom: 0.1em;
  font-size: min(9.5vh, 6.4vw);
  line-height: 1.06;
}
.title.is-medium {
  font-size: min(7.6vh, 5vw);
}
.title.is-long {
  font-size: min(5.8vh, 3.8vw);
  line-height: 1.12;
}
.author {
  margin-top: 1.8vh;
  font-size: max(18px, 3.8vh);
  line-height: 1.25;
}
.progress {
  margin-top: 5.5vh;
  font-size: max(18px, 3.8vh);
  line-height: 1.25;
  font-variant-numeric: tabular-nums;
}
.card {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  width: 100%;
  height: 100%;
  padding: 13% 10% 11% 14%;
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
.track {
  position: absolute;
  right: 0;
  bottom: 0;
  left: 0;
  display: block;
  height: max(8px, 1.75vh);
  background: rgba(0, 0, 0, 0.16);
}
.track-fill {
  display: block;
  height: 100%;
  background: currentColor;
}

@media (orientation: portrait) {
  .idle-frame {
    --cover: min(38vh, 62vw);
  }
  .idle-frame.is-book {
    background-image: linear-gradient(
      170deg,
      rgba(0, 0, 0, 0.1),
      rgba(0, 0, 0, 0) 60%
    );
  }
  .layout {
    flex-direction: column;
    justify-content: center;
  }
  .text {
    flex: none;
    align-items: center;
    width: 100%;
    margin-top: 4vh;
    margin-left: 0;
    text-align: center;
  }
  .title {
    -webkit-line-clamp: 3;
  }
  .reader,
  .author,
  .progress {
    font-size: max(18px, 2.6vh);
  }
  .progress {
    margin-top: 2.5vh;
  }
}
@media (prefers-reduced-motion: reduce) {
  .drift {
    animation: none;
    transform: translate3d(var(--nudge-x), var(--nudge-y), 0);
  }
  .layout.drift {
    transform: none;
  }
}
</style>
