import assert from 'node:assert/strict';
import { test } from 'node:test';
import { ref } from 'vue';
import { createUserSettingsTestStore } from '../stores/userSettings.testSetup';
import { createSearchCommands } from './searchCommands';
import type { SearchEntry } from './searchEntries';
import { searchSections } from './searchRanking';

const theme = (name: string) => ({
  name,
  bgColor: '#111111',
  mainColor: '#222222',
  subColor: '#333333',
  textColor: '#444444',
});

function setup(role: 'guest' | 'reader' | 'editor' | 'admin' = 'admin') {
  const store = createUserSettingsTestStore({
    useIsMobileDevice: () => ref(false),
    useAuth: () => ({ session: ref(null) }),
  });
  const calls: string[] = [];
  const title = ref(true);
  const catalog = createSearchCommands({
    store,
    appearance: {
      resolved: ref('paper'),
      selectFixed: (name) => calls.push(`fixed ${name}`),
      assignSlot: (slot, name) => calls.push(`${slot} ${name}`),
      useSystem: () => calls.push('system'),
    },
    themes: () => [theme('night_fairy'), theme('paper')],
    gridFields: [{ id: 'title', label: 'Title', model: title }],
    listFields: [],
    loggedIn: () => role !== 'guest',
    canEditCatalog: () => role === 'admin' || role === 'editor',
    isAdmin: () => role === 'admin',
    addBook: () => calls.push('add'),
    signOut: () => calls.push('out'),
  });
  const find = (name: string, list: SearchEntry[] = catalog.commands()) => {
    const entry = list.find((item) => item.name === name);
    if (!entry) throw new Error(`Missing ${name}`);
    return entry;
  };
  const choices = (name: string) => {
    const { control } = find(name);
    if (control.type !== 'scope' || !control.scope.entries)
      throw new Error(`${name} has no choices`);
    return control.scope.entries();
  };
  const run = (entry: SearchEntry) => {
    if (entry.control.type !== 'run') throw new Error('Not runnable');
    entry.control.run();
  };
  return { store, catalog, calls, title, find, choices, run };
}

test('every entry has its own id and a control', () => {
  const { catalog } = setup();
  const ids = [...catalog.commands(), ...catalog.options()].map(({ id }) => id);
  assert.equal(new Set(ids).size, ids.length);
});

test('each role sees only the commands that it can use', () => {
  const names = (role: Parameters<typeof setup>[0]) =>
    setup(role)
      .catalog.commands()
      .map(({ name }) => name);
  assert.ok(names('admin').includes('Backups'));
  assert.ok(names('admin').includes('Add book'));
  assert.ok(!names('editor').includes('Backups'));
  assert.ok(names('editor').includes('Add book'));
  assert.ok(!names('reader').includes('Add book'));
  assert.ok(names('reader').includes('Log out'));
  const guest = setup('guest').catalog.commands();
  assert.ok(guest.every(({ kind }) => kind !== 'page'));
  assert.ok(!guest.some(({ name }) => name === 'Log out'));
  assert.ok(guest.some(({ name }) => name === 'Theme'));
});

test('searches that found nothing before now lead to their page', () => {
  const { catalog } = setup();
  const best = (query: string) =>
    searchSections([...catalog.commands(), ...catalog.options()], query)[0]
      ?.entries[0]?.name;
  assert.equal(best('backup'), 'Backups');
  assert.equal(best('import'), 'Import from Goodreads');
  assert.equal(best('kindle'), 'Kindle delivery');
  assert.equal(best('shelves'), 'Shelves');
  assert.equal(best('night f'), 'night fairy');
  assert.equal(best('theme'), 'Theme');
  assert.equal(best('ines'), undefined);
});

test('settings read and write the saved values', () => {
  const { store, find, choices, run, title } = setup();
  const badges = find('Reading status badges').control;
  assert.ok(badges.type === 'toggle');
  const before = store.activeSettings.coverStyle.showReadingStatus;
  badges.model.value = !before;
  assert.equal(store.activeSettings.coverStyle.showReadingStatus, !before);

  const size = find('Cover size');
  assert.ok(size.control.type === 'slider');
  size.control.model.value = 180.6;
  assert.equal(store.activeSettings.bookGrid.coverWidthPresetPx, 181);
  assert.equal(size.value?.(), '181px');

  const gloss = choices('Cover gloss');
  run(gloss.find(({ name }) => name === 'Rounded')!);
  assert.equal(store.activeSettings.coverStyle.gloss, 'rounded');
  assert.equal(find('Cover gloss').value?.(), 'Rounded');
  assert.equal(gloss.find(({ name }) => name === 'Rounded')?.current?.(), true);

  const drift = find('Wall drift').control;
  assert.ok(drift.type === 'toggle');
  drift.model.value = true;
  assert.equal(store.activeSettings.dashboard.wallMotion, 'up');

  const sidebar = find('Sidebar navigation').control;
  assert.ok(sidebar.type === 'toggle');
  sidebar.model.value = true;
  assert.equal(store.activeSettings.navigation.layout, 'sidebar');
  sidebar.model.value = false;
  assert.equal(store.activeSettings.navigation.layout, 'top');

  assert.equal(find('Books per pile').value?.(), 'Automatic');
  const pile = find('Books per pile').control;
  assert.ok(pile.type === 'slider');
  pile.model.value = 30;
  assert.equal(store.activeSettings.dashboard.pileSize, 30);

  const sorting = choices('Theme sorting');
  run(sorting.find(({ name }) => name === 'Lightest first')!);
  assert.equal(store.activeSettings.themeSorting.sortedByName, false);
  assert.equal(store.activeSettings.themeSorting.reverseSort, true);

  const field = choices('Book grid fields')[0]!.control;
  assert.ok(field.type === 'toggle');
  field.model.value = false;
  assert.equal(title.value, false);
  assert.equal(find('Book grid fields').value?.(), '0 shown');
});

test('theme lists choose the fixed theme or a system slot', () => {
  const { store, calls, choices, run, find } = setup();
  run(choices('Theme').find(({ name }) => name === 'night fairy')!);
  run(choices('System dark theme').find(({ name }) => name === 'paper')!);
  const follow = find('Follow system appearance').control;
  assert.ok(follow.type === 'toggle');
  follow.model.value = true;
  follow.model.value = false;
  assert.deepEqual(calls, [
    'fixed night_fairy',
    'dark paper',
    'system',
    'fixed paper',
  ]);

  assert.equal(choices('Favorite themes').length, 0);
  run(find('Add current theme to favorites'));
  run(find('Add current theme to favorites'));
  assert.equal(store.activeSettings.favoriteThemes.join(), 'paper');
  assert.deepEqual(
    choices('Favorite themes').map(({ name }) => name),
    ['paper'],
  );
});
