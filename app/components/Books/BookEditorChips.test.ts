import assert from 'node:assert/strict';
import test from 'node:test';
import * as vue from 'vue';
import {
  compileVueTestComponent,
  createVueTestHost,
  type VueTestNode,
} from '../../../review/vue-test-harness';
import * as bookEditorDirty from '../../utils/bookEditorDirty';
import * as bookMetadata from '../../utils/bookMetadata';
import * as responseError from '../../utils/responseError';
import * as verticalText from '../../utils/verticalText';
import * as suggestions from '../../composables/useBookEditorSuggestions';

const code = compileVueTestComponent(
  new URL('./BookEditor.vue', import.meta.url),
  'book-editor-chips-test',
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

type Request = { url: string; method: string; body: unknown };

async function mountCreateEditor() {
  const requests: Request[] = [];
  const globals = globalThis as Record<string, unknown>;
  globals.window ??= { addEventListener() {}, removeEventListener() {} };
  // v-model on native inputs checks focus through these DOM globals.
  globals.Document ??= class {};
  globals.ShadowRoot ??= class {};
  globals.fetch = async (url: string, init?: RequestInit) => {
    requests.push({
      url,
      method: init?.method ?? 'GET',
      body: init?.body ? JSON.parse(String(init.body)) : null,
    });
    const created = init?.method === 'POST' && url === '/api/books';
    return {
      ok: created,
      status: created ? 200 : 404,
      text: async () => '',
      json: async () => ({ success: true, data: { book: { id: 'b1' } } }),
    };
  };

  const modules: Record<string, unknown> = {
    vue,
    'vue-router': {
      useRouter: () => ({
        currentRoute: { value: { query: {} } },
        replace() {},
      }),
      onBeforeRouteLeave() {},
      onBeforeRouteUpdate() {},
    },
    '~/stores/globalSettings': {
      useGlobalSettingsStore: () => ({
        settings: { metadataProvider: 'googleBooks' },
        pullLatest: async () => {},
      }),
    },
    '~/stores/userSettings': {
      useUserSettingsStore: () => ({ activeSettings: { coverStyle: {} } }),
    },
    '~/utils/apiFetch': { $fetch: async () => ({}) },
    '~/utils/covers': { buildSavedBookCoverUrl: () => null },
    '~/utils/bookPreviewCache': { invalidateBookDetail() {} },
    '~/utils/dashboardCache': { clearDashboardCache() {} },
    '~/utils/navigation': { navigateBackOrReplace() {} },
    '~/utils/bookEditorDirty': bookEditorDirty,
    '~/utils/bookMetadata': bookMetadata,
    '~/utils/bookMetadataClient': { fetchGoogleBooksItems: async () => [] },
    '~/utils/responseError': responseError,
    '~/utils/verticalText': verticalText,
    '~/composables/useBookEditorSuggestions': suggestions,
    '~/components/ui/UiCombobox.vue': stubModule('ui-combobox'),
    '~/components/ui/UiDropdownMenu.vue': stubModule('ui-dropdown-menu'),
    '~/components/ui/UiChip.vue': stubModule('ui-chip'),
    '~/components/AppHeader.vue': stubModule('app-header'),
    '~/components/BookCover.vue': stubModule('book-cover'),
    '~/components/BookMetadataSearchModal.vue': stubModule('metadata-modal'),
    '~/components/ModalWindow.vue': stubModule('modal-window'),
    '~/components/AppViewBar.vue': stubModule('app-view-bar'),
    '~/components/Books/BookDescriptionEditor.vue': stubModule('description'),
    '~/components/Books/BookEditorNameField.vue': stubModule('name-field'),
    '~/components/Books/SpineArtworkEditor.vue': stubModule('spine-editor'),
  };

  const module = { exports: {} as { default: vue.Component } };
  new Function('require', 'module', 'exports', code)(
    (name: string) => {
      if (!(name in modules)) {
        throw new Error(`Unexpected import in BookEditor test: ${name}`);
      }
      return modules[name];
    },
    module,
    module.exports,
  );

  const { renderer, container, all } = createVueTestHost({
    nodeProps: () => ({
      style: {},
      getRootNode: () => null,
      addEventListener() {},
      removeEventListener() {},
    }),
  });
  const app = renderer.createApp({
    render: () => vue.h(module.exports.default, { mode: 'create' }),
  });
  app.config.warnHandler = () => {};
  app.component('Icon', stubComponent('icon'));
  app.directive('tooltip', {});
  app.mount(container);
  await settle();

  const find = (predicate: (node: VueTestNode) => boolean) =>
    all().filter(predicate);
  const one = (predicate: (node: VueTestNode) => boolean) => {
    const found = find(predicate);
    assert.equal(found.length, 1);
    return found[0]!;
  };
  const combobox = (label: string) =>
    one((n) => n.type === 'ui-combobox' && n.props['aria-label'] === label);
  const emit = async (node: VueTestNode, event: string, ...args: unknown[]) => {
    (node.props[event] as (...a: unknown[]) => void)(...args);
    await settle();
  };
  const chips = (label: string) => {
    const field = combobox(label).parent!;
    return find((n) => n.type === 'ui-chip' && isInside(n, field)).map(
      (n) => n.props.label,
    );
  };
  return { app, requests, find, one, combobox, emit, chips };
}

function isInside(node: VueTestNode, ancestor: VueTestNode) {
  for (let p = node.parent; p; p = p.parent) if (p === ancestor) return true;
  return false;
}

async function settle() {
  for (let i = 0; i < 3; i += 1) await vue.nextTick();
}

test('author chips commit on comma and Enter, ignoring duplicates', async () => {
  const view = await mountCreateEditor();
  const authors = view.combobox('Add an author');

  await view.emit(authors, 'onUpdate:modelValue', 'Ann Leckie, Bo Mann');
  assert.deepEqual(view.chips('Add an author'), ['Ann Leckie']);
  assert.equal(view.combobox('Add an author').props.modelValue, 'Bo Mann');

  await view.emit(authors, 'onUpdate:modelValue', 'Bo   Mann, ann leckie,');
  assert.deepEqual(view.chips('Add an author'), ['Ann Leckie', 'Bo Mann']);
  assert.equal(view.combobox('Add an author').props.modelValue, '');

  await view.emit(authors, 'onUpdate:modelValue', 'Cy Dunn');
  await view.emit(authors, 'onSubmit');
  assert.deepEqual(view.chips('Add an author'), [
    'Ann Leckie',
    'Bo Mann',
    'Cy Dunn',
  ]);
  assert.equal(view.combobox('Add an author').props.modelValue, '');
  view.app.unmount();
});

test('selecting a suggestion adds it once and clears the input', async () => {
  const view = await mountCreateEditor();
  const authors = view.combobox('Add an author');

  await view.emit(authors, 'onUpdate:modelValue', 'De');
  await view.emit(authors, 'onSelect', { id: 'a1', name: ' Dee   Ray ' });
  await view.emit(authors, 'onSelect', { id: 'a1', name: 'Other name' });
  await view.emit(authors, 'onSelect', { id: 'a2', name: 'dee ray' });
  assert.deepEqual(view.chips('Add an author'), ['Dee Ray']);
  assert.equal(view.combobox('Add an author').props.modelValue, '');
  view.app.unmount();
});

test('genre chips commit and remove like author chips', async () => {
  const view = await mountCreateEditor();
  const genres = view.combobox('Genres');

  await view.emit(genres, 'onUpdate:modelValue', 'Fantasy, Horror,');
  assert.deepEqual(view.chips('Genres'), ['Fantasy', 'Horror']);
  const fantasy = view.one(
    (n) => n.type === 'ui-chip' && n.props.label === 'Fantasy',
  );
  await view.emit(fantasy, 'onRemove');
  assert.deepEqual(view.chips('Genres'), ['Horror']);
  view.app.unmount();
});

test('reset restores the saved authors', async () => {
  const view = await mountCreateEditor();
  const authors = view.combobox('Add an author');

  await view.emit(authors, 'onUpdate:modelValue', 'Ann,');
  const reset = view.one(
    (n) => n.type === 'icon' && n.props.name === 'ri:reset-left-line',
  );
  await view.emit(reset, 'onClick');
  assert.deepEqual(view.chips('Add an author'), []);
  assert.equal(
    view.find((n) => n.type === 'icon' && n.props.name === 'ri:reset-left-line')
      .length,
    0,
  );
  view.app.unmount();
});

test('create sends ordered authors and pending chip input', async () => {
  const view = await mountCreateEditor();
  const title = view.one(
    (n) => n.type === 'input' && n.props['aria-label'] === 'Title',
  );
  await view.emit(title, 'onUpdate:modelValue', 'A Book');
  await view.emit(
    view.combobox('Add an author'),
    'onUpdate:modelValue',
    'A, B,',
  );
  const moveB = view.one(
    (n) => n.type === 'button' && n.props['aria-label'] === 'Move B earlier',
  );
  await view.emit(moveB, 'onClick');
  await view.emit(view.combobox('Tags'), 'onUpdate:modelValue', 'cozy');
  await view.emit(view.combobox('Genres'), 'onUpdate:modelValue', 'SF, sf,');

  const createButton = view.one(
    (n) =>
      n.type === 'button' &&
      n.children.some((c) => c.type === 'span' && c.text === 'Create'),
  );
  await view.emit(createButton, 'onClick');
  const post = view.requests.find((r) => r.method === 'POST');
  assert.ok(post);
  const body = post.body as Record<string, unknown>;
  assert.deepEqual(body.authors, ['B', 'A']);
  assert.deepEqual(body.tags, ['cozy']);
  assert.deepEqual(body.genres, ['SF']);
  assert.equal(body.title, 'A Book');
  view.app.unmount();
});

test('text fields show a reset control only while changed', async () => {
  const view = await mountCreateEditor();
  const resets = () =>
    view.find(
      (n) => n.type === 'icon' && n.props.name === 'ri:reset-left-line',
    );
  const input = (placeholder: string) =>
    view.one((n) => n.type === 'input' && n.props.placeholder === placeholder);

  await view.emit(input('Title'), 'onUpdate:modelValue', 'Draft');
  await view.emit(input('e.g. en'), 'onUpdate:modelValue', 'en');
  await view.emit(input('e.g. 465'), 'onInput', { target: { value: '12a3' } });
  assert.equal(input('e.g. 465').props.value, '123');
  assert.equal(resets().length, 3);

  for (const reset of resets()) await view.emit(reset, 'onClick');
  assert.equal(resets().length, 0);
  assert.equal(input('e.g. 465').props.value, '');
  view.app.unmount();
});
