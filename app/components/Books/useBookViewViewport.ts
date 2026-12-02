import { ref } from 'vue';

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

  return {
    scrollContainerRef,
    contentRef,
    containerSize,
    scrollTop,
    updateContainerSize,
    onScroll,
    resetScroll,
    isNearBottom,
    startObserving,
    stopObserving,
  };
}
