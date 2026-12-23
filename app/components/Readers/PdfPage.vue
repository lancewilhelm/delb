<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import type { PDFDocumentProxy, RenderTask, TextLayer } from 'pdfjs-dist';
import {
  layerRange,
  PDF_SEARCH_HIGHLIGHT,
  textLayerRange,
} from '~/utils/pdfReader';
import {
  highlightName,
  parsePdfAnchor,
  sameWords,
  type Highlight as Mark,
} from '~/utils/readerMarks';
import { rangeContains } from '~/utils/textSelection';

const props = defineProps<{
  pdf: PDFDocumentProxy;
  page: number;
  viewport: HTMLElement;
  /** The box that the page fits inside at 100% zoom. */
  width: number;
  height: number;
  zoom: number;
  defaultRatio: number;
  /** A search match to mark on this page. */
  highlight?: { query: string; occurrence: number } | null;
  /** The reader's highlights in the whole book. */
  marks: Mark[];
}>();
const emit = defineEmits<{
  rendered: [page: number];
  failed: [];
  mark: [id: string, box: DOMRect];
}>();
const host = ref<HTMLElement | null>(null);
const canvas = ref<HTMLCanvasElement | null>(null);
const layer = ref<HTMLElement | null>(null);
const ratio = ref(props.defaultRatio);
const naturalWidth = ref(0);
const naturalHeight = ref(0);
const visible = ref(false);
let observer: IntersectionObserver | null = null;
let task: RenderTask | null = null;
let textLayer: TextLayer | null = null;
let textReady = false;
let version = 0;

const pageWidth = computed(() => {
  if (!naturalWidth.value || !naturalHeight.value) {
    return Math.min(props.width, props.height / ratio.value) * props.zoom;
  }
  return (
    Math.min(
      props.width,
      (props.height * naturalWidth.value) / naturalHeight.value,
    ) * props.zoom
  );
});

// All pages share the window's highlights, so each page adds and removes its own.
let drawn: { id: string; name: string; range: Range }[] = [];

function clearMarks() {
  for (const { name, range } of drawn) CSS.highlights.get(name)?.delete(range);
  drawn = [];
}

function drawMarks() {
  if (typeof CSS === 'undefined' || !('highlights' in CSS)) return;
  clearMarks();
  if (!textReady || !layer.value) return;
  for (const mark of props.marks) {
    const place = parsePdfAnchor(mark.anchor);
    if (place?.page !== props.page) continue;
    const range = layerRange(layer.value, place.from, place.to);
    // The file may have been replaced since.
    if (!range || !sameWords(range.toString(), mark.text)) continue;
    const name = highlightName(mark.color);
    if (!CSS.highlights.has(name)) {
      CSS.highlights.set(name, new globalThis.Highlight());
    }
    CSS.highlights.get(name)!.add(range);
    drawn.push({ id: mark.id, name, range });
  }
}

function onClick(event: MouseEvent) {
  if (!window.getSelection()?.isCollapsed) return;
  const mark = drawn.find(({ range }) =>
    rangeContains(range, event.clientX, event.clientY),
  );
  if (!mark) return;
  // The click opens the highlight and does not turn the page.
  event.stopPropagation();
  emit('mark', mark.id, mark.range.getBoundingClientRect());
}

function clearTextLayer() {
  clearMarks();
  textLayer?.cancel();
  textLayer = null;
  textReady = false;
  layer.value?.replaceChildren();
}

async function render() {
  const current = ++version;
  const previous = task;
  previous?.cancel();
  if (previous) await previous.promise.catch(() => {});
  if (current !== version || !visible.value || !canvas.value) return;
  try {
    const page = await props.pdf.getPage(props.page);
    if (current !== version || !canvas.value) return;
    const base = page.getViewport({ scale: 1 });
    naturalWidth.value = base.width;
    naturalHeight.value = base.height;
    ratio.value = base.height / base.width;
    const view = page.getViewport({ scale: pageWidth.value / base.width });
    const outputScale = Math.min(
      window.devicePixelRatio || 1,
      2,
      Math.sqrt(16_000_000 / (view.width * view.height)),
    );
    const target = window.document.createElement('canvas');
    target.width = Math.max(1, Math.floor(view.width * outputScale));
    target.height = Math.max(1, Math.floor(view.height * outputScale));
    const rendering = page.render({
      canvas: target,
      viewport: view,
      transform: [outputScale, 0, 0, outputScale, 0, 0],
    });
    task = rendering;
    await rendering.promise;
    if (current !== version || !canvas.value) return;
    canvas.value.width = target.width;
    canvas.value.height = target.height;
    canvas.value.getContext('2d')?.drawImage(target, 0, 0);
    emit('rendered', props.page);

    // The text layer lets a reader select and copy text, and it carries the
    // search highlight. It is drawn after the canvas, so a page shows first.
    clearTextLayer();
    if (layer.value) {
      const { TextLayer: PdfTextLayer } = await import('pdfjs-dist');
      if (current !== version || !layer.value) return;
      layer.value.style.setProperty('--total-scale-factor', String(view.scale));
      const text = new PdfTextLayer({
        textContentSource: page.streamTextContent({
          includeMarkedContent: true,
          disableNormalization: true,
        }),
        container: layer.value,
        viewport: view,
      });
      textLayer = text;
      await text.render().catch(() => {});
      if (current !== version) return;
      textReady = true;
      applyHighlight();
      drawMarks();
    }
    page.cleanup();
  } catch (error) {
    if (current === version) {
      console.error('PDF page rendering failed', error);
      emit('failed');
    }
  }
}

