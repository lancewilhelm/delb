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
import * as bookFilters from '../../utils/bookFilters';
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
    '~/utils/bookFilters': {
      ...bookFilters,
      fetchBookFacets: async () => ({ total: 7, labels: { g1: 'Fantasy' } }),
    },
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
    '~/components/Books/LibraryFilters.vue': stubModule('library-filters'),
    '~/components/Books/LibraryFilterChips.vue': stubModule('filter-chips'),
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
const panelFilters = (view: Library) =>
  view.one((n) => n.type === 'library-filters').props
    .filters as bookFilters.BookFilters;

function chips(view: Library) {
  const row = view.find((n) => n.type === 'filter-chips')[0];
  return (row?.props.chips as bookFilters.FilterChip[] | undefined)?.map(
    (chip) => `${chip.label}: ${chip.text}`,
  );
}

function filtersButtonHighlighted(view: Library) {
  const button = view.one(
    (n) => n.type === 'button' && n.props['aria-haspopup'] === 'dialog',
  );
  return String(button.props.class).includes('bg-(--main-color)');
}

const persistedFilters = {
  filters: {
    ...bookFilters.emptyBookFilters(),
    addedStart: '2026-01-01',
    status: ['reading'],
    genres: ['g1'],
    physical: 'marked',
  },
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

    await vue.nextTick();
    assert.deepEqual(panelFilters(view), persistedFilters.filters);
    assert.deepEqual(chips(view), [
      'Status: Reading',
      'Genre: Fantasy',
      'Added: from 2026-01-01',
      'Physical copy: Marked',
    ]);
    assert.equal(filtersButtonHighlighted(view), true);

    const list = view.one((n) => n.type === 'books-list');
    assert.equal(
      list.props.endpoint,
      '/api/books?status=reading&genres=g1&addedStart=2026-01-01&physical=marked',
    );
    assert.equal(view.find((n) => n.type === 'books-grid').length, 0);
    assert.equal(view.find((n) => n.type === 'bookshelf-view').length, 0);
    assert.equal(view.find((n) => n.type === 'sort-dropdown').length, 1);

    const toggle = view.one((n) => n.type === 'view-toggle');
    assert.equal(toggle.props.mode, 'list');
    assert.equal(list.props.details, undefined);

    // Details is the same paged list with larger rows.
    (toggle.props.onSelect as (view: string) => void)('details');
    await vue.nextTick();
    assert.equal(view.one((n) => n.type === 'books-list').props.details, true);
    (toggle.props.onSelect as (view: string) => void)('list');
    await vue.nextTick();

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

    assert.deepEqual(panelFilters(view).status, ['finished', 'none']);
    assert.equal(panelFilters(view).addedStart, '2026-01-01');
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

    assert.deepEqual(panelFilters(view), bookFilters.emptyBookFilters());
    assert.equal(chips(view), undefined);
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
    assert.equal(toggle.props.mode, 'bookshelf');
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

    const panel = view.one((n) => n.type === 'library-filters');
    (panel.props['onUpdate:title'] as (value: string) => void)('harbor');
    await vue.nextTick();
    assert.equal(entry.titleFilter, 'harbor');
  } finally {
    view.app.unmount();
  }
});

test('removing a chip clears only its own filter', async () => {
  const view = mountLibrary({
    persisted: { booksIndexFilters: persistedFilters },
  });
  try {
    await vue.nextTick();
    const row = view.one((n) => n.type === 'filter-chips');
    const genre = (row.props.chips as bookFilters.FilterChip[]).find(
      (chip) => chip.label === 'Genre',
    );
    (row.props.onRemove as (chip: unknown) => void)(genre);
    await vue.nextTick();
    assert.equal(
      view.one((n) => n.type === 'books-grid').props.endpoint,
      '/api/books?status=reading&addedStart=2026-01-01&physical=marked',
    );
  } finally {
    view.app.unmount();
  }
});
