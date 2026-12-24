import { computed, shallowRef } from 'vue';

const MAX_PLACES = 50;

/**
 * The places that jumps left, so that the reader can go back to them, and
 * forward again. Turning a page is not a jump.
 */
export function useReaderJumps<Place>(options: {
  /** The place on screen, or null before the book opens. */
  current: () => Place | null;
  same: (a: Place, b: Place) => boolean;
  open: (place: Place) => Promise<void> | void;
}) {
  const places = shallowRef<Place[]>([]);
  const undone = shallowRef<Place[]>([]);

  /** Run a jump. The place it left is kept only if the reader moved. */
  async function jump(action: () => Promise<void> | void) {
    const from = options.current();
    await action();
    const to = options.current();
    if (!from || !to || options.same(from, to)) return;
    places.value = [...places.value, from].slice(-MAX_PLACES);
    undone.value = [];
  }

  /** Open the last place in `from`, and keep the one on screen in `to`. */
  async function move(from: typeof places, to: typeof places) {
    const place = from.value.at(-1);
    if (!place) return;
    const left = options.current();
    from.value = from.value.slice(0, -1);
    if (left) to.value = [...to.value, left].slice(-MAX_PLACES);
    await options.open(place);
  }
  const goBack = () => move(places, undone);
  const goForward = () => move(undone, places);

  function clear() {
    places.value = [];
    undone.value = [];
  }

  return {
    jump,
    goBack,
    goForward,
    clear,
    /** Where Back leads, or null when there is nowhere to go back to. */
    backTo: computed(() => places.value.at(-1) ?? null),
    /** The place that Back left, until the next jump. */
    forwardTo: computed(() => undone.value.at(-1) ?? null),
  };
}
