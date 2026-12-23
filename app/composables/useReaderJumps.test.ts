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
