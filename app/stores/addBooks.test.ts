import assert from 'node:assert/strict';
import test from 'node:test';
import { createPinia, setActivePinia } from 'pinia';
import { useAddBooksStore } from '~/stores/addBooks';
import { useAddedBooksStore } from '~/stores/addedBooks';
import { useUiStore } from '~/stores/ui';
import { statusText } from '~/utils/addBookRows';

type Call = { url: string; method: string; body: unknown };
type Answer = { status?: number; body?: unknown };
type Handler = (call: Call) => Answer | Promise<Answer>;

/** Serves both fetch and XMLHttpRequest, which uploads use for progress. */
function setup(t: test.TestContext, handler: Handler) {
  const calls: Call[] = [];
  const answer = async (call: Call) => {
    calls.push(call);
    const { status = 200, body = { success: true } } = await handler(call);
    return { status, text: JSON.stringify(body) };
  };
  const { fetch: realFetch } = globalThis;
  const globals = globalThis as { XMLHttpRequest?: unknown };
  const realXhr = globals.XMLHttpRequest;
  globalThis.fetch = async (input, init) => {
    const { status, text } = await answer({
      url: String(input),
      method: init?.method ?? 'GET',
      body: init?.body ? JSON.parse(String(init.body)) : undefined,
    });
    return new Response(text, {
      status,
      headers: { 'content-type': 'application/json' },
    });
  };
  globals.XMLHttpRequest = class {
    status = 0;
    responseText = '';
    upload = new EventTarget();
    private events = new EventTarget();
    private url = '';
    open(_method: string, url: string) {
      this.url = url;
    }
    setRequestHeader() {}
    addEventListener(name: string, listener: () => void) {
      this.events.addEventListener(name, listener);
    }
    async send(form: FormData) {
      this.upload.dispatchEvent(
        Object.assign(new Event('progress'), {
          lengthComputable: true,
          loaded: 1,
          total: 2,
        }),
      );
      const { status, text } = await answer({
        url: this.url,
        method: 'POST',
        body: Object.fromEntries(
          [...form].map(([key, value]) => [
            key,
            typeof value === 'string' ? value : value.name,
          ]),
        ),
      });
      this.status = status;
      this.responseText = text;
      this.events.dispatchEvent(new Event('load'));
    }
  };
  setActivePinia(createPinia());
  const added = useAddedBooksStore();
  t.after(() => {
    globalThis.fetch = realFetch;
    globals.XMLHttpRequest = realXhr;
    added.dismissToast();
  });
  const ui = useUiStore();
  ui.setAddBookModalVisible(true);
  return { store: useAddBooksStore(), ui, added, calls };
}

async function settle() {
  for (let i = 0; i < 40; i += 1)
    await new Promise((resolve) => setImmediate(resolve));
}

const book = (id: string, title: string, hasPhysicalCopy = false) => ({
  id,
  title,
  coverImagePath: null,
  authorNames: ['Tess Arden'],
  hasPhysicalCopy,
});
const uploaded = (id: string) => ({
  body: {
    data: { results: [{ success: true, book: { id, title: `Title ${id}` } }] },
  },
});
const file = (name: string) => new File(['x'], name);

test('scans queue without waiting and are looked up one at a time in order', async (t) => {
  const release: Array<() => void> = [];
  const { store, calls } = setup(t, async ({ body }) => {
    await new Promise<void>((resolve) => release.push(resolve));
    const { isbn } = body as { isbn: string };
    return {
      body: { data: { outcome: 'added', isbn, book: book(isbn, isbn, true) } },
    };
  });
  store.scan('111');
  store.scan('222');
  store.scan('222');
  store.scan(' ');
  await settle();
  assert.deepEqual(
    store.scans.map((row) => [row.isbn, row.status]),
    [
      ['222', 'waiting'],
      ['111', 'looking'],
    ],
  );
  release.shift()!();
  await settle();
  release.shift()!();
  await settle();
  assert.deepEqual(
    calls.map((call) => call.body),
    [{ isbn: '111' }, { isbn: '222' }],
  );
  assert.ok(store.scans.every((row) => row.status === 'added'));
});

