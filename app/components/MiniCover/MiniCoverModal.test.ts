import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import * as vue from 'vue';
import {
  compileVueTestComponent,
  createVueTestHost,
  type VueTestNode,
} from '../../../review/vue-test-harness';
import * as spineArtwork from '../../../shared/spine-artwork';
import * as spineSeriesReferences from '../../../shared/spine-series-references';
import * as covers from '../../utils/covers';
import * as miniCoverLayout from '../../utils/miniCoverLayout';
import * as responseError from '../../utils/responseError';
import * as shareCardPalette from '../../utils/shareCardPalette';
import * as spineCrop from '../../utils/spineCrop';

const code = compileVueTestComponent(
  new URL('./MiniCoverModal.vue', import.meta.url),
  'mini-cover-modal-test',
);

type SavedSettings = Record<string, unknown> & { spineSource: string };

type Fixture = {
  miniSpine: boolean;
  bookSpine: boolean;
  settings: SavedSettings | null;
  canEdit?: boolean;
  connected?: boolean;
};

type Request = { method: string; url: string; body?: unknown };

const IMAGE_SIZES: [string, number, number][] = [
  ['/mini-cover/spine', 100, 300],
  ['/spine?v=', 200, 300],
  ['/cover?', 400, 600],
  ['blob:', 150, 300],
];

function stubComponent(tag: string) {
  return vue.defineComponent({
    name: tag,
    inheritAttrs: false,
    setup(_props, { attrs, slots }) {
      return () => vue.h(tag, attrs, slots.default?.());
    },
  });
}

const stubModule = (tag: string) => ({
  __esModule: true,
  default: stubComponent(tag),
});

const flush = async () => {
  for (let i = 0; i < 20; i++) {
    await new Promise((resolve) => setImmediate(resolve));
  }
};

function fakeCanvas() {
  return {
    width: 0,
    height: 0,
    getContext: () => ({}),
    toDataURL: () => 'data:image/png;base64,FOLDED',
  };
}

class FakeInput {
  value = 'C:\\fakepath\\spine.png';
  constructor(public files: File[]) {}
}

