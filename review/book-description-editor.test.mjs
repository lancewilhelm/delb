import assert from 'node:assert/strict';
import test from 'node:test';
import Link from '@tiptap/extension-link';
import StarterKit from '@tiptap/starter-kit';
import { Editor } from '@tiptap/vue-3';
import { shallowRef } from 'vue';
import {
  emptyComponentModule,
  mountBookDetailFixture,
} from './book-detail-test-fixture.mjs';
import { compileVueTestComponent } from './vue-test-harness.ts';

const compiledCode = compileVueTestComponent(
  new URL('../app/components/Books/BookDescriptionEditor.vue', import.meta.url),
  'description-editor-test',
);

test('the description editor registers one link with its editing options', (t) => {
  const warnings = t.mock.method(console, 'warn', () => {});
  let editor;
  const view = mountBookDetailFixture({
    compiledCode,
    globals: {},
    host: {},
    imports: {
      '@tiptap/extension-link': Link,
      '@tiptap/starter-kit': StarterKit,
      '@tiptap/vue-3': {
        EditorContent: emptyComponentModule.default,
        useEditor({ extensions }) {
          editor = new Editor({
            element: null,
            content: { type: 'doc', content: [{ type: 'paragraph' }] },
            extensions,
          });
          return shallowRef(editor);
        },
      },
    },
  });
  try {
    const links = editor.extensionManager.extensions.filter(
      (extension) => extension.name === 'link',
    );
    assert.equal(links.length, 1);
    assert.equal(links[0].options.autolink, true);
    assert.equal(links[0].options.linkOnPaste, true);
    assert.equal(links[0].options.openOnClick, false);
    assert.ok(
      !warnings.mock.calls.some(({ arguments: args }) =>
        args.join(' ').includes('Duplicate extension names'),
      ),
    );
  } finally {
    view.app.unmount();
    editor.destroy();
  }
});
