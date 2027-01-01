import assert from 'node:assert/strict';
import test from 'node:test';
import * as vue from 'vue';
import {
  compileVueTestComponent,
  createVueTestHost,
} from '../../../review/vue-test-harness';

const code = compileVueTestComponent(
  new URL('./BookshelfTruncatedNotice.vue', import.meta.url),
  'bookshelf-truncated-notice-test',
);

test('the notice gives both counts and links to All books and Shelves', () => {
  const modules: Record<string, unknown> = {
    vue,
    'vue-router': {
      RouterLink: vue.defineComponent({
        props: ['to'],
        setup:
          (props, { slots }) =>
          () =>
            vue.h('a', { href: props.to }, slots.default?.()),
      }),
    },
  };
  const loaded = { exports: {} as { default: vue.Component } };
  new Function('require', 'module', 'exports', code)(
    (name: string) => modules[name],
    loaded,
    loaded.exports,
  );
  let opened = 0;
  const { renderer, container, all } = createVueTestHost();
  const app = renderer.createApp(loaded.exports.default, {
    shown: 20000,
    total: 25310,
    onShowAll: () => opened++,
  });
  app.component('Icon', () => vue.h('icon'));
  app.mount(container);

  const text = all()
    .map((node) => node.text)
    .join('')
    .replace(/\s+/g, ' ');
  assert.match(text, /shows the first 20,000 of 25,310 books/);
  assert.equal(all().find((node) => node.type === 'a')?.props.href, '/shelves');
  const button = all().find((node) => node.type === 'button');
  (button?.props.onClick as () => void)();
  assert.equal(opened, 1);
  app.unmount();
});
