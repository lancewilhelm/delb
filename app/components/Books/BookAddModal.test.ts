import assert from 'node:assert/strict';
import test from 'node:test';
import * as vue from 'vue';
import {
  compileVueTestComponent,
  createVueTestHost,
  type VueTestNode,
} from '../../../review/vue-test-harness';
import * as bookMetadata from '../../utils/bookMetadata';
import * as responseError from '../../utils/responseError';

const code = compileVueTestComponent(
  new URL('./BookAddModal.vue', import.meta.url),
  'book-add-modal-test',
);

function stubComponent(tag: string, opts: { slotWhenOpen?: boolean } = {}) {
  return vue.defineComponent({
    name: tag,
    inheritAttrs: false,
    setup(_props, { attrs, slots }) {
      return () =>
        vue.h(
          tag,
          attrs,
          opts.slotWhenOpen && !attrs.open ? [] : slots.default?.(),
        );
    },
  });
}

type FetchCall = { url: string; opts: { method?: string; body?: unknown } };
type SeriesSlot = { seriesId: string; seriesName: string; number: number };
type Responder = (call: FetchCall) => unknown;

function mountModal() {
  const fetchCalls: FetchCall[] = [];
  const responders: Responder[] = [];
  const notified: Array<{ book: unknown; action: unknown }> = [];
  const navigations: string[] = [];
  const focusCalls: string[] = [];

  const uiStore = vue.reactive({
    addBookModalVisible: false,
    addBookSeriesSlot: null as SeriesSlot | null,
    setAddBookModalVisible(open: boolean, slot: SeriesSlot | null = null) {
      uiStore.addBookSeriesSlot = open ? slot : null;
      uiStore.addBookModalVisible = open;
    },
    clearAddBookSeriesSlot() {
      uiStore.addBookSeriesSlot = null;
    },
  });

  const modules: Record<string, unknown> = {
    vue,
    '@vueuse/core': { useDropZone: () => ({}) },
    '~/stores/addedBooks': {
      useAddedBooksStore: () => ({
        notify: (book: unknown, action: unknown) =>
          notified.push({ book, action }),
      }),
    },
    '~/stores/ui': { useUiStore: () => uiStore },
    '~/utils/apiFetch': {
      $fetch: async (url: string, opts: FetchCall['opts']) => {
        const call = { url, opts };
        fetchCalls.push(call);
        const responder = responders.shift();
        assert.ok(responder, `unexpected request to ${url}`);
        return responder(call);
      },
    },
    '~/utils/navigation': {
      navigateTo: (path: string) => navigations.push(path),
    },
    '~/utils/covers': {
      buildBookCoverUrl: ({ bookId }: { bookId: string }) => `/cover/${bookId}`,
    },
    '~/utils/bookMetadata': bookMetadata,
    '~/utils/responseError': responseError,
    '~/components/BookMetadataSearchModal.vue': {
      __esModule: true,
      default: stubComponent('metadata-search-modal'),
    },
    '~/components/ModalWindow.vue': {
      __esModule: true,
      default: stubComponent('modal-window', { slotWhenOpen: true }),
    },
    '~/components/ui/UiCheckbox.vue': {
      __esModule: true,
      default: stubComponent('ui-checkbox'),
    },
    '~/components/BookCover.vue': {
      __esModule: true,
      default: stubComponent('book-cover'),
    },
  };

  const module = { exports: {} as { default: vue.Component } };
  new Function('require', 'module', 'exports', code)(
    (name: string) => {
      if (!(name in modules)) {
        throw new Error(`Unexpected import in BookAddModal test: ${name}`);
      }
      return modules[name];
    },
    module,
    module.exports,
  );

  const { renderer, container, all } = createVueTestHost({
    nodeProps: (type) => {
      const listeners: Record<string, Array<(e: unknown) => void>> = {};
      return {
        listeners,
        addEventListener: (name: string, fn: (e: unknown) => void) => {
          (listeners[name] ??= []).push(fn);
        },
        removeEventListener: () => {},
        getRootNode: () => ({}),
        focus: () => focusCalls.push(`focus:${type}`),
        select: () => focusCalls.push(`select:${type}`),
        click: () => {},
      };
    },
  });
  const app = renderer.createApp({
    render: () => vue.h(module.exports.default),
  });
  app.component('Icon', stubComponent('icon-stub'));
  app.directive('tooltip', {});
  app.mount(container);

  const textOf = (node: VueTestNode): string =>
    node.text + node.children.map(textOf).join('');
  const find = (predicate: (node: VueTestNode) => boolean) =>
    all().filter(predicate);
  const button = (label: string) => {
    const matches = find(
      (n) => n.type === 'button' && textOf(n).trim() === label,
    );
    assert.equal(matches.length, 1, `expected one "${label}" button`);
    return matches[0]!;
  };
  const hasButton = (label: string) =>
    find((n) => n.type === 'button' && textOf(n).trim() === label).length > 0;
  const click = async (label: string) => {
    (button(label).props.onClick as () => unknown)();
    await settle();
  };
  const header = () => {
    const title = find((n) => n.props.class === 'text-lg font-semibold')[0]!;
    return {
      title: textOf(title).trim(),
      subtitle: textOf(title.parent!.children[1]!).trim(),
    };
  };
  const errorText = () =>
    find((n) => n.props.class === 'text-sm text-(--contrast-error-color)').map(
      (n) => textOf(n).trim(),
    )[0] ?? null;
  const successText = () =>
    find(
      (n) =>
        typeof n.props.class === 'string' &&
        n.props.class.includes('contrast-status'),
    ).map((n) => textOf(n).trim())[0] ?? null;
  const duplicateModal = () =>
    find((n) => n.type === 'modal-window' && n.props['width-full'] === true)[0];
  const duplicateOpen = () => duplicateModal()?.props.open === true;
  const metadataInput = () =>
    find((n) => n.type === 'input' && n.props.type === 'text')[0]!;
  const fileInput = () =>
    find((n) => n.type === 'input' && n.props.type === 'file')[0]!;
  const pendingNames = () =>
    find(
      (n) => n.type === 'div' && n.props.class === 'truncate' && !!n.parent,
    ).map((n) => textOf(n).trim());

  const pickFiles = async (picked: File[]) => {
    (fileInput().props.onChange as (e: unknown) => void)({
      target: { files: picked },
    });
    await settle();
  };
  const typeQuery = async (value: string) => {
    const input = metadataInput() as VueTestNode & {
      listeners: Record<string, Array<(e: unknown) => void>>;
    };
    input.value = value;
    for (const fn of input.listeners.input ?? []) fn({ target: input });
    await settle();
  };
  const selectSearchResult = async (selection: {
    source: string;
    item: unknown;
  }) => {
    const modal = find((n) => n.type === 'metadata-search-modal')[0]!;
    (modal.props.onSelect as (s: unknown) => void)(selection);
    await settle();
  };

  return {
    app,
    uiStore,
    fetchCalls,
    responders,
    notified,
    navigations,
    focusCalls,
    find,
    textOf,
    button,
    hasButton,
    click,
    header,
    errorText,
    successText,
    duplicateOpen,
    metadataInput,
    pendingNames,
    pickFiles,
    typeQuery,
    selectSearchResult,
  };
}

