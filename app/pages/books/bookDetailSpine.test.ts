import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { compileScript, parse } from '@vue/compiler-sfc';
import { transformSync } from 'esbuild';
import * as vue from 'vue';
import {
  createVueTestHost,
  type VueTestNode,
} from '../../../review/vue-test-harness';
import * as bookLabels from '../../utils/bookLabels';
import * as bookDownload from '../../utils/bookDownload';
import * as bookReadingStatus from '../../utils/bookReadingStatus';
import * as covers from '../../utils/covers';
import * as dateInput from '../../utils/dateInput';
import * as responseError from '../../utils/responseError';

function stubComponent(tag: string) {
  return vue.defineComponent({
    name: tag,
    inheritAttrs: false,
    setup(_props, { attrs, slots }) {
      return () => vue.h(tag, attrs, slots.default?.());
    },
  });
}

function stubModule(tag: string) {
  return { __esModule: true, default: stubComponent(tag) };
}

function mountBookDetail(opts: {
  showDetailSpine: boolean;
  spineRevision: string | null;
  canEdit?: boolean;
  book?: Record<string, unknown>;
  detailsReady?: Promise<void>;
}) {
  const source = readFileSync(
    new URL('./[id]/index.vue', import.meta.url),
    'utf8',
  );
  const { descriptor, errors } = parse(source);
  assert.deepEqual(errors, []);
  const compiled = compileScript(descriptor, {
    id: 'book-detail-test',
    inlineTemplate: true,
  });
  const code = transformSync(compiled.content, {
    loader: 'ts',
    format: 'cjs',
  }).code;

  const activeSettings = vue.reactive({
    coverStyle: {
      gloss: 'classic',
      detailSpineGloss: true,
      showDetailSpine: opts.showDetailSpine,
      roundedRight: false,
      grayscale: false,
      showReadingStatus: false,
      showCopyIndicators: false,
    },
    bookDelete: {
      defaultMode: 'everything',
    },
  });

  const route = vue.reactive({
    params: { id: 'book-1' },
    query: { edit: '' },
  });

  const bookFixture = {
    canEdit: opts.canEdit ?? false,
    id: 'book-1',
    title: 'Dune',
    coverImagePath: 'covers/dune.jpg',
    spineRevision: opts.spineRevision,
    updatedAt: '2026-01-01T00:00:00.000Z',
    createdAt: '2026-01-01T00:00:00.000Z',
    authors: [{ id: 'author-1', name: 'Frank Herbert' }],
    files: [],
    ...opts.book,
  };

  const modules: Record<string, unknown> = {
    vue,
    '@vueuse/core': {
      useResizeObserver: () => {},
      useClipboard: () => ({ copy: () => {} }),
    },
    'vue-router': {
      RouterLink: stubComponent('router-link'),
      useRoute: () => route,
      useRouter: () => ({ back: () => {} }),
    },
    '~/components/ui/UiDropdownMenu.vue': stubModule('ui-dropdown-menu'),
    '~/composables/useHead': { useHead: () => {} },
    '~/stores/shareCard': {
      useShareCardStore: () => ({ open: () => {}, notifyFinished: () => {} }),
    },
    '~/stores/userSettings': {
      useUserSettingsStore: () => ({
        activeSettings,
        updateSettings: async () => {},
      }),
    },
    '~/utils/bookReadingStatus': bookReadingStatus,
    '~/utils/dateInput': dateInput,
    '~/utils/apiFetch': { $fetch: async () => ({}) },
    '~/utils/navigation': { navigateTo: () => {} },
    '~/utils/covers': covers,
    '~/utils/bookPreviewCache': {
      fetchBookDetail: async () => {
        await opts.detailsReady;
        return { ...bookFixture };
      },
      getBookPreview: () => bookFixture,
      invalidateBookDetail: () => {},
    },
    '~/utils/dashboardCache': { clearDashboardCache: () => {} },
    '~/utils/bookDownload': bookDownload,
    '~/utils/descriptionHtml': { sanitizeDescriptionHtml: (s: string) => s },
    '~/utils/bookLabels': bookLabels,
    '~/utils/responseError': responseError,
    '~/components/Books/BookProgressLog.vue': stubModule('book-progress-log'),
    '~/components/Books/BookConvertEpub.vue': stubModule('book-convert-epub'),
    '~/components/Books/BookFileUpload.vue': stubModule('book-file-upload'),
    '~/components/Books/BookMetadataSync.vue': stubModule('book-metadata-sync'),
    '~/components/Books/BookEditor.vue': stubModule('book-editor'),
    '~/components/AppHeader.vue': stubModule('app-header'),
    '~/components/BookCover.vue': stubModule('book-cover'),
    '~/components/Books/BookPastReads.vue': stubModule('book-past-reads'),
    '~/components/Books/BookNotes.vue': stubModule('book-notes'),
    '~/components/Books/BookQuotes.vue': stubModule('book-quotes'),
    '~/components/Books/BookReviewEditor.vue': stubModule('book-review-editor'),
    '~/components/Books/BookSendToKindle.vue': stubModule(
      'book-send-to-kindle',
    ),
    '~/components/Books/BookShareMenu.vue': stubModule('book-share-menu'),
    '~/components/Books/BookPersonalShelves.vue': stubModule(
      'book-personal-shelves',
    ),
    '~/components/Books/BookProgressHistory.vue': stubModule(
      'book-progress-history',
    ),
    '~/components/Books/TbrRationaleEditor.vue': stubModule(
      'tbr-rationale-editor',
    ),
    '~/composables/useBookQuickActions': {
      openDeleteBookModal: () => {},
    },
    '~/components/ui/UiDateInput.vue': stubModule('ui-date-input'),
    '~/components/AppViewBar.vue': stubModule('app-view-bar'),
  };

  const module = { exports: {} as { default: vue.Component } };
  new Function('require', 'module', 'exports', code)(
    (name: string) => {
      if (!(name in modules)) {
        throw new Error(`Unexpected import in book detail page test: ${name}`);
      }
      return modules[name];
    },
    module,
    module.exports,
  );

  const { renderer, container, all } = createVueTestHost({
    mirrorValue: false,
    nodeProps: () => ({
      options: [],
      value: '',
      checked: false,
      style: { display: '' },
      listeners: {} as Record<string, (event: unknown) => void>,
      addEventListener(
        this: { listeners: Record<string, (event: unknown) => void> },
        type: string,
        listener: (event: unknown) => void,
      ) {
        this.listeners[type] = listener;
      },
      removeEventListener() {},
      getRootNode: () => null,
    }),
  });
  const app = renderer.createApp({
    render: () => vue.h(module.exports.default),
  });
  app.component('Icon', stubComponent('icon-stub'));
  app.directive('tooltip', {});
  app.mount(container);

  const findAll = (predicate: (node: VueTestNode) => boolean) =>
    all().filter(predicate);

  return { app, activeSettings, findAll, route };
}

