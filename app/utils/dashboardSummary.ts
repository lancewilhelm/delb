import type { DashboardFacts, DashboardYear } from '#shared/types/dashboard';

/** Formats spelled in capitals in the facts line. */
const FORMAT_NAMES: Record<string, string> = {
  epub: 'EPUB',
  pdf: 'PDF',
  mobi: 'MOBI',
  azw3: 'AZW3',
  cbz: 'CBZ',
  txt: 'TXT',
};

/** A count and its label, so the count can be set apart from the words. */
export type SummaryPart = { value: string; label: string };

function part(count: number, one: string, many = `${one}s`): SummaryPart {
  return { value: count.toLocaleString(), label: count === 1 ? one : many };
}

/** Joins parts into plain text, for labels and tests. */
export function partsText(parts: SummaryPart[]): string {
  return parts.map((p) => `${p.value} ${p.label}`).join(' · ');
}

/**
 * The Library view's facts, in display order. Empty facts are left out, so a
 * library without series or files never shows a zero.
 */
export function libraryFactParts(
  facts: DashboardFacts | undefined,
): SummaryPart[] {
  if (!facts) return [];
  const parts: SummaryPart[] = [];
  if (facts.authors) parts.push(part(facts.authors, 'author'));
  if (facts.series) parts.push(part(facts.series, 'series', 'series'));
  if (facts.genres) parts.push(part(facts.genres, 'genre'));
  if (facts.physicalCopies)
    parts.push(part(facts.physicalCopies, 'physical copy', 'physical copies'));
  const formats = Object.entries(facts.formats ?? {})
    .filter(([, count]) => count > 0)
    .sort(([a, countA], [b, countB]) => countB - countA || a.localeCompare(b));
  for (const [format, count] of formats)
    parts.push({
      value: count.toLocaleString(),
      label: FORMAT_NAMES[format] ?? format.toUpperCase(),
    });
  return parts;
}

/**
 * The Reading view's line about the current year, as text runs: counts are
 * marked `strong`. Joined, it reads "23 books and 7,410 pages finished in 2026".
 */
export function yearInReadingRuns(
  year: DashboardYear | undefined,
): { text: string; strong?: boolean }[] {
  if (!year) return [];
  if (!year.finished) return [{ text: `Nothing finished yet in ${year.year}` }];
  const runs: { text: string; strong?: boolean }[] = [
    { text: year.finished.toLocaleString(), strong: true },
    { text: year.finished === 1 ? ' book' : ' books' },
  ];
  if (year.pages > 0)
    runs.push(
      { text: ' and ' },
      { text: year.pages.toLocaleString(), strong: true },
      { text: year.pages === 1 ? ' page' : ' pages' },
    );
  runs.push({ text: ` finished in ${year.year}` });
  return runs;
}

/** The Reading view's year line as plain text. */
export function yearInReadingLine(year: DashboardYear | undefined): string {
  return yearInReadingRuns(year)
    .map((run) => run.text)
    .join('');
}

const DAY_MS = 86_400_000;

/**
 * A short, calendar-day description of when something happened: "today",
 * "yesterday", "3 days ago", "last week", or a date for anything older than
 * two weeks.
 */
export function relativeDay(iso: string, now: Date = new Date()): string {
  return relativeDayPhrase(iso, now);
}

/** `relativeDay`, capitalized to stand alone ("Today", "3 days ago"). */
export function relativeDayLabel(iso: string, now: Date = new Date()): string {
  const phrase = relativeDayPhrase(iso, now);
  return phrase.charAt(0).toUpperCase() + phrase.slice(1);
}

function relativeDayPhrase(iso: string, now: Date): string {
  const then = new Date(iso);
  if (Number.isNaN(then.getTime())) return '';
  const startOf = (date: Date) =>
    new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime();
  const days = Math.round((startOf(now) - startOf(then)) / DAY_MS);
  if (days <= 0) return 'today';
  if (days === 1) return 'yesterday';
  if (days < 7) return `${days} days ago`;
  if (days < 14) return 'last week';
  return new Intl.DateTimeFormat(undefined, {
    month: 'short',
    day: 'numeric',
    ...(then.getFullYear() === now.getFullYear() ? {} : { year: 'numeric' }),
  }).format(then);
}