async function settle() {
  for (let i = 0; i < 5; i += 1) {
    await new Promise((resolve) => setImmediate(resolve));
    await vue.nextTick();
  }
}

async function openModal(t: test.TestContext) {
  const previousRaf = globalThis.requestAnimationFrame;
  const globals = globalThis as { Document?: unknown; ShadowRoot?: unknown };
  const { Document: previousDocument, ShadowRoot: previousShadowRoot } =
    globals;
  // vModelText checks the input's root node against these on update.
  globals.Document ??= class {};
  globals.ShadowRoot ??= class {};
  globalThis.requestAnimationFrame = ((cb: FrameRequestCallback) => {
    setImmediate(() => cb(0));
    return 0;
  }) as typeof requestAnimationFrame;
  const view = mountModal();
  t.after(() => {
    view.app.unmount();
    globalThis.requestAnimationFrame = previousRaf;
    globals.Document = previousDocument;
    globals.ShadowRoot = previousShadowRoot;
  });
  view.uiStore.setAddBookModalVisible(true);
  await settle();
  return view;
}

/** The error shape that ofetch raises for a Delb JSON error response. */
function apiError(status: number, message: string, data?: unknown) {
  return Object.assign(new Error(`[POST] ${status}`), {
    statusCode: status,
    statusMessage: 'Server Error',
    data: {
      success: false,
      statusCode: status,
      statusMessage: message,
      message,
      ...(data === undefined ? {} : { data }),
    },
  });
}

