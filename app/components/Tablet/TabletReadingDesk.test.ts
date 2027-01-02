import assert from 'node:assert/strict';
import test from 'node:test';
import * as vue from 'vue';
import {
  compileVueTestComponent,
  createVueTestHost,
  type VueTestNode,
} from '../../../review/vue-test-harness';
import * as covers from '../../utils/covers';
import * as pageScrub from '../../utils/pageScrub';
import type { TabletBook, TabletReader } from '../../types/tablet';

const book = (id: string, extra: Partial<TabletBook> = {}): TabletBook => ({
  id,
  title: `Book ${id}`,
  authors: ['Wren Calloway'],
  pageCount: 300,
  hasCover: false,
  coverUpdatedAt: null,
  status: 'reading',
  progressPercent: 50,
  progressPage: 150,
  rating: null,
  tbrRank: null,
  coverColor: '#1f5d60',
  coverTextColor: '#f3e3bd',
  ...extra,
});
const reader = (extra: Partial<TabletReader> = {}): TabletReader => ({
  userId: 'u1',
  name: 'June',
  isSelf: true,
  canUpdate: true,
  reading: [book('a')],
  queue: [book('q', { status: 'to-be-read', tbrRank: 1 })],
  finishedCount: 0,
  ...extra,
});

type Fetch = (
  url: string,
  options: { query: Record<string, unknown> },
) => Promise<unknown>;

function mount(
  initial: Partial<{ readers: TabletReader[]; activeReaderId: string }> = {},
  fetch: Fetch = async () => ({ data: { items: [] } }),
) {
  const modules: Record<string, unknown> = {
    vue,
    '~/utils/apiFetch': { $fetch: fetch },
    '~/components/Tablet/TabletScanner.vue': {
      default: { render: () => null },
    },
    '~/utils/covers': covers,
    '~/utils/pageScrub': pageScrub,
  };
  const compile = (name: string) => {
    const module = { exports: {} as { default: vue.Component } };
    new Function(
      'require',
      'module',
      'exports',
      compileVueTestComponent(new URL(name, import.meta.url), name),
    )(
      (id: string) => {
        assert.ok(id in modules, `unexpected import ${id}`);
        return modules[id];
      },
      module,
      module.exports,
    );
    return module;
  };
  modules['~/components/Tablet/TabletPageSlider.vue'] = compile(
    './TabletPageSlider.vue',
  ).exports;
  const module = compile('./TabletReadingDesk.vue');
  const state = vue.reactive({
    readers: [reader()],
    activeReaderId: 'u1',
    savingBookId: null as string | null,
    ...initial,
  });
  const updates: Record<string, unknown>[] = [];
  const host = createVueTestHost();
  const app = host.renderer.createApp({
    render: () =>
      vue.h(module.exports.default, {
        ...state,
        onUpdateBook: (payload: Record<string, unknown>) =>
          updates.push(payload),
      }),
  });
  app.component('Icon', () => null);
  app.mount(host.container);

  const textOf = (node: VueTestNode): string =>
    node.text + node.children.map(textOf).join('');
  const button = (label: string) => {
    const found = host
      .all()
      .find(
        (node) =>
          node.type === 'button' &&
          (node.props['aria-label'] === label || textOf(node).trim() === label),
      );
    assert.ok(found, `no button ${label}`);
    return found;
  };
  return {
    state,
    updates,
    button,
    async click(label: string) {
      (button(label).props.onClick as () => void)();
      await vue.nextTick();
    },
    async rail(label: string) {
      const found = host
        .all()
        .find(
          (node) =>
            String(node.props.class).includes('desk-rail-btn') &&
            textOf(node).trim() === label,
        );
      (found!.props.onClick as () => void)();
      await new Promise((resolve) => setTimeout(resolve, 5));
    },
    async slide(value: number) {
      const range = host
        .all()
        .find((node) => node.type === 'input' && node.props.type === 'range');
      (range!.props.onInput as (e: unknown) => void)({ target: { value } });
      await vue.nextTick();
    },
    input: (type: string) =>
      host
        .all()
        .find((node) => node.type === 'input' && node.props.type === type),
    text: () => textOf(host.container),
    unmount: () => app.unmount(),
  };
}

test('a view-only reader has disabled controls and a notice', async () => {
  const ui = mount({ readers: [reader({ canUpdate: false })] });
  assert.match(ui.text(), /View only — June has not enabled updates/);
  for (const label of ['To be read', 'Finished'])
    assert.equal(ui.button(label).props.disabled, true, label);
  assert.equal(ui.input('range')!.props.disabled, true);
  await ui.click('Finished');
  await ui.slide(151);
  ui.unmount();
  assert.deepEqual(ui.updates, []);

  const finished = mount({
    readers: [
      reader({
        canUpdate: false,
        reading: [book('a', { status: 'finished' })],
      }),
    ],
  });
  assert.equal(finished.button('3 stars').props.disabled, true);
});

