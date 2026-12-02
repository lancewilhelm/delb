import assert from 'node:assert/strict';
import test from 'node:test';
import {
  emptyComponentModule,
  mountBookDetailFixture,
  settle,
} from './book-detail-test-fixture.mjs';
import { compileVueTestComponent } from './vue-test-harness.ts';
const dateInput = await import('../app/utils/dateInput.ts');
const code = compileVueTestComponent(
  new URL('../app/components/Books/BookProgressHistory.vue', import.meta.url),
  'progress-test',
);
function mount(fetch, props, { compiledCode = code, globals = {} } = {}) {
  return mountBookDetailFixture({
    compiledCode,
    fetch,
    props,
    globals,
    imports: {
      '~/utils/dateInput': dateInput,
      '~/utils/dashboardCache': { clearDashboardCache: () => undefined },
      './BookProgressLog.vue': emptyComponentModule,
    },
    host: {
      nodeProps: () => ({ style: {} }),
      parentNode: (el) => el?.parent ?? null,
    },
  });
}

test('book progress renders latest, history, reloads, and reports failed requests', async () => {
  const previousWindow = globalThis.window;
  globalThis.window = { addEventListener() {}, removeEventListener() {} };
  let fail = false;
  const calls = [];
  const entry = {
    progressPercent: 25,
    pageNumber: 30,
    source: 'manual',
    occurredDate: '2026-11-17',
  };
  const view = mount(
    async (url) => {
      calls.push(url);
      if (fail) throw Error('network');
      return {
        data: {
          latest: entry,
          history: [{ id: 'one', ...entry }],
          hasMore: false,
        },
      };
    },
    { bookId: 'book/one', refreshKey: 0 },
  );
  try {
    await settle();
    assert.equal(calls[0], '/api/books/book%2Fone/progress');
    assert.match(
      view.text(),
      /Latest progress:.*25\s*%.*Page\s*30.*Nov 17.*Manually logged/,
    );
    assert.ok(
      view.find(
        (el) =>
          el.type === 'ol' && el.props['aria-label'] === 'Progress history',
      ),
    );
    fail = true;
    await view
      .find(
        (el) =>
          el.type === 'button' && el.props['aria-label'] === 'Refresh progress',
      )
      .props.onClick();
    await settle();
    assert.match(view.text(), /Could not load progress/);
    fail = false;
    await view
      .find((el) => el.type === 'button' && el.text.trim() === 'Retry')
      .props.onClick();
    await settle();
    assert.match(view.text(), /Latest progress:/);
  } finally {
    view.app.unmount();
    globalThis.window = previousWindow;
  }
});

test('a slower progress response cannot replace a newer refresh', async () => {
  const previousWindow = globalThis.window;
  let focus;
  globalThis.window = {
    addEventListener(_event, callback) {
      focus = callback;
    },
    removeEventListener() {},
  };
  const pending = [];
  const view = mount(() => new Promise((resolve) => pending.push(resolve)), {
    bookId: 'book',
    refreshKey: 0,
  });
  const result = (percent) => ({
    data: {
      latest: {
        progressPercent: percent,
        pageNumber: null,
        source: 'reader',
        occurredDate: '2026-11-17',
      },
      history: [],
      hasMore: false,
    },
  });
  try {
    focus();
    assert.equal(pending.length, 2);
    pending[1](result(65));
    await settle();
    pending[0](result(10));
    await settle();
    assert.match(view.text(), /65\s*%/);
    assert.doesNotMatch(view.text(), /10\s*%/);
  } finally {
    view.app.unmount();
    globalThis.window = previousWindow;
  }
});