const duplicateDetails = {
  code: 'possible_duplicate',
  message: 'Possible duplicate',
  candidates: [
    {
      matchType: 'identifier',
      score: 1,
      book: {
        id: 'existing-1',
        title: 'Existing Title',
        coverImagePath: null,
        authorNames: ['Invented Author'],
        identifiers: [],
      },
    },
  ],
  incoming: { title: 'Incoming Title', author: 'Invented Author' },
};

const MODES = [
  {
    label: 'Upload files',
    icon: 'lucide:upload',
    title: 'Add books',
    subtitle:
      'Drop ebook files here or browse (EPUB, PDF, MOBI, AZW3, CBZ, CBR, CB7, CBT). Metadata will be extracted from the file.',
  },
  {
    label: 'By metadata',
    icon: 'lucide:search',
    title: 'Add book by metadata',
    subtitle:
      'Search using the default metadata provider and add the top result. No file will be downloaded.',
  },
  {
    label: 'Manual entry',
    icon: 'lucide:pen-line',
    title: 'Add book manually',
    subtitle:
      'Create a new book entry from scratch. The record is created when you save.',
  },
];

const ACTIVE = 'bg-(--main-color)/20';
const INACTIVE = 'hover:bg-(--main-color)/10';

test('mode buttons switch the title, subtitle, and active button', async (t) => {
  const view = await openModal(t);

  const modeButtons = () =>
    view.find(
      (n) =>
        n.type === 'button' && MODES.some((m) => view.textOf(n) === m.label),
    );

  // The modal opens in upload mode.
  assert.deepEqual(view.header(), {
    title: MODES[0]!.title,
    subtitle: MODES[0]!.subtitle,
  });

  for (const mode of MODES) {
    await view.click(mode.label);
    assert.deepEqual(view.header(), {
      title: mode.title,
      subtitle: mode.subtitle,
    });

    const buttons = modeButtons();
    // Same elements, in the same order (tab order), with the same attributes.
    assert.deepEqual(
      buttons.map((b) => ({
        label: view.textOf(b),
        icon: view
          .find((n) => n.type === 'icon-stub' && n.parent?.parent === b)
          .map((n) => n.props.name)
          .join(),
        siblings: b.parent?.children.filter((c) => c.type === 'button').length,
        keys: Object.keys(b.props).sort(),
        type: b.props.type,
        disabled: b.props.disabled,
        class: b.props.class,
      })),
      MODES.map((m) => ({
        label: m.label,
        icon: m.icon,
        siblings: 3,
        keys: ['class', 'disabled', 'onClick', 'type'],
        type: 'button',
        disabled: false,
        class: `flex-1 border border-(--contrast-border-color) p-2 rounded-md transition ${
          m === mode ? ACTIVE : INACTIVE
        }`,
      })),
    );
  }
});

test('switching to metadata mode focuses and selects the query input', async (t) => {
  const view = await openModal(t);
  view.focusCalls.length = 0;
  await view.click('By metadata');
  assert.deepEqual(view.focusCalls, ['focus:input', 'select:input']);

  view.focusCalls.length = 0;
  await view.click('Manual entry');
  assert.deepEqual(view.focusCalls, []);
});

