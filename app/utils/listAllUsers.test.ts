import assert from 'node:assert/strict';
import test from 'node:test';
import type { User } from './authClient';
import { listAllUsers } from './listAllUsers';

const users = (count: number) =>
  Array.from({ length: count }, (_, i) => ({ id: `u${i}` }) as User);

function server(all: User[], total: number | undefined = all.length) {
  const offsets: number[] = [];
  return {
    offsets,
    list: async ({ query }: { query: { limit: number; offset: number } }) => {
      assert.equal(query.limit, 100);
      offsets.push(query.offset);
      const page = all.slice(query.offset, query.offset + query.limit);
      return { data: { users: page, total }, error: null };
    },
  };
}

test('every page of users is loaded', async () => {
  const api = server(users(250));
  const result = await listAllUsers(api.list);
  assert.equal(result.users.length, 250);
  assert.equal(result.truncated, false);
  assert.deepEqual(api.offsets, [0, 100, 200]);

  const exact = server(users(200));
  await listAllUsers(exact.list);
  assert.deepEqual(exact.offsets, [0, 100]);
});

test('loading stops at an empty page and at the safety limit', async () => {
  const empty = server(users(100), 500);
  assert.equal((await listAllUsers(empty.list)).users.length, 100);
  assert.deepEqual(empty.offsets, [0, 100]);

  const huge = await listAllUsers(server(users(10_001)).list);
  assert.equal(huge.users.length, 10_000);
  assert.equal(huge.truncated, true);
  const full = await listAllUsers(server(users(10_000)).list);
  assert.equal(full.truncated, false);
});

test('a user that moved to the next page is listed once', async () => {
  const all = users(150);
  const result = await listAllUsers(async ({ query }) => {
    const page = all.slice(query.offset, query.offset + query.limit);
    if (!query.offset) all.unshift({ id: 'new' } as User);
    return { data: { users: page, total: all.length }, error: null };
  });
  assert.equal(result.users.length, 150);
});

test('an error on a later page is reported', async () => {
  const api = server(users(150));
  const result = await listAllUsers(async (options) =>
    options.query.offset
      ? { data: null, error: { message: 'Offline' } }
      : api.list(options),
  );
  assert.equal(result.error?.message, 'Offline');
  assert.deepEqual(result.users, []);
});