test('book detail page gates spine artwork and image request on coverStyle.showDetailSpine', async () => {
  const previousDocument = globalThis.document;
  const previousFetch = globalThis.fetch;
  globalThis.document = {
    addEventListener: () => {},
    removeEventListener: () => {},
  } as unknown as Document;
  globalThis.fetch = (async () => ({
    ok: true,
    json: async () => ({ success: true, data: {} }),
  })) as unknown as typeof fetch;

  const view = mountBookDetail({
    showDetailSpine: true,
    spineRevision: 'rev-1',
  });
  try {
    await vue.nextTick();

    const artworkNodes = () =>
      view.findAll(
        (n) =>
          typeof n.props.class === 'string' &&
          n.props.class.includes('detail-artwork'),
      );
    const spineContainers = () =>
      view.findAll(
        (n) =>
          typeof n.props.class === 'string' &&
          n.props.class.includes('detail-spine'),
      );
    const spineImages = () =>
      view.findAll(
        (n) =>
          n.type === 'img' &&
          typeof n.props.src === 'string' &&
          n.props.src.includes('/api/books/book-1/spine'),
      );
    const covers = () => view.findAll((n) => n.type === 'book-cover');

    // Enabled by default: spine artwork + spine <img> + cover inside .detail-artwork
    assert.equal(artworkNodes().length, 1);
    assert.equal(spineImages().length, 1);
    assert.equal(
      spineImages()[0]?.props.src,
      '/api/books/book-1/spine?v=rev-1',
    );
    assert.equal(covers().length, 1);

    // Rounded cover edges must not round the right edge of the spine itself
    view.activeSettings.coverStyle.roundedRight = true;
    await vue.nextTick();
    assert.equal(spineContainers().length, 1);
    assert.equal(
      String(spineContainers()[0]?.props.class ?? '').includes('rounded-r-2xl'),
      false,
    );

    // Disabled: falls back cleanly to standalone <BookCover> and does not render spine <img>
    view.activeSettings.coverStyle.showDetailSpine = false;
    await vue.nextTick();
    assert.equal(artworkNodes().length, 0);
    assert.equal(spineImages().length, 0);
    assert.equal(covers().length, 1);

    // Re-enabled: spine artwork and spine <img> return
    view.activeSettings.coverStyle.showDetailSpine = true;
    await vue.nextTick();
    assert.equal(artworkNodes().length, 1);
    assert.equal(spineImages().length, 1);
    assert.equal(covers().length, 1);
  } finally {
    view.app.unmount();
    globalThis.document = previousDocument;
    globalThis.fetch = previousFetch;
  }
});

