import assert from 'node:assert/strict';
import test from 'node:test';
import { createPinia } from 'pinia';
import { computed, defineComponent, nextTick, ref } from 'vue';
import { matchedRouteKey, type RouteRecordNormalized } from 'vue-router';
import { createVueTestHost } from '../../review/vue-test-harness';
import { useBookViewViewport } from '../components/Books/useBookViewViewport';
import type { BookViewBook } from '../utils/bookFields';
import { useBookPaging } from './useBookPaging';

const ROW_HEIGHT = 100;
const history = {
  state: null as Record<string, unknown> | null,
  replaceState(state: Record<string, unknown>) {
    history.state = state;
  },
};
Object.assign(globalThis, {
  window: Object.assign(new EventTarget(), { history }),
  IntersectionObserver: class {
    observe() {}
    disconnect() {}
  },
});

async function settle() {
  for (let i = 0; i < 20; i += 1) {
    await new Promise((resolve) => setImmediate(resolve));
    await nextTick();
  }
}

/** A server with numbered books that records each page request. */
function serveBooks(count: number) {
  const library = { prefix: 'Book', requests: [] as string[] };
  globalThis.fetch = async (input) => {
    const { searchParams } = new URL(String(input), 'http://localhost');
    const start = Number(searchParams.get('cursor') ?? 0);
    const limit = Number(searchParams.get('limit'));
    library.requests.push(`${start}+${limit}`);
    const end = Math.min(count, start + limit);
    return Response.json({
      data: {
        books: Array.from({ length: end - start }, (_, i) => ({
          id: String(start + i),
          title: `${library.prefix} ${start + i}`,
        })),
        nextCursor: end < count ? String(end) : null,
      },
    });
  };
  return library;
}

/** Mounts a list whose rows hold one book per 100px of width. */
async function mountList(endpoint = '/api/books') {
  const props = {
    endpoint,
    sort: 'alphabetical' as const,
    sortDir: 'asc' as const,
    rootMargin: '0px',
    selectionEnabled: false,
  };
  const container = { clientWidth: 400, clientHeight: 300, scrollTop: 0 };
  const record = {
    leaveGuards: new Set<() => unknown>(),
    updateGuards: new Set(),
  };
  let books!: { value: BookViewBook[] };
  let deleteBook!: (id: string) => void;
  let viewport!: ReturnType<typeof useBookViewViewport>;

  const { renderer, container: root } = createVueTestHost();
  const app = renderer.createApp(
    defineComponent(() => {
      viewport = useBookViewViewport(() => paging.maybeLoadMoreNearBottom());
      viewport.scrollContainerRef.value = container as unknown as HTMLElement;
      const cols = computed(() =>
        Math.max(1, Math.floor(viewport.containerSize.value.width / 100)),
      );
      const paging = useBookPaging({
        props,
        limit: () => 150,
        scrollContainerRef: viewport.scrollContainerRef,
        sentinelRef: ref(null),
        resetView: viewport.resetScroll,
        isNearBottom: () =>
          viewport.isNearBottom(
            Math.ceil(paging.books.value.length / cols.value) * ROW_HEIGHT,
          ),
        currentAnchor: viewport.currentAnchor,
        holdAnchor: viewport.holdAnchor,
        onError: assert.fail,
        debugLog: () => {},
      });
      books = paging.books;
      deleteBook = paging.onBookDeleted;
      viewport.trackLayout({
        indexAt: (top) => Math.floor(top / ROW_HEIGHT) * cols.value,
        offsetOf: (index) => Math.floor(index / cols.value) * ROW_HEIGHT,
        loadBooks: paging.restoreOrLoadFirstPage,
      });
      return () => null;
    }),
  );
  app.use(createPinia());
  app.provide(
    matchedRouteKey,
    computed(() => record as unknown as RouteRecordNormalized),
  );
  app.mount(root);
  await settle();

  return {
    container,
    deleteBook,
    titles: () => books.value.map((book) => book.title),
    async scrollTo(top: number) {
      container.scrollTop = top;
      viewport.onScroll();
      await settle();
    },
    async resize(size: { width?: number; height?: number }) {
      container.clientWidth = size.width ?? container.clientWidth;
      container.clientHeight = size.height ?? container.clientHeight;
      window.dispatchEvent(new Event('resize'));
      await settle();
    },
    leave() {
      for (const guard of record.leaveGuards) guard();
      app.unmount();
    },
  };
}

test('a resize keeps the loaded books and the book at the top of the view', async () => {
  history.state = null;
  const library = serveBooks(1000);
  const list = await mountList();
  await list.scrollTo(1230);
  library.requests.length = 0;

  await list.resize({ height: 280 });
  assert.equal(list.container.scrollTop, 1230);

  // Book 48 starts row 12 in four columns and row 24 in two.
  await list.resize({ width: 200 });
  assert.equal(list.container.scrollTop, 2430);
  await list.resize({ width: 400 });
  assert.equal(list.container.scrollTop, 1230);
  assert.deepEqual(library.requests, []);

  // Scrolling picks a new book to hold on to.
  await list.scrollTo(800);
  await list.resize({ width: 200 });
  assert.equal(list.container.scrollTop, 1600);
  list.leave();
});

test('going back shows the list as it was and then refreshes its books', async () => {
  history.state = null;
  const library = serveBooks(1000);
  const list = await mountList();
  await list.scrollTo(3000);
  await list.scrollTo(6000);
  const loaded = list.titles().length;
  assert.ok(loaded > 200);
  const top = list.container.scrollTop;
  const entry = history.state;

  // A back step moves the browser to another entry before the guards run.
  history.state = { other: true };
  list.leave();

  history.state = entry;
  library.prefix = 'Edited';
  library.requests.length = 0;
  const returned = await mountList();
  assert.equal(returned.container.scrollTop, top);
  assert.equal(returned.titles().length, loaded);
  assert.equal(returned.titles()[0], 'Edited 0');
  assert.equal(returned.titles().at(-1), `Edited ${loaded - 1}`);
  assert.equal(library.requests[0], '0+200');
  returned.leave();
});

test('a new visit and a different list both start at the top', async () => {
  history.state = null;
  const library = serveBooks(1000);
  const list = await mountList();
  await list.scrollTo(1230);
  const entry = history.state;
  list.leave();

  for (const [state, endpoint] of [
    [null, '/api/books'],
    [entry, '/api/books?title=lantern'],
  ] as const) {
    history.state = state;
    library.requests.length = 0;
    const next = await mountList(endpoint);
    assert.equal(next.container.scrollTop, 0);
    assert.deepEqual(library.requests, ['0+150']);
    next.leave();
  }
});

test('a book deleted during the refresh stays deleted', async () => {
  history.state = null;
  serveBooks(1000);
  const list = await mountList();
  list.leave();

  const serve = globalThis.fetch;
  let release!: () => void;
  const held = new Promise<void>((resolve) => (release = resolve));
  globalThis.fetch = async (...args) => {
    await held;
    return serve(...args);
  };
  const returned = await mountList();
  returned.deleteBook('1');
  release();
  await settle();
  assert.deepEqual(returned.titles().slice(0, 2), ['Book 0', 'Book 2']);

  await returned.scrollTo(3500);
  assert.ok(returned.titles().length > 150);
  returned.leave();
});
