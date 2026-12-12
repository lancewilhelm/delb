import assert from 'node:assert/strict';
import { test } from 'node:test';
import { effectScope, nextTick, ref } from 'vue';
import { useHead } from '~/composables/useHead';

globalThis.document = { title: '' } as Document;

// app.vue installs the title template once, before any page sets a title.
useHead({
  titleTemplate: (title: string | undefined) =>
    title ? `${title} | Delb` : 'Delb',
});

test('a static title is shown with the Delb suffix', () => {
  useHead({ title: 'Login' });
  assert.equal(document.title, 'Login | Delb');
});

test('an empty title shows Delb alone', () => {
  useHead({ title: '' });
  assert.equal(document.title, 'Delb');
  useHead({ title: () => undefined });
  assert.equal(document.title, 'Delb');
});

test('a getter title follows its source until its scope stops', async () => {
  const name = ref('Synthetic Book');
  const scope = effectScope();
  scope.run(() => useHead({ title: () => name.value }));
  assert.equal(document.title, 'Synthetic Book | Delb');

  name.value = 'Another Book';
  await nextTick();
  assert.equal(document.title, 'Another Book | Delb');

  scope.stop();
  name.value = 'Ignored';
  await nextTick();
  assert.equal(document.title, 'Another Book | Delb');
});

test('a ref title follows the ref', async () => {
  const name = ref('Shelves');
  const scope = effectScope();
  scope.run(() => useHead({ title: name }));
  assert.equal(document.title, 'Shelves | Delb');
  name.value = '';
  await nextTick();
  assert.equal(document.title, 'Delb');
  scope.stop();
});
