import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { transformSync } from 'esbuild';
import * as vue from 'vue';
import {
  compileVueTestComponent,
  createVueTestHost,
  type VueTestNode,
} from '../../../review/vue-test-harness';
import * as readerMarks from '../../utils/readerMarks';
import * as responseError from '../../utils/responseError';

type Call = { url: string; opts: Record<string, unknown> };
type Responder = (call: Call) => unknown;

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
  for (let i = 0; i < 4; i += 1) {
    await new Promise((resolve) => setImmediate(resolve));
    await vue.nextTick();
  }
}

async function mountEntries(
  file: 'BookNotes.vue' | 'BookQuotes.vue',
  initial: unknown,
  currentPage: number | null = null,
) {
  const calls: Call[] = [];
  const responders: Responder[] = [
    () => {
      if (initial instanceof Error) throw initial;
      return { data: initial };
    },
  ];
  const confirms: unknown[] = [];
  const modules: Record<string, unknown> = {
    vue,
    '~/utils/apiFetch': {
      $fetch: async (url: string, opts: Record<string, unknown> = {}) => {
        const call = { url, opts };
        calls.push(call);
        const responder = responders.shift();
        if (!responder) throw new Error(`Unexpected request: ${url}`);
        return responder(call);
      },
    },
    '~/utils/readerMarks': readerMarks,
    '~/utils/responseError': responseError,
    '~/composables/useConfirmDialog': {
      confirmDialog: async (options: unknown) => {
        confirms.push(options);
        return true;
      },
    },
  };
  const code = compileVueTestComponent(
    new URL(`./${file}`, import.meta.url),
    'reading-entries-test',
  );
  // Helper modules next to the component run against the same stubs.
  const evaluate = (source: string) => {
    const module = { exports: {} as Record<string, unknown> };
    new Function('require', 'module', 'exports', source)(
      load,
      module,
      module.exports,
    );
    return module.exports;
  };
  function load(name: string): unknown {
    const local = /^~\/components\/Books\/(\w+)$/.exec(name);
    if (local && !(name in modules)) {
      const path = new URL(`./${local[1]}.ts`, import.meta.url);
      modules[name] = evaluate(
        transformSync(readFileSync(path, 'utf8'), {
          loader: 'ts',
          format: 'cjs',
        }).code,
      );
    }
    if (!(name in modules)) throw new Error(`Unexpected import: ${name}`);
    return modules[name];
  }
  const module = evaluate(code) as { default: vue.Component };
  const { renderer, container, all } = createVueTestHost({
    nodeProps: () => ({
      focus() {},
      getRootNode: () => null,
      addEventListener() {},
      removeEventListener() {},
    }),
  });
  const app = renderer.createApp({
    render: () => vue.h(module.default, { bookId: 'b 1', currentPage }),
  });
  app.config.warnHandler = () => {};
  app.component('Icon', stubComponent('icon'));
  app.mount(container);
  await settle();

  const textOf = (node: VueTestNode): string =>
    node.type === '#comment'
      ? ''
      : [node.text, ...node.children.map(textOf)].join(' ');
  const button = (label: string, index = 0) => {
    const found = all().filter(
      (n) => n.type === 'button' && textOf(n).trim() === label,
    );
    assert.ok(found[index], `a "${label}" button`);
    return found[index]!;
  };
  const fire = async (node: VueTestNode, event: string, arg?: unknown) => {
    (node.props[event] as (e?: unknown) => void)(
      arg ?? { preventDefault() {} },
    );
    await settle();
  };
  const field = (type: string, index = 0) =>
    all().filter((n) => n.type === type)[index]!;
  const type = async (node: VueTestNode, value: unknown) => {
    await fire(node, 'onUpdate:modelValue', value);
  };
  const text = () => textOf(container).replace(/\s+/g, ' ').trim();
  return {
    app,
    calls,
    responders,
    confirms,
    button,
    fire,
    field,
    type,
    text,
    form: () => all().find((n) => n.type === 'form')!,
  };
}

const globals = globalThis as Record<string, unknown>;
globals.Document ??= class {};
globals.ShadowRoot ??= class {};

const stamp = '2026-01-02T12:00:00Z';

test('notes load, show page prefixes, and add with the current page', async () => {
  const view = await mountEntries(
    'BookNotes.vue',
    [{ id: 'n1', text: 'p. 41 — Big reveal', createdAt: stamp }],
    12,
  );
  assert.equal(view.calls[0]!.url, '/api/books/b%201/notes');
  assert.match(view.text(), /Notes 1/);
  assert.match(view.text(), /p\. 41 Big reveal/);

  await view.fire(view.button('Add note'), 'onClick');
  await view.type(view.field('textarea'), 'Second thought');
  view.responders.push(() => ({
    data: { id: 'n2', text: 'p. 12 — Second thought', createdAt: stamp },
  }));
  await view.fire(view.form(), 'onSubmit');
  assert.deepEqual(view.calls[1], {
    url: '/api/books/b%201/notes',
    opts: { method: 'POST', body: { text: 'p. 12 — Second thought' } },
  });
  assert.match(view.text(), /Notes 2/);
  assert.equal(view.text().includes('Save note'), false);
  view.app.unmount();
});