test('each scan outcome keeps its own state, and only a failure can retry', async (t) => {
  let down = true;
  const { store } = setup(t, ({ body }) => {
    const { isbn } = body as { isbn: string };
    if (isbn === 'bad') return { status: 400, body: { message: 'Not valid' } };
    if (isbn === 'down' && down)
      return { status: 502, body: { message: 'Provider down' } };
    if (isbn === 'none')
      return { body: { data: { outcome: 'not_found', isbn } } };
    return {
      body: { data: { outcome: 'already', isbn, book: book('b', 'B', true) } },
    };
  });
  for (const isbn of ['bad', 'down', 'none', 'have']) store.scan(isbn);
  await settle();
  assert.deepEqual(
    store.scans.map((row) => [row.status, statusText(row), !!row.canRetry]),
    [
      ['already', 'Already marked as physical', false],
      ['notFound', 'No book found', false],
      ['failed', 'Provider down', true],
      ['failed', 'Not valid', false],
    ],
  );
  assert.equal(store.scansToReview, 3);

  down = false;
  store.retry(store.scans[2]!);
  await settle();
  assert.equal(store.scans[2]!.status, 'already');

  store.clearFinished();
  assert.deepEqual(
    store.scans.map((row) => row.status),
    ['notFound', 'failed'],
  );
});

test('undo removes an added book, and only unmarks a book that was there', async (t) => {
  const { store, calls, added } = setup(t, ({ url, body }) => {
    if (url !== '/api/books/scan') return {};
    const { isbn } = body as { isbn: string };
    return {
      body: { data: { outcome: isbn, isbn, book: book(isbn, isbn, true) } },
    };
  });
  store.scan('added');
  store.scan('marked');
  await settle();
  calls.length = 0;
  const before = added.revision;
  for (const row of [...store.scans]) await store.undo(row);
  assert.deepEqual(calls, [
    {
      url: '/api/books/bulk/copies',
      method: 'POST',
      body: { bookIds: ['marked'], physical: false },
    },
    { url: '/api/books/added', method: 'DELETE', body: undefined },
  ]);
  assert.equal(store.scans.length, 0);
  assert.equal(added.revision, before + 2);
});

test('a failed undo keeps the row and says why', async (t) => {
  const { store } = setup(t, ({ url }) =>
    url === '/api/books/scan'
      ? {
          body: { data: { outcome: 'added', isbn: '1', book: book('a', 'A') } },
        }
      : { status: 403, body: { message: 'Editors only' } },
  );
  store.scan('1');
  await settle();
  assert.equal(await store.undo(store.scans[0]!), false);
  assert.equal(store.scans[0]!.note, 'Could not undo: Editors only');
  assert.equal(store.scans[0]!.busy, false);
});

test('a scan review marks the chosen book, or adds a different one', async (t) => {
  const item = {
    id: 'v',
    volumeInfo: { title: 'Glass Harbor Light: A Novel' },
  };
  const owned = [book('one', 'Glass Harbor Light'), book('two', 'Copy', true)];
  const { store, calls } = setup(t, ({ url, body }) =>
    url === '/api/books/scan'
      ? {
          body: {
            data: {
              outcome: 'review',
              isbn: (body as { isbn: string }).isbn,
              provider: 'googleBooks',
              item,
              candidates: owned.map((b) => ({ book: b })),
            },
          },
        }
      : { body: { data: { book: { id: 'new', title: 'New' } } } },
  );
  for (const isbn of ['1', '2', '3']) store.scan(isbn);
  await settle();
  const [third, second, first] = store.scans;
  assert.equal(first!.title, 'Glass Harbor Light: A Novel');
  calls.length = 0;
  await store.decide(first!, owned[0]!);
  await store.decide(second!, owned[1]!);
  await store.decide(third!, null);
  assert.deepEqual(
    [first, second, third].map((row) => row!.status),
    ['marked', 'already', 'added'],
    'undo must not unmark a book that already had a copy',
  );
  const sent = { provider: 'googleBooks', item, hasPhysicalCopy: true };
  assert.deepEqual(
    calls.map((call) => call.body),
    [
      { ...sent, duplicateAction: 'use_existing', existingBookId: 'one' },
      { ...sent, duplicateAction: 'use_existing', existingBookId: 'two' },
      { ...sent, duplicateAction: 'add_new' },
    ],
  );
});