test('quick moves add up to one page update', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const ui = mount();
  await ui.slide(160);
  await ui.slide(170);
  await ui.slide(169);
  assert.match(ui.text(), /56%Page 169 of 300/);
  assert.deepEqual(ui.updates, []);
  t.mock.timers.tick(600);
  assert.deepEqual(ui.updates, [
    { userId: 'u1', bookId: 'a', progressPage: 169 },
  ]);
});

test('a book without a page count moves by percent within 0 to 100', async () => {
  const ui = mount({
    readers: [
      reader({
        reading: [
          book('a', {
            pageCount: null,
            progressPage: null,
            progressPercent: 95,
          }),
        ],
      }),
    ],
  });
  await ui.slide(105);
  ui.unmount();
  assert.deepEqual(ui.updates, [
    { userId: 'u1', bookId: 'a', progressPercent: 100 },
  ]);
});

test('a status change carries an unsent page, and finishing replaces it', async () => {
  const ui = mount();
  await ui.slide(160);
  await ui.click('To be read');
  assert.deepEqual(ui.updates, [
    { userId: 'u1', bookId: 'a', progressPage: 160, status: 'to-be-read' },
  ]);

  const other = mount();
  await other.slide(160);
  await other.click('Finished');
  other.unmount();
  assert.deepEqual(other.updates, [
    { userId: 'u1', bookId: 'a', status: 'finished' },
  ]);
});

test('a finished book stays open so that it can be rated', async () => {
  const ui = mount();
  await ui.click('Finished');
  ui.state.readers = [reader({ reading: [book('b')] })];
  await vue.nextTick();
  await ui.click('4 stars');
  assert.equal(ui.button('4 stars').props['aria-pressed'], true);
  await ui.click('4 stars');
  assert.deepEqual(ui.updates.slice(1), [
    { userId: 'u1', bookId: 'a', rating: 8 },
    { userId: 'u1', bookId: 'a', rating: 0 },
  ]);
});

test('a refused change returns to the saved values', async () => {
  const ui = mount();
  await ui.click('Finished');
  ui.state.savingBookId = 'a';
  await vue.nextTick();
  assert.equal(ui.button('Finished').props['aria-pressed'], true);
  ui.state.savingBookId = null;
  await vue.nextTick();
  assert.equal(ui.button('Finished').props['aria-pressed'], false);
});

test('changing the reader saves a waiting page for the first reader', async () => {
  const ui = mount({
    readers: [
      reader(),
      reader({ userId: 'u2', name: 'Ada', reading: [book('z')] }),
    ],
  });
  await ui.slide(151);
  ui.state.activeReaderId = 'u2';
  await vue.nextTick();
  assert.deepEqual(ui.updates, [
    { userId: 'u1', bookId: 'a', progressPage: 151 },
  ]);
  assert.match(ui.text(), /Book z/);
});

test('Books loads for the reader, ignores old answers, and opens a book', async () => {
  const answers: ((value: unknown) => void)[] = [];
  const queries: Record<string, unknown>[] = [];
  const ui = mount(
    { readers: [reader(), reader({ userId: 'u2', name: 'Ada' })] },
    (url, { query }) => {
      assert.equal(url, '/api/tablet/books');
      queries.push(query);
      return new Promise((resolve) => answers.push(resolve));
    },
  );
  await ui.rail('Books');
  ui.state.activeReaderId = 'u2';
  await vue.nextTick();
  answers[1]!({ data: { items: [book('new', { status: '' })] } });
  answers[0]!({ data: { items: [book('old')] } });
  await new Promise((resolve) => setTimeout(resolve, 5));
  assert.deepEqual(queries, [
    { readerId: 'u1', limit: 60 },
    { readerId: 'u2', limit: 60 },
  ]);
  assert.doesNotMatch(ui.text(), /Book old/);
  await ui.click('Book new, Wren Calloway');
  await ui.click('To be read');
  assert.deepEqual(ui.updates, [
    { userId: 'u2', bookId: 'new', status: 'to-be-read' },
  ]);
});

test('Find waits for typing to stop and reports a failure', async (t) => {
  const queries: unknown[] = [];
  const ui = mount({}, async (_url, { query }) => {
    queries.push(query.q);
    throw new Error('offline');
  });
  await ui.rail('Find');
  assert.deepEqual(queries, []);
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const onInput = ui.input('search')!.props.onInput as (e: unknown) => void;
  onInput({ target: { value: 'sa' } });
  onInput({ target: { value: 'salt ' } });
  t.mock.timers.tick(300);
  await vue.nextTick();
  await vue.nextTick();
  await vue.nextTick();
  assert.deepEqual(queries, ['salt']);
  assert.match(ui.text(), /Could not load books/);
});
