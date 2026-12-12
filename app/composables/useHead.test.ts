import assert from 'node:assert/strict';
import { test } from 'node:test';
import { effectScope, nextTick, ref } from 'vue';
import { headElement, useHead } from '~/composables/useHead';

type FakeElement = { tagName: string; id: string };
const headChildren: FakeElement[] = [];
globalThis.document = {
  title: '',
  head: { appendChild: (el: FakeElement) => headChildren.push(el) },
  getElementById: (id: string) =>
    headChildren.find((el) => el.id === id) ?? null,
  createElement: (tagName: string) => ({ tagName, id: '' }),
} as unknown as Document;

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

test('headElement reuses an element that the boot script added', () => {
  const boot = { tagName: 'style', id: 'currentFontFamilyStyle' };
  headChildren.push(boot);
  assert.equal(headElement('style', 'currentFontFamilyStyle'), boot);
  assert.equal(headChildren.length, 1);

  const favicon = headElement('link', 'favicon');
  assert.deepEqual(favicon, { tagName: 'link', id: 'favicon' });
  assert.equal(headElement('link', 'favicon'), favicon);
  assert.equal(headChildren.length, 2);
});
