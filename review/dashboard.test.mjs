import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { compileScript, parse } from '@vue/compiler-sfc';
import { renderToString } from '@vue/server-renderer';
import { transformSync } from 'esbuild';
import { createPinia, defineStore } from 'pinia';
import { createPersistedState } from 'pinia-plugin-persistedstate';
import * as vue from 'vue';

const StubNull = { render: () => null };
const heroes = [];
const HeroStub = {
  props: [
    'view',
    'libraryArt',
    'wallMotion',
    'recent',
    'pileBooks',
    'reading',
    'upNext',
    'facts',
    'year',
  ],
  emits: ['set-view', 'set-art', 'need-more', 'status-change'],
  setup(props, { emit }) {
    heroes.push({
      props,
      setView: (view) => emit('set-view', view),
      setArt: (style) => emit('set-art', style),
      needMore: () => emit('need-more'),
      change: (bookId, status) => emit('status-change', { bookId, status }),
    });
    return () =>
      vue.h(
        'span',
        (props.reading ?? [])
          .map((b) => `${b.title} ${Math.round(b.progress ?? 0)}%`)
          .join(' '),
      );
  },
};

function evaluate(source, globals = {}, linkCapture = null) {
  const { code } = transformSync(source, { loader: 'ts', format: 'cjs' });
  const module = { exports: {} };
  const RouterLink = {
    props: ['to'],
    setup(props, { attrs, slots }) {
      if (linkCapture)
        linkCapture.push({ to: props.to, onClick: attrs.onClick });
      return () => vue.h('a', { ...attrs, href: props.to }, slots.default?.());
    },
  };
  new Function('require', 'module', 'exports', ...Object.keys(globals), code)(
    (name) => {
      if (name === 'vue') return vue;
      if (name === '@vueuse/core')
        return { useElementSize: () => ({ width: vue.ref(0) }) };
      if (name === '~/composables/useWallDrift')
        return {
          useWallDrift: () => ({
            rowStart: vue.ref(0),
            active: vue.computed(() => false),
            reset() {},
          }),
        };
      if (name === 'pinia') return { defineStore };
      if (name === 'vue-router') return { RouterLink };
      if (name === '~/utils/apiFetch')
        return { $fetch: globals.$fetch ?? (async () => ({})) };
      if (name === '~/utils/bookPreviewCache')
        return { primeBookPreviews: () => undefined };
      if (name === '~/utils/dashboardCache')
        return {
          readDashboardCache: () => null,
          writeDashboardCache: () => undefined,
          readShelvesCache: () => null,
          writeShelvesCache: () => undefined,
        };
      if (name === '#shared/reading-status')
        return evaluate(
          readFileSync(
            new URL('../shared/reading-status.ts', import.meta.url),
            'utf8',
          ),
        );
      if (name === '~/utils/dashboardArt') return dashboardArt;
      if (name === '~/utils/dashboardSummary') return dashboardSummary;
      if (name === '~/composables/useAuth') return { useAuth: globals.useAuth };
      if (name === '~/composables/useHead')
        return { useHead: globals.useHead ?? (() => undefined) };
      if (name === '~/stores/booksIndexFilters')
        return { useBooksIndexFiltersStore: globals.useBooksIndexFiltersStore };
      if (name === '~/stores/ui')
        return { useUiStore: globals.useUiStore ?? (() => ({})) };
      if (name === '~/stores/userSettings')
        return { useUserSettingsStore: globals.useUserSettingsStore };
      if (name === '~/stores/addedBooks')
        return { useAddedBooksStore: globals.useAddedBooksStore };
      if (name === '~/components/Dashboard/DashboardHero.vue')
        return { __esModule: true, default: HeroStub };
      if (name === '~/components/ui/SegmentedOptions.vue')
        return { __esModule: true, default: SegmentedOptions };
      if (name === '~/components/Dashboard/DashboardListTile.vue')
        return { __esModule: true, default: globals.TileStub ?? StubNull };
      if (name.startsWith('~/components/'))
        return { __esModule: true, default: StubNull };
      throw new Error(`Unexpected require in dashboard.test.mjs: ${name}`);
    },
    module,
    module.exports,
    ...Object.values(globals),
  );
  return module.exports;
}