test('book detail keeps the spine proportions when the full details replace the preview', async (t) => {
  t.mock.method(globalThis, 'fetch', async () => Response.json({ data: {} }));
  class FakeImage {
    naturalWidth = 120;
    naturalHeight = 960;
  }
  const previousImage = globalThis.HTMLImageElement;
  globalThis.HTMLImageElement = FakeImage as unknown as typeof HTMLImageElement;
  let showDetails = () => {};
  const view = mountBookDetail({
    showDetailSpine: true,
    spineRevision: 'rev-1',
    detailsReady: new Promise((resolve) => (showDetails = resolve)),
  });
  t.after(() => {
    view.app.unmount();
    globalThis.HTMLImageElement = previousImage;
  });
  const ratio = () =>
    view.findAll((n) => n.props.class === 'jacket')[0]?.props.style;

  await settle();
  const [image] = view.findAll(
    (n) => n.type === 'img' && String(n.props.src).includes('/spine?v=rev-1'),
  );
  assert.ok(image);
  (image.props.onLoad as (event: unknown) => void)({ target: new FakeImage() });
  await settle();
  assert.deepEqual(ratio(), { '--spine-ratio': 0.125 });

  showDetails();
  await settle();
  assert.deepEqual(ratio(), { '--spine-ratio': 0.125 });
});

test('book detail page falls back to standalone cover when book has no spineRevision', async () => {
  const previousDocument = globalThis.document;
  const previousFetch = globalThis.fetch;
  globalThis.document = {
    addEventListener: () => {},
    removeEventListener: () => {},
  } as unknown as Document;
  globalThis.fetch = (async () => ({
    ok: true,
    json: async () => ({ success: true, data: {} }),
  })) as unknown as typeof fetch;

  const view = mountBookDetail({
    showDetailSpine: true,
    spineRevision: null,
  });
  try {
    await vue.nextTick();
    const artworkNodes = view.findAll(
      (n) =>
        typeof n.props.class === 'string' &&
        n.props.class.includes('detail-artwork'),
    );
    const spineImages = view.findAll(
      (n) =>
        n.type === 'img' &&
        typeof n.props.src === 'string' &&
        n.props.src.includes('/spine'),
    );
    const covers = view.findAll((n) => n.type === 'book-cover');
    assert.equal(artworkNodes.length, 0);
    assert.equal(spineImages.length, 0);
    assert.equal(covers.length, 1);
  } finally {
    view.app.unmount();
    globalThis.document = previousDocument;
    globalThis.fetch = previousFetch;
  }
});

test('book detail mounts file metadata sync only while editing', async (t) => {
  t.mock.method(globalThis, 'fetch', async () => Response.json({ data: {} }));

  const view = mountBookDetail({
    showDetailSpine: false,
    spineRevision: null,
    canEdit: true,
  });
  t.after(() => view.app.unmount());
  const metadataSync = () =>
    view.findAll((n) => n.type === 'book-metadata-sync');

  await vue.nextTick();
  assert.equal(metadataSync().length, 0);

  view.route.query.edit = '1';
  await vue.nextTick();
  const [sync] = metadataSync();
  assert.ok(sync);
  assert.equal(sync.parent?.type, 'section');
  assert.ok(
    sync.parent.children.some(
      (n) => n.type === 'h2' && n.text === 'Files and copies',
    ),
  );

  view.route.query.edit = '';
  await vue.nextTick();
  assert.equal(metadataSync().length, 0);
});

type StatusPost = { url: string; body: Record<string, unknown> };

