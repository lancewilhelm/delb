import type {
  TabletBook,
  TabletCoverItem,
  TabletDevicePrefs,
  TabletIdleMode,
  TabletIdleTransition,
  TabletNightMode,
  TabletNightScreen,
  TabletReader,
  TabletStaticIdleMode,
} from '../types/tablet';
import { buildBookCoverUrl } from './covers';
import { isKnownThemeName } from './themePreference';

const STORAGE_KEY = 'delb.tabletDevicePrefs';
const STATIC_IDLE_MODES: TabletStaticIdleMode[] = [
  'scrolling-color',
  'scrolling-mixed',
  'cover-frame',
];
const IDLE_MODES: TabletIdleMode[] = [...STATIC_IDLE_MODES, 'rotate'];
const IDLE_TRANSITIONS: TabletIdleTransition[] = ['fade', 'cut'];
const NIGHT_MODES: TabletNightMode[] = ['auto', 'on', 'off'];
const NIGHT_SCREENS: TabletNightScreen[] = [
  'clock',
  'tide',
  'bedside',
  'lamplight',
];
const MIN_IDLE_SECONDS = 10;
const MIN_ROTATE_SECONDS = 30;
const MAX_IDLE_SECONDS = 24 * 60 * 60;

/** Each row stays small enough for a tablet with 2 GB of memory. */
export const MAX_COVERS_PER_ROW = 14;
/** One loop of a row must be wider than the screen, or a gap would show. */
export const MIN_COVERS_PER_LOOP = 8;

export const DEFAULT_TABLET_DEVICE_PREFS: TabletDevicePrefs = {
  theme: null,
  idleMode: 'scrolling-color',
  idleRotateModes: ['scrolling-color', 'cover-frame'],
  idleRotateSeconds: 300,
  idleTransition: 'fade',
  idleTimeoutSeconds: 120,
  nightMode: 'auto',
  nightScreen: 'clock',
  nightStartHour: 22,
  nightEndHour: 7,
  // The tablet usually stands with its back to a wall or in a dock.
  scanCamera: 'user',
};

function numberInRange(
  value: unknown,
  min: number,
  max: number,
  fallback: number,
): number {
  return Number.isInteger(value) &&
    (value as number) >= min &&
    (value as number) <= max
    ? (value as number)
    : fallback;
}

function normalizeRotateModes(value: unknown): TabletStaticIdleMode[] {
  if (!Array.isArray(value))
    return [...DEFAULT_TABLET_DEVICE_PREFS.idleRotateModes];
  const seen = new Set<TabletStaticIdleMode>();
  for (const item of value) {
    const match = STATIC_IDLE_MODES.find((mode) => mode === item);
    if (match) seen.add(match);
  }
  return seen.size
    ? [...seen]
    : [...DEFAULT_TABLET_DEVICE_PREFS.idleRotateModes];
}

function normalizePrefs(value: unknown): TabletDevicePrefs {
  const raw = (
    value && typeof value === 'object' ? value : {}
  ) as Partial<TabletDevicePrefs>;
  const defaults = DEFAULT_TABLET_DEVICE_PREFS;
  return {
    // The custom palette belongs to an account, so a device cannot choose it.
    theme:
      isKnownThemeName(raw.theme) && raw.theme !== 'custom' ? raw.theme : null,
    idleMode:
      IDLE_MODES.find((mode) => mode === raw.idleMode) ?? defaults.idleMode,
    idleRotateModes: normalizeRotateModes(raw.idleRotateModes),
    idleRotateSeconds: numberInRange(
      raw.idleRotateSeconds,
      MIN_ROTATE_SECONDS,
      MAX_IDLE_SECONDS,
      defaults.idleRotateSeconds,
    ),
    idleTransition:
      IDLE_TRANSITIONS.find((mode) => mode === raw.idleTransition) ??
      defaults.idleTransition,
    idleTimeoutSeconds:
      raw.idleTimeoutSeconds === 0
        ? 0
        : numberInRange(
            raw.idleTimeoutSeconds,
            MIN_IDLE_SECONDS,
            MAX_IDLE_SECONDS,
            defaults.idleTimeoutSeconds,
          ),
    nightMode:
      NIGHT_MODES.find((mode) => mode === raw.nightMode) ?? defaults.nightMode,
    nightScreen:
      NIGHT_SCREENS.find((screen) => screen === raw.nightScreen) ??
      defaults.nightScreen,
    nightStartHour: numberInRange(
      raw.nightStartHour,
      0,
      23,
      defaults.nightStartHour,
    ),
    nightEndHour: numberInRange(raw.nightEndHour, 0, 23, defaults.nightEndHour),
    scanCamera:
      raw.scanCamera === 'environment' ? 'environment' : defaults.scanCamera,
  };
}