test('uploads start at once, and a duplicate or bad file does not stop the rest', async (t) => {
  const { store, calls } = setup(t, ({ body }) => {
    const name = (body as { file: string }).file;
    if (
      name === 'dup.epub' &&
      !(body as { replaceBookId?: string }).replaceBookId
    )
      return {
        body: {
          data: {
            results: [
              {
                success: false,
                code: 'possible_duplicate',
                details: { candidates: [{ book: book('old', 'Old') }] },
              },
            ],
          },
        },
      };
    if (name === 'broken.pdf')
      return {
        body: { data: { results: [{ success: false, error: 'Unreadable' }] } },
      };
    return uploaded(name);
  });
  store.addFiles([
    file('a.EPUB'),
    file('dup.epub'),
    file('notes.txt'),
    file('broken.pdf'),
    file('z.cb7'),
  ]);
  await settle();
  assert.deepEqual(
    store.uploads.map((row) => [row.title, row.status]),
    [
      ['Title z.cb7', 'added'],
      ['broken.pdf', 'failed'],
      ['notes.txt', 'failed'],
      ['dup.epub', 'review'],
      ['Title a.EPUB', 'added'],
    ],
  );
  assert.deepEqual(
    calls.map((call) => (call.body as { file: string }).file),
    ['a.EPUB', 'dup.epub', 'broken.pdf', 'z.cb7'],
  );

  calls.length = 0;
  const duplicate = store.uploads[3]!;
  await store.decide(duplicate, book('old', 'Old'));
  assert.deepEqual(calls[0]!.body, {
    file: 'dup.epub',
    allowDuplicate: '1',
    replaceBookId: 'old',
  });
  assert.equal(duplicate.status, 'replaced');
});

test('only the first new book fills the missing series number', async (t) => {
  const { store, ui, calls } = setup(t, ({ url, body }) =>
    url === '/api/books/upload'
      ? uploaded((body as { file: string }).file)
      : { status: 500, body: { message: 'Nope' } },
  );
  ui.setAddBookModalVisible(true, {
    seriesId: 's1',
    seriesName: 'Example',
    number: 3,
  });
  store.addFiles([file('a.epub'), file('b.epub')]);
  await settle();
  assert.deepEqual(
    calls.filter((call) => call.method === 'PUT'),
    [
      {
        url: '/api/books/a.epub',
        method: 'PUT',
        body: { seriesId: 's1', seriesIndex: 3 },
      },
    ],
  );
  assert.equal(store.uploads[1]!.status, 'added');
  assert.match(store.uploads[1]!.note ?? '', /could not make it number 3/i);
  assert.equal(store.uploads[0]!.note, undefined);
});

test('a book that finishes after the window closes gets a toast instead', async (t) => {
  const { store, ui, added } = setup(t, ({ body }) =>
    uploaded((body as { file: string }).file),
  );
  store.addFiles([file('a.epub')]);
  await settle();
  assert.equal(added.toast, null);
  assert.equal(added.revision, 1);
  ui.setAddBookModalVisible(false);
  store.addFiles([file('b.epub')]);
  await settle();
  assert.equal(added.toast?.book.id, 'b.epub');
});

