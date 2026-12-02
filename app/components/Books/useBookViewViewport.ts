import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';

export function useBookViewViewport(onScrollPositionChanged: () => void) {
  const scrollContainerRef = ref<HTMLElement | null>(null);
  const contentRef = ref<HTMLElement | null>(null);
  const containerSize = ref({ width: 0, height: 0 });
  const scrollTop = ref(0);
  let resizeObserver: ResizeObserver | null = null;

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
    containerSize.value = { width, height: container.clientHeight };
  }

  function onScroll() {
    const container = scrollContainerRef.value;
    if (!container) return;
    scrollTop.value = container.scrollTop;
    onScrollPositionChanged();
  }

  function resetScroll() {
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
    dimension,
    hasBooks,
    loadFirstPage,
  }: {
    dimension: () => number;
    hasBooks: () => boolean;
    loadFirstPage: (preserveSelection?: boolean) => Promise<void>;
  }) {
    let layoutKey: string | null = null;
    watch(
      [dimension, () => containerSize.value.height],
      async ([size, height]) => {
        if (!scrollContainerRef.value || !hasBooks()) return;
        const key = `${size}x${height}`;
        if (layoutKey === key) return;
        layoutKey = key;

        await loadFirstPage(true);
      },
      { flush: 'post' },
    );

    onMounted(async () => {
      await nextTick();
      updateContainerSize();
      onScroll();
      layoutKey = `${dimension()}x${containerSize.value.height}`;
      startObserving();
      await loadFirstPage();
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
    trackLayout,
  };
}