const dashboardArt = evaluate(
  readFileSync(
    new URL('../app/utils/dashboardArt.ts', import.meta.url),
    'utf8',
  ),
);
const dashboardSummary = evaluate(
  readFileSync(
    new URL('../app/utils/dashboardSummary.ts', import.meta.url),
    'utf8',
  ),
);

function loadStore(name) {
  return evaluate(
    readFileSync(new URL(`../app/stores/${name}.ts`, import.meta.url), 'utf8'),
  );
}

function compile(filename, globals, links) {
  const { descriptor, errors } = parse(
    readFileSync(new URL(filename, import.meta.url), 'utf8'),
  );
  assert.deepEqual(errors, []);
  const compiled = compileScript(descriptor, {
    id: 'dashboard-test',
    inlineTemplate: true,
  });
  return evaluate(compiled.content, globals, links).default;
}

const SegmentedOptions = compile('../app/components/ui/SegmentedOptions.vue');
const { useBooksIndexFiltersStore } = loadStore('booksIndexFilters');
const { useUiStore } = loadStore('ui');

const counts = {
  total: 20,
  reading: 2,
  to_be_read: 5,
  finished: 10,
  dnf: 0,
  none: 3,
};
const book = (id, extra = {}) => ({
  id,
  title: id,
  coverImagePath: null,
  hasPhysicalCopy: false,
  hasAudiobookCopy: false,
  updatedAt: '2026-11-01T00:00:00Z',
  progress: null,
  finishedDate: null,
  ...extra,
});

const facts = {
  authors: 12,
  series: 3,
  genres: 5,
  physicalCopies: 4,
  formats: { epub: 18, pdf: 2 },
};
const year = { year: 2026, finished: 7, pages: 2140 };

/** Server-renders the dashboard hero with persisted browsing state. */
async function libraryCard(extraProps = {}) {
  const links = [];
  let card = null;
  const cardProps = {
    view: 'library',
    counts,
    facts,
    year,
    reading: [book('Now reading', { progress: 42, hasFile: true })],
    upNext: [book('Queued')],
    recent: Array.from({ length: 20 }, (_, i) => book(`recent-${i}`)),
    initialCoverCount: 20,
    libraryArt: 'wall',
    wallMotion: 'off',
    ...extraProps,
  };
  const values = new Map();
  const storage = {
    getItem: (key) => values.get(key) ?? null,
    setItem: (key, value) => values.set(key, value),
  };
  const pinia = createPinia();
  pinia.use(createPersistedState({ storage }));
  // Pinia plugins (persistence) only attach once pinia is installed on an app.
  const app = vue.createSSRApp({ render: () => vue.h(card, cardProps) });
  app.use(pinia);
  const filters = useBooksIndexFiltersStore(pinia);
  const ui = useUiStore(pinia);
  filters.$patch({
    addedStart: '2026-01-01',
    addedEnd: '2026-11-04',
    selectedStatuses: ['to_be_read'],
    includeNoStatus: true,
    filesFilter: 'none',
  });
  ui.setBooksSortKey('pages');
  ui.setBooksSortDirection('desc');
  ui.setBooksViewMode('list');
  const initialFilters = JSON.stringify(filters.$state);
  const initialUi = JSON.stringify(ui.$state);

  card = compile(
    '../app/components/Dashboard/DashboardHero.vue',
    {
      useBooksIndexFiltersStore: () => filters,
      useUiStore: () => ui,
      useAuth: () => ({ canEditCatalog: vue.ref(true) }),
    },
    links,
  );
  app.component('Icon', StubNull);
  const html = await renderToString(app);
  return {
    html,
    filters,
    ui,
    initialFilters,
    initialUi,
    links,
    storage,
  };
}