test('mode switch clears messages, and reopening starts in upload mode', async (t) => {
  const view = await openModal(t);
  await view.click('By metadata');
  view.responders.push(() => {
    throw apiError(500, 'Provider down');
  });
  await view.typeQuery('Invented Book');
  await view.click('Add top result');
  assert.equal(view.errorText(), 'Provider down');

  await view.click('Manual entry');
  assert.equal(view.errorText(), null);

  view.uiStore.setAddBookModalVisible(false);
  await settle();
  view.uiStore.setAddBookModalVisible(true);
  await settle();
  assert.equal(view.header().title, 'Add books');
});

test('mode buttons are disabled while a request is in flight', async (t) => {
  const view = await openModal(t);
  await view.click('By metadata');
  let release!: () => void;
  view.responders.push(
    () =>
      new Promise((resolve) => {
        release = () =>
          resolve({ success: true, data: { book: { id: 'b1', title: 'T' } } });
      }),
  );
  await view.typeQuery('Invented Book');
  await view.click('Add top result');
  for (const mode of MODES) {
    assert.equal(view.button(mode.label).props.disabled, true);
  }
  release();
  await settle();
});

test('manual entry closes the modal and opens the blank editor', async (t) => {
  const view = await openModal(t);
  await view.click('Manual entry');
  await view.click('Start manual entry');
  assert.equal(view.uiStore.addBookModalVisible, false);
  assert.deepEqual(view.navigations, ['/books/new']);
});

const SLOT = { seriesId: 's1', seriesName: 'Example & Co', number: 3 };

async function openForSlot(t: test.TestContext) {
  const view = await openModal(t);
  view.uiStore.setAddBookModalVisible(false);
  await settle();
  view.uiStore.setAddBookModalVisible(true, SLOT);
  await settle();
  return view;
}

const uploaded = (id: string) => () => ({
  success: true,
  data: { results: [{ success: true, book: { id, title: `Title ${id}` } }] },
});

test('only the first added book fills the missing series number', async (t) => {
  const view = await openForSlot(t);
  view.responders.push(uploaded('b1'), () => ({}), uploaded('b2'));
  await view.pickFiles([new File(['x'], 'a.epub'), new File(['x'], 'b.epub')]);
  await view.click('Upload');
  assert.deepEqual(
    view.fetchCalls.map((c) => c.url),
    ['/api/books/upload', '/api/books/b1', '/api/books/upload'],
  );
  assert.deepEqual(view.fetchCalls[1]!.opts, {
    method: 'PUT',
    body: { seriesId: 's1', seriesIndex: 3 },
  });
  assert.equal(view.notified.length, 2);
  assert.equal(view.uiStore.addBookModalVisible, false);
});

test('a book whose series cannot be saved is still reported as added', async (t) => {
  const view = await openForSlot(t);
  view.responders.push(uploaded('b1'), () => {
    throw apiError(500, 'Nope');
  });
  await view.pickFiles([new File(['x'], 'a.epub')]);
  await view.click('Upload');
  assert.equal(view.notified.length, 1);
  assert.equal(view.uiStore.addBookModalVisible, true);
  assert.match(view.errorText() ?? '', /could not make it number 3/);
});

test('manual entry carries the series and number to the editor', async (t) => {
  const view = await openForSlot(t);
  await view.click('Manual entry');
  await view.click('Start manual entry');
  assert.deepEqual(view.navigations, [
    '/books/new?series=Example%20%26%20Co&number=3',
  ]);
});

test('upload accepts files by ebook extension only', async (t) => {
  const view = await openModal(t);
  await view.pickFiles([
    new File(['x'], 'a.epub', { type: '' }),
    new File(['x'], 'b.EPUB', { type: 'application/epub+zip' }),
    new File(['x'], 'c.epub', { type: 'application/octet-stream' }),
    new File(['x'], 'd.pdf', { type: 'application/pdf' }),
    new File(['x'], 'e.pdf', { type: '' }),
    new File(['x'], 'f.mobi', { type: '' }),
    new File(['x'], 'g.azw3', { type: '' }),
    new File(['x'], 'h.txt', { type: 'text/plain' }),
    new File(['x'], 'i', { type: 'application/epub+zip' }),
    new File(['x'], 'j.pdf.zip', { type: 'application/pdf' }),
  ]);
  assert.deepEqual(view.pendingNames(), [
    'a.epub',
    'b.EPUB',
    'c.epub',
    'd.pdf',
    'e.pdf',
    'f.mobi',
    'g.azw3',
  ]);
});

