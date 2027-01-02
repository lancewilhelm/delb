import assert from 'node:assert/strict';
import test, { afterEach } from 'node:test';
import type {
  TabletBook,
  TabletCoverItem,
  TabletDevicePrefs,
  TabletReader,
} from '../types/tablet';
import {
  activeIdleScreen,
  buildScrollingRows,
  DEFAULT_TABLET_DEVICE_PREFS,
  isNightHour,
  pickOtherCover,
  stepNightHour,
  loadTabletDevicePrefs,
  MAX_COVERS_PER_ROW,
  MIN_COVERS_PER_LOOP,
  saveTabletDevicePrefs,
  selectFeaturedBook,
  shuffleCoversMixed,
  sortCoversByColorTide,
  tabletCoverUrl,
} from './tabletDisplay';

const KEY = 'delb.tabletDevicePrefs';
const originalStorage = Object.getOwnPropertyDescriptor(
  globalThis,
  'localStorage',
);

function useStorage(storage: unknown) {
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: storage,
  });
}

function memoryStorage(initial?: string) {
  const values = new Map<string, string>();
  if (initial !== undefined) values.set(KEY, initial);
  useStorage({
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => values.set(key, value),
  });
  return values;
}

afterEach(() => {
  if (originalStorage) {
    Object.defineProperty(globalThis, 'localStorage', originalStorage);
  } else {
    Reflect.deleteProperty(globalThis, 'localStorage');
  }
});

function cover(
  id: string | number,
  values: Partial<TabletCoverItem> = {},
): TabletCoverItem {
  return {
    id: String(id),
    title: `Book ${id}`,
    authors: [],
    hasCover: true,
    coverUpdatedAt: null,
    coverColor: '#123456',
    hue: 0,
    saturation: 0.5,
    lightness: 0.5,
    isNeutral: false,
    ...values,
  };
}
const library = (count: number) =>
  Array.from({ length: count }, (_, i) => cover(i));
const ids = (covers: TabletCoverItem[]) => covers.map(({ id }) => id);

test('device preferences survive a save and a load', () => {
  memoryStorage();
  const prefs: TabletDevicePrefs = {
    theme: 'nord',
    idleMode: 'rotate',
    idleRotateModes: ['scrolling-mixed', 'cover-frame'],
    idleRotateSeconds: 900,
    idleTransition: 'cut',
    idleTimeoutSeconds: 0,
    nightMode: 'on',
    nightScreen: 'lamplight',
    nightStartHour: 0,
    nightEndHour: 5,
    scanCamera: 'environment',
  };
  saveTabletDevicePrefs(prefs);
  assert.deepEqual(loadTabletDevicePrefs(), prefs);
});

test('missing or unreadable preferences use the defaults', () => {
  for (const raw of [undefined, '{broken', 'null', '4', '[]']) {
    memoryStorage(raw);
    assert.deepEqual(loadTabletDevicePrefs(), DEFAULT_TABLET_DEVICE_PREFS);
  }
});

test('the defaults cannot be changed through a loaded copy', () => {
  useStorage(undefined);
  const loaded = loadTabletDevicePrefs();
  loaded.idleTimeoutSeconds = 999;
  loaded.idleRotateModes.push('scrolling-mixed');
  assert.equal(loadTabletDevicePrefs().idleTimeoutSeconds, 120);
  assert.deepEqual(
    loadTabletDevicePrefs().idleRotateModes,
    DEFAULT_TABLET_DEVICE_PREFS.idleRotateModes,
  );
});

test('an invalid field uses its default and keeps the valid fields', () => {
  memoryStorage(
    JSON.stringify({
      theme: 'custom',
      idleMode: 'fireworks',
      idleRotateModes: ['scrolling-color', 'bogus', 'scrolling-color'],
      idleRotateSeconds: 5,
      idleTransition: 'wipe',
      idleTimeoutSeconds: -5,
      nightMode: 'off',
      nightScreen: 'sunrise',
      nightStartHour: 24,
      nightEndHour: '6',
      scanCamera: 'side',
      extra: true,
    }),
  );
  assert.deepEqual(loadTabletDevicePrefs(), {
    ...DEFAULT_TABLET_DEVICE_PREFS,
    idleRotateModes: ['scrolling-color'],
    nightMode: 'off',
  });
});