test('notes edit, report save errors, and delete after confirming', async () => {
  const view = await mountEntries('BookNotes.vue', [
    { id: 'n1', text: 'Old', createdAt: stamp },
  ]);
  await view.fire(view.button('Edit'), 'onClick');
  await view.type(view.field('textarea'), 'New');
  view.responders.push(() => {
    throw Object.assign(new Error('x'), { data: { message: 'Too long' } });
  });
  await view.fire(view.form(), 'onSubmit');
  assert.match(view.text(), /Too long/);

  view.responders.push(() => ({
    data: { id: 'n1', text: 'New', createdAt: stamp },
  }));
  await view.fire(view.form(), 'onSubmit');
  assert.deepEqual(view.calls[2], {
    url: '/api/books/b%201/notes/n1',
    opts: { method: 'PUT', body: { text: 'New' } },
  });
  assert.match(view.text(), /New/);
  assert.equal(view.text().includes('Too long'), false);

  view.responders.push(() => ({}));
  await view.fire(view.button('Delete'), 'onClick');
  assert.deepEqual(view.confirms, [
    {
      title: 'Delete note?',
      message: 'This note will be permanently removed from your reading notes.',
      confirmLabel: 'Delete note',
      tone: 'danger',
    },
  ]);
  assert.deepEqual(view.calls[3], {
    url: '/api/books/b%201/notes/n1',
    opts: { method: 'DELETE' },
  });
  assert.match(view.text(), /Notes are private to you/);
  view.app.unmount();
});

test('notes show delete failures', async () => {
  const view = await mountEntries('BookNotes.vue', [
    { id: 'n1', text: 'Kept', createdAt: stamp },
  ]);
  view.responders.push(() => {
    throw new Error('offline');
  });
  await view.fire(view.button('Delete'), 'onClick');
  assert.match(view.text(), /Could not delete the note\./);
  assert.match(view.text(), /Kept/);
  view.app.unmount();
});

test('quotes add and edit with a location', async () => {
  const view = await mountEntries(
    'BookQuotes.vue',
    [
      {
        id: 'q1',
        text: 'Line',
        location: 'Ch. 2',
        anchor: '',
        color: '',
        note: 'Why?',
        createdAt: stamp,
      },
    ],
    7,
  );
  assert.equal(view.calls[0]!.url, '/api/books/b%201/quotes');
  assert.match(view.text(), /Quotes 1/);
  assert.match(view.text(), /Line\s+Why\?\s+Ch\. 2/);

  await view.fire(view.button('Add quote'), 'onClick');
  await view.type(view.field('textarea'), 'Another');
  view.responders.push(() => {
    throw 'offline';
  });
  await view.fire(view.form(), 'onSubmit');
  assert.match(view.text(), /Could not save the quote\. Your draft is kept\./);
  view.responders.push(() => ({
    data: { id: 'q2', text: 'Another', location: 'p. 7', createdAt: stamp },
  }));
  await view.fire(view.form(), 'onSubmit');
  assert.deepEqual(view.calls[2]!.opts, {
    method: 'POST',
    body: { text: 'Another', location: 'p. 7' },
  });

  await view.fire(view.button('Edit'), 'onClick');
  await view.type(view.field('input'), 'Ch. 3');
  view.responders.push(() => ({
    data: { id: 'q1', text: 'Line', location: 'Ch. 3', createdAt: stamp },
  }));
  await view.fire(view.form(), 'onSubmit');
  assert.deepEqual(view.calls[3], {
    url: '/api/books/b%201/quotes/q1',
    opts: {
      method: 'PUT',
      body: { text: 'Line', location: 'Ch. 3', note: 'Why?' },
    },
  });
  assert.match(view.text(), /Quotes 2/);
  view.app.unmount();
});

test('a failed load shows the error and Retry reloads', async () => {
  for (const [file, message] of [
    ['BookNotes.vue', 'Could not load your notes. Try again.'],
    ['BookQuotes.vue', 'Could not load your quotes. Try again.'],
  ] as const) {
    const view = await mountEntries(file, new Error('offline'));
    assert.ok(view.text().includes(message));
    view.responders.push(() => ({ data: [] }));
    await view.fire(view.button('Retry'), 'onClick');
    assert.equal(view.text().includes(message), false);
    assert.equal(view.calls.length, 2);
    view.app.unmount();
  }
});
