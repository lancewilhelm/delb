import assert from 'node:assert/strict';
import test from 'node:test';
import * as vue from 'vue';
import {
  compileVueTestComponent,
  createVueTestHost,
  type VueTestNode,
} from '../../../review/vue-test-harness';

const code = compileVueTestComponent(
  new URL('./BookDescriptionEditor.vue', import.meta.url),
  'book-description-editor-toolbar-test',
);

function mountEditor() {
  const calls: string[] = [];
  const active = new Set<string>();
  const chain = new Proxy(
    {},
    {
      get(_target, name: string) {
        return (arg?: unknown) => {
          calls.push(
            arg === undefined ? name : `${name}:${JSON.stringify(arg)}`,
          );
          return chain;
        };
      },
    },
  );
  const fakeEditor = {
    isEmpty: true,
    getHTML: () => '',
    getAttributes: () => ({}),
    isActive: (name: string, attrs?: Record<string, unknown>) =>
      active.has(attrs ? `${name}:${JSON.stringify(attrs)}` : name),
    chain: () => chain,
    commands: { focus() {}, setContent() {} },
  };
  const modules: Record<string, unknown> = {
    vue,
    '@tiptap/extension-link': { configure: () => ({}) },
    '@tiptap/starter-kit': { configure: () => ({}) },
    '@tiptap/vue-3': {
      EditorContent: { render: () => null },
      useEditor: () => vue.shallowRef(fakeEditor),
    },
  };
  const module = { exports: {} as Record<string, unknown> };
  new Function('require', 'module', 'exports', code)(
    (name: string) => {
      if (Object.hasOwn(modules, name)) return modules[name];
      throw new Error(`Unexpected require: ${name}`);
    },
    module,
    module.exports,
  );
  const { renderer, container, all } = createVueTestHost();
  const app = renderer.createApp(module.exports.default as vue.Component, {
    modelValue: '',
  });
  app.directive('tooltip', (el: VueTestNode, binding) => {
    el.props['data-tooltip'] = binding.value;
  });
  app.component('Icon', {
    props: { name: String },
    setup: (props: { name: string }) => () => vue.h('i', { name: props.name }),
  });
  app.mount(container);
  return { app, all, calls, active };
}

function attrs(node: VueTestNode) {
  return Object.fromEntries(
    Object.entries(node.props).filter(
      ([, value]) => value !== undefined && typeof value !== 'function',
    ),
  );
}

function toolbarOutline(all: () => VueTestNode[]) {
  const groups = all().find(
    (node) => node.props.class === 'desc-toolbar-groups',
  )!;
  return groups.children
    .filter((node) => node.type !== '#text' && node.type !== '#comment')
    .map((node) =>
      node.props.class === 'desc-sep'
        ? `sep ${JSON.stringify(attrs(node))}`
        : {
            group: attrs(node),
            buttons: node.children
              .filter((child) => child.type === 'button')
              .map((button) => ({
                ...attrs(button),
                icon: attrs(button.children.find((c) => c.type === 'i')!),
              })),
          },
    );
}

function button(all: () => VueTestNode[], label: string) {
  const found = all().find(
    (node) => node.type === 'button' && node.props['aria-label'] === label,
  );
  assert.ok(found, `Expected ${label} button`);
  return found;
}

function tool(label: string, icon: string, pressed?: 'false') {
  return {
    'data-tooltip': label,
    type: 'button',
    class: 'desc-tool-btn',
    title: label,
    'aria-label': label,
    ...(pressed ? { 'aria-pressed': pressed } : {}),
    icon: { name: icon, class: 'text-sm', 'aria-hidden': 'true' },
  };
}

test('the description toolbar renders its groups and buttons in order', () => {
  const { app, all } = mountEditor();
  try {
    const sep = `sep ${JSON.stringify({ class: 'desc-sep', 'aria-hidden': 'true' })}`;
    const group = (label: string) => ({
      class: 'desc-toolbar-group',
      role: 'group',
      'aria-label': label,
    });
    assert.deepEqual(toolbarOutline(all), [
      {
        group: group('Text style'),
        buttons: [
          tool('Paragraph', 'lucide:pilcrow', 'false'),
          tool('Heading 2', 'lucide:heading-2', 'false'),
          tool('Heading 3', 'lucide:heading-3', 'false'),
        ],
      },
      sep,
      {
        group: group('Formatting'),
        buttons: [
          tool('Bold', 'lucide:bold', 'false'),
          tool('Italic', 'lucide:italic', 'false'),
        ],
      },
      sep,
      {
        group: group('Lists and quote'),
        buttons: [
          tool('Bullet list', 'lucide:list', 'false'),
          tool('Numbered list', 'lucide:list-ordered', 'false'),
          tool('Blockquote', 'lucide:quote', 'false'),
        ],
      },
      sep,
      {
        group: group('Links and reset'),
        buttons: [
          tool('Add or edit link', 'lucide:link', 'false'),
          tool('Remove link', 'lucide:unlink'),
          tool('Clear formatting', 'lucide:remove-formatting'),
        ],
      },
    ]);
  } finally {
    app.unmount();
  }
});

test('each toolbar button runs its editor command on mousedown', () => {
  const { app, all, calls } = mountEditor();
  const expected: Record<string, string[]> = {
    Paragraph: ['focus', 'setParagraph', 'run'],
    'Heading 2': ['focus', 'toggleHeading:{"level":2}', 'run'],
    'Heading 3': ['focus', 'toggleHeading:{"level":3}', 'run'],
    Bold: ['focus', 'toggleBold', 'run'],
    Italic: ['focus', 'toggleItalic', 'run'],
    'Bullet list': ['focus', 'toggleBulletList', 'run'],
    'Numbered list': ['focus', 'toggleOrderedList', 'run'],
    Blockquote: ['focus', 'toggleBlockquote', 'run'],
    'Remove link': ['focus', 'extendMarkRange:"link"', 'unsetLink', 'run'],
    'Clear formatting': ['focus', 'unsetAllMarks', 'clearNodes', 'run'],
  };
  try {
    for (const [label, commands] of Object.entries(expected)) {
      calls.length = 0;
      let prevented = false;
      const onMousedown = button(all, label).props.onMousedown as (
        event: unknown,
      ) => void;
      onMousedown({
        preventDefault() {
          prevented = true;
        },
      });
      assert.ok(prevented, `${label} prevents mousedown`);
      assert.deepEqual(calls, commands, label);
    }
  } finally {
    app.unmount();
  }
});

test('toolbar buttons show the active editor state', async () => {
  const { app, all, active } = mountEditor();
  try {
    active.add('bold');
    active.add('heading:{"level":3}');
    active.add('link');
    app._instance!.proxy!.$forceUpdate();
    await vue.nextTick();
    for (const label of ['Bold', 'Heading 3', 'Add or edit link']) {
      assert.equal(button(all, label).props.class, 'desc-tool-btn is-active');
      assert.equal(button(all, label).props['aria-pressed'], 'true');
    }
    assert.equal(button(all, 'Italic').props.class, 'desc-tool-btn');
    assert.equal(button(all, 'Heading 2').props['aria-pressed'], 'false');
    assert.equal(button(all, 'Remove link').props['aria-pressed'], undefined);
  } finally {
    app.unmount();
  }
});
