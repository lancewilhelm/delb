import {
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  shallowRef,
  watch,
} from 'vue';

/**
 * A place in a book list that survives a new layout: a book, and how far the
 * view is scrolled past the top of its row.
 */
export type BookViewAnchor = { index: number; offset: number };

type RowLayout = {
  indexAt: (top: number) => number;
  offsetOf: (index: number) => number;
};

export function useBookViewViewport(onScrollPositionChanged: () => void) {
  const scrollContainerRef = ref<HTMLElement | null>(null);
  const contentRef = ref<HTMLElement | null>(null);
  const containerSize = ref({ width: 0, height: 0 });
  const scrollTop = ref(0);
  let resizeObserver: ResizeObserver | null = null;

  // While an anchor is held, the view follows its book through every layout
  // change, such as new column counts and late row measurements. The reader's
  // next scroll releases it.
  let layout: RowLayout | null = null;
  const heldAnchor = shallowRef<BookViewAnchor | null>(null);
  let heldScrollTop = 0;

  function currentAnchor(): BookViewAnchor {
    if (heldAnchor.value) return heldAnchor.value;
    const index = layout?.indexAt(scrollTop.value) ?? 0;
    return {
      index,
      offset: scrollTop.value - (layout?.offsetOf(index) ?? 0),
    };
  }

  function holdAnchor(anchor: BookViewAnchor) {
    heldAnchor.value = anchor;
  }

  watch(
    () =>
      heldAnchor.value && layout
        ? layout.offsetOf(heldAnchor.value.index) + heldAnchor.value.offset
        : null,
    (top) => {
      const container = scrollContainerRef.value;
      if (top === null || !container) return;
      container.scrollTop = top;
      heldScrollTop = container.scrollTop;
      scrollTop.value = heldScrollTop;
    },
    { flush: 'post' },
  );

  function updateContainerSize() {
    const container = scrollContainerRef.value;
    if (!container) return;
    let width = container.clientWidth;
    const content = contentRef.value;
    if (content) {
      const style = window.getComputedStyle(content);
      const left = Number.parseFloat(style.paddingLeft || '0') || 0;
      const right = Number.parseFloat(style.paddingRight || '0') || 0;
      const next = content.clientWidth - left - right;
      width = Number.isFinite(next) ? Math.max(0, next) : width;
    }
    // Read the anchor before the new width changes the layout.
    const previousWidth = containerSize.value.width;
    if (previousWidth && width !== previousWidth) holdAnchor(currentAnchor());
    containerSize.value = { width, height: container.clientHeight };
  }

  function onScroll() {
    const container = scrollContainerRef.value;
    if (!container) return;
    if (Math.abs(container.scrollTop - heldScrollTop) > 1) {
      heldAnchor.value = null;
    }
    scrollTop.value = container.scrollTop;
    onScrollPositionChanged();
  }

  function resetScroll() {
    heldAnchor.value = null;
    const container = scrollContainerRef.value;
    if (!container) return;
    container.scrollTop = 0;
    scrollTop.value = 0;
  }

  function isNearBottom(totalHeight: number) {
    const { height } = containerSize.value;
    const remaining = totalHeight - (scrollTop.value + height);
    return remaining <= Math.max(1000, height);
  }

  function startObserving() {
    const container = scrollContainerRef.value;
    if (container && typeof ResizeObserver !== 'undefined') {
      resizeObserver = new ResizeObserver(updateContainerSize);
      resizeObserver.observe(container);
    }
    window.addEventListener('resize', updateContainerSize);
  }

  function stopObserving() {
    resizeObserver?.disconnect();
    resizeObserver = null;
    window.removeEventListener('resize', updateContainerSize);
  }

  function trackLayout({
    loadBooks,
    ...rowLayout
  }: RowLayout & { loadBooks: () => Promise<void> }) {
    layout = rowLayout;

    onMounted(async () => {
      await nextTick();
      updateContainerSize();
      onScroll();
      startObserving();
      await loadBooks();
    });

    onBeforeUnmount(stopObserving);
  }

  return {
    scrollContainerRef,
    contentRef,
    containerSize,
    scrollTop,
    onScroll,
    resetScroll,
    isNearBottom,
    currentAnchor,
    holdAnchor,
    trackLayout,
  };
}
