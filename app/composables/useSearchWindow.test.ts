import assert from 'node:assert/strict';
import { test } from 'node:test';
import { nextTick, ref } from 'vue';
import type { SearchEntry } from '../utils/searchEntries';
import { useLibrarySearch, type SearchResponse } from './useLibrarySearch';
import { useSearchWindow } from './useSearchWindow';

const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

function response(titles: string[], authors: string[] = []): SearchResponse {
  const named = (names: string[]) => names.map((name) => ({ id: name, name }));
  return {
    data: {
      buckets: {
        books: titles.map((title) => ({
          id: title,
          title,
          subtitle: 'Someone',
        })),
        authors: named(authors),
        series: [],
        shelves: [],
        publishers: [],
        genres: [],
        tags: [],
      },
    },
  };
}

function setup({ delay = 60_000, canSearchLibrary = true } = {}) {
  const requests: {
    q: string;
    limit: number;
    signal: AbortSignal;
    resolve: (value: SearchResponse) => void;
    reject: () => void;
  }[] = [];
  const library = useLibrarySearch(
    (query, signal) =>
      new Promise((resolve, reject) => {
        requests.push({ ...query, signal, resolve, reject: () => reject() });
      }),
    delay,
  );
  const badges = ref(false);
  const size = ref(150);
  const visited: string[] = [];
  const commands: SearchEntry[] = [
    {
      id: 'page:/books',
      kind: 'page',
      name: 'Books',
      control: { type: 'link', to: '/books' },
    },
    {
      id: 'badges',
      kind: 'setting',
      name: 'Dusk badges',
      control: { type: 'toggle', model: badges },
    },
    {
      id: 'size',
      kind: 'setting',
      name: 'Cover size',
      control: { type: 'slider', model: size, min: 1, max: 9 },
    },
    {
      id: 'theme',
      kind: 'setting',
      name: 'Theme',
      control: {
        type: 'scope',
        scope: {
          id: 'themes',
          label: 'Theme',
          entries: () =>
            ['night', 'paper'].map((name) => ({
              id: name,
              kind: 'setting',
              name,
              control: { type: 'run', run: () => visited.push(name) },
              current: () => name === 'paper',
            })),
        },
      },
    },
  ];
  const view = useSearchWindow({
    library,
    canSearchLibrary: () => canSearchLibrary,
    commands: () => commands,
    options: () => [],
    reading: () => [],
    navigate: (to) => visited.push(to),
    close: () => visited.push('close'),
  });
  return { view, library, requests, visited, badges };
}

test('Enter waits for the library, and skips the typing delay', async () => {
  const { view, requests, visited, badges } = setup();
  view.query.value = 'dusk';
  assert.equal(view.current.value?.id, 'badges');
  assert.equal(requests.length, 0);
  view.enter();
  assert.equal(requests.length, 1);
  assert.equal(badges.value, false);
  requests[0]!.resolve(response(['Dusk']));
  await settle();
  assert.deepEqual(visited, ['close', '/books/Dusk']);
  assert.equal(badges.value, false);
});

test('typing again or a failed search drops a waiting Enter', async () => {
  const { view, library, requests, visited, badges } = setup();
  view.query.value = 'dus';
  view.enter();
  view.query.value = 'dusk';
  assert.equal(requests[0]!.signal.aborted, true);
  requests[0]!.resolve(response(['Dust']));
  await settle();
  assert.deepEqual(visited, []);
  view.enter();
  requests[1]!.reject();
  await settle();
  assert.equal(library.failed.value, true);
  assert.equal(badges.value, false);
  // The commands still work once the reader knows that the library did not.
  view.enter();
  assert.equal(badges.value, true);
});

test('a moved highlight stays on its entry and acts at once', async () => {
  const { view, library, requests, badges } = setup();
  view.query.value = 'dusk';
  view.move(1);
  view.move(-1);
  library.flush();
  requests[0]!.resolve(response(['Dusk', 'Dusk Road']));
  await settle();
  assert.equal(view.sections.value[0]?.entries[0]?.name, 'Dusk');
  assert.equal(view.current.value?.id, 'badges');
  view.enter();
  assert.equal(badges.value, true);
});

