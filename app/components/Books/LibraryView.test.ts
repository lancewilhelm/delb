import assert from 'node:assert/strict';
import test from 'node:test';
import { createPinia } from 'pinia';
import { createPersistedState } from 'pinia-plugin-persistedstate';
import * as vue from 'vue';
import {
  compileVueTestComponent,
  createVueTestHost,
  type VueTestNode,
} from '../../../review/vue-test-harness';
import * as bookReadingStatus from '../../utils/bookReadingStatus';
import * as bulkConversionSummary from '../../utils/bulkConversionSummary';
import * as fetchBookIds from '../../utils/fetchBookIds';
import * as responseError from '../../utils/responseError';
import * as addedBooks from '../../stores/addedBooks';
import * as bookSelection from '../../stores/bookSelection';
import * as booksIndexFilters from '../../stores/booksIndexFilters';
import * as ui from '../../stores/ui';

// Vue's v-model directive checks the focused element against these classes.
Object.assign(globalThis, {
  Document: class {},
  ShadowRoot: class {},
});

const code = compileVueTestComponent(
  new URL('./LibraryView.vue', import.meta.url),
  'library-view-test',
);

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

const popoverStub = vue.defineComponent({
  inheritAttrs: false,
  setup(_props, { attrs, slots }) {
    return () =>
      vue.h('ui-popover', attrs, [
        slots.trigger?.({ open: false, toggle: () => {}, panelId: 'panel' }),
        slots.default?.(),
      ]);
  },
});

function mountLibrary(opts: {
  persisted: Record<string, unknown>;
  query?: Record<string, string>;
  selectMode?: boolean;
  entry?: { titleFilter?: string };
}) {
  const values = new Map(
    Object.entries(opts.persisted).map(([id, state]) => [
      `delb.${id}`,
      JSON.stringify(state),
    ]),
  );
  const pinia = createPinia();
  pinia.use(
    createPersistedState({
      key: (id) => `delb.${id}`,
      storage: {
        getItem: (key) => values.get(key) ?? null,
        setItem: (key, value) => values.set(key, value),
      },
    }),
  );

  const route = vue.reactive({ params: {}, query: opts.query ?? {} });
  const entry = opts.entry ?? {};
  const modules: Record<string, unknown> = {
    vue,
    ofetch: { FetchError: class FetchError extends Error {} },
    'vue-router': {
      RouterLink: stubComponent('router-link'),
      useRoute: () => route,
    },
    '~/utils/bulkConversionSummary': bulkConversionSummary,
    '~/utils/bookReadingStatus': bookReadingStatus,
    '~/utils/fetchBookIds': fetchBookIds,
    '~/utils/responseError': responseError,
    '~/utils/apiFetch': { $fetch: async () => ({}) },
    '~/utils/dashboardCache': { clearDashboardCache: () => {} },
    '~/utils/historyEntryState': { historyEntryState: () => entry },
    '~/composables/useHead': { useHead: () => {} },
    '~/composables/useAuth': {
      useAuth: () => ({ canEditCatalog: vue.ref(true) }),
    },
    '~/stores/bookSelection': bookSelection,
    '~/stores/booksIndexFilters': booksIndexFilters,
    '~/stores/addedBooks': addedBooks,
    '~/stores/ui': ui,
    '~/components/ui/UiConfirmDialog.vue': stubModule('ui-confirm-dialog'),
    '~/components/ui/UiCheckbox.vue': stubModule('ui-checkbox'),
    '~/components/ui/UiDropdownMenu.vue': stubModule('ui-dropdown-menu'),
    '~/components/ui/UiPopover.vue': { __esModule: true, default: popoverStub },
    '~/components/AppHeader.vue': stubModule('app-header'),
    '~/components/Books/BookBulkEditModal.vue': stubModule('bulk-edit-modal'),
    '~/components/Books/BookExportModal.vue': stubModule('export-modal'),
    '~/components/Books/BookMergeModal.vue': stubModule('merge-modal'),
    '~/components/Books/BooksInfiniteGrid.vue': stubModule('books-grid'),
    '~/components/Books/BooksInfiniteList.vue': stubModule('books-list'),
    '~/components/Books/SortDropdown.vue': stubModule('sort-dropdown'),
    '~/components/Books/BooksViewToggle.vue': stubModule('view-toggle'),
    '~/components/ModalWindow.vue': {
      __esModule: true,
      default: vue.defineComponent({ render: () => null }),
    },
    '~/components/Books/LibraryDateRange.vue': stubModule('date-range'),
    '~/components/ViewSelectorDropdown.vue': stubModule('view-selector'),
    '~/components/Books/BookshelfView.vue': stubModule('bookshelf-view'),
  };

  const module = { exports: {} as { default: vue.Component } };
  new Function('require', 'module', 'exports', code)(
    (name: string) => {
      if (!(name in modules)) {
        throw new Error(`Unexpected import in LibraryView test: ${name}`);
      }
      return modules[name];
    },
    module,
    module.exports,
  );

  // A native <select> reads its options to show the v-model value.
  let host: ReturnType<typeof createVueTestHost> | null = null;
  host = createVueTestHost({
    nodeProps: (type) => {
      const listeners = {
        addEventListener() {},
        removeEventListener() {},
        getRootNode: () => null,
      };
      if (type !== 'select') return listeners;
      const options: VueTestNode[] = new Proxy([], {
        get: (_target, key) =>
          Reflect.get(
            host!
              .all()
              .find((node) => node.props.__options === options)!
              .children.filter((child) => child.type === 'option'),
            key,
          ),
      });
      return {
        ...listeners,
        options,
        selectedIndex: -1,
        props: { __options: options },
      };
    },
  });
  const { renderer, container, all } = host;

  if (opts.selectMode) {
    bookSelection.useBookSelectionStore(pinia).setMode({ enabled: true });
  }
  const app = renderer.createApp({
    render: () => vue.h(module.exports.default),
  });
  app.use(pinia);
  app.component('Icon', stubComponent('icon'));
  app.directive('tooltip', {});
  app.mount(container);

  const find = (predicate: (node: VueTestNode) => boolean) =>
    all().filter(predicate);
  const one = (predicate: (node: VueTestNode) => boolean) => {
    const found = find(predicate);
    assert.equal(found.length, 1);
    return found[0]!;
  };
  return {
    app,
    find,
    one,
    text: () =>
      all()
        .map((n) => n.text)
        .join(' '),
  };
}