test('Browse all books clears every persisted filter and preserves browsing preferences', async () => {
  const view = await libraryCard();
  const allBooks = view.links.find((link) => link.to === '/books');
  assert.ok(allBooks, 'the Library view links to the Books view');
  await allBooks.onClick?.();

  assert.equal(
    view.filters.isApplied,
    false,
    'Browse all books clears filters',
  );
  assert.equal(view.filters.addedStart, '');
  assert.equal(view.filters.addedEnd, '');
  assert.deepEqual(view.filters.selectedStatuses, []);
  assert.equal(view.filters.includeNoStatus, false);
  assert.equal(view.filters.filesFilter, 'any');
  assert.equal(JSON.stringify(view.ui.$state), view.initialUi);

  view.filters.$persist();
  const pinia = createPinia();
  pinia.use(createPersistedState({ storage: view.storage }));
  vue.createSSRApp({ render: () => null }).use(pinia);
  assert.equal(
    useBooksIndexFiltersStore(pinia).isApplied,
    false,
    'cleared filters remain persisted',
  );
});

test('the Library view shows the total, authors, and series without extra facts or status links', async () => {
  const view = await libraryCard();
  assert.match(view.html, /aria-pressed="true"[^>]*>\s*Library/);
  assert.match(view.html, />20</);
  assert.match(view.html, /<b>12<\/b> authors/);
  assert.match(view.html, /<b>3<\/b> series/);
  assert.doesNotMatch(view.html, /genres|physical copies|EPUB/);
  assert.doesNotMatch(view.html, /Your library/, 'no eyebrow');
  assert.deepEqual(
    view.links.map((link) => link.to),
    ['/books'],
    'no status chips',
  );
});

test('an empty library says so and offers Add books to editors', async () => {
  const empty = {
    total: 0,
    reading: 0,
    to_be_read: 0,
    finished: 0,
    dnf: 0,
    none: 0,
  };
  const view = await libraryCard({
    counts: empty,
    facts: { authors: 0, series: 0, genres: 0, physicalCopies: 0, formats: {} },
    reading: [],
    upNext: [],
    recent: [],
    initialCoverCount: 0,
  });
  assert.match(view.html, /No books yet/);
  assert.match(view.html, /Add a book or import a folder/);
  assert.match(view.html, /Add books/);
  assert.match(view.html, /hero-ghost-pile/);
  assert.doesNotMatch(view.html, /Browse all books/);
});

test('the Reading view puts books in progress in front with the year in reading', async () => {
  const view = await libraryCard({ view: 'reading' });
  // SSR fragment markers sit between text runs; the text is what matters.
  const html = view.html.replace(/<!--[\s\S]*?-->/g, '');
  assert.match(html, /aria-pressed="true"[^>]*>\s*Reading/);
  assert.match(html, /books in progress/);
  assert.match(
    html,
    /<b>7<\/b> books and <b>2,140<\/b> pages finished in 2026/,
  );
  assert.match(html, /<b>5<\/b> in your To be read\s+queue/);
  assert.doesNotMatch(html, /Browse all books/);
});

// ---- Page behavior (custom renderer, no DOM) --------------------------------
function mountedPage(globals) {
  const node = (tag, text = '') => ({
    tag,
    text,
    children: [],
    props: {},
    parent: null,
  });
  const renderer = vue.createRenderer({
    createElement: node,
    createText: (text) => node('#text', text),
    createComment: (text) => node('#comment', text),
    setText: (element, text) => {
      element.text = text;
    },
    setElementText: (element, text) => {
      element.text = text;
      element.children = [];
    },
    parentNode: (element) => element.parent,
    nextSibling: (element) =>
      element.parent?.children[element.parent.children.indexOf(element) + 1] ??
      null,
    patchProp: (element, key, _previous, value) => {
      element.props[key] = value;
    },
    insert(element, parent, anchor) {
      if (element.parent)
        element.parent.children.splice(
          element.parent.children.indexOf(element),
          1,
        );
      const index = anchor
        ? parent.children.indexOf(anchor)
        : parent.children.length;
      parent.children.splice(index, 0, element);
      element.parent = parent;
    },
    remove(element) {
      element.parent?.children.splice(
        element.parent.children.indexOf(element),
        1,
      );
      element.parent = null;
    },
  });
  const page = compile('../app/pages/index.vue', globals);
  const app = renderer.createApp({ render: () => vue.h(page) });
  app.component('Icon', StubNull);
  const root = node('root');
  app.mount(root);
  const all = (element = root) => [element, ...element.children.flatMap(all)];
  const text = () =>
    all()
      .map((element) => element.text)
      .join(' ');
  const button = (label) =>
    all().find(
      (element) => element.tag === 'button' && element.text.trim() === label,
    );
  return { app, all, text, button };
}

