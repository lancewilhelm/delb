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
import * as bookDownload from '../../utils/bookDownload';
import * as bookReadingStatus from '../../utils/bookReadingStatus';
import * as covers from '../../utils/covers';
import * as dateInput from '../../utils/dateInput';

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
      fetchBookDetail: async () => bookFixture,
      getBookPreview: () => bookFixture,
      invalidateBookDetail: () => {},
    },
    '~/utils/dashboardCache': { clearDashboardCache: () => {} },
    '~/utils/bookDownload': bookDownload,
    '~/utils/descriptionHtml': { sanitizeDescriptionHtml: (s: string) => s },
    '~/components/Books/BookProgressLog.vue': stubModule('book-progress-log'),
    '~/components/Books/BookConvertEpub.vue': stubModule('book-convert-epub'),
    '~/components/Books/BookFileUpload.vue': stubModule('book-file-upload'),
    '~/components/Books/BookMetadataSync.vue': stubModule('book-metadata-sync'),
    '~/components/Books/BookEditor.vue': stubModule('book-editor'),
    '~/components/AppHeader.vue': stubModule('app-header'),
    '~/components/BookCover.vue': stubModule('book-cover'),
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
    '~/components/ViewSelectorDropdown.vue': stubModule(
      'view-selector-dropdown',
    ),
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
      addEventListener() {},
      removeEventListener() {},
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

test('book detail mounts EPUB metadata sync only while editing', async (t) => {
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