test('upload duplicate opens the review, and skip closes it', async (t) => {
  const view = await openModal(t);
  await view.pickFiles([new File(['x'], 'dup.epub', { type: '' })]);
  view.responders.push(() => ({
    success: true,
    data: {
      results: [
        {
          success: false,
          code: 'possible_duplicate',
          details: duplicateDetails,
        },
      ],
    },
  }));
  await view.click('Upload');
  assert.equal(view.duplicateOpen(), true);
  assert.equal(
    view.errorText(),
    'Possible duplicate detected. Review required.',
  );

  await view.click('Skip upload');
  assert.equal(view.duplicateOpen(), false);
  assert.equal(view.uiStore.addBookModalVisible, false);
  assert.equal(view.fetchCalls.length, 1);
});

test('upload duplicate review summarizes the incoming book', async (t) => {
  const view = await openModal(t);
  await view.pickFiles([new File(['x'], 'dup.epub', { type: '' })]);
  view.responders.push(() => ({
    success: true,
    data: {
      results: [
        {
          success: false,
          code: 'possible_duplicate',
          details: {
            ...duplicateDetails,
            incoming: {
              title: 'Incoming Title',
              identifiers: [
                { type: 'isbn13', value: '9780000000002' },
                { type: '', value: '' },
                'not an identifier',
                { value: '42' },
              ],
            },
          },
        },
      ],
    },
  }));
  await view.click('Upload');
  const texts = view
    .find((n) => n.type === 'div' && !!n.parent)
    .map((n) => view.textOf(n).trim());
  assert.ok(texts.includes('Incoming Title'));
  assert.ok(texts.includes('Unknown Author'));
  assert.ok(texts.includes('isbn13:9780000000002, :42'));
});

for (const action of ['Upload anyway', 'Replace selected'] as const) {
  test(`upload duplicate "${action}" re-uploads with the review choice`, async (t) => {
    const view = await openModal(t);
    await view.pickFiles([new File(['x'], 'dup.epub', { type: '' })]);
    view.responders.push(() => ({
      success: true,
      data: {
        results: [
          {
            success: false,
            code: 'possible_duplicate',
            details: duplicateDetails,
          },
        ],
      },
    }));
    await view.click('Upload');
    view.responders.push(() => ({
      success: true,
      data: { results: [{ success: true, book: { id: 'new-1', title: '' } }] },
    }));
    await view.click(action);

    const form = view.fetchCalls[1]!.opts.body as FormData;
    assert.equal((form.get('file') as File).name, 'dup.epub');
    assert.equal(form.get('allowDuplicate'), '1');
    assert.equal(
      form.get('replaceBookId'),
      action === 'Replace selected' ? 'existing-1' : null,
    );
    assert.equal(view.duplicateOpen(), false);
    assert.equal(view.uiStore.addBookModalVisible, false);
    assert.deepEqual(view.notified, [
      {
        book: { id: 'new-1', title: 'dup.epub' },
        action: action === 'Replace selected' ? 'replaced' : 'added',
      },
    ]);
  });
}

test('upload failure shows the server message', async (t) => {
  const view = await openModal(t);
  await view.pickFiles([new File(['x'], 'a.epub', { type: '' })]);
  view.responders.push(() => {
    throw apiError(413, 'File too large');
  });
  await view.click('Upload');
  assert.equal(view.errorText(), 'File too large');
});

// The two metadata paths: "Add top result" for the typed query, and a
// result picked in the search modal.
type MetadataPath = {
  name: string;
  run: (view: Awaited<ReturnType<typeof openModal>>) => Promise<void>;
  body: Record<string, unknown>;
  emptyTitleSuccess: string;
  missingIdFallback: string;
  refocusesOnError: boolean;
};