test('a search import that conflicts becomes a review', async (t) => {
  const { store } = setup(t, () => ({
    status: 409,
    body: {
      message: 'Possible duplicate',
      data: { candidates: [{ book: book('old', 'Old') }] },
    },
  }));
  const row = {
    id: 'r',
    title: 'T',
    status: 'waiting' as const,
    physical: false,
    record: {
      provider: 'googleBooks' as const,
      item: { id: 'v', volumeInfo: {} },
    },
  };
  await store.importRecord(row);
  assert.equal(row.status, 'review');
});

test('adding a book by hand settles the scan that had no record', async (t) => {
  const { store, calls } = setup(t, ({ url, body }) =>
    url === '/api/books/scan'
      ? {
          body: {
            data: {
              outcome: 'not_found',
              isbn: (body as { isbn: string }).isbn,
            },
          },
        }
      : { body: { data: { book: { id: 'm', title: 'Letters' } } } },
  );
  store.scan('123');
  await settle();
  store.resolvingScan = store.scans[0]!.id;
  const error = await store.addManually({
    title: 'Letters',
    authors: ['Hana Brook'],
    series: '',
    seriesIndex: null,
    isbn: '123',
    physical: true,
  });
  assert.equal(error, null);
  assert.deepEqual(calls[1]!.body, {
    title: 'Letters',
    authors: ['Hana Brook'],
    seriesName: null,
    seriesIndex: null,
    identifiers: 'isbn:123',
    hasPhysicalCopy: true,
  });
  assert.equal(store.scans.length, 0);
  assert.equal(store.manual[0]!.status, 'added');
});

test('a reload restarts stopped lookups and drops finished scans', async (t) => {
  const { store, calls } = setup(t, () => ({
    body: { data: { outcome: 'not_found', isbn: '1' } },
  }));
  store.$patch({
    scans: [
      { id: 'y', title: 'Old', isbn: '2', status: 'added', physical: true },
      {
        id: 'x',
        title: 'ISBN 1',
        isbn: '1',
        status: 'looking',
        physical: true,
      },
    ],
  });
  store.resume();
  await settle();
  assert.equal(calls.length, 1);
  assert.deepEqual(
    store.scans.map((row) => [row.id, row.status]),
    [['x', 'notFound']],
  );
});

const wishFor = (id: string, extra = {}) => ({
  id,
  rank: 2,
  form: 'any',
  thisEdition: false,
  title: 'B',
  authors: ['Tess Arden'],
  isbn: '111',
  note: 'Blue cover',
  provider: 'googleBooks',
  item: { id: 'v', volumeInfo: { title: 'B' } },
  bookId: null,
  owned: null,
  ...extra,
});
const found = (extra = {}) => ({
  body: {
    data: {
      outcome: 'new',
      isbn: '111',
      provider: 'googleBooks',
      item: { id: 'v', volumeInfo: { title: 'B', authors: ['Tess Arden'] } },
      ...extra,
    },
  },
});
const isCheck = (url: string) => url.startsWith('/api/wishlist/check');

test('a check saves nothing until a choice, and buying takes the wish off', async (t) => {
  const { store, calls } = setup(t, ({ url, method, body }) => {
    if (isCheck(url)) return found();
    if (url === '/api/wishlist')
      return {
        body: { data: { created: true, wish: wishFor('w', body as object) } },
      };
    if (method === 'PUT')
      return { body: { data: { wish: wishFor('w', body as object) } } };
    if (url === '/api/books/metadata-import/create')
      return { body: { data: { book: { id: 'b', title: 'B' } } } };
    return {};
  });
  store.checking = true;
  store.scan('111');
  await settle();
  const row = store.scans[0]!;
  assert.equal(row.status, 'checked');
  assert.equal(calls.length, 1);

  await store.want(row, 'any', false);
  assert.equal(row.status, 'wished');
  await store.changeWish(row, { form: 'print', thisEdition: true });
  assert.equal(statusText(row), 'On your wishlist · Print · This edition');
  await store.undo(row);
  assert.deepEqual([row.status, row.wish], ['checked', undefined]);

  await store.want(row, 'print', false);
  row.status = 'checked';
  calls.length = 0;
  await store.buy(row);
  assert.equal(row.status, 'added');
  assert.deepEqual(
    calls.map(({ url, method }) => [method, url]),
    [
      ['POST', '/api/books/metadata-import/create'],
      ['DELETE', '/api/wishlist/w'],
    ],
  );
  calls.length = 0;
  await store.undo(row);
  assert.deepEqual(
    calls.map(({ url, method }) => [method, url]),
    [
      ['DELETE', '/api/books/b'],
      ['POST', '/api/wishlist'],
    ],
  );
  assert.deepEqual([row.status, row.wish?.form], ['checked', 'print']);
});

