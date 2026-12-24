import assert from 'node:assert/strict';
import { test } from 'node:test';
import { useReaderJumps } from './useReaderJumps.ts';

function reader(start: number | null = 1) {
  let page = start;
  const jumps = useReaderJumps<{ page: number }>({
    current: () => (page == null ? null : { page }),
    same: (a, b) => a.page === b.page,
    open: (place) => {
      page = place.page;
    },
  });
  return {
    ...jumps,
    page: () => page,
    turnTo: (to: number) => {
      page = to;
    },
    jumpTo: (to: number) =>
      jumps.jump(async () => {
        page = to;
      }),
  };
}

test('going back returns through each place that a jump left', async () => {
  const r = reader();
  await r.jumpTo(10);
  r.turnTo(12);
  await r.jumpTo(30);
  assert.deepEqual(r.backTo.value, { page: 12 });
  await r.goBack();
  assert.equal(r.page(), 12);
  await r.goBack();
  assert.equal(r.page(), 1);
  assert.equal(r.backTo.value, null);
  await r.goBack();
  assert.equal(r.page(), 1);
});

test('turning pages or jumping to the same place leaves nothing to go back to', async () => {
  const r = reader();
  r.turnTo(5);
  await r.jumpTo(5);
  assert.equal(r.backTo.value, null);
});

test('opening the book is not a jump', async () => {
  const r = reader(null);
  await r.jumpTo(8);
  assert.equal(r.backTo.value, null);
});

test('going forward returns to the places that going back left', async () => {
  const r = reader();
  await r.jumpTo(10);
  await r.jumpTo(30);
  await r.goBack();
  await r.goBack();
  assert.equal(r.page(), 1);
  assert.deepEqual(r.forwardTo.value, { page: 10 });
  r.turnTo(2);
  await r.goForward();
  await r.goForward();
  assert.equal(r.page(), 30);
  assert.equal(r.forwardTo.value, null);
  await r.goBack();
  await r.goBack();
  assert.equal(r.page(), 2);
});

test('a new jump forgets the places ahead', async () => {
  const r = reader();
  await r.jumpTo(10);
  await r.goBack();
  await r.jumpTo(20);
  assert.equal(r.forwardTo.value, null);
});