/** Reads the preferences of this device. Each invalid field uses its default. */
export function loadTabletDevicePrefs(): TabletDevicePrefs {
  try {
    return normalizePrefs(
      JSON.parse(localStorage.getItem(STORAGE_KEY) ?? 'null'),
    );
  } catch {
    return {
      ...DEFAULT_TABLET_DEVICE_PREFS,
      idleRotateModes: [...DEFAULT_TABLET_DEVICE_PREFS.idleRotateModes],
    };
  }
}

export function saveTabletDevicePrefs(prefs: TabletDevicePrefs): void {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(normalizePrefs(prefs)));
  } catch {
    // Storage can be full or blocked. The display still works without it.
  }
}

/** Picks the idle screen for the current rotation step. */
export function activeIdleScreen(
  prefs: TabletDevicePrefs,
  rotationStep: number,
): TabletStaticIdleMode {
  if (prefs.idleMode !== 'rotate') return prefs.idleMode;
  const modes = prefs.idleRotateModes.length
    ? prefs.idleRotateModes
    : DEFAULT_TABLET_DEVICE_PREFS.idleRotateModes;
  const index =
    ((Math.trunc(rotationStep) % modes.length) + modes.length) % modes.length;
  return modes[index]!;
}

/**
 * Picks a featured book for Cover frame and the night clock. When rotating,
 * higher steps cycle through every opted-in reader's books in progress.
 */
export function selectFeaturedBook(
  readers: TabletReader[],
  activeReaderId: string,
  step = 0,
): { book: TabletBook | null; readerName: string | null } {
  const showNames = readers.length > 1;
  const preferred =
    readers.find((reader) => reader.userId === activeReaderId) ??
    readers[0] ??
    null;
  const orderedReaders = preferred
    ? [
        preferred,
        ...readers.filter((reader) => reader.userId !== preferred.userId),
      ]
    : readers;

  const readingEntries: { book: TabletBook; readerName: string | null }[] = [];
  for (const reader of orderedReaders) {
    for (const book of reader.reading) {
      readingEntries.push({
        book,
        readerName: showNames ? reader.name : null,
      });
    }
  }
  if (readingEntries.length) {
    const index =
      ((Math.trunc(step) % readingEntries.length) + readingEntries.length) %
      readingEntries.length;
    return readingEntries[index]!;
  }
  if (preferred?.queue[0]) {
    return {
      book: preferred.queue[0],
      readerName: showNames ? preferred.name : null,
    };
  }
  return { book: null, readerName: null };
}

/** The start hour is part of the night and the end hour is not. */
export function isNightHour(now: Date, prefs: TabletDevicePrefs): boolean {
  if (prefs.nightMode !== 'auto') return prefs.nightMode === 'on';
  const hour = now.getHours();
  const { nightStartHour: start, nightEndHour: end } = prefs;
  return start <= end
    ? hour >= start && hour < end
    : hour >= start || hour < end;
}

/** Moves a night hour by one. It skips the other hour, so a night never is empty. */
export function stepNightHour(
  prefs: TabletDevicePrefs,
  field: 'nightStartHour' | 'nightEndHour',
  step: 1 | -1,
): number {
  const other =
    field === 'nightStartHour' ? prefs.nightEndHour : prefs.nightStartHour;
  const next = (prefs[field] + step + 24) % 24;
  return next === other ? (next + step + 24) % 24 : next;
}

/** Crimson hues just below 360 degrees sort with the other reds. */
function tideHue(hue: number): number {
  return (((hue + 15) % 360) + 360) % 360;
}

/**
 * Orders covers from red to purple. Neutral covers follow from dark to light,
 * so dark covers meet purple and pale covers meet red when the row repeats.
 */