test('the last results stay until the next ones arrive', async () => {
  const { view, library, requests } = setup();
  view.query.value = 'du';
  library.flush();
  requests[0]!.resolve(response(['Dune Gardens', 'Dusk Road']));
  await settle();
  view.query.value = 'dus';
  assert.equal(library.pending.value, true);
  assert.deepEqual(
    view.sections.value.flatMap(({ entries }) => entries.map((e) => e.name)),
    ['Dusk Road', 'Dusk badges'],
  );
  view.query.value = '';
  assert.equal(library.pending.value, false);
  assert.equal(library.entries.value.length, 0);
});

test('scopes narrow the list and step back one at a time', async () => {
  const { view, library, requests, visited } = setup();
  view.query.value = '>';
  assert.equal(view.scope.value?.label, 'Commands');
  assert.equal(view.query.value, '');
  view.query.value = 'theme';
  assert.equal(library.pending.value, false);
  view.enter();
  assert.equal(view.scope.value?.label, 'Theme');
  assert.equal(view.query.value, '');
  // The list opens at the current choice.
  assert.equal(view.current.value?.id, 'paper');
  view.move(-1);
  view.enter();
  assert.deepEqual(visited, ['night']);
  assert.equal(view.stepBack(), true);
  assert.equal(view.scope.value?.label, 'Commands');
  assert.equal(view.stepBack(), true);
  assert.equal(view.scope.value, undefined);
  assert.equal(view.stepBack(), false);

  // "More books" keeps the query and asks for a longer list.
  view.query.value = 'dusk';
  library.flush();
  requests
    .at(-1)!
    .resolve(response([1, 2, 3, 4, 5, 6, 7].map((n) => `Dusk ${n}`)));
  await settle();
  const more = view.sections.value
    .flatMap(({ entries }) => entries)
    .find(({ name }) => name === 'More books');
  view.activate(more!);
  library.flush();
  assert.equal(view.query.value, 'dusk');
  assert.equal(requests.at(-1)!.limit, 50);
});

test('the preview follows books and closes on anything else', async () => {
  const { view, library, requests } = setup();
  view.query.value = 'dusk';
  library.flush();
  requests[0]!.resolve(response(['Dusk', 'Dusk Road'], ['Dusk Vale']));
  await settle();
  assert.equal(view.current.value?.kind, 'book');
  view.togglePreview();
  assert.equal(view.previewBook.value?.title, 'Dusk');
  view.move(1);
  await nextTick();
  assert.equal(view.previewBook.value?.title, 'Dusk Road');
  view.move(1);
  await nextTick();
  assert.equal(view.current.value?.kind, 'author');
  assert.equal(view.previewOpen.value, false);
  view.togglePreview();
  assert.equal(view.previewOpen.value, false);
  view.move(-1);
  await nextTick();
  assert.equal(view.previewOpen.value, false);
});

test('Escape closes the editor, and a guest never searches the library', () => {
  const { view, requests, library } = setup({ canSearchLibrary: false });
  view.query.value = 'cover size';
  assert.equal(library.pending.value, false);
  view.enter();
  assert.equal(view.editingId.value, 'size');
  assert.equal(view.stepBack(), true);
  assert.equal(view.editingId.value, null);
  assert.equal(requests.length, 0);
});

test('the preview steps between books only, and typing closes it', async () => {
  const { view, library, requests } = setup();
  view.query.value = 'dusk';
  library.flush();
  requests[0]!.resolve(response(['Dusk', 'Dusk Road'], ['Dusk Vale']));
  await settle();
  view.togglePreview();
  view.moveBook(-1);
  assert.equal(view.previewBook.value?.title, 'Dusk');
  view.moveBook(1);
  assert.equal(view.previewBook.value?.title, 'Dusk Road');
  view.moveBook(1);
  assert.equal(view.previewBook.value?.title, 'Dusk Road');
  view.query.value = 'dusk r';
  library.flush();
  assert.equal(view.previewOpen.value, false);
});
