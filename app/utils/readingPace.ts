/** Words per minute, until the reader's own pace is known. */
export const DEFAULT_WORDS_PER_MINUTE = 250;
const MIN_WORDS_PER_MINUTE = 80;
const MAX_WORDS_PER_MINUTE = 900;

export function normalizeWordsPerMinute(value: unknown): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) {
    return DEFAULT_WORDS_PER_MINUTE;
  }
  return Math.round(
    Math.min(MAX_WORDS_PER_MINUTE, Math.max(MIN_WORDS_PER_MINUTE, value)),
  );
}

const CJK = /[\p{sc=Han}\p{sc=Hiragana}\p{sc=Katakana}]/gu;

/** Count words. Two characters count as one word in Chinese and Japanese. */
export function countWords(text: string): number {
  const characters = text.match(CJK)?.length ?? 0;
  const spaced = text.replace(CJK, ' ').match(/[\p{L}\p{N}]\S*/gu)?.length ?? 0;
  return spaced + Math.round(characters / 2);
}

export type PageView = {
  section: number;
  page: number;
  pages: number;
  /** Words in the section. */
  words: number;
};

/**
 * Learn a reader's pace from how long each page stays open. Only a turn to
 * the next page says anything: jumps, resizing, and going back do not.
 */
export function createPaceTracker(
  wordsPerMinute: number,
  now: () => number = () => performance.now(),
) {
  let pace = normalizeWordsPerMinute(wordsPerMinute);
  let shown: (PageView & { since: number }) | null = null;

  function show(view: PageView | null) {
    const last = shown;
    if (
      last &&
      view &&
      last.section === view.section &&
      last.page === view.page &&
      last.pages === view.pages
    ) {
      return;
    }
    shown = view && { ...view, since: now() };
    if (!last || !view) return;
    if (
      view.section !== last.section ||
      view.pages !== last.pages ||
      view.page !== last.page + 1
    ) {
      return;
    }
    const words = last.words / last.pages;
    const seconds = (now() - last.since) / 1000;
    // A nearly empty page, a page that was skipped, or one left open while
    // the reader was away does not show how fast they read.
    if (words < 40 || seconds < 4 || seconds > 300) return;
    const measured = (words / seconds) * 60;
    if (measured < 60 || measured > 700) return;
    // One slow page moves the pace only a little.
    pace = pace * 0.9 + measured * 0.1;
  }

  return {
    show,
    /** Stop timing the page, such as while a menu covers it. */
    pause: () => {
      shown = null;
    },
    get wordsPerMinute() {
      return normalizeWordsPerMinute(pace);
    },
  };
}

/** Such as "5 min" or "1 h 10 min". */
export function formatReadingTime(words: number, wordsPerMinute: number) {
  const minutes = Math.max(1, Math.ceil(words / wordsPerMinute));
  if (minutes < 60) return `${minutes} min`;
  const rest = minutes % 60;
  return `${Math.floor(minutes / 60)} h${rest ? ` ${rest} min` : ''}`;
}

/** A typical chapter file has about one word in seven bytes. */
const TYPICAL_WORDS_PER_BYTE = 1 / 7;
/** The typical value counts as much as this many bytes of measured text. */
const TYPICAL_WEIGHT = 20000;

/**
 * Estimate the words in sections that are not open yet. Only their file sizes
 * are known, so the sections that were opened show how many words this book
 * has for its size.
 */
export function createWordEstimate(sections: { size: number }[]) {
  const measured = new Map<number, number>();

  return {
    measure: (section: number, words: number) => {
      if (words > 0 && sections[section]) measured.set(section, words);
    },
    /** Words after `section`, up to and including `last`. */
    wordsAfter: (section: number, last: number) => {
      let words = TYPICAL_WEIGHT * TYPICAL_WORDS_PER_BYTE;
      let bytes = TYPICAL_WEIGHT;
      for (const [i, count] of measured) {
        words += count;
        bytes += sections[i]!.size;
      }
      let left = 0;
      for (let i = section + 1; i <= last; i++) {
        left += measured.get(i) ?? ((sections[i]?.size ?? 0) * words) / bytes;
      }
      return left;
    },
  };
}