function mockStatusApi(
  t: test.TestContext,
  respond: (body: Record<string, unknown>) => Response,
) {
  const posts: StatusPost[] = [];
  t.mock.method(
    globalThis,
    'fetch',
    async (url: string, init?: { method?: string; body?: string }) => {
      if (init?.method === 'POST' && url.endsWith('/status')) {
        const body = JSON.parse(init.body ?? '{}');
        posts.push({ url, body });
        return respond(body);
      }
      return Response.json({ data: {} });
    },
  );
  return posts;
}

async function settle() {
  for (let i = 0; i < 5; i++) {
    await new Promise((resolve) => setTimeout(resolve, 0));
    await vue.nextTick();
  }
}

function textOf(node: VueTestNode): string {
  return (node.text + node.children.map(textOf).join('')).trim();
}

type BookDetailView = ReturnType<typeof mountBookDetail>;

function dateRows(view: BookDetailView) {
  return view
    .findAll((n) => n.type === 'ui-date-input')
    .map((input) => ({
      label: textOf(input.parent!.children[0]!),
      ariaLabel: input.props['aria-label'],
      value: input.props.modelValue,
      clearable: input.props.clearable,
      input,
    }));
}

function rowFor(view: BookDetailView, label: string) {
  const row = dateRows(view).find((r) => r.label === label);
  assert.ok(row, `expected a ${label} date row`);
  return row;
}

async function editDate(view: BookDetailView, label: string, value: string) {
  const { input } = rowFor(view, label);
  (input.props['onUpdate:modelValue'] as (v: string) => void)(value);
  await vue.nextTick();
  (input.props.onCommit as (v: string) => void)(value);
  await settle();
}

function progressRefreshKey(view: BookDetailView) {
  const [history] = view.findAll((n) => n.type === 'book-progress-history');
  return history?.props['refresh-key'] ?? history?.props.refreshKey;
}

function hasText(view: BookDetailView, text: string) {
  return view.findAll((n) => n.type !== '#text' && textOf(n) === text).length;
}

const STARTED = '2026-03-04T12:00:00';
const FINISHED = '2026-04-05T12:00:00';
const DNF = '2026-05-06T12:00:00';

test('book detail shows the reading date rows that match the status', async (t) => {
  mockStatusApi(t, () => Response.json({ data: {} }));
  const cases: Array<{
    book: Record<string, unknown>;
    rows: Array<[string, string, string]>;
  }> = [
    {
      book: { userStatus: 'reading', userStatusStartedAt: STARTED },
      rows: [['Started', 'Started date', '2026-03-04']],
    },
    {
      book: {
        userStatus: 'finished',
        userStatusStartedAt: STARTED,
        userStatusFinishedAt: FINISHED,
      },
      rows: [
        ['Started', 'Started date', '2026-03-04'],
        ['Finished', 'Finished date', '2026-04-05'],
      ],
    },
    {
      book: { userStatus: 'dnf', userStatusDnfAt: DNF },
      rows: [
        ['Started', 'Started date', ''],
        ['DNF', 'DNF date', '2026-05-06'],
      ],
    },
    { book: { userStatus: 'to_be_read' }, rows: [] },
    { book: { userStatus: null }, rows: [] },
    {
      book: { userStatus: 'to_be_read', userStatusFinishedAt: FINISHED },
      rows: [['Finished', 'Finished date', '2026-04-05']],
    },
    {
      book: {
        userStatus: null,
        userStatusStartedAt: STARTED,
        userStatusDnfAt: DNF,
      },
      rows: [
        ['Started', 'Started date', '2026-03-04'],
        ['DNF', 'DNF date', '2026-05-06'],
      ],
    },
  ];

  for (const { book, rows } of cases) {
    const view = mountBookDetail({
      showDetailSpine: false,
      spineRevision: null,
      book,
    });
    try {
      await settle();
      const rendered = dateRows(view);
      assert.deepEqual(
        rendered.map((r) => [r.label, r.ariaLabel, r.value]),
        rows,
        JSON.stringify(book),
      );
      assert.ok(rendered.every((r) => r.clearable === ''));
      assert.equal(hasText(view, 'Dates'), rows.length ? 1 : 0);
    } finally {
      view.app.unmount();
    }
  }
});