async function flush() {
  for (let index = 0; index < 4; index++) await vue.nextTick();
}

function settingsStore() {
  const store = vue.reactive({
    activeSettings: { dashboard: dashboardArt.defaultDashboardSettings() },
    patches: [],
    paths: [],
    updateSettingAtPath(path, value) {
      store.paths.push(path);
      const key = {
        'dashboard.libraryArt': 'libraryArt',
        'dashboard.view': 'view',
      }[path];
      assert.ok(key, `unexpected setting ${path}`);
      store.activeSettings.dashboard = dashboardArt.normalizeDashboardSettings({
        ...structuredClone(vue.toRaw(store.activeSettings.dashboard)),
        [key]: value,
      });
    },
    updateSettings(patch) {
      store.patches.push(patch);
      const next = structuredClone(vue.toRaw(store.activeSettings.dashboard));
      Object.assign(next.cardArt.overrides, patch.dashboard.cardArt.overrides);
      store.activeSettings.dashboard =
        dashboardArt.normalizeDashboardSettings(next);
    },
  });
  return store;
}

function harness(t) {
  const requests = [];
  const tiles = [];
  const TileStub = {
    props: [
      'listKey',
      'artStyle',
      'books',
      'pileBooks',
      'to',
      'count',
      'overridden',
    ],
    emits: ['set-art'],
    setup(props, { emit }) {
      tiles.push({ props, setArt: (style) => emit('set-art', style) });
      return () => vue.h('span', { 'data-tile': props.listKey });
    },
  };
  const settings = settingsStore();
  // The Add book dialog bumps `revision` after each book it adds.
  const addedBooks = vue.reactive({ revision: 0 });
  const view = mountedPage({
    useHead() {},
    useAuth: () => ({ user: vue.ref({ id: 'u1', name: 'Reader' }) }),
    useUserSettingsStore: () => settings,
    useAddedBooksStore: () => addedBooks,
    TileStub,
    $fetch: (url, options) =>
      new Promise((resolve, reject) =>
        requests.push({ url, ...options, resolve, reject }),
      ),
  });
  t.after(() => view.app.unmount());
  return { view, requests, tiles, settings, addedBooks };
}

const overview = (title) => ({
  success: true,
  data: {
    counts,
    recent: [book(title)],
    lists: {
      reading: [book(title, { progress: 42 })],
      to_be_read: [book('Queued')],
      finished: [book('Done', { finishedDate: '2026-11-02' })],
      dnf: [],
      none: [],
    },
  },
});

test('overview errors can retry and status changes reload the overview', async (t) => {
  const { view, requests } = harness(t);
  const overviews = () =>
    requests.filter((r) => r.url === '/api/dashboard/overview');
  const shelves = requests.find((r) => r.url === '/api/shelves');
  assert.equal(shelves.query.previews, 25, 'shelves ask for card-art previews');
  assert.equal(shelves.query.pile, 10, 'shelves ask for a pile sample');
  assert.equal(overviews().length, 1);
  assert.equal(
    'collectionId' in overviews()[0].query,
    false,
    'the overview has no collection scope',
  );
  assert.ok(view.text().includes('Loading…'));

  overviews()[0].reject(new Error('offline'));
  await flush();
  assert.ok(view.text().includes('Could not load your dashboard'));
  view.button('Retry').props.onClick();
  await flush();
  overviews()[1].resolve(overview('New book'));
  await flush();
  assert.ok(
    view.text().includes('New book'),
    'books in progress reach the hero',
  );
  assert.ok(view.text().includes('42%'));
  assert.ok(!view.text().includes('Could not load your dashboard'));

  // Re-saving Reading keeps the overview; moving a book out reloads it.
  const hero = heroes.at(-1);
  hero.change('New book', 'reading');
  await flush();
  assert.equal(overviews().length, 2);
  hero.change('New book', 'finished');
  await flush();
  assert.equal(overviews().length, 3, 'status change reloads the overview');
  overviews()[2].resolve(overview('Fresh book'));
  await flush();
  assert.ok(view.text().includes('Fresh book'));
});