test('activeIdleScreen returns the static mode or cycles through rotation modes', () => {
  assert.equal(
    activeIdleScreen(
      { ...DEFAULT_TABLET_DEVICE_PREFS, idleMode: 'cover-frame' },
      3,
    ),
    'cover-frame',
  );
  const rotating: TabletDevicePrefs = {
    ...DEFAULT_TABLET_DEVICE_PREFS,
    idleMode: 'rotate',
    idleRotateModes: ['scrolling-color', 'scrolling-mixed', 'cover-frame'],
  };
  assert.equal(activeIdleScreen(rotating, 0), 'scrolling-color');
  assert.equal(activeIdleScreen(rotating, 1), 'scrolling-mixed');
  assert.equal(activeIdleScreen(rotating, 2), 'cover-frame');
  assert.equal(activeIdleScreen(rotating, 3), 'scrolling-color');
});

test('selectFeaturedBook cycles across opted-in readers with active reader first', () => {
  const mkBook = (id: string): TabletBook => ({
    id,
    title: `Book ${id}`,
    authors: [],
    pageCount: 200,
    hasCover: false,
    coverUpdatedAt: null,
    status: 'reading',
    progressPercent: 50,
    progressPage: 100,
    rating: null,
    tbrRank: null,
    coverColor: '#123456',
    coverTextColor: '#ffffff',
  });
  const readers: TabletReader[] = [
    {
      userId: 'u1',
      name: 'Alex',
      isSelf: true,
      canUpdate: true,
      reading: [mkBook('b1')],
      queue: [],
      finishedCount: 0,
    },
    {
      userId: 'u2',
      name: 'Sam',
      isSelf: false,
      canUpdate: true,
      reading: [mkBook('b2')],
      queue: [],
      finishedCount: 0,
    },
  ];
  assert.equal(selectFeaturedBook(readers, 'u2', 0).book?.id, 'b2');
  assert.equal(selectFeaturedBook(readers, 'u2', 0).readerName, 'Sam');
  assert.equal(selectFeaturedBook(readers, 'u2', 1).book?.id, 'b1');
  assert.equal(selectFeaturedBook(readers, 'u2', 1).readerName, 'Alex');
  assert.equal(selectFeaturedBook(readers, 'u2', 2).book?.id, 'b2');
});

test('blocked storage does not raise an error', () => {
  const blocked = () => {
    throw new Error('blocked');
  };
  useStorage({ getItem: blocked, setItem: blocked });
  assert.deepEqual(loadTabletDevicePrefs(), DEFAULT_TABLET_DEVICE_PREFS);
  assert.doesNotThrow(() => saveTabletDevicePrefs(DEFAULT_TABLET_DEVICE_PREFS));
});

test('night hours follow the mode and can pass midnight', () => {
  const night = (hour: number, prefs: Partial<TabletDevicePrefs> = {}) =>
    isNightHour(new Date(2027, 0, 1, hour, 30), {
      ...DEFAULT_TABLET_DEVICE_PREFS,
      ...prefs,
    });
  assert.deepEqual(
    [21, 22, 23, 0, 6, 7, 12].map((hour) => night(hour)),
    [false, true, true, true, true, false, false],
  );
  const early = { nightStartHour: 1, nightEndHour: 6 };
  assert.deepEqual(
    [0, 1, 5, 6].map((hour) => night(hour, early)),
    [false, true, true, false],
  );
  assert.equal(night(8, { nightStartHour: 8, nightEndHour: 8 }), false);
  assert.equal(night(12, { nightMode: 'on' }), true);
  assert.equal(night(23, { nightMode: 'off' }), false);
});

test('the color tide runs from red to purple and then through neutrals', () => {
  const covers = [
    cover('white', { isNeutral: true, hue: 50, lightness: 0.98 }),
    cover('blue', { hue: 220 }),
    cover('black', { isNeutral: true, hue: 200, lightness: 0.05 }),
    cover('purple', { hue: 285 }),
    cover('green', { hue: 130 }),
    cover('crimson', { hue: 352 }),
    cover('gray', { isNeutral: true, hue: 0, lightness: 0.5 }),
    cover('yellow', { hue: 52 }),
    cover('red', { hue: 4 }),
    cover('orange', { hue: 28 }),
  ];
  const before = ids(covers);
  assert.deepEqual(ids(sortCoversByColorTide(covers)), [
    'crimson',
    'red',
    'orange',
    'yellow',
    'green',
    'blue',
    'purple',
    'black',
    'gray',
    'white',
  ]);
  assert.deepEqual(ids(covers), before);
});

