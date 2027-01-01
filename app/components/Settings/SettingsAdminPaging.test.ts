import assert from 'node:assert/strict';
import test from 'node:test';
import * as vue from 'vue';
import {
  compileVueTestComponent,
  createVueTestHost,
  type VueTestNode,
} from '../../../review/vue-test-harness';
import { listAllUsers } from '../../utils/listAllUsers';
import * as roles from '../../utils/roles';
import * as tagRules from '../../utils/tagRules';

type Query = { limit: number; offset: number };

const slot = (_: unknown, { slots }: vue.SetupContext) => slots.default?.();

async function mount(
  name: string,
  props: Record<string, unknown>,
  api: {
    listUsers?: (options: { query: Query }) => Promise<unknown>;
    fetch?: (url: string, options?: { query: Query }) => Promise<unknown>;
  },
) {
  const component = (value: unknown) => ({ __esModule: true, default: value });
  const modules: Record<string, unknown> = {
    vue: { ...vue, vModelText: {}, vModelSelect: {} },
    '~/components/ui/UiCheckbox.vue': component(() => null),
    '~/components/ModalWindow.vue': component(() => null),
    '~/components/Settings/UI/SettingsUIGroup.vue': component(slot),
    '~/components/Settings/UI/SettingsUIToggle.vue': component(() => null),
    '~/components/Settings/SettingsAdminUserTagRules.vue': component(
      () => null,
    ),
    '~/composables/useAuth': {
      useAuth: () => ({
        admin: { listUsers: api.listUsers },
        user: vue.ref(null),
        isAdmin: vue.ref(true),
      }),
    },
    '~/composables/useConfirmDialog': {},
    '~/stores/globalSettings': {
      useGlobalSettingsStore: () => ({ settings: {} }),
    },
    '~/stores/toast': { useToastStore: () => ({}) },
    '~/utils/listAllUsers': { listAllUsers },
    '~/utils/logger': { logger: { error() {} } },
    '~/utils/roles': roles,
    '~/utils/tagRules': tagRules,
    '~/utils/apiFetch': { $fetch: api.fetch },
    '~/utils/responseError': { extractFetchErrorMessage: () => null },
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
  const host = createVueTestHost();
  const app = host.renderer.createApp(module.exports.default, props);
  app.component('Icon', () => null);
  app.mount(host.container);
  await new Promise((resolve) => setTimeout(resolve, 20));
  const textOf = (node: VueTestNode): string =>
    node.text + node.children.map(textOf).join('');
  return {
    count: (type: string) =>
      host.all().filter((node) => node.type === type).length,
    text: () => textOf(host.container),
  };
}

const accounts = Array.from({ length: 250 }, (_, i) => ({
  id: `u${i}`,
  name: `Reader ${i}`,
  email: `reader${i}@example.invalid`,
  role: 'editor',
  createdAt: '2026-01-01T00:00:00Z',
}));
const listUsers = async ({ query }: { query: Query }) => ({
  data: {
    users: accounts.slice(query.offset, query.offset + query.limit),
    total: accounts.length,
  },
  error: null,
});

test('the user settings list accounts from every page', async () => {
  const ui = await mount('./SettingsAdminUsers.vue', {}, { listUsers });
  assert.equal(ui.count('tr'), 251, 'a header and every account');
  assert.match(ui.text(), /reader249@example\.invalid/);
});

test('the dropbox settings offer accounts from every page', async () => {
  const ui = await mount('./SettingsAdminDropbox.vue', {}, { listUsers });
  assert.equal(ui.count('option'), 251, 'the owner and every account');
});

function tagServer(pages: number) {
  const offsets: number[] = [];
  return {
    offsets,
    fetch: async (url: string, options?: { query: Query }) => {
      if (url !== '/api/tags')
        return { data: { allowTags: [], blockTags: [] } };
      const { offset } = options!.query;
      offsets.push(offset);
      return {
        data: {
          tags: [{ id: `t${offset}`, name: `Tag ${offset}` }],
          hasMore: offsets.length < pages,
        },
      };
    },
  };
}

test('tag rules list tags past the fiftieth page', async () => {
  const api = tagServer(60);
  const ui = await mount(
    './SettingsAdminUserTagRules.vue',
    { userId: 'u1' },
    api,
  );
  assert.equal(ui.count('li'), 60);
  assert.equal(api.offsets.at(-1), 5900);
  assert.doesNotMatch(ui.text(), /could not list every tag/);
});

test('tag rules say when the list of tags is cut', async () => {
  const api = tagServer(Infinity);
  const ui = await mount(
    './SettingsAdminUserTagRules.vue',
    { userId: 'u1' },
    api,
  );
  assert.equal(api.offsets.length, 1000);
  assert.match(ui.text(), /could not list every tag/);
});