async function mountModal(fixture: Fixture) {
  const requests: Request[] = [];
  const images: string[] = [];
  let revision = 1;

  const $fetch = async (
    url: string,
    opts: { method?: string; body?: unknown } = {},
  ) => {
    const method = opts.method ?? 'GET';
    requests.push({ method, url, body: opts.body });
    if (method === 'POST' && url === '/api/books/book-1/mini-cover/spine') {
      return { revision: `mini-rev-${++revision}` };
    }
    if (method !== 'GET') return {};
    if (url === '/api/books/book-1/mini-cover') {
      return {
        hasSpine: fixture.miniSpine,
        spineRevision: fixture.miniSpine ? 'mini-rev-1' : null,
        spineEdits: null,
        settings: fixture.settings,
        updatedAt: null,
      };
    }
    if (url === '/api/books/book-1/spine?variant=metadata') {
      return {
        exists: fixture.bookSpine,
        revision: fixture.bookSpine ? 'book-rev-1' : null,
      };
    }
    if (url === '/api/books/book-1/spine-generate/connection') {
      return { connected: fixture.connected ?? false };
    }
    if (url === '/api/books/book-1/spine-generate/series-references') {
      return [];
    }
    throw new Error(`Unexpected request ${method} ${url}`);
  };

  const loadImage = async (url: string) => {
    images.push(url);
    const size = IMAGE_SIZES.find(([part]) => url.includes(part));
    if (!size) throw new Error(`Unexpected image ${url}`);
    return { src: url, naturalWidth: size[1], naturalHeight: size[2] };
  };

  const store = vue.reactive({
    openBookId: 'book-1' as string | null,
    close() {
      store.openBookId = null;
    },
  });

  const modules: Record<string, unknown> = {
    vue,
    '~/utils/browserImage': { loadImage, sampleImagePixels: () => null },
    '~/components/Books/SpineCropSelection.vue': stubModule(
      'spine-crop-selection',
    ),
    '~/utils/spineCrop': spineCrop,
    '~/components/Books/SpineSeriesReferenceList.vue': stubModule(
      'spine-series-reference-list',
    ),
    '~/components/ModalWindow.vue': stubModule('modal-window'),
    '~/stores/miniCover': { useMiniCoverStore: () => store },
    '~/utils/apiFetch': { $fetch },
    '~/utils/spineGeneration': {
      getSpineGenerationErrorMessage: () => 'generation failed',
      requestSpineGeneration: async () => {
        throw new Error('not used');
      },
    },
    '~/utils/bookPreviewCache': {
      fetchBookDetail: async () => ({
        id: 'book-1',
        title: 'The Lantern Cartographer',
        coverImagePath: 'covers/book-1.jpg',
        updatedAt: '2026-01-01T00:00:00.000Z',
        canEdit: fixture.canEdit ?? true,
        authors: [{ id: 'author-1', name: 'Mira Okonkwo' }],
      }),
    },
    '~/utils/covers': covers,
    '~/utils/miniCoverLayout': miniCoverLayout,
    '~/utils/miniCoverRender': {
      renderMiniCover: () => {},
      sampleEdgeColor: (img: { src: string }) =>
        img.src.startsWith('blob:') ? '#112233' : '#445566',
    },
    '~/utils/pngExport': {
      canCopyImage: () => false,
      downloadPngBlob: () => {},
    },
    '~/utils/pngPhys': { canvasToPhysicalPngBlob: async () => new Blob() },
    '~/utils/shareCardPalette': shareCardPalette,
    '~/utils/responseError': responseError,
    '~~/shared/spine-artwork': spineArtwork,
    '~~/shared/spine-series-references': spineSeriesReferences,
  };

  const module = { exports: {} as { default: vue.Component } };
  new Function('require', 'module', 'exports', code)(
    (name: string) => {
      if (!(name in modules)) {
        throw new Error(`Unexpected import in mini cover modal test: ${name}`);
      }
      return modules[name];
    },
    module,
    module.exports,
  );

  const { renderer, container, all } = createVueTestHost({
    mirrorValue: false,
    nodeProps: (type) => ({
      value: '',
      checked: false,
      addEventListener() {},
      removeEventListener() {},
      ...(type === 'canvas' ? fakeCanvas() : {}),
    }),
  });
  const app = renderer.createApp({
    render: () => vue.h(module.exports.default),
  });
  app.component('Icon', stubComponent('icon-stub'));
  app.mount(container);
  await flush();

  const textOf = (node: VueTestNode): string =>
    node.type === '#text'
      ? node.text
      : node.text + node.children.map(textOf).join('');
  const label = (node: VueTestNode) => textOf(node).replace(/\s+/g, ' ').trim();
  const button = (text: string) => {
    const found = all().filter(
      (n) => n.type === 'button' && label(n).endsWith(text),
    );
    assert.equal(found.length, 1, `expected one "${text}" button`);
    return found[0]!;
  };
  const hasButton = (text: string) =>
    all().some((n) => n.type === 'button' && label(n).endsWith(text));
  const click = async (text: string) => {
    (button(text).props.onClick as (event: unknown) => unknown)({});
    await flush();
  };
  const sourceButtons = () =>
    all().filter(
      (n) =>
        n.type === 'button' &&
        ['Mini spine', 'Book spine', 'Uploaded', 'Generated', 'Plain'].includes(
          label(n),
        ),
    );
  const activeSource = () => {
    const active = sourceButtons().filter((n) =>
      String(n.props.class ?? '').includes('active'),
    );
    assert.equal(active.length, 1);
    return label(active[0]!);
  };
  const footerNote = () =>
    label(
      all().find(
        (n) =>
          n.type === 'span' &&
          String(n.props.class ?? '').includes('footer-note'),
      )!,
    );
  const byClass = (cls: string) =>
    all().filter((n) =>
      String(n.props.class ?? '')
        .split(' ')
        .includes(cls),
    );
  const fileInput = () =>
    all().find((n) => n.type === 'input' && n.props.type === 'file')!;

  return {
    app,
    requests,
    images,
    button,
    hasButton,
    click,
    activeSource,
    footerNote,
    byClass,
    fileInput,
    label,
  };
}

