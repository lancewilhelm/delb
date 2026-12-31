import assert from 'node:assert/strict';
import test from 'node:test';
import * as vue from 'vue';
import {
  compileVueTestComponent,
  createVueTestHost,
  type VueTestNode,
} from '../../../../review/vue-test-harness';

type Row = { id: string; title: string; status: string; isbn?: string };

function mount(name: string, props: Record<string, unknown> = {}) {
  const calls: unknown[][] = [];
  const paths: string[] = [];
  const keys: Array<(event: Record<string, unknown>) => void> = [];
  let addError: string | null = null;
  const store = vue.reactive({
    scans: [] as Row[],
    manual: [] as Row[],
    resolvingScan: null as string | null,
    scan: (isbn: string) => calls.push(['scan', isbn]),
    remove: (row: Row) => calls.push(['remove', row.id]),
    addManually: async (book: unknown) => {
      calls.push(['addManually', book]);
      return addError;
    },
  });
  const uiStore = vue.reactive({
    addBookSeriesSlot: null as { seriesName: string; number: number } | null,
  });
  // Shows the review slot, as the real row does while it is reviewed.
  const row = vue.defineComponent({
    props: ['row', 'reviewing'],
    emits: ['review'],
    setup:
      (rowProps, { slots, emit }) =>
      () =>
        vue.h(
          'li',
          { review: () => emit('review') },
          rowProps.reviewing ? slots.review?.() : [],
        ),
  });
  const modules: Record<string, unknown> = {
    vue: { ...vue, vModelText: {}, vShow: {} },
    '@vueuse/core': {
      useEventListener: (_: unknown, _name: string, listener: never) =>
        keys.push(listener),
    },
    './AddBooksCamera.vue': { __esModule: true, default: () => null },
    './AddBookRow.vue': { __esModule: true, default: row },
    '~/components/ui/UiCheckbox.vue': {
      __esModule: true,
      default: (_: unknown, { attrs }: vue.SetupContext) =>
        vue.h('checkbox', attrs),
    },
    '~/composables/useIsMobileDevice': {
      useIsMobileDevice: () => vue.ref(false),
    },
    '~/stores/addBooks': { useAddBooksStore: () => store },
    '~/stores/ui': { useUiStore: () => uiStore },
    '~/utils/navigation': { navigateTo: (path: string) => paths.push(path) },
  };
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
  let focused: string | null = null;
  const host = createVueTestHost({
    nodeProps: () => ({
      focus(this: VueTestNode) {
        focused = this.type;
      },
    }),
  });
  const instance = vue.ref();
  const emitted: unknown[][] = [];
  const globals = globalThis as { window?: unknown };
  globals.window ??= globalThis;
  const app = host.renderer.createApp({
    render: () =>
      vue.h(module.exports.default, {
        ...props,
        ref: instance,
        onContinueIn: (...args: unknown[]) => emitted.push(args),
        onClose: () => emitted.push(['close']),
      }),
  });
  app.component('Icon', () => null);
  app.mount(host.container);

  const textOf = (node: VueTestNode): string =>
    node.text + node.children.map(textOf).join('');
  const find = (type: string, match: (node: VueTestNode) => boolean) => {
    const node = host.all().find((n) => n.type === type && match(n));
    assert.ok(node, `no ${type}`);
    return node;
  };
  const inputs = () => host.all().filter((node) => node.type === 'input');
  return {
    store,
    uiStore,
    calls,
    paths,
    keys,
    emitted,
    instance,
    inputs,
    focused: () => focused,
    failWith: (message: string) => (addError = message),
    alert: () =>
      host
        .all()
        .filter((node) => node.props.role === 'alert')
        .map(textOf)
        .join(''),
    type(index: number, value: string) {
      (inputs()[index]!.props['onUpdate:modelValue'] as (v: string) => void)(
        value,
      );
    },
    async submit() {
      const form = find('form', () => true);
      await (form.props.onSubmit as (event: unknown) => unknown)({
        preventDefault() {},
      });
      await vue.nextTick();
    },
    async press(label: string) {
      const button = find('button', (node) => textOf(node).trim() === label);
      (button.props.onClick as () => void)();
      await vue.nextTick();
    },
    async review() {
      (find('li', () => true).props.review as () => void)();
      await vue.nextTick();
    },
  };
}

test('scanning clears the field for the next book', async () => {
  const ui = mount('./AddBooksScan.vue', { active: true });
  for (const isbn of ['9780000000019', '9780000000026']) {
    ui.type(0, isbn);
    await ui.submit();
  }
  ui.type(0, '');
  await ui.submit();
  assert.deepEqual(ui.calls, [
    ['scan', '9780000000019'],
    ['scan', '9780000000026'],
    ['scan', ''],
  ]);
});

test('a digit typed elsewhere returns to the ISBN field, only on the Scan tab', () => {
  const key = (extra = {}) => ({ key: '9', target: {}, ...extra });
  const hidden = mount('./AddBooksScan.vue', { active: false });
  hidden.keys[0]!(key());
  assert.equal(hidden.focused(), null);

  const ui = mount('./AddBooksScan.vue', { active: true });
  ui.keys[0]!(key({ key: 'Enter' }));
  ui.keys[0]!(key({ ctrlKey: true }));
  assert.equal(ui.focused(), null);
  ui.keys[0]!(key());
  assert.equal(ui.focused(), 'input');
});

test('an ISBN that no provider has continues in Search or Manual', async () => {
  const ui = mount('./AddBooksScan.vue', { active: true });
  ui.store.scans = [
    { id: 'r', title: 'ISBN 123', isbn: '123', status: 'notFound' },
  ];
  await vue.nextTick();
  await ui.review();
  await ui.press('Enter details');
  await ui.review();
  await ui.press('Search by title');
  assert.equal(ui.store.resolvingScan, 'r');
  assert.deepEqual(ui.emitted, [
    ['manual', '123'],
    ['search', '123'],
  ]);
});

test('manual entry checks the form, then clears it for the next book', async () => {
  const ui = mount('./AddBooksManual.vue');
  await ui.submit();
  assert.equal(ui.alert(), 'Enter a title and an author.');
  ui.type(0, ' Letters ');
  ui.type(1, 'Hana Brook, , Ivo Lind');
  ui.type(3, 'two');
  await ui.submit();
  assert.equal(ui.alert(), 'Enter the series number as a number.');
  assert.equal(ui.calls.length, 0);
  ui.type(3, '2,5');

  ui.failWith('Editors only');
  await ui.submit();
  assert.equal(ui.alert(), 'Editors only');
  await ui.press('More fields');
  assert.equal(
    ui.paths[0],
    '/books/new?title=Letters&author=Hana+Brook%2C+Ivo+Lind&number=2%2C5',
    'a failed add keeps what was typed',
  );

  assert.deepEqual(ui.calls[0], [
    'addManually',
    {
      title: 'Letters',
      authors: ['Hana Brook', 'Ivo Lind'],
      series: '',
      seriesIndex: 2.5,
      isbn: '',
      physical: false,
    },
  ]);
});

test('manual entry starts from a series gap or from a scanned ISBN', async () => {
  const ui = mount('./AddBooksManual.vue');
  ui.uiStore.addBookSeriesSlot = { seriesName: 'Example', number: 3 };
  ui.instance.value.reset();
  await ui.press('More fields');
  ui.uiStore.addBookSeriesSlot = null;
  ui.instance.value.startPhysical('123');
  await ui.press('More fields');
  assert.deepEqual(ui.paths, [
    '/books/new?series=Example&number=3',
    '/books/new?isbn=123&physical=1',
  ]);
});
