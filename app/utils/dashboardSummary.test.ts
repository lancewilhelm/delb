import assert from 'node:assert/strict';
import test from 'node:test';
import {
  libraryFactParts,
  relativeDay,
  relativeDayLabel,
  yearInReadingRuns,
  type SummaryPart,
} from './dashboardSummary';

const partsText = (parts: SummaryPart[]) =>
  parts.map((p) => `${p.value} ${p.label}`).join(' · ');
const yearInReadingLine = (year: Parameters<typeof yearInReadingRuns>[0]) =>
  yearInReadingRuns(year)
    .map((run) => run.text)
    .join('');

test('library facts show only nonzero authors and series', () => {
  assert.deepEqual(libraryFactParts(undefined), []);
  assert.deepEqual(
    libraryFactParts({
      authors: 1,
      series: 0,
      genres: 0,
      physicalCopies: 0,
      formats: {},
    }),
    [{ value: '1', label: 'author' }],
  );
  assert.equal(
    partsText(
      libraryFactParts({
        authors: 612,
        series: 1,
        genres: 14,
        physicalCopies: 1,
        formats: { pdf: 96, epub: 1102, cbr: 0 },
      }),
    ),
    '612 authors · 1 series',
  );
  assert.equal(
    partsText(
      libraryFactParts({
        authors: 0,
        series: 0,
        genres: 2,
        physicalCopies: 0,
        formats: { fb2: 3 },
      }),
    ),
    '',
  );
});

test('year in reading names books and pages', () => {
  assert.equal(yearInReadingLine(undefined), '');
  assert.equal(
    yearInReadingLine({ year: 2026, finished: 0, pages: 0 }),
    'Nothing finished yet in 2026',
  );
  assert.equal(
    yearInReadingLine({ year: 2026, finished: 1, pages: 0 }),
    '1 book finished in 2026',
  );
  assert.equal(
    yearInReadingLine({ year: 2026, finished: 23, pages: 7410 }),
    '23 books and 7,410 pages finished in 2026',
  );
  assert.deepEqual(
    yearInReadingRuns({ year: 2026, finished: 2, pages: 1 })
      .filter((run) => run.strong)
      .map((run) => run.text),
    ['2', '1'],
    'counts are set apart',
  );
});

test('relative days count calendar days', () => {
  const now = new Date(2026, 10, 28, 9, 0);
  assert.equal(
    relativeDay(new Date(2026, 10, 28, 1).toISOString(), now),
    'today',
  );
  assert.equal(
    relativeDay(new Date(2026, 10, 27, 23).toISOString(), now),
    'yesterday',
  );
  assert.equal(
    relativeDay(new Date(2026, 10, 25, 12).toISOString(), now),
    '3 days ago',
  );
  assert.equal(
    relativeDay(new Date(2026, 10, 19).toISOString(), now),
    'last week',
  );
  assert.match(relativeDay(new Date(2026, 9, 1).toISOString(), now), /Oct/);
  assert.match(relativeDay(new Date(2025, 0, 5).toISOString(), now), /2025/);
  assert.equal(relativeDay('not a date', now), '');
  assert.equal(
    relativeDayLabel(new Date(2026, 10, 28, 1).toISOString(), now),
    'Today',
  );
});