test('status tiles use Auto art, link to their lists, and save per-tile choices', async (t) => {
  const { requests, tiles, settings } = harness(t);
  requests
    .find((r) => r.url === '/api/dashboard/overview')
    .resolve(overview('Book'));
  requests
    .find((r) => r.url === '/api/shelves')
    .resolve({
      data: {
        shelves: [
          {
            id: 's1',
            name: 'Favs',
            count: 2,
            previews: [{ id: 'a', title: 'A' }],
          },
        ],
      },
    });
  await flush();
  const tile = (key) => tiles.findLast((entry) => entry.props.listKey === key);
  assert.deepEqual(
    ['reading', 'to_be_read', 'finished', 'shelf:s1'].map(
      (key) => tile(key).props.artStyle,
    ),
    ['stack', 'fan', 'shelf', 'fan'],
  );
  assert.equal(tile('dnf'), undefined, 'DNF lives in Books, not the dashboard');
  assert.equal(tile('none'), undefined, 'No status lives in Books');
  assert.equal(tile('to_be_read').props.to, '/to-be-read');
  assert.equal(tile('finished').props.to, '/books?status=finished');
  assert.equal(tile('shelf:s1').props.to, '/shelves/s1');

  tile('to_be_read').setArt('wall');
  await flush();
  assert.equal(tile('to_be_read').props.artStyle, 'wall');
  assert.equal(tile('to_be_read').props.overridden, true);
  tile('to_be_read').setArt(null);
  await flush();
  assert.equal(tile('to_be_read').props.artStyle, 'fan', 'reset to Auto');
  assert.deepEqual(settings.activeSettings.dashboard.cardArt.overrides, {});
});

test('the Library art switches between Pile and Wall through settings', async (t) => {
  const { settings } = harness(t);
  await flush();
  const hero = heroes.at(-1);
  assert.equal(hero.props.libraryArt, 'pile', 'Pile is the default');
  hero.setArt('wall');
  await flush();
  assert.equal(settings.activeSettings.dashboard.libraryArt, 'wall');
  assert.equal(hero.props.libraryArt, 'wall');
});

test('the view toggle remembers the choice and changes the sections below', async (t) => {
  const { view, requests, tiles, settings } = harness(t);
  requests
    .find((r) => r.url === '/api/dashboard/overview')
    .resolve(overview('Book'));
  await flush();
  const hero = () => heroes.at(-1);
  const tileKeys = () =>
    view
      .all()
      .filter((element) => element.props['data-tile'])
      .map((element) => element.props['data-tile']);
  assert.equal(hero().props.view, 'library', 'Library leads by default');
  assert.ok(view.text().includes('Recently added'));
  assert.ok(!view.text().includes('Up next'));
  assert.deepEqual(tileKeys(), ['reading', 'to_be_read', 'finished']);

  hero().setView('reading');
  await flush();
  assert.deepEqual(settings.paths, ['dashboard.view']);
  assert.equal(settings.activeSettings.dashboard.view, 'reading');
  assert.equal(hero().props.view, 'reading');
  assert.ok(view.text().includes('Up next'));
  assert.ok(!view.text().includes('Recently added'));
  assert.deepEqual(
    tileKeys(),
    ['to_be_read', 'finished'],
    'the hero already shows the books in progress',
  );
  hero().setView('reading');
  await flush();
  assert.equal(
    settings.paths.length,
    1,
    'choosing the same view saves nothing',
  );
  assert.ok(tiles.length);
});

