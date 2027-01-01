import assert from 'node:assert/strict';
import test from 'node:test';
import type { PDFDocumentProxy } from 'pdfjs-dist';
import {
  loadPdfOutline,
  pageSearchText,
  searchPdf,
  spreadPages,
  spreadStart,
  type PdfSearchCursor,
  type PdfSearchResult,
} from './pdfReader';
import { progressSegments, segmentFill } from './readerProgress';

test('two-page spreads keep the first page alone', () => {
  assert.equal(spreadStart(1, true), 1);
  assert.equal(spreadStart(2, true), 2);
  assert.equal(spreadStart(3, true), 2);
  assert.equal(spreadStart(7, false), 7);
  assert.deepEqual(spreadPages(1, 10, true), [1]);
  assert.deepEqual(spreadPages(5, 10, true), [4, 5]);
  assert.deepEqual(spreadPages(10, 10, true), [10]);
  assert.deepEqual(spreadPages(4, 10, false), [4]);
});

test('page search text follows the text layer order', () => {
  const text = pageSearchText([
    { str: 'The salt', hasEOL: true },
    { type: 'beginMarkedContent' } as { str?: string },
    { str: 'road ran', hasEOL: false },
    { str: '', hasEOL: true },
    { str: 'inland.' },
  ]);
  assert.equal(text, 'The salt road ran inland.');
});

test('progress segments cover the book once per chapter', () => {
  assert.deepEqual(progressSegments([]), [{ start: 0, end: 1 }]);
  assert.deepEqual(progressSegments([0.5, 0.1, 0.5]), [
    { start: 0, end: 0.5 },
    { start: 0.5, end: 1 },
  ]);
  const many = Array.from({ length: 80 }, (_, i) => i / 80);
  assert.deepEqual(progressSegments(many), [{ start: 0, end: 1 }]);
  assert.equal(segmentFill({ start: 0.5, end: 1 }, 0.75), 50);
  assert.equal(segmentFill({ start: 0.5, end: 1 }, 0.2), 0);
});

function fakePdf(pages: string[]) {
  const read: number[] = [];
  const pdf = {
    numPages: pages.length,
    getPage: async (page: number) => {
      read.push(page);
      return {
        getTextContent: async () => ({ items: [{ str: pages[page - 1] }] }),
        cleanup() {},
      };
    },
  } as unknown as PDFDocumentProxy;
  return { pdf, read };
}

async function searchOnce(
  pdf: PDFDocumentProxy,
  limit?: number,
  from?: PdfSearchCursor | null,
) {
  const search = searchPdf(pdf, 'salt', new AbortController().signal, {
    limit,
    from,
  });
  const results: PdfSearchResult[] = [];
  while (true) {
    const step = await search.next();
    if (step.done) return { results, next: step.value };
    results.push(...step.value);
  }
}

test('a PDF search continues after its limit without gaps or repeats', async () => {
  const { pdf, read } = fakePdf(['salt salt salt', 'none', 'salt salt']);
  const places = (results: PdfSearchResult[]) =>
    results.map(({ page, occurrence }) => [page, occurrence]);

  const first = await searchOnce(pdf, 2);
  assert.deepEqual(places(first.results), [
    [1, 0],
    [1, 1],
  ]);
  assert.deepEqual(first.next, { page: 1, occurrence: 2 });
  const second = await searchOnce(pdf, 2, first.next);
  assert.deepEqual(places(second.results), [
    [1, 2],
    [3, 0],
  ]);
  read.length = 0;
  const last = await searchOnce(pdf, 2, second.next);
  assert.deepEqual(places(last.results), [[3, 1]]);
  assert.equal(last.next, null);
  assert.deepEqual(read, [3], 'earlier pages are not read again');
});

test('a PDF search that ends exactly at its limit has nothing more', async () => {
  const exact = await searchOnce(fakePdf(['salt '.repeat(500), 'none']).pdf);
  assert.equal(exact.results.length, 500);
  assert.equal(exact.next, null);
  const over = await searchOnce(fakePdf(['salt '.repeat(501)]).pdf);
  assert.equal(over.results.length, 500);
  assert.deepEqual(over.next, { page: 1, occurrence: 500 });
});

test('a PDF outline keeps its order and stops at 10,000 entries', async () => {
  type Node = { title: string; dest: unknown[]; items: Node[] };
  const entry = (title: string, items: Node[] = []): Node => ({
    title,
    dest: [0],
    items,
  });
  const load = (outline: Node[]) =>
    loadPdfOutline({
      getOutline: async () => outline,
    } as unknown as PDFDocumentProxy);

  const small = await load([
    entry('A', [entry('A1'), entry('A2')]),
    entry('B'),
  ]);
  assert.deepEqual(
    small.map(({ label, depth, page }) => [label, depth, page]),
    [
      ['A', 0, 1],
      ['A1', 1, 1],
      ['A2', 1, 1],
      ['B', 0, 1],
    ],
  );
  const wide = Array.from({ length: 10_050 }, (_, i) => entry(`${i}`));
  assert.equal((await load(wide)).length, 10_000);
  const cyclic = entry('again');
  cyclic.items.push(cyclic);
  assert.equal((await load([cyclic])).length, 10_000);
});
