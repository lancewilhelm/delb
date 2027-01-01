import assert from 'node:assert/strict';
import test from 'node:test';
import {
  incompleteHealthChecks,
  mergeHealthReports,
  type HealthReport,
} from './healthReport';

const filesCheck = (checked: number, missing: string[]) => ({
  id: 'book-files.missing-on-disk',
  name: 'Book files missing on disk',
  status: missing.length ? ('error' as const) : ('warn' as const),
  message: `checked ${checked}`,
  meta: { checked, total: 4, incomplete: checked < 4 },
  sample: missing.map((id) => ({ id })),
});

const report = (
  checked: number,
  missing: string[],
  emptyTitles: string[],
): HealthReport => ({
  mode: 'deep',
  startedAt: `start-${checked}`,
  finishedAt: `finish-${checked}`,
  overall: 'warn',
  incomplete: checked < 4,
  nextCursor: checked < 4 ? { after: checked } : null,
  results: [
    {
      id: 'books.empty-title',
      name: 'Empty book titles',
      status: 'error',
      message: '',
      meta: { emptyCount: emptyTitles.length },
      sample: emptyTitles.map((id) => ({ id })),
    },
    filesCheck(checked, missing),
  ],
});

test('resumed reports accumulate samples and advance the cursor', () => {
  const first = report(2, ['f1'], ['b1']);
  const second = mergeHealthReports(first, report(3, [], ['b1']));
  const last = mergeHealthReports(second, report(4, ['f4'], ['b1', 'b2']));

  assert.deepEqual(second.nextCursor, { after: 3 });
  assert.equal(last.nextCursor, null);
  assert.equal(last.incomplete, false);
  assert.equal(last.startedAt, 'start-2');
  assert.equal(last.finishedAt, 'finish-4');
  assert.deepEqual(last.results[1]?.sample, [{ id: 'f1' }, { id: 'f4' }]);
  assert.equal(last.results[1]?.meta?.checked, 4);
  // A check without scan progress reruns in full, so its sample is replaced.
  assert.deepEqual(last.results[0]?.sample, [{ id: 'b1' }, { id: 'b2' }]);
  assert.equal(first.results[1]?.sample?.length, 1);
});

test('only unfinished checks are listed', () => {
  assert.deepEqual(incompleteHealthChecks(report(2, [], [])), [
    {
      id: 'book-files.missing-on-disk',
      name: 'Book files missing on disk',
      checked: 2,
      total: 4,
    },
  ]);
  assert.deepEqual(incompleteHealthChecks(report(4, [], [])), []);
});
