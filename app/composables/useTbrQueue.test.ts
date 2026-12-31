import assert from 'node:assert/strict';
import test from 'node:test';
import { effectScope } from 'vue';
import { useTbrQueue } from './useTbrQueue';

const book = (id: string, rank: number, rationale = '') => ({
  id,
  title: id,
  rank,
  rationale,
});

/** Runs the queue against `respond`, which gets each request's method and path. */
async function withQueue(
  respond: (method: string, path: string) => unknown,
  run: (queue: ReturnType<typeof useTbrQueue>) => Promise<void>,
) {
  const previous = globalThis.fetch;
  globalThis.fetch = (async (
    input: string | URL | Request,
    init?: RequestInit,
  ) =>
    Response.json(
      await respond(init?.method ?? 'GET', String(input)),
    )) as typeof fetch;
  const scope = effectScope();
  try {
    const queue = scope.run(useTbrQueue)!;
    await queue.load();
    await run(queue);
  } finally {
    scope.stop();
    globalThis.fetch = previous;
  }
}
const page = (...books: ReturnType<typeof book>[]) => ({
  data: { books, count: books.length },
});
const settle = () => new Promise((resolve) => setTimeout(resolve, 5));

test('a delayed reorder refresh cannot replace a rationale saved while it was in flight', async () => {
  let completeRefresh!: (value: unknown) => void;
  const delayed = new Promise((resolve) => {
    completeRefresh = resolve;
  });
  let reads = 0;
  await withQueue(
    (method) => {
      if (method === 'POST') return { success: true };
      return ++reads === 1
        ? page(book('Alpha', 1, 'Old reason'), book('Beta', 2))
        : delayed;
    },
    async (queue) => {
      const move = queue.move('Alpha', 2);
      await settle();
      queue.rationaleSaved('Alpha', 'New saved reason');
      completeRefresh(page(book('Beta', 1), book('Alpha', 2, 'Old reason')));
      await move;
      assert.deepEqual(
        queue.books.value.map((b) => [b.id, b.rationale]),
        [
          ['Beta', ''],
          ['Alpha', 'New saved reason'],
        ],
      );
      assert.equal(queue.announcement.value, 'Alpha moved to position 2.');
    },
  );
});

test('a book that left the queue goes at once, and moves wait for the new ranks', async () => {
  let completeRefresh!: (value: unknown) => void;
  const delayed = new Promise((resolve) => {
    completeRefresh = resolve;
  });
  let reads = 0;
  const posts: string[] = [];
  await withQueue(
    (method, path) => {
      if (method === 'POST') {
        posts.push(path);
        return { success: true };
      }
      return ++reads === 1
        ? page(book('Alpha', 1), book('Beta', 2), book('Gamma', 3))
        : delayed;
    },
    async (queue) => {
      const removal = queue.removed('Alpha');
      assert.deepEqual(
        queue.books.value.map((b) => [b.id, b.rank]),
        [
          ['Beta', 1],
          ['Gamma', 2],
        ],
      );
      await queue.move('Gamma', 1);
      assert.deepEqual(posts, []);
      completeRefresh(page(book('Beta', 1), book('Gamma', 2)));
      await removal;
      assert.equal(queue.busy.value, false);
    },
  );
});
