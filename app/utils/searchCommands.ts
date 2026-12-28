import type { Ref } from 'vue';
import {
  MAX_APP_TOP_PADDING,
  useAppTopPadding,
} from '~/composables/useAppTopPadding';
import type { useUserSettingsStore } from '~/stores/userSettings';
import type { BookshelfDesign, BookshelfTexture } from '~/stores/userSettings';
import {
  DEFAULT_APPEARANCE_CONTRAST,
  MAX_APPEARANCE_CONTRAST,
  MIN_APPEARANCE_CONTRAST,
} from './appearanceContrast';
import { BOOKSHELF_DESIGN_LABELS } from './bookshelfStyle';
import { COVER_GLOSS_OPTIONS, type CoverGloss } from './covers';
import {
  CARD_ART_LABELS,
  CARD_ART_STYLES,
  DEFAULT_CUSTOM_PILE_SIZE,
  MAX_PILE_SIZE,
  MAX_POUR_SPEED,
  MAX_WALL_DRIFT_SPEED,
  MIN_POUR_SPEED,
  MIN_WALL_DRIFT_SPEED,
  type CardArtDefault,
  type LibraryArtStyle,
  type PilePourMode,
  type PileSize,
  type WallMotion,
} from './dashboardArt';
import {
  bookTitleFonts,
  fontFamilyOptions,
  type BookTitleFont,
  type FontFamily,
} from './fontFamilies';
import {
  CATALOG_NAV_ITEMS,
  HOME_NAV_ITEM,
  PRIMARY_NAV_ITEMS,
  type NavigationLayout,
} from './navItems';
import type { SearchControl, SearchEntry, SearchTheme } from './searchEntries';

type FieldSwitch = { id: string; label: string; model: Ref<boolean> };
type ThemeSlot = 'fixed' | 'light' | 'dark' | 'favorites';

export type SearchCommandSources = {
  store: Pick<
    ReturnType<typeof useUserSettingsStore>,
    'activeSettings' | 'settingRef' | 'mobileSettingRef' | 'updateSettings'
  >;
  appearance: {
    resolved: Ref<string>;
    selectFixed: (theme: string) => void;
    assignSlot: (slot: 'light' | 'dark', theme: string) => void;
    useSystem: () => void;
  };
  /** Every theme, the custom one included. */
  themes: () => SearchTheme[];
  gridFields: FieldSwitch[];
  listFields: FieldSwitch[];
  loggedIn: () => boolean;
  canEditCatalog: () => boolean;
  isAdmin: () => boolean;
  addBook: () => void;
  signOut: () => void;
};

/** Wraps a computed-like getter and setter as a ref that controls can write. */
function modelOf<T>(get: () => T, set: (value: T) => void): Ref<T> {
  return {
    get value() {
      return get();
    },
    set value(next) {
      set(next);
    },
  } as Ref<T>;
}

/**
 * Everything the search window offers besides library records. The settings are
 * built once and read the store live; `commands` applies the account's role.
 */