export function sortCoversByColorTide(
  covers: TabletCoverItem[],
): TabletCoverItem[] {
  return [...covers].sort((a, b) => {
    if (a.isNeutral !== b.isNeutral) return a.isNeutral ? 1 : -1;
    const byColor = a.isNeutral ? 0 : tideHue(a.hue) - tideHue(b.hue);
    return byColor || a.lightness - b.lightness || a.id.localeCompare(b.id);
  });
}

/** Picks a random cover that is not in `shown`, or null when all of them are. */
export function pickOtherCover(
  covers: TabletCoverItem[],
  shown: TabletCoverItem[],
  random: () => number = Math.random,
): TabletCoverItem | null {
  const ids = new Set(shown.map((cover) => cover.id));
  const others = covers.filter((cover) => !ids.has(cover.id));
  return others[Math.floor(random() * others.length)] ?? null;
}

/** Mulberry32, a small generator that returns the same values for a seed. */
function seededRandom(seed: number): () => number {
  let state = seed >>> 0;
  return () => {
    state = (state + 0x6d2b79f5) >>> 0;
    let t = state;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/**
 * Shuffles covers in a repeatable way. Copies of one book are never adjacent,
 * including across the loop, unless they fill more than half of the list.
 */
export function shuffleCoversMixed(
  covers: TabletCoverItem[],
  seed = 1,
): TabletCoverItem[] {
  const random = seededRandom(seed);
  const shuffled = [...covers];
  for (let i = shuffled.length - 1; i > 0; i--) {
    const j = Math.floor(random() * (i + 1));
    [shuffled[i], shuffled[j]] = [shuffled[j]!, shuffled[i]!];
  }

  const groups = new Map<string, TabletCoverItem[]>();
  for (const cover of shuffled) {
    const group = groups.get(cover.id);
    if (group) group.push(cover);
    else groups.set(cover.id, [cover]);
  }
  if (groups.size === shuffled.length) return shuffled;

  // Largest groups first, into the even positions and then the odd positions.
  const grouped = [...groups.values()]
    .sort((a, b) => b.length - a.length)
    .flat();
  const evenCount = Math.ceil(grouped.length / 2);
  return grouped.map(
    (_, i) => grouped[i % 2 ? evenCount + (i - 1) / 2 : i / 2]!,
  );
}

function sampleEvenly<T>(items: T[], count: number): T[] {
  if (items.length <= count) return items;
  return Array.from(
    { length: count },
    (_, i) => items[Math.floor((i * items.length) / count)]!,
  );
}

/**
 * Splits ordered covers into rows that loop. The second half of each row is a
 * copy of the first half, so a `-50%` translation ends where it started.
 */
export function buildScrollingRows(
  covers: TabletCoverItem[],
  rowCount = 3,
): TabletCoverItem[][] {
  const unique = [...new Map(covers.map((c) => [c.id, c])).values()];
  if (!unique.length || rowCount < 1) return [];

  const fillsEveryRow = unique.length >= rowCount * MIN_COVERS_PER_LOOP;
  const picked = sampleEvenly(unique, rowCount * MAX_COVERS_PER_ROW);

  return Array.from({ length: rowCount }, (_, row) => {
    let loop: TabletCoverItem[];
    if (fillsEveryRow) {
      // Dealing in turn keeps neighbors in the order close together on screen.
      loop = picked.filter((_, i) => i % rowCount === row);
    } else {
      // Small libraries share covers, so each row starts at a different book.
      const start = Math.floor((row * unique.length) / rowCount);
      const turned = [...unique.slice(start), ...unique.slice(0, start)];
      const once = sampleEvenly(turned, MAX_COVERS_PER_ROW);
      const repeats = Math.ceil(MIN_COVERS_PER_LOOP / once.length);
      loop = Array.from({ length: repeats }, () => once).flat();
    }
    return [...loop, ...loop];
  });
}

export function tabletCoverUrl(
  book: { id: string; hasCover: boolean; coverUpdatedAt: string | null },
  variant: 'thumb' | 'source' = 'thumb',
): string | null {
  if (!book.id || !book.hasCover) return null;
  return buildBookCoverUrl({
    bookId: book.id,
    variant,
    updatedAt: book.coverUpdatedAt,
  });
}
