import assert from 'node:assert/strict';
import test from 'node:test';
import {
  bookFiltersQuery,
  emptyBookFilters,
  filterChips,
  filterValuesText,
  parseBookFiltersQuery,
  visibleOptions,
} from './bookFilters';

const filters = (part: Partial<ReturnType<typeof emptyBookFilters>>) => ({
  ...emptyBookFilters(),
  ...part,
});

test('no filters give an empty query', () => {
  assert.equal(bookFiltersQuery(emptyBookFilters()), '');
  assert.equal(bookFiltersQuery(emptyBookFilters(), '  '), '');
});

test('equal filters give the same query in any order', () => {
  const a = bookFiltersQuery(filters({ genres: ['b', 'a'], status: ['dnf'] }));
  assert.equal(a, 'status=dnf&genres=a%2Cb');
  assert.equal(
    a,
    bookFiltersQuery(filters({ genres: ['a', 'b', 'a'], status: ['dnf'] })),
  );
});

test('a query round-trips through the filters', () => {
  const set = filters({
    status: ['none', 'to_be_read'],
    series: ['none', 's1'],
    lengths: ['short'],
    finishedEnd: '2026-02-01',
    audiobook: 'unmarked',
  });
  const parsed = parseBookFiltersQuery(bookFiltersQuery(set, 'Salt & tide'));
  assert.deepEqual(parsed, { filters: set, title: 'Salt & tide' });
});

test('values are named as alternatives', () => {
  const labels = { g1: 'Fantasy', g2: 'Horror' };
  assert.equal(
    filterValuesText('genres', ['g2', 'g1'], labels),
    'Fantasy or Horror',
  );
  assert.equal(filterValuesText('genres', ['gone'], labels), 'Unavailable');
  assert.equal(filterValuesText('status', ['none'], {}), 'No status');
});

test('each set filter gets one chip', () => {
  const chips = filterChips(
    filters({
      genres: ['g1'],
      addedStart: '2026-01-01',
      addedEnd: '2026-02-01',
    }),
    ' salt ',
    { g1: 'Fantasy' },
  );
  assert.deepEqual(
    chips.map((c) => [c.label, c.text, c.keys]),
    [
      ['Title', 'salt', ['title']],
      ['Genre', 'Fantasy', ['genres']],
      ['Added', 'from 2026-01-01 to 2026-02-01', ['addedStart', 'addedEnd']],
    ],
  );
});

test('options hide empty values but keep the selected ones', () => {
  const labels = { gone: 'Old genre' };
  assert.deepEqual(
    visibleOptions(
      'genres',
      [
        { value: 'g1', label: 'Fantasy', count: 2 },
        { value: 'none', count: 0 },
      ],
      ['gone'],
      labels,
    ),
    [
      { value: 'gone', label: 'Old genre', count: 0 },
      { value: 'g1', label: 'Fantasy', count: 2 },
    ],
  );
  // Values that Delb defines keep their own order.
  assert.deepEqual(
    visibleOptions(
      'lengths',
      [
        { value: 'long', count: 1 },
        { value: 'short', count: 3 },
      ],
      [],
      {},
    ).map((o) => o.value),
    ['short', 'long'],
  );
});
