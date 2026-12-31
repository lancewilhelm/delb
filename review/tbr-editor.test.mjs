import assert from 'node:assert/strict';
import test from 'node:test';
import { mountBookDetailFixture, settle } from './book-detail-test-fixture.mjs';
import { compileVueTestComponent } from './vue-test-harness.ts';

const code = compileVueTestComponent(
  new URL('../app/components/Books/TbrRationaleEditor.vue', import.meta.url),
  'tbr-component-test',
);

function mount(fetch, props, { compiledCode = code, globals = {} } = {}) {
  return mountBookDetailFixture({
    compiledCode,
    fetch,
    props,
    globals,
    imports: {
      '~/utils/bookPreviewCache': { primeBookPreviews: () => undefined },
    },
    host: {
      nextSibling: () => null,
    },
  });
}

test('the real rationale editor retains a failed draft, retries it, and cancels without saving', async () => {
  const previous = globalThis.document;
  const previousDocumentClass = globalThis.Document;
  globalThis.Document = class {
    activeElement = null;
  };
  globalThis.document = new globalThis.Document();
  let fail = true;
  const calls = [];
  const emitted = [];
  const view = mount(
    async (_url, options) => {
      calls.push(options.body.rationale);
      if (fail) throw Error('network unavailable');
      return { data: { rationale: options.body.rationale.trim() } };
    },
    {
      bookId: 'one',
      rationale: 'Original',
      onSaved: (value) => emitted.push(value),
    },
  );
  try {
    await settle();
    await view
      .find((el) => el.props['aria-label'] === 'Edit your TBR rationale')
      .props.onClick();
    await settle();
    view
      .find((el) => el.type === 'textarea')
      .props['onUpdate:modelValue']('Keep this draft');
    await view
      .find((el) => el.type === 'form')
      .props.onSubmit({ preventDefault() {} });
    await settle();
    assert.equal(
      view.find((el) => el.type === 'textarea').value,
      'Keep this draft',
    );
    assert.match(view.text(), /Your draft is kept/);
    assert.deepEqual(emitted, []);
    fail = false;
    await view
      .find((el) => el.type === 'form')
      .props.onSubmit({ preventDefault() {} });
    await settle();
    assert.deepEqual(calls, ['Keep this draft', 'Keep this draft']);
    assert.deepEqual(emitted, ['Keep this draft']);
    assert.match(view.text(), /Keep this draft/);
    await view
      .find((el) => el.props['aria-label'] === 'Edit your TBR rationale')
      .props.onClick();
    await settle();
    view
      .find((el) => el.type === 'textarea')
      .props['onUpdate:modelValue']('Discard this');
    view
      .find(
        (el) =>
          el.type === 'button' &&
          [el.text, ...el.children.map((child) => child.text)]
            .join(' ')
            .trim() === 'Cancel',
      )
      .props.onClick();
    await settle();
    assert.match(view.text(), /Keep this draft/);
    assert.equal(calls.length, 2);
  } finally {
    view.app.unmount();
    globalThis.document = previous;
    globalThis.Document = previousDocumentClass;
  }
});

test('book details load the saved rationale and offer retry after a failed read', async () => {
  let reads = 0;
  const view = mount(
    async () => {
      if (++reads === 1) throw Error('network unavailable');
      return { data: { rationale: 'Saved on the queue page' } };
    },
    { bookId: 'one' },
  );
  try {
    await settle();
    assert.match(view.text(), /Could not load/);
    await view
      .find(
        (el) =>
          el.type === 'button' &&
          [el.text, ...el.children.map((child) => child.text)]
            .join(' ')
            .trim() === 'Retry',
      )
      .props.onClick();
    await settle();
    assert.match(view.text(), /Saved on the queue page/);
    assert.equal(reads, 2);
  } finally {
    view.app.unmount();
  }
});
