import assert from 'node:assert/strict';
import test from 'node:test';
import * as vue from 'vue';
import {
  compileVueTestComponent,
  createVueTestHost,
  type VueTestNode,
} from '../../../review/vue-test-harness';
import * as healthReport from '../../utils/healthReport';

type Body = { mode: string; cursor?: unknown };

const component = (value: unknown) => ({ __esModule: true, default: value });
const name = 'SettingsAdminLibrary.vue';

function mount(fetch: (url: string, options: { body: Body }) => unknown) {
  const modules: Record<string, unknown> = {
    vue,
    '~/components/Books/BookMergeModal.vue': component(() => null),
    '~/components/ui/UiCheckbox.vue': component(() => null),
    '~/components/Settings/UI/SettingsUIGroup.vue': component(
      (_: unknown, { slots }: vue.SetupContext) => slots.default?.(),
    ),
    '~/utils/apiFetch': { $fetch: fetch },
    '~/utils/responseError': {
      extractFetchErrorMessage: (err: Error) => err.message,
    },
    '~/utils/bulkConversionSummary': {},
    '~/utils/healthReport': healthReport,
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
  host.renderer.createApp(module.exports.default).mount(host.container);
  const textOf = (node: VueTestNode): string =>
    node.text + node.children.map(textOf).join('');
  const button = (label: string) =>
    host
      .all()
      .find((node) => node.type === 'button' && textOf(node).trim() === label);
  return {
    button,
    text: () => textOf(host.container).replace(/\s+/g, ' '),
    async click(label: string) {
      const target = button(label);
      assert.ok(target, `no ${label} button`);
      (target.props.onClick as () => void)();
      await new Promise((resolve) => setTimeout(resolve, 0));
    },
  };
}

const report = (checked: number, missing: string[]) => ({
  success: true,
  data: {
    mode: 'deep',
    startedAt: 's',
    finishedAt: 'f',
    overall: 'warn',
    incomplete: checked < 12400,
    nextCursor: checked < 12400 ? { files: checked } : null,
    results: [
      {
        id: 'book-files.missing-on-disk',
        name: 'Book files missing on disk',
        status: 'warn',
        message: '',
        meta: { checked, total: 12400, incomplete: checked < 12400 },
        sample: missing.map((id) => ({ id })),
      },
    ],
  },
});

test('Continue scan resumes from the cursor until the scan finishes', async () => {
  const bodies: Body[] = [];
  const replies = [
    report(5000, ['file-a']),
    new Error('offline'),
    report(10000, []),
    report(12400, ['file-b']),
    report(5000, []),
  ];
  const view = mount(async (_url, { body }) => {
    bodies.push(body);
    const reply = replies.shift();
    if (reply instanceof Error) throw reply;
    return reply;
  });

  await view.click('Run deep checks');
  const progress = (n: number) =>
    `Book files missing on disk: ${n.toLocaleString()} of ${(12400).toLocaleString()} checked`;
  assert.ok(view.text().includes(progress(5000)));

  // A failed pass keeps the report and its cursor, so it can be retried.
  await view.click('Continue scan');
  assert.match(view.text(), /offline/);
  await view.click('Continue scan');
  assert.ok(view.text().includes(progress(10000)));

  await view.click('Continue scan');
  assert.equal(view.button('Continue scan'), undefined);
  assert.match(view.text(), /file-a.*file-b/);

  await view.click('Run deep checks');
  assert.doesNotMatch(view.text(), /file-a/);
  assert.deepEqual(bodies, [
    { mode: 'deep' },
    { mode: 'deep', cursor: { files: 5000 } },
    { mode: 'deep', cursor: { files: 5000 } },
    { mode: 'deep', cursor: { files: 10000 } },
    { mode: 'deep' },
  ]);
});
