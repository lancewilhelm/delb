import {
  type SearchEntry,
  type SearchKind,
  type SearchScope,
} from './searchEntries';

/** Result sections in display order. Ties between kinds follow it too. */
const SECTIONS = [
  { kind: 'book', label: 'Books', limit: 5 },
  { kind: 'author', label: 'Authors', limit: 3 },
  { kind: 'series', label: 'Series', limit: 3 },
  { kind: 'shelf', label: 'Shelves', limit: 3 },
  { kind: 'publisher', label: 'Publishers', limit: 3 },
  { kind: 'genre', label: 'Genres', limit: 3 },
  { kind: 'tag', label: 'Tags', limit: 3 },
  { kind: 'page', label: 'Go to', limit: 3 },
  { kind: 'action', label: 'Actions', limit: 3 },
  { kind: 'setting', label: 'Settings', limit: 3 },
] as const satisfies readonly {
  kind: SearchKind;
  label: string;
  limit: number;
}[];

export type SearchSection = { label: string; entries: SearchEntry[] };

/** Lower is better. Settings add `SETTING` unless their full name is typed. */
const RANK = {
  authorName: -1,
  exact: 0,
  authorWord: 0.5,
  nameStart: 1,
  nameWords: 2,
  keywords: 3,
  exactOption: 4,
  optionStart: 8,
  contains: 9,
};
const SETTING = 4;

function fold(text: string) {
  return text
    .normalize('NFKD')
    .replace(/\p{M}/gu, '')
    .toLowerCase()
    .replace(/\s+/g, ' ')
    .trim();
}

function wordsOf(text: string) {
  return text.split(/[^\p{L}\p{N}]+/u).filter(Boolean);
}

/** Whether every word of the query begins a word of the text. */
function beginsWords(queryWords: string[], text: string) {
  const words = wordsOf(text);
  return (
    queryWords.length > 0 &&
    queryWords.every((typed) => words.some((word) => word.startsWith(typed)))
  );
}

function identifierOf(text: string) {
  return text
    .replace(/^\s*isbn(?:-?1[03])?\s*[:#]?/i, '')
    .replace(/[^0-9a-z]/gi, '')
    .toLowerCase();
}

/** How well an entry matches, or null when it does not. Lower is better. */
export function rankEntry(entry: SearchEntry, rawQuery: string): number | null {
  const query = fold(rawQuery);
  if (!query) return null;
  const names = [entry.name, ...(entry.aliases ?? [])].map(fold);

  if (entry.option) {
    if (names.includes(query)) return RANK.exactOption;
    return names.some((name) => name.startsWith(query))
      ? RANK.optionStart
      : null;
  }
  if (entry.kind === 'author') {
    if (names.includes(query)) return RANK.authorName;
    // A whole first or last name is enough. Shorter words are often articles.
    if (query.length > 2 && names.some((n) => wordsOf(n).includes(query)))
      return RANK.authorWord;
  }
  if (names.includes(query)) return RANK.exact;
  const identifier = identifierOf(rawQuery);
  if (
    identifier.length > 3 &&
    entry.identifiers?.some((value) => identifierOf(value) === identifier)
  )
    return RANK.exact;

  const queryWords = wordsOf(query);
  const demotion = entry.kind === 'setting' ? SETTING : 0;
  if (names.some((name) => name.startsWith(query)))
    return RANK.nameStart + demotion;
  if (names.some((name) => beginsWords(queryWords, name)))
    return RANK.nameWords + demotion;
  const rest = [...names, entry.detail, entry.keywords]
    .filter((text) => text !== undefined)
    .map(fold)
    .join(' ');
  if (beginsWords(queryWords, rest)) return RANK.keywords + demotion;
  return entry.matched ? RANK.contains : null;
}

function sectionIndex(entry: SearchEntry) {
  return SECTIONS.findIndex(({ kind }) => kind === entry.kind);
}

/** Matching entries, best first. Equal matches keep section order, then their own. */
function rankEntries(entries: SearchEntry[], query: string) {
  return entries
    .map((entry) => ({ entry, rank: rankEntry(entry, query) }))
    .filter((item): item is { entry: SearchEntry; rank: number } => {
      return item.rank !== null;
    })
    .sort(
      (a, b) =>
        a.rank - b.rank || sectionIndex(a.entry) - sectionIndex(b.entry),
    )
    .map(({ entry }) => entry);
}

/** Filters one short list, such as the themes, in its own order within each match level. */
export function filterEntries(entries: SearchEntry[], query: string) {
  if (!query.trim()) return entries;
  return rankEntries(
    entries.map((entry) => ({
      ...entry,
      option: false,
      matched: fold(entry.name).includes(fold(query)),
    })),
    query,
  );
}

/**
 * Groups the matches for a query. One best match leads, then the sections in
 * their fixed order, each cut to its limit with a row that opens the rest.
 * A scope shows only its own kinds, uncut.
 */
export function searchSections(
  entries: SearchEntry[],
  query: string,
  scope?: SearchScope,
): SearchSection[] {
  const kinds = scope?.kinds;
  const ranked = rankEntries(
    kinds ? entries.filter(({ kind }) => kinds.includes(kind)) : entries,
    query,
  );
  const best = kinds ? undefined : ranked[0];
  const sections: SearchSection[] = best
    ? [{ label: 'Best match', entries: [best] }]
    : [];
  for (const { kind, label, limit } of SECTIONS) {
    const all = ranked.filter((entry) => entry.kind === kind);
    const rest = all.filter((entry) => entry !== best);
    if (!rest.length) continue;
    if (kinds || rest.length <= limit) {
      sections.push({ label, entries: rest });
      continue;
    }
    // Commands are all here to count. The server caps what it returns.
    const counted = kind === 'page' || kind === 'action' || kind === 'setting';
    const noun = kind === 'page' ? 'pages' : label.toLowerCase();
    sections.push({
      label,
      entries: [
        ...rest.slice(0, limit),
        {
          id: `more:${kind}`,
          kind,
          name: counted ? `Show all ${all.length} ${noun}` : `More ${noun}`,
          icon: 'lucide:chevron-right',
          control: {
            type: 'scope',
            keepQuery: true,
            scope: {
              id: kind,
              label: kind === 'page' ? 'Pages' : label,
              kinds: [kind],
            },
          },
        },
      ],
    });
  }
  return sections;
}

/** Everything in a scope before anything is typed. Settings show by group. */
export function browseSections(
  entries: SearchEntry[],
  scope: SearchScope,
): SearchSection[] {
  const sections = new Map<string, SearchEntry[]>();
  for (const { kind, label } of SECTIONS) {
    if (!scope.kinds?.includes(kind)) continue;
    for (const entry of entries) {
      if (entry.kind !== kind || entry.option) continue;
      const heading = kind === 'setting' ? (entry.detail ?? label) : label;
      const section = sections.get(heading);
      if (section) section.push(entry);
      else sections.set(heading, [entry]);
    }
  }
  return [...sections].map(([label, list]) => ({ label, entries: list }));
}