const pickedItem = { id: 'hc-1', title: 'Picked Title' };

const METADATA_PATHS: MetadataPath[] = [
  {
    name: 'query',
    run: async (view) => {
      await view.click('Add top result');
    },
    body: { query: 'Invented Book', hasPhysicalCopy: true },
    emptyTitleSuccess: 'Book added successfully.',
    missingIdFallback: 'Failed to create book from metadata.',
    refocusesOnError: true,
  },
  {
    name: 'selected item',
    run: async (view) => {
      await view.selectSearchResult({ source: 'hardcover', item: pickedItem });
    },
    body: { provider: 'hardcover', item: pickedItem, hasPhysicalCopy: true },
    emptyTitleSuccess: 'Added book from Hardcover.',
    missingIdFallback: 'Failed to add book from metadata.',
    refocusesOnError: false,
  },
];

async function metadataView(t: test.TestContext) {
  const view = await openModal(t);
  await view.click('By metadata');
  await view.typeQuery('  Invented Book  ');
  const physical = view.find(
    (n) =>
      n.type === 'ui-checkbox' && n.props.label === 'Mark as a physical copy',
  )[0]!;
  (physical.props['onUpdate:modelValue'] as (v: boolean) => void)(true);
  await settle();
  view.focusCalls.length = 0;
  return view;
}

for (const path of METADATA_PATHS) {
  test(`metadata ${path.name}: success sends the body and closes`, async (t) => {
    const view = await metadataView(t);
    view.responders.push(() => ({
      success: true,
      data: { book: { id: 'b1', title: 'Invented Title' } },
    }));
    await path.run(view);
    assert.deepEqual(view.fetchCalls, [
      {
        url: '/api/books/metadata-import/create',
        opts: { method: 'POST', body: path.body },
      },
    ]);
    assert.deepEqual(view.notified, [
      { book: { id: 'b1', title: 'Invented Title' }, action: 'added' },
    ]);
    assert.equal(view.uiStore.addBookModalVisible, false);
  });

  test(`metadata ${path.name}: success messages with and without a title`, async (t) => {
    const view = await metadataView(t);
    const keepOpen = view.find(
      (n) =>
        n.type === 'ui-checkbox' &&
        n.props.label === 'Keep open and refocus after each add',
    )[0]!;
    (keepOpen.props['onUpdate:modelValue'] as (v: boolean) => void)(true);
    await settle();

    view.responders.push(() => ({
      success: true,
      data: { book: { id: 'b1', title: 'Invented Title' } },
    }));
    await path.run(view);
    assert.equal(view.successText(), 'Added “Invented Title”.');
    assert.equal(view.uiStore.addBookModalVisible, true);
    assert.deepEqual(view.focusCalls, ['focus:input', 'select:input']);

    await view.typeQuery('Invented Book');
    view.responders.push(() => ({
      success: true,
      data: { book: { id: 'b2', title: '' } },
    }));
    await path.run(view);
    assert.equal(view.successText(), path.emptyTitleSuccess);
  });

  test(`metadata ${path.name}: missing book id shows the fallback`, async (t) => {
    const view = await metadataView(t);
    view.responders.push(() => ({ success: true, data: {} }));
    await path.run(view);
    assert.equal(view.errorText(), path.missingIdFallback);

    view.responders.push(() => ({ success: true, message: 'Server said no' }));
    await path.run(view);
    assert.equal(view.errorText(), 'Server said no');
  });

  test(`metadata ${path.name}: request errors show the server message`, async (t) => {
    const view = await metadataView(t);
    view.responders.push(() => {
      throw apiError(502, 'Provider unavailable');
    });
    await path.run(view);
    assert.equal(view.errorText(), 'Provider unavailable');
    assert.equal(view.successText(), null);
    assert.deepEqual(
      view.focusCalls,
      path.refocusesOnError ? ['focus:input', 'select:input'] : [],
    );

    view.responders.push(() => {
      throw Object.assign(new Error('fetch failed'), { data: 'not json' });
    });
    await path.run(view);
    assert.equal(view.errorText(), 'fetch failed');
  });

  for (const withItem of [true, false]) {
    test(`metadata ${path.name}: duplicate ${
      withItem ? 'with' : 'without'
    } metadata item opens the review`, async (t) => {
      const view = await metadataView(t);
      const serverItem = { id: 'server-item', volumeInfo: {} };
      view.responders.push(() => {
        throw apiError(409, 'Possible duplicate', {
          ...duplicateDetails,
          ...(withItem
            ? { metadata: { provider: 'googleBooks', item: serverItem } }
            : {}),
        });
      });
      await path.run(view);
      assert.equal(view.duplicateOpen(), true);
      assert.equal(
        view.errorText(),
        'Possible duplicate detected. Review required.',
      );

      // The pending import decides whether "Add new entry" can proceed, and
      // what it sends.
      const addNew = view.button('Add new entry');
      const expectedPending = withItem
        ? { provider: 'googleBooks', item: serverItem }
        : path.name === 'selected item'
          ? { provider: 'hardcover', item: pickedItem }
          : null;
      assert.equal(addNew.props.disabled, expectedPending === null);
      if (!expectedPending) {
        await view.click('Cancel');
        assert.equal(view.duplicateOpen(), false);
        return;
      }

      view.responders.push(() => ({
        success: true,
        data: { book: { id: 'b9', title: 'Resolved Title' } },
      }));
      await view.click('Add new entry');
      assert.deepEqual(view.fetchCalls[1]!.opts.body, {
        ...expectedPending,
        hasPhysicalCopy: true,
        duplicateAction: 'add_new',
        existingBookId: 'existing-1',
      });
      assert.equal(view.duplicateOpen(), false);
      assert.deepEqual(view.notified, [
        { book: { id: 'b9', title: 'Resolved Title' }, action: 'added' },
      ]);
    });
  }
}