const previousDocument = globalThis.document;
const previousInput = globalThis.HTMLInputElement;
const previousCreateObjectURL = URL.createObjectURL;
const previousRevokeObjectURL = URL.revokeObjectURL;
const revoked: string[] = [];
let objectUrls = 0;

test.before(() => {
  globalThis.document = {
    createElement: () => fakeCanvas(),
  } as unknown as Document;
  globalThis.HTMLInputElement = FakeInput as unknown as typeof HTMLInputElement;
  URL.createObjectURL = () => `blob:mini-${++objectUrls}`;
  URL.revokeObjectURL = (url: string) => {
    revoked.push(url);
  };
});

test.after(() => {
  globalThis.document = previousDocument;
  globalThis.HTMLInputElement = previousInput;
  URL.createObjectURL = previousCreateObjectURL;
  URL.revokeObjectURL = previousRevokeObjectURL;
});

const SAVED: SavedSettings = {
  spineSource: 'mini',
  spineFit: 'stretch',
  spineOffset: 0.25,
  backStyle: 'solid',
  orientation: 'ltr',
  resolution: 'standard',
  bleedMm: 3,
  foldMarks: false,
  trimMarks: true,
};

test('opening the modal requests the book, saved mini cover, both spines, cover and editor extras', async () => {
  const view = await mountModal({
    miniSpine: true,
    bookSpine: true,
    settings: null,
    connected: true,
  });
  try {
    assert.deepEqual(
      view.requests.map((r) => `${r.method} ${r.url}`),
      [
        'GET /api/books/book-1/mini-cover',
        'GET /api/books/book-1/spine?variant=metadata',
        'GET /api/books/book-1/spine-generate/connection',
        'GET /api/books/book-1/spine-generate/series-references',
      ],
    );
    assert.deepEqual(view.images, [
      '/api/books/book-1/cover?variant=source&v=1767225600000',
      '/api/books/book-1/mini-cover/spine?v=mini-rev-1',
      '/api/books/book-1/spine?v=book-rev-1',
    ]);
  } finally {
    view.app.unmount();
  }
});

const SOURCE_CASES: {
  settings: SavedSettings | null;
  miniSpine: boolean;
  bookSpine: boolean;
  active: string;
}[] = [];
for (const saved of [null, 'mini', 'book', 'plain']) {
  for (const [miniSpine, bookSpine] of [
    [true, true],
    [false, true],
    [false, false],
  ] as const) {
    const settings = saved ? { ...SAVED, spineSource: saved } : null;
    const fallback = miniSpine
      ? 'Mini spine'
      : bookSpine
        ? 'Book spine'
        : 'Plain';
    const active =
      saved === 'mini' && miniSpine
        ? 'Mini spine'
        : saved === 'book' && bookSpine
          ? 'Book spine'
          : saved === 'plain'
            ? 'Plain'
            : fallback;
    SOURCE_CASES.push({ settings, miniSpine, bookSpine, active });
  }
}

for (const c of SOURCE_CASES) {
  test(`saved source ${c.settings?.spineSource ?? 'none'} with mini=${c.miniSpine} book=${c.bookSpine} restores ${c.active} and saves the same settings`, async () => {
    const view = await mountModal(c);
    try {
      assert.equal(view.activeSource(), c.active);
      assert.equal(
        view.footerNote(),
        '20 × 10 × 30 mm miniature wrap (50 × 30 mm flat)',
      );
      assert.equal(view.hasButton('Save settings'), false);

      await view.click('Front on left');
      assert.equal(
        view.footerNote(),
        'Mini cover settings have unsaved changes.',
      );
      await view.click('Save settings');
      const put = view.requests.at(-1)!;
      assert.equal(put.method, 'PUT');
      assert.equal(put.url, '/api/books/book-1/mini-cover');
      const expectedSource =
        c.active === 'Mini spine'
          ? 'mini'
          : c.active === 'Book spine'
            ? 'book'
            : 'plain';
      // Without saved settings the recommended fit for the restored spine applies.
      const expectedFit = c.settings
        ? { spineFit: 'stretch', spineOffset: 0.25 }
        : {
            spineFit: expectedSource === 'mini' ? 'stretch' : 'crop',
            spineOffset: 0,
          };
      assert.deepEqual(put.body, {
        settings: {
          ...(c.settings ?? {
            backStyle: 'same',
            resolution: 'high',
            bleedMm: 0,
            foldMarks: true,
            trimMarks: false,
          }),
          ...expectedFit,
          spineSource: expectedSource,
          orientation: 'rtl',
        },
      });
      assert.equal(
        view.footerNote(),
        '20 × 10 × 30 mm miniature wrap (50 × 30 mm flat)',
      );
    } finally {
      view.app.unmount();
    }
  });
}