test('book detail hides the masthead progress bar once the book is finished', async (t) => {
  mockStatusApi(t, () => Response.json({ data: {} }));
  const cases = [
    ['reading', 1],
    ['dnf', 1],
    [null, 1],
    ['finished', 0],
  ] as const;

  for (const [userStatus, bars] of cases) {
    const view = mountBookDetail({
      showDetailSpine: false,
      spineRevision: null,
      book: { userStatus, pages: 303 },
    });
    try {
      await settle();
      const [history] = view.findAll((n) => n.type === 'book-progress-history');
      assert.ok(history);
      (history.props.onLatest as (latest: unknown) => void)({
        progressPercent: 100,
        pageNumber: 303,
      });
      await vue.nextTick();
      assert.equal(
        view.findAll((n) => n.type === 'progress').length,
        bars,
        `status ${userStatus}`,
      );
    } finally {
      view.app.unmount();
    }
  }
});

const dateCases = [
  [
    'Started',
    'startedAt',
    { userStatus: 'reading', userStatusStartedAt: STARTED },
  ],
  [
    'Finished',
    'finishedAt',
    { userStatus: 'finished', userStatusFinishedAt: FINISHED },
  ],
  ['DNF', 'dnfAt', { userStatus: 'dnf', userStatusDnfAt: DNF }],
] as const;

for (const [label, key, book] of dateCases) {
  test(`book detail saves, clears, and restores the ${label} date`, async (t) => {
    let reply: (body: Record<string, unknown>) => Response = (body) =>
      Response.json({ data: body });
    const posts = mockStatusApi(t, (body) => reply(body));
    const view = mountBookDetail({
      showDetailSpine: false,
      spineRevision: null,
      book,
    });
    t.after(() => view.app.unmount());
    await settle();
    assert.notEqual(rowFor(view, label).value, '');
    const refreshBefore = Number(progressRefreshKey(view));

    reply = () =>
      Response.json({ success: true, data: { [key]: '2026-07-09T12:00:00' } });
    await editDate(view, label, '2026-07-08');
    assert.deepEqual(posts.at(-1), {
      url: '/api/books/book-1/status',
      body: { [key]: '2026-07-08' },
    });
    assert.equal(rowFor(view, label).value, '2026-07-09');
    assert.equal(progressRefreshKey(view), refreshBefore + 1);

    reply = () => Response.json({ success: true, data: { [key]: null } });
    await editDate(view, label, '');
    assert.deepEqual(posts.at(-1)?.body, { [key]: null });
    assert.equal(rowFor(view, label).value, '');

    reply = () =>
      Response.json(
        { success: false, message: 'Date is not allowed' },
        { status: 400 },
      );
    await editDate(view, label, '2026-08-01');
    assert.deepEqual(posts.at(-1)?.body, { [key]: '2026-08-01' });
    assert.equal(rowFor(view, label).value, '');
    assert.ok(hasText(view, 'Date is not allowed') > 0);
    assert.equal(progressRefreshKey(view), refreshBefore + 2);
  });
}

test('book detail hides a date row once clearing leaves no status for it', async (t) => {
  const posts = mockStatusApi(t, () =>
    Response.json({ data: { finishedAt: null } }),
  );
  const view = mountBookDetail({
    showDetailSpine: false,
    spineRevision: null,
    book: { userStatus: null, userStatusFinishedAt: FINISHED },
  });
  t.after(() => view.app.unmount());
  await settle();
  assert.deepEqual(
    dateRows(view).map((r) => r.label),
    ['Finished'],
  );

  await editDate(view, 'Finished', '');
  assert.deepEqual(posts.at(-1)?.body, { finishedAt: null });
  assert.deepEqual(dateRows(view), []);
  assert.equal(hasText(view, 'Dates'), 0);
});

