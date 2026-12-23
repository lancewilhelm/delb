import { computed, shallowRef } from 'vue';

const MAX_PLACES = 50;

/**
 * The places that jumps left, so that the reader can go back to them. Turning
 * a page is not a jump.
 */
export function useReaderJumps<Place>(options: {
  /** The place on screen, or null before the book opens. */
  current: () => Place | null;
  same: (a: Place, b: Place) => boolean;
  open: (place: Place) => Promise<void> | void;
}) {
  const places = shallowRef<Place[]>([]);

  /** Run a jump. The place it left is kept only if the reader moved. */
  async function jump(action: () => Promise<void> | void) {
    const from = options.current();
    await action();
    const to = options.current();
    if (!from || !to || options.same(from, to)) return;
    places.value = [...places.value, from].slice(-MAX_PLACES);
  }

  async function goBack() {
    const place = places.value.at(-1);
    if (!place) return;
    places.value = places.value.slice(0, -1);
    await options.open(place);
  }

  function clear() {
    places.value = [];
  }

  return {
    jump,
    goBack,
    clear,
    /** Where Back leads, or null when there is nowhere to go back to. */
    backTo: computed(() => places.value.at(-1) ?? null),
  };
}