test('an uploaded spine can be trimmed, saved as the mini spine, and removed again', async () => {
  const view = await mountModal({
    miniSpine: false,
    bookSpine: true,
    settings: null,
  });
  try {
    assert.equal(view.activeSource(), 'Book spine');
    const file = new File([new Uint8Array([1, 2, 3])], 'spine.png', {
      type: 'image/png',
    });
    const target = new FakeInput([file]);
    await (view.fileInput().props.onChange as (e: unknown) => Promise<void>)({
      target,
    });
    await flush();
    assert.equal(target.value, '');
    assert.equal(view.activeSource(), 'Uploaded');
    assert.equal(view.images.at(-1), 'blob:mini-1');
    assert.equal(
      view.footerNote(),
      'Unsaved uploaded mini spine — save it to reuse later.',
    );
    assert.equal(view.hasButton('Save mini spine & settings'), true);

    await view.click('Book spine');
    assert.equal(view.activeSource(), 'Book spine');
    assert.equal(view.hasButton('Save mini spine & settings'), false);
    await view.click('Uploaded');

    await view.click('Trim spine');
    await view.click('Auto-fit 1:3');
    await view.click('Apply trim');

    await view.click('Save mini spine & settings');
    const post = view.requests.at(-1)!;
    assert.equal(post.method, 'POST');
    assert.equal(post.url, '/api/books/book-1/mini-cover/spine');
    const body = post.body as FormData;
    assert.equal(body.get('file'), file);
    assert.equal(body.get('revision'), '');
    // The 150 x 300 upload is auto-trimmed to 1:3 by cutting a sixth from each side.
    assert.deepEqual(JSON.parse(String(body.get('edits'))), {
      top: 0,
      right: 16.7,
      bottom: 0,
      left: 16.7,
      stretch: true,
    });
    assert.deepEqual(JSON.parse(String(body.get('settings'))), {
      spineSource: 'mini',
      spineFit: 'stretch',
      spineOffset: 0,
      backStyle: 'same',
      orientation: 'ltr',
      resolution: 'high',
      bleedMm: 0,
      foldMarks: true,
      trimMarks: false,
    });
    assert.equal(
      view.images.at(-1),
      '/api/books/book-1/mini-cover/spine?v=mini-rev-2',
    );
    assert.deepEqual(revoked, ['blob:mini-1']);
    assert.equal(view.activeSource(), 'Mini spine');
    assert.equal(view.hasButton('Uploaded'), false);
    assert.equal(
      view.footerNote(),
      '20 × 10 × 30 mm miniature wrap (50 × 30 mm flat)',
    );

    await view.click('Remove mini spine');
    const del = view.requests.at(-1)!;
    assert.deepEqual(
      { method: del.method, url: del.url, body: del.body },
      {
        method: 'DELETE',
        url: '/api/books/book-1/mini-cover/spine',
        body: { revision: 'mini-rev-2' },
      },
    );
    assert.equal(view.activeSource(), 'Book spine');
    assert.equal(view.hasButton('Mini spine'), false);
  } finally {
    view.app.unmount();
  }
});

test('the folded preview lays out both rounded shoulders as mirror images', async () => {
  const view = await mountModal({
    miniSpine: true,
    bookSpine: false,
    settings: null,
  });
  try {
    await view.click('3D Folded');
    const faces = view
      .byClass('book-face')
      .filter((n) => Object.keys((n.props.style as object) ?? {}).length)
      .map((n) => ({ class: n.props.class, style: n.props.style }));
    assert.equal(faces.length, 15);
    const snapshot = new URL(
      './MiniCoverModal.folded.snapshot.json',
      import.meta.url,
    );
    assert.deepEqual(faces, JSON.parse(readFileSync(snapshot, 'utf8')));
  } finally {
    view.app.unmount();
  }
});
