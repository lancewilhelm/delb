import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import test from 'node:test';

const read = (path: string) =>
  readFileSync(new URL(path, import.meta.url), 'utf8');

test('the viewport height falls back to vh in every browser without dvh', () => {
  assert.match(
    read('./assets/css/main.css'),
    /\n:root \{[^}]*--viewport-height: 100vh;\s*\}\s*@supports \(height: 100dvh\) \{\s*:root \{\s*--viewport-height: 100dvh;/,
  );
});

test('the app shell and search dialogs use the shared viewport height', () => {
  const app = read('./app.vue');
  const dialog = read('./components/Search/DialogFrame.vue');

  assert.match(app, /class="app-viewport [^"]*h-\(--viewport-height\)/);
  assert.match(dialog, /max-h-\[calc\(var\(--viewport-height\)-2rem\)\]/);
  for (const source of [app, dialog]) {
    assert.doesNotMatch(source, /\[data-kindle\][^}]*(?:height|vh)/);
  }
});

test('no component uses a dynamic viewport unit directly', () => {
  const offenders = readdirSync(new URL('.', import.meta.url), {
    recursive: true,
    encoding: 'utf8',
  })
    .filter((path) => /\.(?:vue|css|ts)$/.test(path))
    .filter((path) => !/\.test\.ts$|^assets\/css\/main\.css$/.test(path))
    .filter((path) => /dv[hw]\b/.test(read(`./${path}`)));

  assert.deepEqual(offenders, []);
});
