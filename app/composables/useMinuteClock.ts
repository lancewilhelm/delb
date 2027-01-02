import { computed, onBeforeUnmount, ref } from 'vue';

/** The time without AM or PM, updated at the start of each minute. */
export function useMinuteClock() {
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
  /** A small step each minute, so that a still picture does not burn in. */
  const nudge = computed(() => {
    const minute = Math.floor(now.value.getTime() / 60_000);
    return {
      '--nudge-x': `${((minute % 7) - 3) * 0.6}vw`,
      '--nudge-y': `${((minute % 5) - 2) * 0.9}vh`,
    };
  });
  return { now, clock, nudge };
}