function applyHighlight() {
  if (!props.highlight || !textReady || !layer.value) return;
  if (typeof CSS === 'undefined' || !('highlights' in CSS)) return;
  if (typeof globalThis.Highlight !== 'function') return;
  const range = textLayerRange(
    layer.value,
    props.highlight.query,
    props.highlight.occurrence,
  );
  if (!range) return;
  const found = new globalThis.Highlight(range);
  // A match shows over the reader's own highlights.
  found.priority = 1;
  CSS.highlights.set(PDF_SEARCH_HIGHLIGHT, found);
  const rect = range.getBoundingClientRect();
  const scroller = props.viewport;
  const box = scroller.getBoundingClientRect();
  if (rect.top < box.top + 40 || rect.bottom > box.bottom - 40) {
    scroller.scrollBy({ top: rect.top - box.top - box.height / 3 });
  }
}

watch(
  [visible, () => props.width, () => props.height, () => props.zoom],
  render,
);
watch(() => props.highlight, applyHighlight);
watch(() => props.marks, drawMarks);
onMounted(() => {
  observer = new IntersectionObserver(
    ([entry]) => {
      visible.value = entry!.isIntersecting;
      if (!visible.value && canvas.value) {
        canvas.value.width = 0;
        canvas.value.height = 0;
        clearTextLayer();
      }
    },
    { root: props.viewport, rootMargin: '100% 0px' },
  );
  if (host.value) observer.observe(host.value);
});
onBeforeUnmount(() => {
  version++;
  task?.cancel();
  clearTextLayer();
  observer?.disconnect();
});
</script>

<template>
  <div
    ref="host"
    :data-pdf-page="page"
    class="pdf-page relative shrink-0 bg-white"
    :style="{ width: `${pageWidth}px`, aspectRatio: `1 / ${ratio}` }"
    @click="onClick"
  >
    <canvas
      ref="canvas"
      role="img"
      :aria-label="`Page ${page}`"
      class="block h-full w-full"
    />
    <div ref="layer" class="pdf-text-layer" />
  </div>
</template>

<style>
/* The text layer that pdf.js draws over each page. Its spans are created at
   run time, so these rules cannot be scoped. They follow the rules in
   pdfjs-dist/web/pdf_viewer.css that the layer needs. */
.pdf-page {
  box-shadow:
    0 1px 2px rgb(0 0 0 / 0.12),
    0 8px 24px rgb(0 0 0 / 0.18);
}
.pdf-text-layer {
  --min-font-size: 1;
  --text-scale-factor: calc(var(--total-scale-factor) * var(--min-font-size));
  --min-font-size-inv: calc(1 / var(--min-font-size));
  --scale-round-x: 1px;
  --scale-round-y: 1px;
  position: absolute;
  inset: 0;
  overflow: clip;
  line-height: 1;
  text-align: initial;
  letter-spacing: normal;
  word-spacing: normal;
  text-size-adjust: none;
  forced-color-adjust: none;
  transform-origin: 0 0;
  caret-color: CanvasText;
  /* A highlight tints the page and leaves the letters under it dark. */
  mix-blend-mode: multiply;
}
.pdf-text-layer :is(span, br) {
  position: absolute;
  color: transparent;
  white-space: pre;
  cursor: text;
  transform-origin: 0% 0%;
}
.pdf-text-layer > :not(.markedContent),
.pdf-text-layer .markedContent span:not(.markedContent) {
  --font-height: 0;
  --scale-x: 1;
  --rotate: 0deg;
  font-size: calc(var(--text-scale-factor) * var(--font-height));
  transform: rotate(var(--rotate)) scaleX(var(--scale-x))
    scale(var(--min-font-size-inv));
}
.pdf-text-layer .markedContent {
  display: contents;
}
.pdf-text-layer ::selection {
  background: rgb(0 110 255 / 0.28);
}
::highlight(delb-mark-yellow) {
  background-color: rgb(250 204 21 / 0.38);
}
::highlight(delb-mark-green) {
  background-color: rgb(74 222 128 / 0.38);
}
::highlight(delb-mark-blue) {
  background-color: rgb(96 165 250 / 0.38);
}
::highlight(delb-mark-pink) {
  background-color: rgb(244 114 182 / 0.38);
}
::highlight(delb-pdf-search) {
  background-color: rgb(250 204 21 / 0.5);
  color: transparent;
}
</style>