export function createSearchCommands(sources: SearchCommandSources) {
  const { store, appearance } = sources;

  // --- Settings
  function setting(
    name: string,
    group: string,
    icon: string,
    control: SearchControl,
    extra: Partial<SearchEntry> = {},
  ): SearchEntry {
    const value =
      control.type === 'slider' || control.type === 'number'
        ? () =>
            `${control.model.value}${control.type === 'slider' ? (control.suffix ?? '') : ''}`
        : undefined;
    return {
      id: `setting:${group}:${name}`,
      kind: 'setting',
      name,
      detail: group,
      icon,
      control,
      value,
      ...extra,
    };
  }
  const toggle = (path: string): SearchControl => ({
    type: 'toggle',
    model: store.settingRef<boolean>(path),
  });
  const slider = (
    model: Ref<number>,
    min: number,
    max: number,
    suffix = '',
    step = 1,
  ): SearchControl => ({
    type: 'slider',
    model: modelOf(
      () => model.value,
      (value) => {
        model.value = Math.round(value);
      },
    ),
    min,
    max,
    step,
    suffix,
  });
  const numberPath = (path: string) => store.settingRef<number>(path);

  /** A setting that is one of a few named values. */
  function choice<T extends string>(
    name: string,
    group: string,
    icon: string,
    model: Ref<T>,
    options: readonly { value: T; label: string }[],
    extra: Partial<SearchEntry> = {},
  ): SearchEntry {
    return setting(
      name,
      group,
      icon,
      {
        type: 'scope',
        scope: {
          id: `choice:${group}:${name}`,
          label: name,
          entries: () =>
            options.map(({ value, label }) => ({
              id: `choice:${group}:${name}:${value}`,
              kind: 'setting',
              name: label,
              icon,
              control: {
                type: 'run',
                run: () => {
                  model.value = value;
                },
              },
              current: () => model.value === value,
            })),
        },
      },
      {
        value: () =>
          options.find(({ value }) => value === model.value)?.label ?? '',
        ...extra,
      },
    );
  }

  function fieldList(
    name: string,
    group: string,
    icon: string,
    fields: FieldSwitch[],
    panel: 'grid-fields' | 'list-fields',
  ): SearchEntry {
    const reorder: SearchEntry = {
      id: `fields:${panel}:reorder`,
      kind: 'setting',
      name: 'Reorder fields',
      icon: 'lucide:list-ordered',
      control: {
        type: 'scope',
        scope: { id: `panel:${panel}`, label: 'Reorder fields', panel },
      },
    };
    return setting(
      name,
      group,
      icon,
      {
        type: 'scope',
        scope: {
          id: `fields:${panel}`,
          label: name,
          entries: () => [
            ...fields.map(({ id, label, model }): SearchEntry => ({
              id: `fields:${panel}:${id}`,
              kind: 'setting',
              name: label,
              icon: 'lucide:columns-3',
              control: { type: 'toggle', model },
            })),
            reorder,
          ],
        },
      },
      {
        value: () =>
          `${fields.filter(({ model }) => model.value).length} shown`,
        keywords: `show hide reorder order columns ${fields.map(({ label }) => label).join(' ')}`,
      },
    );
  }

  // --- Themes
  const favorites = () => store.activeSettings.favoriteThemes ?? [];
  const displayName = (theme: string) => theme.replaceAll('_', ' ');

  function themeEntries(slot: ThemeSlot): SearchEntry[] {
    const chosen = () =>
      slot === 'light' || slot === 'dark'
        ? store.activeSettings.themePreference[slot]
        : appearance.resolved.value;
    return sources
      .themes()
      .filter(({ name }) => slot !== 'favorites' || favorites().includes(name))
      .map((theme) => ({
        id: `theme:${slot}:${theme.name}`,
        kind: 'setting',
        name: displayName(theme.name),
        detail: 'Theme',
        icon: 'lucide:palette',
        theme,
        option: true,
        control: {
          type: 'run',
          run: () => {
            if (slot === 'light' || slot === 'dark')
              appearance.assignSlot(slot, theme.name);
            else appearance.selectFixed(theme.name);
          },
        },
        current: () => chosen() === theme.name,
      }));
  }
  function themePicker(
    name: string,
    icon: string,
    slot: ThemeSlot,
    value: () => string,
    keywords = '',
  ) {
    return setting(
      name,
      'Themes',
      icon,
      {
        type: 'scope',
        scope: {
          id: `themes:${slot}`,
          label: name,
          entries: () => themeEntries(slot),
        },
      },
      { value, keywords },
    );
  }

  const fontOptions = (): SearchEntry[] =>
    fontFamilyOptions.map((font: FontFamily) => ({
      id: `font:${font}`,
      kind: 'setting',
      name: font,
      detail: 'Interface font',
      icon: 'ri:font-family',
      option: true,
      control: {
        type: 'run',
        run: () => void store.updateSettings({ fontFamily: font }),
      },
      current: () => store.activeSettings.fontFamily === font,
    }));

  const themeSorting = modelOf(
    () => {
      const { sortedByName, reverseSort } = store.activeSettings.themeSorting;
      return `${sortedByName ? 'name' : 'brightness'}-${reverseSort ? 'down' : 'up'}`;
    },
    (value) => {
      void store.updateSettings({
        themeSorting: {
          sortedByName: value.startsWith('name'),
          reverseSort: value.endsWith('down'),
        },
      });
    },
  );

  // --- Dashboard
  const pileSize = store.settingRef<PileSize>('dashboard.pileSize');
  const speed = (path: string, min: number, max: number) =>
    slider(numberPath(path), min, max);

  const navigationLayout =
    store.settingRef<NavigationLayout>('navigation.layout');
  const coverLimitHint = 'Up to 25 books.';
  const coverLimit = (
    name: string,
    key: string,
    keywords = 'max maximum cover count',
  ) =>
    setting(
      name,
      'Cover style',
      'lucide:images',
      {
        type: 'number',
        model: numberPath(`coverStyle.${key}MaxCovers`),
        hint: coverLimitHint,
      },
      { keywords },
    );

  const settings: SearchEntry[] = [
    themePicker(
      'Theme',
      'lucide:palette',
      'fixed',
      () => displayName(appearance.resolved.value),
      'color dark light',
    ),
    themePicker(
      'Favorite themes',
      'lucide:star',
      'favorites',
      () => `${favorites().length} saved`,
    ),
    themePicker('System light theme', 'lucide:sun', 'light', () =>
      displayName(store.activeSettings.themePreference.light),
    ),
    themePicker('System dark theme', 'lucide:moon', 'dark', () =>
      displayName(store.activeSettings.themePreference.dark),
    ),
    setting(
      'Follow system appearance',
      'Themes',
      'lucide:monitor',
      {
        type: 'toggle',
        model: modelOf(
          () => store.activeSettings.themePreference.mode === 'system',
          (on) => {
            if (on) appearance.useSystem();
            else appearance.selectFixed(appearance.resolved.value);
          },
        ),
      },
      { keywords: 'dark light mode automatic' },
    ),
    setting(
      'Contrast',
      'Themes',
      'lucide:contrast',
      slider(
        numberPath('appearanceContrast'),
        MIN_APPEARANCE_CONTRAST,
        MAX_APPEARANCE_CONTRAST,
        '%',
        5,
      ),
    ),
    setting(
      'Custom theme colors',
      'Themes',
      'lucide:paintbrush',
      {
        type: 'scope',
        scope: {
          id: 'panel:custom-theme',
          label: 'Custom theme colors',
          panel: 'custom-theme',
        },
      },
      { keywords: 'edit' },
    ),
    choice(
      'Theme sorting',
      'Themes',
      'lucide:arrow-down-a-z',
      themeSorting,
      [
        { value: 'name-up', label: 'Name, A to Z' },
        { value: 'name-down', label: 'Name, Z to A' },
        { value: 'brightness-up', label: 'Darkest first' },
        { value: 'brightness-down', label: 'Lightest first' },
      ],
      { keywords: 'order brightness' },
    ),
    setting(
      'Interface font',
      'Font',
      'ri:font-family',
      {
        type: 'scope',
        scope: {
          id: 'choice:font',
          label: 'Interface font',
          entries: fontOptions,
        },
      },
      {
        value: () => store.activeSettings.fontFamily,
        keywords: 'family typeface',
      },
    ),
    choice<BookTitleFont>(
      'Book title font',
      'Font',
      'lucide:heading',
      store.settingRef('bookTitleFont'),
      bookTitleFonts.map((value) => ({
        value,
        label: value === 'interface' ? 'Interface font' : value,
      })),
      { keywords: 'serif typeface' },
    ),
    choice<CoverGloss>(
      'Cover gloss',
      'Cover style',
      'mage:stars-b-fill',
      store.settingRef('coverStyle.gloss'),
      COVER_GLOSS_OPTIONS,
    ),
    setting(
      'Spine gloss',
      'Cover style',
      'lucide:sparkles',
      toggle('coverStyle.detailSpineGloss'),
    ),
    setting(
      'Show spine on book details',
      'Cover style',
      'lucide:panel-left',
      toggle('coverStyle.showDetailSpine'),
    ),
    setting(
      'Rounded covers',
      'Cover style',
      'lucide:squircle',
      toggle('coverStyle.roundedRight'),
      { keywords: 'right corners edge' },
    ),
    setting(
      'Grayscale covers',
      'Cover style',
      'lucide:contrast',
      toggle('coverStyle.grayscale'),
      { keywords: 'filter black white' },
    ),
    setting(
      'Reading status badges',
      'Cover style',
      'lucide:badge-check',
      toggle('coverStyle.showReadingStatus'),
    ),
    setting(
      'Physical and audiobook badges',
      'Cover style',
      'lucide:copy',
      toggle('coverStyle.showCopyIndicators'),
      { keywords: 'copy indicators' },
    ),
    coverLimit('Cover limit for authors', 'authors'),
    coverLimit('Cover limit for series', 'series'),
    coverLimit('Cover limit for publishers', 'publishers'),
    coverLimit('Cover limit for tags and genres', 'tags'),
    setting(
      'Cover size',
      'Book grid',
      'lucide:ruler-dimension-line',
      slider(numberPath('bookGrid.coverWidthPresetPx'), 100, 250, 'px'),
      { keywords: 'width minimum' },
    ),
    setting(
      'Cover gap',
      'Book grid',
      'lucide:align-horizontal-space-around',
      slider(numberPath('bookGrid.gap'), 2, 100, 'px'),
      { keywords: 'space spacing between' },
    ),
    setting(
      'Stretch covers to fill each row',
      'Book grid',
      'lucide:arrow-left-right',
      toggle('bookGrid.dynamicCoverSizing'),
      { keywords: 'dynamic cover sizing' },
    ),
    fieldList(
      'Book grid fields',
      'Book grid',
      'lucide:layout-grid',
      sources.gridFields,
      'grid-fields',
    ),
    fieldList(
      'Book list fields',
      'Book list',
      'lucide:list',
      sources.listFields,
      'list-fields',
    ),
    setting(
      'Row height',
      'Book list',
      'lucide:rows',
      slider(numberPath('bookList.rowHeightPx'), 56, 160, 'px'),
    ),
    setting(
      'Sidebar navigation',
      'Navigation',
      'lucide:panel-left',
      {
        type: 'toggle',
        model: modelOf(
          () => navigationLayout.value === 'sidebar',
          (on) => {
            navigationLayout.value = on ? 'sidebar' : 'top';
          },
        ),
      },
      { keywords: 'layout top bar menu' },
    ),
    choice<BookshelfDesign>(
      'Bookcase design',
      'Bookshelf',
      'lucide:library',
      store.settingRef('bookshelfStyle.design'),
      (Object.keys(BOOKSHELF_DESIGN_LABELS) as BookshelfDesign[]).map(
        (value) => ({ value, label: BOOKSHELF_DESIGN_LABELS[value] }),
      ),
    ),
    setting('Bookcase color', 'Bookshelf', 'lucide:paint-bucket', {
      type: 'color',
      model: store.settingRef<string>('bookshelfStyle.color'),
    }),
    choice<BookshelfTexture>(
      'Bookcase texture',
      'Bookshelf',
      'lucide:layers-2',
      store.settingRef('bookshelfStyle.texture'),
      [
        { value: 'wood', label: 'Wood grain' },
        { value: 'smooth', label: 'Smooth' },
      ],
      { keywords: 'finish' },
    ),
    choice<LibraryArtStyle>(
      'Library art',
      'Dashboard',
      'lucide:image',
      store.settingRef('dashboard.libraryArt'),
      [
        { value: 'wall', label: 'Wall' },
        { value: 'pile', label: 'Pile' },
        { value: 'shelf', label: 'Shelf' },
      ],
    ),
    setting(
      'Reading backdrop',
      'Dashboard',
      'lucide:blend',
      slider(numberPath('dashboard.readingBackdropOpacity'), 0, 100, '%'),
      { keywords: 'opacity art' },
    ),
    setting(
      'Spine art only',
      'Dashboard',
      'lucide:book',
      toggle('dashboard.shelfSpinesOnly'),
      { keywords: 'library shelf' },
    ),
    setting(
      'Automatic pile size',
      'Dashboard',
      'lucide:wand-sparkles',
      {
        type: 'toggle',
        model: modelOf(
          () => pileSize.value === 'auto',
          (on) => {
            pileSize.value = on ? 'auto' : DEFAULT_CUSTOM_PILE_SIZE;
          },
        ),
      },
      { keywords: 'books' },
    ),
    setting(
      'Books per pile',
      'Dashboard',
      'lucide:layers',
      slider(
        modelOf(
          () =>
            pileSize.value === 'auto'
              ? DEFAULT_CUSTOM_PILE_SIZE
              : pileSize.value,
          (value) => {
            pileSize.value = value;
          },
        ),
        1,
        MAX_PILE_SIZE,
      ),
      {
        keywords: 'size count',
        value: () =>
          pileSize.value === 'auto' ? 'Automatic' : String(pileSize.value),
      },
    ),
    choice<PilePourMode>(
      'Pile pour',
      'Dashboard',
      'lucide:arrow-down-to-line',
      store.settingRef('dashboard.pilePourMode'),
      [
        { value: 'staggered', label: 'Staggered' },
        { value: 'together', label: 'All at once' },
        { value: 'none', label: 'No pour' },
      ],
      { keywords: 'animation' },
    ),
    setting(
      'Pour speed',
      'Dashboard',
      'lucide:gauge',
      speed('dashboard.pourSpeed', MIN_POUR_SPEED, MAX_POUR_SPEED),
      { keywords: 'pile' },
    ),
    // The setting stores a direction, so that others can be added later.
    setting(
      'Wall drift',
      'Dashboard',
      'lucide:arrow-up',
      {
        type: 'toggle',
        model: modelOf(
          () =>
            store.settingRef<WallMotion>('dashboard.wallMotion').value === 'up',
          (on) => {
            store.settingRef<WallMotion>('dashboard.wallMotion').value = on
              ? 'up'
              : 'off';
          },
        ),
      },
      { keywords: 'motion up animation' },
    ),
    setting(
      'Wall drift speed',
      'Dashboard',
      'lucide:gauge',
      speed(
        'dashboard.wallDriftSpeed',
        MIN_WALL_DRIFT_SPEED,
        MAX_WALL_DRIFT_SPEED,
      ),
      { keywords: 'motion' },
    ),
    choice<CardArtDefault>(
      'Default card art',
      'Dashboard',
      'lucide:layout-dashboard',
      store.settingRef('dashboard.cardArt.default'),
      [
        { value: 'auto', label: 'Auto' },
        ...CARD_ART_STYLES.map((value) => ({
          value,
          label: CARD_ART_LABELS[value],
        })),
      ],
    ),
    setting('Separate mobile settings', 'Mobile', 'lucide:smartphone', {
      type: 'toggle',
      model: store.mobileSettingRef<boolean>('enabled'),
    }),
    setting('Mobile search button', 'Mobile', 'lucide:search', {
      type: 'toggle',
      model: store.mobileSettingRef<boolean>('mobileSpecific.searchButton'),
    }),
    setting(
      'Extra top padding',
      'Mobile',
      'lucide:smartphone',
      slider(useAppTopPadding(), 0, MAX_APP_TOP_PADDING, 'px', 2),
      { keywords: 'ios iphone blur status bar offset safe area' },
    ),
    setting(
      'Minimum width for two columns',
      'Reader',
      'lucide:book-open',
      slider(numberPath('reader.minSpreadWidth'), 400, 5000, 'px'),
      { keywords: 'reader spread pages' },
    ),
  ];

  // --- Pages
  function page(
    name: string,
    to: string,
    icon: string,
    extra: Partial<SearchEntry> = {},
  ): SearchEntry {
    return {
      id: `page:${to}`,
      kind: 'page',
      name,
      icon,
      control: { type: 'link', to },
      ...extra,
    };
  }
  const views = [
    page(HOME_NAV_ITEM.label, HOME_NAV_ITEM.to, HOME_NAV_ITEM.icon, {
      aliases: ['Dashboard'],
    }),
    ...PRIMARY_NAV_ITEMS.map(({ label, to, icon }) =>
      page(label, to, icon, {
        aliases: to === '/to-be-read' ? ['TBR'] : undefined,
      }),
    ),
    ...CATALOG_NAV_ITEMS.map(({ label, to, icon }) =>
      page(label, to, icon, {
        keywords: to === '/highlights' ? 'quotes notes passages' : undefined,
      }),
    ),
    page('Settings', '/settings/general', 'lucide:settings', {
      keywords:
        'preferences options general account profile password email credentials share cards about version',
    }),
    page('Connections', '/settings/connections', 'lucide:plug', {
      detail: 'Settings',
      keywords: 'mcp agent ereader e-reader kindle opds koreader token',
    }),
    page('Import from Goodreads', '/settings/import', 'lucide:book-up', {
      detail: 'Settings',
      keywords: 'csv upload',
    }),
    page('Appearance settings', '/settings/appearance', 'lucide:palette', {
      detail: 'Settings',
      keywords: 'look colors',
    }),
  ];
  // These lead to a group of settings, so they rank as settings do: a shelf
  // named "Dark winter reads" comes before Reader settings for "read".
  const settingsGroups = (
    [
      ['Navigation settings', 'navigation', 'lucide:panel-left'],
      ['Bookshelf settings', 'bookshelf', 'lucide:library'],
      ['Dashboard settings', 'dashboard', 'lucide:layout-dashboard'],
      ['Cover style settings', 'cover-style', 'lucide:book-image'],
      ['Book grid settings', 'book-grid', 'lucide:layout-grid'],
      ['Book list settings', 'book-list', 'lucide:list'],
      ['Reader settings', 'reader', 'lucide:book-open'],
      ['Font settings', 'font', 'ri:font-family'],
      ['Theme settings', 'themes', 'lucide:palette'],
    ] as const
  ).map(([name, anchor, icon]) =>
    page(name, `/settings/appearance#${anchor}`, icon, {
      kind: 'setting',
      detail: 'Appearance',
    }),
  );
  const admin = (
    [
      [
        'Library management',
        'library',
        'lucide:library',
        'health checks files scan',
      ],
      ['Import from Calibre', 'library#import-calibre', 'lucide:book-up', ''],
      [
        'Similar names',
        'names',
        'lucide:combine',
        'merge duplicate authors series publishers',
      ],
      ['Dropbox', 'dropbox', 'lucide:inbox', 'ingestion folder'],
      [
        'Metadata providers',
        'metadata',
        'lucide:book-open',
        'google books hardcover api key',
      ],
      ['Spine generation', 'spines', 'lucide:sparkles', 'prompt art'],
      [
        'Kindle delivery',
        'kindle',
        'lucide:send',
        'smtp gmail email send sender',
      ],
      [
        'Users',
        'users',
        'lucide:users',
        'accounts roles registration tag rules',
      ],
      [
        'Backups',
        'backups',
        'lucide:database-backup',
        'database restore download',
      ],
      ['Logs', 'logs', 'lucide:scroll-text', 'errors system'],
    ] as const
  ).map(([name, path, icon, keywords]) =>
    page(name, `/settings/admin/${path}`, icon, { detail: 'Admin', keywords }),
  );

  // --- Actions
  function action(
    name: string,
    icon: string,
    run: () => void,
    keywords: string,
    closes = false,
  ): SearchEntry {
    return {
      id: `action:${name}`,
      kind: 'action',
      name,
      icon,
      keywords,
      control: { type: 'run', run, closes },
    };
  }
  const addBook = action(
    'Add book',
    'lucide:book-plus',
    sources.addBook,
    'upload new import file',
    true,
  );
  const themeActions = [
    action(
      'Random theme',
      'lucide:dice-5',
      () => {
        const themes = sources
          .themes()
          .filter(({ name }) => name !== appearance.resolved.value);
        const theme = themes[Math.floor(Math.random() * themes.length)];
        if (theme) appearance.selectFixed(theme.name);
      },
      'surprise shuffle',
    ),
    action(
      'Add current theme to favorites',
      'lucide:heart',
      () => {
        const theme = appearance.resolved.value;
        if (favorites().includes(theme)) return;
        void store.updateSettings({ favoriteThemes: [...favorites(), theme] });
      },
      'save star',
    ),
    action(
      'Reset contrast',
      'lucide:rotate-ccw',
      () =>
        void store.updateSettings({
          appearanceContrast: DEFAULT_APPEARANCE_CONTRAST,
        }),
      'default',
    ),
  ];
  const signOut = action(
    'Log out',
    'lucide:log-out',
    sources.signOut,
    'sign out',
    true,
  );

  /** What this account can use. Temporary links open without an account. */
  function commands(): SearchEntry[] {
    if (!sources.loggedIn()) return [...themeActions, ...settings];
    return [
      ...views,
      ...(sources.isAdmin() ? admin : []),
      ...(sources.canEditCatalog() ? [addBook] : []),
      ...themeActions,
      signOut,
      ...settings,
      ...settingsGroups,
    ];
  }

  /** Theme and font names, which the main list offers once their start is typed. */
  function options(): SearchEntry[] {
    return [...themeEntries('fixed'), ...fontOptions()];
  }

  return { commands, options };
}