test('buying marks an ebook as owned in print, and adds another edition', async (t) => {
  let owned = {};
  const { store, calls } = setup(t, ({ url }) => {
    if (isCheck(url)) return found({ outcome: 'owned', owned });
    if (url === '/api/books/metadata-import/create')
      return { body: { data: { book: { id: 'new', title: 'B' } } } };
    return {};
  });
  store.checking = true;
  owned = { book: book('b', 'B'), hasPrint: false, hasEbook: true };
  store.scan('111');
  await settle();
  await store.buy(store.scans[0]!);
  assert.equal(store.scans[0]!.status, 'marked');
  assert.equal(calls.at(-1)!.url, '/api/books/bulk/copies');

  owned = { book: book('b', 'B', true), hasPrint: true, otherEdition: true };
  store.scan('222');
  await settle();
  await store.buy(store.scans[0]!);
  assert.equal(store.scans[0]!.status, 'added');
  assert.equal(
    (calls.at(-1)!.body as { duplicateAction: string }).duplicateAction,
    'add_new',
  );
});

test('a check that might match asks first, then answers', async (t) => {
  const { store, calls } = setup(t, () =>
    found({ outcome: 'maybe', candidates: [{ book: book('b', 'B', true) }] }),
  );
  store.checking = true;
  store.scan('111');
  await settle();
  const row = store.scans[0]!;
  assert.equal(row.status, 'review');
  assert.equal(store.scansToReview, 1);
  await store.decide(row, row.candidates![0]!.book);
  assert.equal(row.status, 'checked');
  assert.equal(row.check?.owned?.hasPrint, true);
  assert.equal(calls.length, 1, 'the answer changes nothing');
});

test('scans without signal wait in order, then finish what was asked', async (t) => {
  let signal = false;
  const { store, calls } = setup(t, ({ url, body }) => {
    if (!signal) throw new TypeError('Failed to fetch');
    if (isCheck(url)) return found({ isbn: url.split('=')[1] });
    if (url === '/api/wishlist')
      return {
        body: { data: { created: true, wish: wishFor('w', body as object) } },
      };
    const { isbn } = body as { isbn: string };
    return {
      body: { data: { outcome: 'added', isbn, book: book(isbn, isbn, true) } },
    };
  });
  t.after(() => store.$reset());
  store.checking = true;
  store.scan('111');
  await settle();
  store.scan('222');
  store.checking = false;
  store.scan('333');
  await settle();
  assert.deepEqual(
    store.scans.map((row) => row.status),
    ['offline', 'offline', 'offline'],
  );
  assert.equal(store.scansOffline, 3);
  await store.want(store.scans[2]!, 'any', false);
  store.clearFinished();
  assert.equal(store.scans.length, 3, 'closing the window keeps them');

  signal = true;
  calls.length = 0;
  await store.runScans();
  assert.deepEqual(
    store.scans.map((row) => row.status),
    ['added', 'checked', 'wished'],
  );
  assert.equal(calls.filter(({ url }) => url === '/api/wishlist').length, 1);
  assert.equal(store.offline, false);
});