test('metadata query: an empty query asks for one without a request', async (t) => {
  const view = await openModal(t);
  await view.click('By metadata');
  await view.typeQuery('   ');
  view.focusCalls.length = 0;
  const onKeydown = view.metadataInput().props.onKeydown as (
    e: unknown,
  ) => void;
  onKeydown({ key: 'Enter', preventDefault() {} });
  await settle();
  assert.equal(view.errorText(), 'Please enter a search query.');
  assert.deepEqual(view.focusCalls, ['focus:input', 'select:input']);
  assert.equal(view.fetchCalls.length, 0);
});

test('metadata duplicate resolution: use existing and replace selected', async (t) => {
  for (const [label, action, message, notifiedAction] of [
    [
      'Use existing entry',
      'use_existing',
      'Using existing book entry.',
      'kept',
    ],
    [
      'Replace selected',
      'replace_existing',
      'Replaced existing entry with “T”.',
      'replaced',
    ],
  ] as const) {
    const view = await metadataView(t);
    const keepOpen = view.find(
      (n) =>
        n.type === 'ui-checkbox' &&
        n.props.label === 'Keep open and refocus after each add',
    )[0]!;
    (keepOpen.props['onUpdate:modelValue'] as (v: boolean) => void)(true);
    await settle();
    view.responders.push(() => {
      throw apiError(409, 'Possible duplicate', duplicateDetails);
    });
    await view.selectSearchResult({ source: 'googleBooks', item: pickedItem });
    view.responders.push(() => ({
      success: true,
      data: {
        book: { id: 'existing-1', title: action === 'use_existing' ? '' : 'T' },
      },
    }));
    await view.click(label);
    assert.equal(
      (view.fetchCalls[1]!.opts.body as { duplicateAction: string })
        .duplicateAction,
      action,
    );
    assert.equal(view.successText(), message);
    assert.equal(view.duplicateOpen(), false);
    assert.equal(view.notified[0]!.action, notifiedAction);
  }
});
