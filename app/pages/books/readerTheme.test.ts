import assert from 'node:assert/strict';
import test from 'node:test';
import * as vue from 'vue';
import {
  compileVueTestComponent,
  createVueTestHost,
  type VueTestNode,
} from '../../../review/vue-test-harness';
import * as readerFile from '../../utils/readerFile';
import * as readingPositionQueue from '../../utils/readingPositionQueue';
import * as responseError from '../../utils/responseError';

const APP_TOKENS = { bg: '#101010', text: '#f0f0f0', link: '#ff8800' };

function stubComponent(tag: string) {
  return vue.defineComponent({
    name: tag,
    inheritAttrs: false,
    setup(_props, { attrs, slots }) {
      return () => vue.h(tag, attrs, slots.default?.());
    },
  });
}

async function settle() {
  for (let i = 0; i < 20; i++) {
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

async function mountReader(opts: { theme: string; download?: Response }) {
  const overrides = new Map<string, string>();
  const rendition = {
    themes: {
      register() {},
      select() {},
      fontSize() {},
      override(name: string, value: string) {
        overrides.set(name, value);
      },
    },
    on() {},
    off() {},
    display: async () => {},
    destroy() {},
    location: null,
  };
  const book = {
    ready: Promise.resolve(),
    loaded: { navigation: Promise.resolve([]) },
    locations: {
      length: () => 0,
      generate: () => new Promise(() => {}),
    },
    renderTo: () => rendition,
    destroy() {},
  };

  const settings: Record<string, vue.Ref<unknown>> = {
    'reader.fontSize': vue.ref(100),
    'reader.lineHeight': vue.ref(120),
    'reader.theme': vue.ref(opts.theme),
    'reader.displayMode': vue.ref('pages'),
  };

  const globals = globalThis as Record<string, unknown>;
  const previous = {
    window: globals.window,
    document: globals.document,
    getComputedStyle: globals.getComputedStyle,
    fetch: globals.fetch,
  };
  globals.window = {
    location: { origin: 'http://reader.example.invalid' },
    addEventListener() {},
    removeEventListener() {},
  };
  globals.document = { documentElement: {} };
  globals.getComputedStyle = () => ({
    getPropertyValue: (name: string) =>
      ({
        '--bg-color': ` ${APP_TOKENS.bg} `,
        '--text-color': ` ${APP_TOKENS.text} `,
        '--main-color': ` ${APP_TOKENS.link} `,
      })[name] ?? '',
  });
  globals.fetch = async (input: string) => {
    const url = String(input);
    if (url.startsWith('http://reader.example.invalid/api/books/book-1/')) {
      return (
        opts.download ??
        new Response(new ArrayBuffer(4), {
          headers: { 'content-type': 'application/epub+zip' },
        })
      );
    }
    if (url === '/api/books/book-1') {
      return Response.json({
        data: { book: { title: 'Invented Title' }, files: [] },
      });
    }
    return Response.json({ success: true, data: {} });
  };

  const modules: Record<string, unknown> = {
    vue,
    'vue-router': {
      onBeforeRouteLeave: () => {},
      useRoute: () => ({ query: {} }),
      useRouter: () => ({ back: () => {}, replace: () => {} }),
    },
    epubjs: { __esModule: true, default: () => book },
    '~/components/Books/ReaderScaleInput.vue': {
      __esModule: true,
      default: stubComponent('reader-scale-input'),
    },
    '~/components/Readers/PdfReader.vue': {
      __esModule: true,
      default: stubComponent('pdf-reader'),
    },
    '~/composables/useHead': { useHead: () => {} },
    '~/composables/useIsMobileDevice': {
      useIsMobileDevice: () => vue.computed(() => false),
    },
    '~/stores/userSettings': {
      useUserSettingsStore: () => ({
        settingRef: (key: string) => settings[key],
      }),
    },
    '~/utils/navigation': { navigateBackOrReplace: () => {} },
    '~/utils/readerFile': readerFile,
    '~/utils/readingPositionQueue': readingPositionQueue,
    '~/utils/responseError': responseError,
  };

  const code = compileVueTestComponent(
    new URL('./[id]/read.vue', import.meta.url),
    'reader-theme-test',
  );
  const load = (name: string) => {
    if (!(name in modules)) {
      throw new Error(`Unexpected import in reader test: ${name}`);
    }
    return modules[name];
  };
  const module = { exports: {} as { default: vue.Component } };
  // esbuild's transform keeps dynamic import() native; route it to the stubs.
  new Function(
    'require',
    'module',
    'exports',
    'importStub',
    code.replace(/\bimport\(/g, 'importStub('),
  )(load, module, module.exports, async (name: string) => load(name));

  const { renderer, container, all } = createVueTestHost({
    mirrorValue: false,
    nodeProps: () => ({
      checked: false,
      addEventListener() {},
      removeEventListener() {},
    }),
  });
  const app = renderer.createApp({
    render: () =>
      vue.h(module.exports.default, {
        source: { kind: 'book', bookId: 'book-1' },
      }),
  });
  app.component('Icon', stubComponent('icon-stub'));
  app.directive('tooltip', {});
  app.mount(container);
  await settle();

  const byLabel = (label: string) =>
    all().find((n) => n.props['aria-label'] === label);
  const open = byLabel('Reader settings');
  assert.ok(open, 'settings button renders');
  (open.props.onClick as (e: unknown) => void)({ stopPropagation() {} });
  await vue.nextTick();

  return {
    all,
    byLabel,
    overrides,
    theme: settings['reader.theme']!,
    unmount() {
      app.unmount();
      Object.assign(globals, previous);
    },
  };
}

type View = Awaited<ReturnType<typeof mountReader>>;

/** The element's class list as the browser sees it: deduplicated tokens. */
function classes(node: VueTestNode | undefined) {
  const tokens = String(node?.props.class ?? '').split(/\s+/);
  return [...new Set(tokens.filter(Boolean))].sort();
}

function radios(view: View, name: 'readerTheme' | 'readerDisplayMode') {
  const values =
    name === 'readerTheme'
      ? ['light', 'gray', 'shadow', 'app']
      : ['pages', 'scroll'];
  return view
    .all()
    .filter((n) => n.type === 'input' && values.includes(String(n.props.value)))
    .map((input) => {
      const span = input.parent?.children.find((c) => c.type === 'span');
      return {
        value: input.props.value,
        type: input.props.type,
        inputClass: input.props.class,
        label: span?.text.trim(),
        labelClass: classes(span),
        checked: (input as unknown as { checked: boolean }).checked,
      };
    });
}

function observe(view: View) {
  const pageSurface = view
    .all()
    .find(
      (n) =>
        n.type === 'div' &&
        n.children.some((c) => c.type === 'div' && c.children.length === 0) &&
        classes(n).includes('flex-1') &&
        classes(n).includes('min-w-0') &&
        classes(n).includes('h-full'),
    );
  return {
    surface: classes(pageSurface),
    prev: classes(view.byLabel('Previous page')),
    next: classes(view.byLabel('Next page')),
    tokens: {
      bg: view.overrides.get('--reader-bg'),
      text: view.overrides.get('--reader-text'),
      link: view.overrides.get('--reader-link'),
    },
    themeRadios: radios(view, 'readerTheme'),
    modeRadios: radios(view, 'readerDisplayMode'),
  };
}

const PAGE_SURFACE = ['flex-1', 'h-full', 'min-w-0'];
const PREV = ['cursor-pointer', 'flex', 'items-center', 'p-2', 'shrink-0'];
const NEXT = [...PREV, 'hover:bg-(--sub-color)/5'];
const SWATCH = [
  'border-2',
  'flex',
  'font-medium',
  'items-center',
  'justify-center',
  'peer-checked:border-(--main-color)',
  'px-2',
  'py-1',
  'rounded-md',
  'text-center',
  'text-xs',
];
const MODE_SPAN = [
  'bg-(--sub-alt-color)',
  'block',
  'font-medium',
  'peer-checked:bg-(--main-color)',
  'peer-checked:text-(--contrast-inverse-color)',
  'px-2',
  'py-1',
  'rounded-md',
  'text-(--contrast-text-color)',
  'text-center',
  'text-xs',
];

const THEME_OPTIONS = [
  {
    value: 'light',
    label: 'Light',
    swatch: ['bg-white', 'text-[#111]', 'border-white'],
  },
  {
    value: 'gray',
    label: 'Gray',
    swatch: ['bg-[#1b1b1b]', 'text-[#ddd]', 'border-[#1b1b1b]'],
  },
  {
    value: 'shadow',
    label: 'Shadow',
    swatch: ['bg-black', 'text-[#eee]', 'border-black'],
  },
  {
    value: 'app',
    label: 'Delb',
    swatch: [
      'bg-(--bg-color)',
      'text-(--contrast-text-color)',
      'border-(--contrast-border-color)',
    ],
  },
];

const EXPECTED: Record<
  string,
  {
    surface: string[];
    hover: string;
    tokens: { bg: string; text: string; link: string };
  }
> = {
  light: {
    surface: ['bg-[#fff]', 'text-[#111]'],
    hover: 'hover:bg-[#eee]',
    tokens: { bg: '#ffffff', text: '#111111', link: '#2563eb' },
  },
  gray: {
    surface: ['bg-[#1b1b1b]', 'text-[#ddd]'],
    hover: 'hover:bg-[#222]',
    tokens: { bg: '#1b1b1b', text: '#dddddd', link: '#93c5fd' },
  },
  shadow: {
    surface: ['bg-black', 'text-[#eee]'],
    hover: 'hover:bg-[#111]',
    tokens: { bg: '#000000', text: '#eeeeee', link: '#eeeeee' },
  },
  app: {
    surface: [],
    hover: 'hover:bg-(--sub-color)/5',
    tokens: APP_TOKENS,
  },
  system: {
    surface: [],
    hover: 'hover:bg-(--sub-color)/5',
    tokens: APP_TOKENS,
  },
};

function expected(theme: string) {
  const e = EXPECTED[theme]!;
  const sorted = (list: string[]) => [...new Set(list)].sort();
  return {
    surface: sorted([...PAGE_SURFACE, ...e.surface]),
    prev: sorted([...PREV, ...e.surface, e.hover]),
    next: sorted([...NEXT, ...e.surface, e.hover]),
    tokens: e.tokens,
    themeRadios: THEME_OPTIONS.map((o) => ({
      value: o.value,
      type: 'radio',
      inputClass: 'sr-only peer',
      label: o.label,
      labelClass: sorted([...SWATCH, ...o.swatch]),
      checked: o.value === theme,
    })),
    modeRadios: ['pages', 'scroll'].map((value) => ({
      value,
      type: 'radio',
      inputClass: 'sr-only peer',
      label: value === 'pages' ? 'Pages' : 'Scroll',
      labelClass: MODE_SPAN,
      checked: value === 'pages',
    })),
  };
}

for (const theme of Object.keys(EXPECTED)) {
  test(`reader theme ${theme} styles the page, buttons, radios and EPUB tokens`, async () => {
    const view = await mountReader({ theme });
    try {
      assert.deepEqual(observe(view), expected(theme));
    } finally {
      view.unmount();
    }
  });
}

test('changing the reader theme restyles the open reader', async () => {
  const view = await mountReader({ theme: 'light' });
  try {
    for (const theme of ['gray', 'shadow', 'app', 'light']) {
      view.theme.value = theme;
      await vue.nextTick();
      assert.deepEqual(observe(view), expected(theme));
    }
  } finally {
    view.unmount();
  }
});

test('reader shows the download error when the book has no EPUB', async () => {
  const view = await mountReader({
    theme: 'app',
    download: new Response(null, { status: 404 }),
  });
  try {
    assert.ok(
      view
        .all()
        .some(
          (n) => n.text.trim() === 'This book is not available as an EPUB.',
        ),
    );
  } finally {
    view.unmount();
  }
});