test('the mixed order is repeatable and keeps every cover', () => {
  const covers = library(50);
  const mixed = ids(shuffleCoversMixed(covers, 7));
  assert.deepEqual(mixed, ids(shuffleCoversMixed(covers, 7)));
  assert.notDeepEqual(mixed, ids(shuffleCoversMixed(covers, 8)));
  assert.notDeepEqual(mixed, ids(covers));
  assert.deepEqual([...mixed].sort(), ids(covers).sort());
  assert.deepEqual(shuffleCoversMixed([]), []);
});

test('the mixed order separates repeated covers, also across the loop', () => {
  const lists = [
    [...library(5), ...library(5), ...library(5)],
    [...library(4), ...library(1), ...library(1)],
    [...library(3), ...library(2), ...library(1)],
  ];
  for (const covers of lists) {
    for (let seed = 0; seed < 50; seed++) {
      const mixed = ids(shuffleCoversMixed(covers, seed));
      assert.equal(mixed.length, covers.length);
      mixed.forEach((id, i) =>
        assert.notEqual(id, mixed[(i + 1) % mixed.length]),
      );
    }
  }
});

test('rows loop without a gap for any library size', () => {
  for (const count of [1, 2, 3, 7, 8, 10, 15, 23, 24, 25, 42, 43, 120, 5000]) {
    const rows = buildScrollingRows(library(count));
    assert.equal(rows.length, 3);
    for (const row of rows) {
      const half = row.length / 2;
      const loop = ids(row.slice(0, half));
      assert.deepEqual(loop, ids(row.slice(half)), `${count} books`);
      assert.ok(half >= MIN_COVERS_PER_LOOP, `${count} books`);
      assert.ok(half <= MAX_COVERS_PER_ROW, `${count} books`);
      if (count > 1) {
        loop.forEach((id, i) => assert.notEqual(id, loop[(i + 1) % half]));
      }
    }
  }
  assert.deepEqual(buildScrollingRows([]), []);
});

test('large libraries show different books from the whole order in each row', () => {
  const rows = buildScrollingRows(library(120));
  const shown = rows.flatMap((row) => ids(row.slice(0, row.length / 2)));
  assert.equal(new Set(shown).size, 3 * MAX_COVERS_PER_ROW);
  assert.ok(Math.max(...shown.map(Number)) > 110);
});

test('medium libraries show every book once', () => {
  const rows = buildScrollingRows(library(25));
  const shown = rows.flatMap((row) => ids(row.slice(0, row.length / 2)));
  assert.equal(shown.length, 25);
  assert.equal(new Set(shown).size, 25);
});

test('small libraries start each row at a different book', () => {
  const rows = buildScrollingRows(library(10));
  assert.equal(new Set(rows.map((row) => row[0]!.id)).size, 3);
});

test('the row count can change and repeated books count once', () => {
  assert.equal(buildScrollingRows(library(40), 2).length, 2);
  assert.deepEqual(buildScrollingRows(library(40), 0), []);
  const rows = buildScrollingRows([...library(30), ...library(30)]);
  const shown = rows.flatMap((row) => ids(row.slice(0, row.length / 2)));
  assert.equal(shown.length, 30);
});

test('cover URLs match the rest of the app', () => {
  const book = {
    id: 'b/1',
    hasCover: true,
    coverUpdatedAt: '2026-01-01T00:00:00Z',
  };
  assert.equal(
    tabletCoverUrl(book),
    '/api/books/b%2F1/cover?variant=thumb&v=1767225600000',
  );
  assert.equal(
    tabletCoverUrl({ ...book, coverUpdatedAt: null }, 'source'),
    '/api/books/b%2F1/cover?variant=source',
  );
  assert.equal(tabletCoverUrl({ ...book, hasCover: false }), null);
});

test('a night hour wraps around midnight and skips the other hour', () => {
  const prefs = {
    ...DEFAULT_TABLET_DEVICE_PREFS,
    nightStartHour: 23,
    nightEndHour: 1,
  };
  assert.equal(stepNightHour(prefs, 'nightStartHour', 1), 0);
  assert.equal(stepNightHour(prefs, 'nightEndHour', -1), 0);
  const close = { ...prefs, nightStartHour: 0 };
  assert.equal(stepNightHour(close, 'nightStartHour', 1), 2);
  assert.equal(stepNightHour(close, 'nightEndHour', -1), 23);
});

test('another cover is never one that is already shown', () => {
  const all = [cover('a'), cover('b'), cover('c')];
  assert.equal(pickOtherCover(all, [all[0]!, all[2]!])?.id, 'b');
  assert.equal(pickOtherCover(all, [all[0]!], () => 0.99)?.id, 'c');
  assert.equal(pickOtherCover(all, all), null);
  assert.equal(pickOtherCover([], []), null);
});