test('a drifting wall loads older covers in pages', async (t) => {
  const { requests } = harness(t);
  const firstPage = {
    success: true,
    data: {
      ...overview('Book').data,
      counts: { ...counts, total: 100 },
      recent: Array.from({ length: 45 }, (_, i) => book(`r${i}`)),
    },
  };
  requests.find((r) => r.url === '/api/dashboard/overview').resolve(firstPage);
  await flush();
  const card = () => heroes.at(-1);
  assert.equal(card().props.wallMotion, 'off', 'drift is opt-in');
  assert.equal(card().props.recent.length, 45);

  card().needMore();
  card().needMore();
  await flush();
  const pages = () => requests.filter((r) => r.url === '/api/dashboard/recent');
  assert.equal(pages().length, 1, 'one page at a time');
  assert.equal(pages()[0].query.offset, 45);
  pages()[0].resolve({
    data: {
      books: Array.from({ length: 45 }, (_, i) => book(`r${45 + i}`)),
      nextOffset: 90,
    },
  });
  await flush();
  assert.equal(card().props.recent.length, 90);
  card().needMore();
  await flush();
  assert.equal(pages()[1].query.offset, 90);

  pages()[1].resolve({ data: { books: [book('r90')], nextOffset: null } });
  await flush();
  assert.equal(card().props.recent.length, 91);
});

test('a book from the Add book dialog leads Recently added and the wall', async (t) => {
  const { view, requests, addedBooks } = harness(t);
  const overviews = () =>
    requests.filter((r) => r.url === '/api/dashboard/overview');
  const pages = () => requests.filter((r) => r.url === '/api/dashboard/recent');
  const card = () => heroes.at(-1);
  const withRecent = (ids) => ({
    success: true,
    data: {
      ...overview('Book').data,
      counts: { ...counts, total: 100 },
      recent: ids.map((id) => book(id)),
    },
  });
  const first45 = Array.from({ length: 45 }, (_, i) => `r${i}`);

  overviews()[0].resolve(withRecent(first45));
  await flush();
  card().needMore();
  await flush();
  pages()[0].resolve({
    data: {
      books: Array.from({ length: 45 }, (_, i) => book(`r${45 + i}`)),
      nextOffset: 90,
    },
  });
  await flush();
  assert.equal(card().props.recent.length, 90);
  assert.ok(!view.text().includes('Uploaded book'));

  // An older page is still loading when the upload finishes.
  card().needMore();
  await flush();
  assert.equal(pages().length, 2);
  addedBooks.revision++;
  await flush();
  assert.equal(overviews().length, 2, 'an added book reloads the overview');
  overviews()[1].resolve(
    withRecent(['Uploaded book', ...first45.slice(0, 44)]),
  );
  await flush();
  assert.ok(view.text().includes('Uploaded book'), 'Recently added shows it');
  assert.equal(card().props.recent[0].id, 'Uploaded book');
  assert.equal(
    card().props.recent.length,
    45,
    'older pages start over because every offset moved by one',
  );
  pages()[1].resolve({ data: { books: [book('r90')], nextOffset: null } });
  await flush();
  assert.equal(card().props.recent.length, 45, 'the stale page is dropped');
  card().needMore();
  await flush();
  assert.equal(pages()[2].query.offset, 45);
  pages()[2].resolve({
    data: {
      books: Array.from({ length: 45 }, (_, i) => book(`r${44 + i}`)),
      nextOffset: 90,
    },
  });
  await flush();
  assert.equal(card().props.recent.length, 90);

  // A reload with the same newest book keeps the pages it has.
  addedBooks.revision++;
  await flush();
  overviews()[2].resolve(
    withRecent(['Uploaded book', ...first45.slice(0, 44)]),
  );
  await flush();
  assert.equal(card().props.recent.length, 90);
});

