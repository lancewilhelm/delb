import assert from 'node:assert/strict';
import * as vue from 'vue';
import { createVueTestHost } from './vue-test-harness.ts';

const StubLink = {
  props: ['to'],
  setup:
    (props, { slots }) =>
    () =>
      vue.h('a', { href: props.to }, slots.default?.()),
};
const StubNull = { render: () => null };
const StubTbrEditor = {
  props: ['bookId', 'rationale'],
  setup: (props) => () =>
    vue.h('div', {
      'data-editor-book': props.bookId,
      'data-editor-value': props.rationale,
    }),
};

export const emptyComponentModule = { __esModule: true, default: StubNull };

export function mountBookDetailFixture({
  compiledCode,
  fetch,
  props,
  globals,
  imports,
  host,
}) {
  const modules = {
    vue,
    'vue-router': { RouterLink: StubLink },
    '~/utils/apiFetch': { $fetch: fetch },
    '~/utils/descriptionHtml': { sanitizeDescriptionHtml: (value) => value },
    '~/composables/useHead': { useHead: globals.useHead ?? (() => undefined) },
    '~/stores/ui': { useUiStore: globals.useUiStore },
    '~/components/Books/TbrRationaleEditor.vue': {
      __esModule: true,
      default: StubTbrEditor,
    },
    ...imports,
  };
  const module = { exports: {} };
  new Function(
    'require',
    'module',
    'exports',
    '$fetch',
    ...Object.keys(globals),
    compiledCode,
  )(
    (name) => {
      if (Object.hasOwn(modules, name)) return modules[name];
      if (name.startsWith('~/components/')) return emptyComponentModule;
      throw new Error(`Unexpected require: ${name}`);
    },
    module,
    module.exports,
    fetch,
    ...Object.values(globals),
  );
  const { nodeProps, ...hostOptions } = host;
  const { renderer, container, all } = createVueTestHost({
    ...hostOptions,
    nodeProps: (type) => ({
      tagName: type.toUpperCase(),
      addEventListener() {},
      removeEventListener() {},
      focus() {},
      getRootNode() {
        return globalThis.document;
      },
      ...nodeProps?.(type),
    }),
  });
  const app = renderer.createApp(module.exports.default, props);
  app.component('NuxtLink', StubLink);
  for (const name of [
    'Icon',
    'AppHeader',
    'ViewSelectorDropdown',
    'BookCover',
    'ClientOnly',
  ])
    app.component(name, StubNull);
  app.component('BooksTbrRationaleEditor', StubTbrEditor);
  app.mount(container);

  const find = (predicate) => {
    const found = all().find(predicate);
    assert.ok(found, 'Expected rendered control');
    return found;
  };
  const text = () =>
    all()
      .map((el) => el.text)
      .join(' ');
  return { app, find, text };
}

export async function settle() {
  await new Promise(setImmediate);
  await vue.nextTick();
}