test('book detail saves the To be read position without refreshing progress history', async (t) => {
  let reply: (body: Record<string, unknown>) => Response = (body) =>
    Response.json({ data: body });
  const posts = mockStatusApi(t, (body) => reply(body));
  // v-model on the rank input checks focus with `instanceof Document`.
  const domGlobals = globalThis as { Document?: unknown; ShadowRoot?: unknown };
  const { Document, ShadowRoot } = domGlobals;
  domGlobals.Document ??= class {};
  domGlobals.ShadowRoot ??= class {};
  t.after(() => Object.assign(domGlobals, { Document, ShadowRoot }));
  const view = mountBookDetail({
    showDetailSpine: false,
    spineRevision: null,
    book: { userStatus: 'to_be_read', userStatusTbrRank: 3 },
  });
  t.after(() => view.app.unmount());
  await settle();
  const rankInput = () => {
    const [input] = view.findAll((n) => n.props.id === 'tbr-order');
    assert.ok(input);
    return input;
  };
  const button = (label: string) => {
    const [node] = view.findAll((n) => n.props['aria-label'] === label);
    assert.ok(node);
    return node;
  };
  const typeRank = async (value: string) => {
    const input = rankInput() as VueTestNode & {
      listeners: Record<string, (e: unknown) => void>;
    };
    input.value = value;
    input.listeners.input?.({ target: input });
    (input.props.onChange as () => void)();
    await settle();
  };
  const refreshBefore = progressRefreshKey(view);
  assert.equal(String(rankInput().value), '3');

  (button('Move down the queue').props.onClick as () => void)();
  await settle();
  assert.deepEqual(posts.at(-1), {
    url: '/api/books/book-1/status',
    body: { tbrRank: 4 },
  });
  assert.equal(String(rankInput().value), '4');

  (button('Move up the queue').props.onClick as () => void)();
  await settle();
  assert.deepEqual(posts.at(-1)?.body, { tbrRank: 3 });
  assert.equal(String(rankInput().value), '3');

  await typeRank('7');
  assert.deepEqual(posts.at(-1)?.body, { tbrRank: 7 });
  assert.equal(String(rankInput().value), '7');

  await typeRank('');
  assert.deepEqual(posts.at(-1)?.body, { tbrRank: null });
  assert.equal(String(rankInput().value), '');

  reply = () => Response.json({ data: { tbrRank: 2 } });
  await typeRank('5');
  assert.deepEqual(posts.at(-1)?.body, { tbrRank: 5 });
  assert.equal(String(rankInput().value), '2');

  const postsBefore = posts.length;
  await typeRank('2.5');
  assert.equal(posts.length, postsBefore);
  assert.equal(String(rankInput().value), '2');
  assert.ok(hasText(view, 'TBR rank must be a whole number.') > 0);

  reply = () =>
    Response.json({ message: 'Rank is out of range' }, { status: 500 });
  await typeRank('99');
  assert.deepEqual(posts.at(-1)?.body, { tbrRank: 99 });
  assert.equal(String(rankInput().value), '2');
  assert.ok(hasText(view, 'Rank is out of range') > 0);
  assert.equal(progressRefreshKey(view), refreshBefore);
});

test('book detail saves the reader progress sync switch and restores it on failure', async (t) => {
  const puts: StatusPost[] = [];
  let reply = (): Response =>
    Response.json({ data: { progressSyncEnabled: true } });
  t.mock.method(
    globalThis,
    'fetch',
    async (url: string, init?: { method?: string; body?: string }) => {
      if (init?.method === 'PUT' && url.endsWith('/progress-sync')) {
        puts.push({ url, body: JSON.parse(init.body ?? '{}') });
        return reply();
      }
      return Response.json({ data: {} });
    },
  );
  const view = mountBookDetail({
    showDetailSpine: false,
    spineRevision: null,
    book: { userProgressSyncEnabled: false },
  });
  t.after(() => view.app.unmount());
  await settle();
  const toggle = async (checked: boolean) => {
    const [input] = view.findAll(
      (n) => n.type === 'input' && n.props.type === 'checkbox',
    ) as Array<
      VueTestNode & {
        checked: boolean;
        listeners: Record<string, (e: unknown) => void>;
      }
    >;
    assert.ok(input);
    input.checked = checked;
    input.listeners.change?.({ target: input });
    (input.props.onChange as () => void)();
    await settle();
    return input;
  };
  const refreshBefore = Number(progressRefreshKey(view));

  let input = await toggle(true);
  assert.deepEqual(puts.at(-1), {
    url: '/api/books/book-1/progress-sync',
    body: { enabled: true },
  });
  assert.equal(input.checked, true);
  assert.equal(Number(progressRefreshKey(view)), refreshBefore + 1);

  reply = () =>
    Response.json({ message: 'Sync is unavailable' }, { status: 500 });
  input = await toggle(false);
  assert.deepEqual(puts.at(-1)?.body, { enabled: false });
  assert.equal(input.checked, true);
  assert.ok(hasText(view, 'Sync is unavailable') > 0);

  reply = () => new Response('', { status: 502 });
  await toggle(false);
  assert.ok(hasText(view, 'Failed to save progress sync (502)') > 0);
});