test('piles show random samples and keep them through a refresh', async (t) => {
  const { requests, tiles } = harness(t);
  const overviews = () =>
    requests.filter((r) => r.url === '/api/dashboard/overview');
  // Each sample fits its list: one book in All books and in Reading.
  const withPiles = (
    pick,
    extraCounts = {},
    reading = [`${pick}-reading`],
  ) => ({
    success: true,
    data: {
      ...overview('Book').data,
      counts: { ...counts, total: 1, reading: 1, ...extraCounts },
      piles: {
        all: [book(`${pick}-all`)],
        reading: reading.map((id) => book(id)),
        to_be_read: [],
        finished: [],
        dnf: [],
        none: [],
      },
    },
  });
  const tile = (key) => tiles.findLast((entry) => entry.props.listKey === key);
  const ids = (books) => books?.map((b) => b.id);
  const card = () => heroes.at(-1);

  overviews()[0].resolve(withPiles('first'));
  requests
    .find((r) => r.url === '/api/shelves')
    .resolve({
      data: {
        shelves: [
          {
            id: 's1',
            name: 'Favs',
            count: 1,
            previews: [{ id: 'a', title: 'A' }],
            pile: [{ id: 'b', title: 'B' }],
          },
        ],
      },
    });
  await flush();
  assert.deepEqual(ids(tile('reading').props.pileBooks), ['first-reading']);
  assert.deepEqual(ids(tile('shelf:s1').props.pileBooks), ['b']);
  assert.deepEqual(ids(card().props.pileBooks), ['first-all']);

  // A reload with the same counts brings a new sample; the piles keep theirs.
  const moveOutOfReading = () => heroes.at(-1).change('Book', 'finished');
  moveOutOfReading();
  await flush();
  overviews()[1].resolve(withPiles('second'));
  await flush();
  assert.deepEqual(ids(tile('reading').props.pileBooks), ['first-reading']);
  assert.deepEqual(ids(card().props.pileBooks), ['first-all']);

  // Once a list changes size, its pile takes the new sample.
  moveOutOfReading();
  await flush();
  overviews()[2].resolve(
    withPiles('third', { reading: 2, finished: 11 }, ['third-a', 'third-b']),
  );
  await flush();
  assert.deepEqual(ids(tile('reading').props.pileBooks), [
    'third-a',
    'third-b',
  ]);
  assert.deepEqual(ids(card().props.pileBooks), ['first-all']);
});

test('the pile size setting sizes every sample and waits for a fitting one', async (t) => {
  const { requests, tiles, settings } = harness(t);
  const overviews = () =>
    requests.filter((r) => r.url === '/api/dashboard/overview');
  const shelvesRequests = () =>
    requests.filter((r) => r.url === '/api/shelves');
  const tile = (key) => tiles.findLast((entry) => entry.props.listKey === key);
  assert.equal(overviews()[0].query.pile, undefined, 'Auto keeps the defaults');
  assert.equal(shelvesRequests()[0].query.pile, 10);

  settings.activeSettings.dashboard = dashboardArt.normalizeDashboardSettings({
    ...structuredClone(vue.toRaw(settings.activeSettings.dashboard)),
    pileSize: 50,
  });
  await flush();
  assert.equal(overviews().length, 2, 'a new size reloads the overview');
  assert.equal(overviews()[1].query.pile, 50);
  assert.equal(shelvesRequests()[1].query.pile, 50);

  // Reading has 2 books, so a fitting sample holds both; one book does not fit.
  const withReading = (ids) => ({
    success: true,
    data: {
      ...overview('Book').data,
      piles: {
        all: [],
        reading: ids.map((id) => book(id)),
        to_be_read: [],
        finished: [],
        dnf: [],
        none: [],
      },
    },
  });
  overviews()[1].resolve(withReading(['only-one']));
  await flush();
  assert.deepEqual(tile('reading').props.pileBooks, [], 'waits for a fit');
  heroes.at(-1).change('Book', 'finished');
  await flush();
  overviews()[2].resolve(withReading(['r1', 'r2']));
  await flush();
  assert.deepEqual(
    tile('reading').props.pileBooks.map((b) => b.id),
    ['r1', 'r2'],
  );
});