type Library = ReturnType<typeof mountLibrary>;

// Stubs receive attrs as written in the template, so read either spelling.
function prop(node: VueTestNode, name: string) {
  const kebab = name.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`);
  return node.props[name] ?? node.props[kebab];
}

function dateRange(view: Library, label: string) {
  const node = view.one(
    (n) => n.type === 'date-range' && n.props.label === label,
  );
  return [node.props.start, node.props.end];
}

function checkedStatuses(view: Library) {
  return view
    .find((n) => n.type === 'ui-checkbox' && prop(n, 'modelValue') === true)
    .map((n) => n.props.label);
}

function selectedOption(view: Library, label: string) {
  const select = view
    .one(
      (n) =>
        n.type === 'label' &&
        n.children.some((c) => c.type === '#text' && c.text.trim() === label),
    )
    .children.find((c) => c.type === 'select') as VueTestNode & {
    options: VueTestNode[];
    selectedIndex: number;
  };
  return select.options[select.selectedIndex]?.value;
}

function filtersButtonHighlighted(view: Library) {
  const button = view.one(
    (n) => n.type === 'button' && n.props['aria-haspopup'] === 'dialog',
  );
  return String(button.props.class).includes('bg-(--main-color)');
}

const persistedFilters = {
  addedStart: '2026-01-01',
  addedEnd: '2026-02-01',
  finishedStart: '2026-03-01',
  finishedEnd: '2026-04-01',
  selectedStatuses: ['reading'],
  includeNoStatus: false,
  filesFilter: 'has',
  physicalFilter: 'marked',
  audiobookFilter: 'any',
};

test('library shows persisted filters and the persisted list view after mount', async () => {
  const view = mountLibrary({
    persisted: {
      booksIndexFilters: persistedFilters,
      ui: { booksViewMode: 'list', bookshelfActive: false },
    },
  });
  try {
    await vue.nextTick();

    assert.deepEqual(dateRange(view, 'Added'), ['2026-01-01', '2026-02-01']);
    assert.deepEqual(dateRange(view, 'Finished'), ['2026-03-01', '2026-04-01']);
    assert.deepEqual(checkedStatuses(view), ['Reading']);
    assert.equal(selectedOption(view, 'Files'), 'has');
    assert.equal(selectedOption(view, 'Physical'), 'marked');
    assert.equal(filtersButtonHighlighted(view), true);

    const list = view.one((n) => n.type === 'books-list');
    assert.equal(
      list.props.endpoint,
      '/api/books?addedStart=2026-01-01&addedEnd=2026-02-01&finishedStart=2026-03-01&finishedEnd=2026-04-01&status=reading&files=has&physical=marked',
    );
    assert.equal(view.find((n) => n.type === 'books-grid').length, 0);
    assert.equal(view.find((n) => n.type === 'bookshelf-view').length, 0);
    assert.equal(view.find((n) => n.type === 'sort-dropdown').length, 1);

    const toggle = view.one((n) => n.type === 'view-toggle');
    assert.equal(prop(toggle, 'showBookshelf'), true);
    assert.equal(toggle.props.bookshelf, false);

    // A grid or list load error has no page-level message.
    const before = view.text();
    (list.props.onError as ((m: string) => void) | undefined)?.('Load failed');
    await vue.nextTick();
    assert.equal(view.text(), before);
    assert.equal(view.text().includes('Load failed'), false);
  } finally {
    view.app.unmount();
  }
});

test('a status deep link replaces the persisted status filter in the controls', async () => {
  const view = mountLibrary({
    persisted: { booksIndexFilters: persistedFilters },
    query: { status: 'finished,none' },
  });
  try {
    await vue.nextTick();

    assert.deepEqual(checkedStatuses(view), ['No status', 'Finished']);
    assert.deepEqual(dateRange(view, 'Added'), ['2026-01-01', '2026-02-01']);
    assert.equal(filtersButtonHighlighted(view), true);
    assert.equal(view.find((n) => n.type === 'books-grid').length, 1);
  } finally {
    view.app.unmount();
  }
});

test('library with no saved filters shows defaults and an unhighlighted filter button', async () => {
  const view = mountLibrary({ persisted: {} });
  try {
    await vue.nextTick();

    assert.deepEqual(dateRange(view, 'Added'), ['', '']);
    assert.deepEqual(checkedStatuses(view), []);
    assert.equal(selectedOption(view, 'Files'), 'any');
    assert.equal(filtersButtonHighlighted(view), false);
    assert.equal(view.find((n) => n.type === 'books-grid').length, 1);
  } finally {
    view.app.unmount();
  }
});

test('opening the library in bookshelf mode shows the bookshelf and leaves select mode', async () => {
  const view = mountLibrary({
    persisted: { ui: { booksViewMode: 'grid', bookshelfActive: true } },
    selectMode: true,
  });
  try {
    await vue.nextTick();

    assert.equal(view.find((n) => n.type === 'bookshelf-view').length, 1);
    assert.equal(view.find((n) => n.type === 'books-grid').length, 0);
    assert.equal(view.find((n) => n.type === 'sort-dropdown').length, 0);
    const toggle = view.one((n) => n.type === 'view-toggle');
    assert.equal(prop(toggle, 'showBookshelf'), true);
    assert.equal(toggle.props.bookshelf, true);
    assert.equal(
      view.find((n) => n.type === 'button' && n.props['aria-label'] === 'Done')
        .length,
      0,
    );
    view.one((n) => n.type === 'button' && n.props['aria-label'] === 'Select');
  } finally {
    view.app.unmount();
  }
});

test('the title filter comes back with its history entry', async () => {
  const entry = { titleFilter: 'lantern' };
  const view = mountLibrary({ persisted: {}, entry });
  try {
    await vue.nextTick();

    const grid = view.one((n) => n.type === 'books-grid');
    assert.equal(grid.props.endpoint, '/api/books?title=lantern');

    const input = view.one(
      (n) => n.type === 'input' && 'onUpdate:modelValue' in n.props,
    );
    (input.props['onUpdate:modelValue'] as (value: string) => void)('harbor');
    await vue.nextTick();
    assert.equal(entry.titleFilter, 'harbor');
  } finally {
    view.app.unmount();
  }
});
