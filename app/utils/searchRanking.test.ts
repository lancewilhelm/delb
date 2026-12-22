import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { SearchEntry, SearchKind } from './searchEntries';
import { filterEntries, rankEntry, searchSections } from './searchRanking';

function entry(
  kind: SearchKind,
  name: string,
  extra: Partial<SearchEntry> = {},
): SearchEntry {
  return {
    id: `${kind}:${name}`,
    kind,
    name,
    control: { type: 'run', run: () => {} },
    ...extra,
  };
}
const book = (name: string, authors: string, extra = {}) =>
  entry('book', name, { detail: authors, ...extra });

const entries = [
  book('Darker Rivers', 'Jun Abara'),
  book('The Dark Grid', 'Ines Halloran', {
    identifiers: ['978-1-4028-9462-6'],
  }),
  book('Cover Story', 'Wendell Oake'),
  book('Mara Finch', 'Odile Marsh'),
  book('Emma', 'Odile Marsh'),
  entry('author', 'Ines Halloran'),
  entry('author', 'Mara Finch'),
  entry('author', 'Emma Vale'),
  entry('shelf', 'Dark winter reads'),
  entry('tag', 'series starter'),
  entry('page', 'Home', { aliases: ['Dashboard'] }),
  entry('page', 'Series'),
  entry('setting', 'Dashboard settings'),
  entry('setting', 'Reader settings'),
  entry('setting', 'Theme', { keywords: 'color dark light' }),
  entry('setting', 'Contrast'),
  entry('setting', 'Reading status badges'),
  entry('setting', 'Cover size'),
  entry('setting', 'Cover gap'),
  entry('setting', 'Cover gloss'),
  entry('setting', 'Rounded covers'),
  entry('setting', 'nord', { option: true }),
  entry('setting', 'sage nord', { option: true }),
];
const best = (query: string) => {
  const first = searchSections(entries, query)[0]?.entries[0];
  return first && `${first.kind}:${first.name}`;
};

test('the best match is the one that Enter should open', () => {
  const expected = {
    // An author's exact name beats their books, and a book of the same name.
    ines: 'author:Ines Halloran',
    'ines halloran': 'author:Ines Halloran',
    'mara finch': 'author:Mara Finch',
    // One word of an author's name does not beat an exact title.
    emma: 'book:Emma',
    // A setting leads only when its whole name is typed.
    read: 'shelf:Dark winter reads',
    cover: 'book:Cover Story',
    contrast: 'setting:Contrast',
    'cover gl': 'setting:Cover gloss',
    dark: 'book:Darker Rivers',
    series: 'page:Series',
    dashboard: 'page:Home',
    nord: 'setting:nord',
    'ISBN 9781402894626': 'book:The Dark Grid',
  };
  for (const [query, name] of Object.entries(expected))
    assert.equal(best(query), name, query);
});

test('words match from their start, in any order, without accents', () => {
  const zoe = book('Zoë’s Garden', 'Ana Müller', { matched: true });
  assert.notEqual(rankEntry(zoe, 'garden zoe'), null);
  assert.notEqual(rankEntry(zoe, 'muller gar'), null);
  assert.equal(rankEntry(entry('setting', 'Spine gloss'), 'ines'), null);
  assert.equal(rankEntry(entry('setting', 'Contrast'), '???'), null);
  assert.equal(rankEntry(entry('setting', 'Contrast'), '  '), null);
  // The server found it by some other means, so it stays, but last.
  assert.ok(
    rankEntry(zoe, 'arden')! > rankEntry(entry('setting', 'Ardent'), 'arden')!,
  );
});

test('sections keep a fixed order and cut long lists', () => {
  const sections = searchSections(entries, 'cover');
  assert.deepEqual(
    sections.map(({ label }) => label),
    ['Best match', 'Settings'],
  );
  const more = searchSections(
    [...entries, entry('setting', 'Cover limit')],
    'cover',
  )[1]?.entries;
  assert.deepEqual(
    more?.map(({ name }) => name),
    ['Cover size', 'Cover gap', 'Cover gloss', 'Show all 5 settings'],
  );
  const { control } = more![3]!;
  assert.ok(control.type === 'scope' && control.keepQuery);
  const all = searchSections(entries, 'cover', control.scope);
  assert.equal(all.length, 1);
  assert.equal(all[0]?.entries.length, 4);
});

test('option names appear only from their first letters, and in full in their own list', () => {
  const names = searchSections(entries, 'nor').flatMap((s) =>
    s.entries.map(({ name }) => name),
  );
  assert.deepEqual(names, ['nord']);
  const themes = entries.filter(({ option }) => option);
  assert.deepEqual(
    filterEntries(themes, 'nord').map(({ name }) => name),
    ['nord', 'sage nord'],
  );
  assert.equal(filterEntries(themes, ''), themes);
});
