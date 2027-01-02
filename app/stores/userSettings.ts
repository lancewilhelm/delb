import type { MetadataProviderKey } from '~/utils/bookMetadata';
import { useDebounceFn } from '@vueuse/core';
import { useAuth } from '~/composables/useAuth';
import { useIsMobileDevice } from '~/composables/useIsMobileDevice';
import { $fetch } from '~/utils/apiFetch';
import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import {
  defaultBookFields,
  normalizeBookFields,
  type BookFieldPreference,
} from '~/utils/bookFields';
import { normalizeCustomTheme, type CustomTheme } from '~/utils/customTheme';
import {
  DEFAULT_APPEARANCE_CONTRAST,
  normalizeAppearanceContrast,
} from '~/utils/appearanceContrast';
import {
  defaultDashboardSettings,
  isReadingGoal,
  normalizeDashboardSettings,
  type DashboardSettings,
} from '~/utils/dashboardArt';
import {
  normalizeBrowseCardArt,
  type BrowseCardArtSettings,
} from '~/utils/browseCards';
import {
  defaultFontFamily,
  normalizeBookTitleFont,
  type BookTitleFont,
  type FontFamily,
} from '~/utils/fontFamilies';
import type { CoverGloss } from '~/utils/covers';
import {
  defaultThemePreference,
  normalizeFavoriteThemes,
  normalizeThemePreference,
  type ThemePreference,
} from '~/utils/themePreference';
import { NAVIGATION_LAYOUTS, type NavigationLayout } from '~/utils/navItems';
import {
  DEFAULT_WORDS_PER_MINUTE,
  normalizeWordsPerMinute,
} from '~/utils/readingPace';

export type BookDeleteMode = 'db_only' | 'everything';

const readerThemes = [
  'system',
  'light',
  'sepia',
  'gray',
  'shadow',
  'app',
] as const;
export type ReaderTheme = (typeof readerThemes)[number];
const readerTypefaces = ['charis', 'literata', 'geist', 'publisher'] as const;
const readerSpacings = ['compact', 'normal', 'relaxed'] as const;
const readerColumnChoices = ['single', 'double'] as const;
const comicLayouts = ['pages', 'panels', 'scroll'] as const;
const comicFits = ['page', 'width'] as const;
const readerDisplayModes = ['pages', 'scroll'] as const;
const readerTextAligns = ['publisher', 'start', 'justify'] as const;
const readerChapterStatuses = ['time', 'book', 'pages'] as const;
const readerPageWidths = ['narrow', 'medium', 'wide', 'full'] as const;
export const DEFAULT_BOOKSHELF_COLOR = '#895b3b';
export type BookshelfTexture = 'wood' | 'smooth';
export const BOOKSHELF_DESIGNS = [
  'classic',
  'traditional',
  'modern',
  'industrial',
  'floating',
] as const;
export type BookshelfDesign = (typeof BOOKSHELF_DESIGNS)[number];
export type BookshelfStyle = {
  design: BookshelfDesign;
  color: string;
  texture: BookshelfTexture;
};

export interface BaseUserSettings {
  themePreference: ThemePreference;
  appearanceContrast: number;
  bookshelfStyle: BookshelfStyle;
  customTheme?: CustomTheme;
  fontFamily: FontFamily;
  bookTitleFont: BookTitleFont;
  favoriteThemes: string[];
  themeSorting: {
    sortedByName: boolean;
    reverseSort: boolean;
  };
  coverStyle: {
    gloss: CoverGloss;
    detailSpineGloss: boolean;
    showDetailSpine: boolean;
    roundedRight: boolean;
    grayscale: boolean;
    showReadingStatus: boolean;
    showCopyIndicators: boolean;
    authorsMaxCovers: number;
    seriesMaxCovers: number;
    publishersMaxCovers: number;
    tagsMaxCovers: number;
  };

  /**
   * Grid appearance options (book grid view).
   * - coverSizing: "static" keeps fixed-width thumbnails (current behavior)
   * - coverSizing: "dynamic" makes thumbnails expand/shrink to fill row width
   * - coverWidthPresetPx: base width used by grid layout (default: 172px)
   */
  bookGrid: {
    dynamicCoverSizing: boolean;
    coverWidthPresetPx: number;
    gap: number;
    fields: BookFieldPreference[];
  };

  /**
   * List appearance options (book list view).
   */
  bookList: {
    fields: BookFieldPreference[];
    rowHeightPx: number;
  };

  /**
   * Per-user metadata search provider selection.
   * Used by the metadata search modal to search one or more providers at once.
   */
  metadataSearch: {
    providers: MetadataProviderKey[];
  };

  /**
   * Per-user default for deleting a book.
   * - db_only: delete database rows only (leaves library folder untouched)
   * - everything: delete database rows and remove the book folder under `library/`
   *
   * Used by the book detail delete confirmation modal to preselect the option.
   */
  bookDelete: {
    defaultMode: BookDeleteMode;
  };

  /**
   * Main navigation: the top bar or a sidebar, and whether the sidebar shows
   * only icons on wide screens.
   */
  navigation: {
    layout: NavigationLayout;
    sidebarCollapsed: boolean;
  };

  /**
   * Dashboard: the library status bar and each tile's card art.
   */
  dashboard: DashboardSettings;
  browseCardArt: BrowseCardArtSettings;

  /**
   * Share cards: whether finishing a book offers a share card.
   */
  shareCard: {
    promptOnFinish: boolean;
  };

  /**
   * What the reader shares with the tablet display. This is one choice per
   * account: every device profile holds the same values.
   */
  tabletDisplay: {
    shareReading: boolean;
    allowRemoteUpdates: boolean;
  };

  /**
   * Reader settings
   */
  reader: {
    fontSize: number;
    spacing: (typeof readerSpacings)[number];
    displayMode: 'pages' | 'scroll';
    columns: (typeof readerColumnChoices)[number];
    /** Layout of the PDF reader, separate from the EPUB layout. */
    pdfDisplayMode: (typeof readerDisplayModes)[number];
    /** The comic reader has its own layout too. */
    comicDisplayMode: (typeof comicLayouts)[number];
    comicColumns: (typeof readerColumnChoices)[number];
    comicFit: (typeof comicFits)[number];
    theme: ReaderTheme;
    minSpreadWidth: number;
    typeface: (typeof readerTypefaces)[number];
    textAlign: (typeof readerTextAligns)[number];
    pageWidth: (typeof readerPageWidths)[number];
    /** Opacity of the book's text and pages, in percent, for reading at night. */
    textOpacity: number;
    /** Also dim the toolbars, panels, and settings by the text opacity. */
    dimInterface: boolean;
    /** What the bottom bar shows about the rest of the chapter. */
    chapterStatus: (typeof readerChapterStatuses)[number];
    /** The reader's own pace, learned from page turns. */
    wordsPerMinute: number;
  };
}

export interface MobileSettingsConfig {
  enabled: boolean;
  settings: BaseUserSettings;
}

export interface UserSettings extends BaseUserSettings {
  /** Dashboard-only book exclusions shared across device profiles. */
  dashboardHiddenBooks: Record<string, true>;
  /** Optional number of books to finish, by calendar year. */
  readingGoals: Record<string, number>;
  kindleEmail: string;
  mobile: MobileSettingsConfig;
}

function getBaseDefaults(): BaseUserSettings {
  return {
    themePreference: defaultThemePreference(),
    appearanceContrast: DEFAULT_APPEARANCE_CONTRAST,
    bookshelfStyle: {
      design: 'classic',
      color: DEFAULT_BOOKSHELF_COLOR,
      texture: 'wood',
    },
    fontFamily: defaultFontFamily,
    bookTitleFont: 'interface',
    favoriteThemes: [],
    themeSorting: {
      sortedByName: false,
      reverseSort: false,
    },
    coverStyle: {
      gloss: 'classic',
      detailSpineGloss: true,
      showDetailSpine: true,
      roundedRight: false,
      grayscale: false,
      showReadingStatus: false,
      showCopyIndicators: false,
      authorsMaxCovers: 8,
      seriesMaxCovers: 8,
      publishersMaxCovers: 8,
      tagsMaxCovers: 8,
    },
    bookGrid: {
      dynamicCoverSizing: true,
      coverWidthPresetPx: 172,
      gap: 12,
      fields: defaultBookFields(),
    },
    bookList: {
      fields: defaultBookFields(),
      rowHeightPx: 84,
    },
    metadataSearch: {
      // Default to Google Books; Hardcover will be enabled client-side only if available.
      providers: ['googleBooks'],
    },
    // Product decision: default to deleting everything from disk to avoid orphaned library folders.
    bookDelete: {
      defaultMode: 'everything',
    },
    navigation: {
      layout: 'top',
      sidebarCollapsed: false,
    },
    dashboard: defaultDashboardSettings(),
    browseCardArt: normalizeBrowseCardArt(),
    shareCard: {
      promptOnFinish: true,
    },
    tabletDisplay: {
      shareReading: false,
      allowRemoteUpdates: false,
    },
    reader: {
      fontSize: 100,
      spacing: 'normal',
      displayMode: 'pages',
      columns: 'single',
      pdfDisplayMode: 'scroll',
      comicDisplayMode: 'pages',
      comicColumns: 'double',
      comicFit: 'page',
      theme: 'app',
      minSpreadWidth: 1100,
      typeface: 'charis',
      textAlign: 'publisher',
      pageWidth: 'medium',
      textOpacity: 100,
      dimInterface: false,
      chapterStatus: 'time',
      wordsPerMinute: DEFAULT_WORDS_PER_MINUTE,
    },
  };
}

function getDefaultSettings(): UserSettings {
  const base = getBaseDefaults();
  return {
    ...base,
    dashboardHiddenBooks: {},
    readingGoals: {},
    kindleEmail: '',
    mobile: {
      enabled: false,
      settings: cloneValue(base),
    },
  };
}

export type SettingsApiGetResponse = {
  success: boolean;
  data?: {
    userSettings: {
      settings: unknown;
      updatedAt: string | number | Date;
    } | null;
    globalSettings: unknown;
  };
};

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function cloneValue<T>(value: T): T {
  if (Array.isArray(value)) {
    return value.map((entry) => cloneValue(entry)) as T;
  }
  if (isPlainObject(value)) {
    const cloned: Record<string, unknown> = {};
    for (const [key, entry] of Object.entries(value)) {
      cloned[key] = cloneValue(entry);
    }
    return cloned as T;
  }
  return value;
}

function mergeRecord<T extends object>(base: T, overrides: object): T {
  const merged = { ...base } as Record<string, unknown>;
  for (const [key, value] of Object.entries(overrides)) {
    const baseValue = merged[key];
    merged[key] =
      isPlainObject(baseValue) && isPlainObject(value)
        ? mergeRecord(baseValue, value)
        : value;
  }
  return merged as T;
}

function oneOf<T extends string>(
  allowed: readonly T[],
  value: unknown,
  fallback: T,
): T {
  return allowed.find((known) => known === value) ?? fallback;
}

function normalizeReaderTheme(theme: unknown): ReaderTheme {
  if (theme === 'dark') return 'gray';
  return readerThemes.find((known) => known === theme) ?? 'app';
}

/** The lowest text opacity, so that the text never fades out completely. */
export const READER_MIN_TEXT_OPACITY = 30;

function normalizeTextOpacity(value: unknown): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) return 100;
  return Math.min(100, Math.max(READER_MIN_TEXT_OPACITY, Math.round(value)));
}

/** Sharing is off unless it was turned on, and updates need sharing. */
function normalizeTabletDisplay(
  value: unknown,
): BaseUserSettings['tabletDisplay'] {
  const saved = isPlainObject(value) ? value : {};
  const shareReading = saved.shareReading === true;
  return {
    shareReading,
    allowRemoteUpdates: shareReading && saved.allowRemoteUpdates === true,
  };
}

function normalizeProfileSettings(
  settings: BaseUserSettings,
): BaseUserSettings {
  const themePreference = normalizeThemePreference(settings.themePreference);
  return {
    ...settings,
    themePreference,
    favoriteThemes: normalizeFavoriteThemes(settings.favoriteThemes),
    bookTitleFont: normalizeBookTitleFont(settings.bookTitleFont),
    appearanceContrast: normalizeAppearanceContrast(
      settings.appearanceContrast,
    ),
    bookshelfStyle: {
      design:
        BOOKSHELF_DESIGNS.find(
          (design) => design === settings.bookshelfStyle?.design,
        ) ?? 'classic',
      color:
        typeof settings.bookshelfStyle?.color === 'string' &&
        /^#[0-9a-f]{6}$/i.test(settings.bookshelfStyle.color)
          ? settings.bookshelfStyle.color
          : DEFAULT_BOOKSHELF_COLOR,
      texture:
        settings.bookshelfStyle?.texture === 'smooth' ? 'smooth' : 'wood',
    },
    coverStyle: {
      ...settings.coverStyle,
      gloss: settings.coverStyle?.gloss ?? 'classic',
      showDetailSpine:
        typeof settings.coverStyle?.showDetailSpine === 'boolean'
          ? settings.coverStyle.showDetailSpine
          : true,
    },
    ...(settings.customTheme !== undefined ||
    Object.values(themePreference).includes('custom')
      ? { customTheme: normalizeCustomTheme(settings.customTheme) }
      : {}),
    navigation: {
      layout: oneOf(NAVIGATION_LAYOUTS, settings.navigation?.layout, 'top'),
      sidebarCollapsed: settings.navigation?.sidebarCollapsed === true,
    },
    dashboard: normalizeDashboardSettings(settings.dashboard),
    browseCardArt: normalizeBrowseCardArt(settings.browseCardArt),
    shareCard: {
      promptOnFinish: settings.shareCard?.promptOnFinish !== false,
    },
    tabletDisplay: normalizeTabletDisplay(settings.tabletDisplay),
    reader: {
      ...settings.reader,
      theme: normalizeReaderTheme(settings.reader?.theme),
      typeface: oneOf(readerTypefaces, settings.reader?.typeface, 'charis'),
      spacing: oneOf(readerSpacings, settings.reader?.spacing, 'normal'),
      columns: oneOf(readerColumnChoices, settings.reader?.columns, 'single'),
      pdfDisplayMode: oneOf(
        readerDisplayModes,
        settings.reader?.pdfDisplayMode,
        'scroll',
      ),
      comicDisplayMode: oneOf(
        comicLayouts,
        settings.reader?.comicDisplayMode,
        'pages',
      ),
      comicColumns: oneOf(
        readerColumnChoices,
        settings.reader?.comicColumns,
        'double',
      ),
      comicFit: oneOf(comicFits, settings.reader?.comicFit, 'page'),
      textAlign: oneOf(
        readerTextAligns,
        settings.reader?.textAlign,
        'publisher',
      ),
      pageWidth: oneOf(readerPageWidths, settings.reader?.pageWidth, 'medium'),
      textOpacity: normalizeTextOpacity(settings.reader?.textOpacity),
      dimInterface: settings.reader?.dimInterface === true,
      chapterStatus: oneOf(
        readerChapterStatuses,
        settings.reader?.chapterStatus,
        'time',
      ),
      wordsPerMinute: normalizeWordsPerMinute(settings.reader?.wordsPerMinute),
    },
  };
}

function migrateProfile(
  value: unknown,
  inherited?: Record<string, unknown>,
): Record<string, unknown> {
  if (!isPlainObject(value)) return {};
  const { theme, ...profile } = value;
  if (typeof theme === 'string' && theme) {
    profile.themePreference = normalizeThemePreference(undefined, theme);
  } else if ('themePreference' in profile) {
    profile.themePreference = normalizeThemePreference(profile.themePreference);
  }
  if (isPlainObject(profile.coverStyle)) {
    const { glossySpine, ...coverStyle } = profile.coverStyle;
    const { gloss } = coverStyle;
    if (gloss !== 'off' && gloss !== 'classic' && gloss !== 'rounded') {
      if (typeof glossySpine === 'boolean') {
        coverStyle.gloss = glossySpine ? 'classic' : 'off';
      } else {
        delete coverStyle.gloss;
      }
    }
    profile.coverStyle = coverStyle;
  }
  for (const key of ['bookGrid', 'bookList']) {
    const view = profile[key];
    if (isPlainObject(view)) {
      const { showTitle, showAuthors, showSeries, ...rest } = view;
      const inheritedView = inherited?.[key];
      profile[key] = {
        ...rest,
        fields: normalizeBookFields(
          view.fields,
          key === 'bookGrid'
            ? { showTitle, showAuthors, showSeries }
            : undefined,
          isPlainObject(inheritedView)
            ? normalizeBookFields(inheritedView.fields, inheritedView)
            : undefined,
        ),
      };
    }
  }
  return profile;
}

function migrateIncoming(value: unknown): Partial<UserSettings> {
  if (!isPlainObject(value)) return {};
  const profile = migrateProfile(value);
  if (isPlainObject(value.mobile)) {
    const mobile = { ...value.mobile } as Record<string, unknown>;
    if (isPlainObject(mobile.settings))
      mobile.settings = migrateProfile(mobile.settings);
    if (isPlainObject(mobile.overrides))
      mobile.overrides = migrateProfile(mobile.overrides, profile);
    profile.mobile = mobile;
  }
  return profile as Partial<UserSettings>;
}

function normalizeSettings(remote: Partial<UserSettings>): UserSettings {
  const baseDefaults = getBaseDefaults();
  const defaults = getDefaultSettings();
  const merged = mergeRecord(defaults, migrateIncoming(remote));
  const mobileBase = isPlainObject(merged.mobile)
    ? merged.mobile
    : defaults.mobile;
  const normalizedBase = normalizeProfileSettings(getBaseSettings(merged));
  const legacyOverrides = (mobileBase as { overrides?: unknown }).overrides;
  const mobileSettings = isPlainObject(legacyOverrides)
    ? mergeRecord(normalizedBase, legacyOverrides)
    : isPlainObject(mobileBase.settings)
      ? mergeRecord(cloneValue(baseDefaults), mobileBase.settings)
      : cloneValue(baseDefaults);

  return {
    ...merged,
    ...normalizedBase,
    kindleEmail:
      typeof merged.kindleEmail === 'string' ? merged.kindleEmail : '',
    dashboardHiddenBooks: Object.fromEntries(
      Object.entries(
        isPlainObject(merged.dashboardHiddenBooks)
          ? merged.dashboardHiddenBooks
          : {},
      ).flatMap(([id, hidden]) =>
        hidden === true ? [[id, true] as const] : [],
      ),
    ),
    readingGoals: Object.fromEntries(
      Object.entries(
        isPlainObject(merged.readingGoals) ? merged.readingGoals : {},
      ).filter(([year, goal]) => /^\d{4}$/.test(year) && isReadingGoal(goal)),
    ) as Record<string, number>,
    mobile: {
      enabled: !!mobileBase.enabled,
      settings: {
        ...normalizeProfileSettings(mobileSettings),
        tabletDisplay: { ...normalizedBase.tabletDisplay },
      },
    },
  };
}

function getBaseSettings(settings: UserSettings): BaseUserSettings {
  const { dashboardHiddenBooks, readingGoals, kindleEmail, mobile, ...base } =
    settings;
  return base;
}

function getSettingValue<T>(
  settings: BaseUserSettings,
  path: string,
): T | undefined {
  return path.split('.').reduce<unknown>(
    (acc, key) => {
      if (!acc || typeof acc !== 'object') return undefined;
      return (acc as Record<string, unknown>)[key];
    },
    settings as unknown as Record<string, unknown>,
  ) as T | undefined;
}

function buildSettingsPatch(
  path: string,
  value: unknown,
): Partial<BaseUserSettings> {
  if (!path) return {};
  return path
    .split('.')
    .reduceRight<unknown>(
      (patch, key) => ({ [key]: patch }),
      value,
    ) as Partial<BaseUserSettings>;
}

function mergeConcurrentEdits(
  base: unknown,
  local: unknown,
  remote: unknown,
): unknown {
  if (JSON.stringify(base) === JSON.stringify(local)) return remote;
  if (isPlainObject(base) && isPlainObject(local) && isPlainObject(remote)) {
    const keys = new Set([
      ...Object.keys(base),
      ...Object.keys(local),
      ...Object.keys(remote),
    ]);
    return Object.fromEntries(
      [...keys].map((key) => [
        key,
        mergeConcurrentEdits(base[key], local[key], remote[key]),
      ]),
    );
  }
  return local;
}

function timestampMillis(value: string | number | Date): number {
  const timestamp = new Date(value).getTime();
  return Number.isFinite(timestamp) ? timestamp : 0;
}

function nextSettingsRevision(...timestamps: (string | number | Date)[]): Date {
  return new Date(
    Math.max(
      Date.now(),
      ...timestamps.map((timestamp) => timestampMillis(timestamp) + 1),
    ),
  );
}

export const useUserSettingsStore = defineStore(
  'userSettings',
  () => {
    const settings = ref<UserSettings>(getDefaultSettings());
    const dashboardHiddenBookWrites = ref(0);
    const dashboardHiddenBooksSaving = computed(
      () => dashboardHiddenBookWrites.value > 0,
    );
    let editBase: UserSettings | null = null;
    let acknowledgedRevision = 0;
    const isMobile = useIsMobileDevice();
    /** Returns whether the user is on mobile and using mobile overrides */
    const usingMobileOverrides = computed(
      () => settings.value.mobile.enabled && isMobile.value,
    );
    const activeSettings = computed<BaseUserSettings>(() =>
      usingMobileOverrides.value
        ? settings.value.mobile.settings
        : getBaseSettings(settings.value),
    );

    /**
     * Push the full user settings blob to the server.
     * Keep this intentionally lightweight; server stores JSON.
     */
    async function push(attempt = 0) {
      const { session } = useAuth();
      if (!session.value) return;

      const sessionId = session.value.id;
      const snapshot = JSON.stringify(settings.value);
      const revision = timestampMillis(updatedAt.value);
      const result = await $fetch<{
        success: boolean;
        accepted: boolean;
        data?: {
          settings: Partial<UserSettings>;
          updatedAt: string | Date;
        } | null;
      }>('/api/settings/user', {
        method: 'PUT',
        body: {
          settings: JSON.parse(snapshot),
          updatedAt: new Date(revision),
        },
      });

      if (session.value?.id !== sessionId) return;
      const unchanged =
        revision === timestampMillis(updatedAt.value) &&
        snapshot === JSON.stringify(settings.value);
      if (result.success && result.accepted) {
        if (revision >= acknowledgedRevision) {
          acknowledgedRevision = revision;
          editBase = unchanged ? null : JSON.parse(snapshot);
        }
        if (unchanged) synced.value = true;
        return;
      }
      if (!unchanged) return;
      synced.value = false;
      if (!result.data) return;
      const remote = normalizeSettings({
        ...settings.value,
        ...migrateIncoming(result.data.settings),
      });
      settings.value = normalizeSettings(
        mergeConcurrentEdits(
          editBase ?? JSON.parse(snapshot),
          settings.value,
          remote,
        ) as UserSettings,
      );
      editBase = cloneValue(remote);
      updatedAt.value = nextSettingsRevision(
        updatedAt.value,
        result.data.updatedAt,
      );
      if (attempt < 2) await push(attempt + 1);
    }

    /**
     * Pull latest settings from the server and hydrate locally.
     * Server is the source of truth on load. Pass a response to share one
     * request with the global settings store.
     */
    async function pull(response?: Promise<SettingsApiGetResponse>) {
      const { session } = useAuth();
      if (!session.value) return;

      const sessionId = session.value.id;
      const before = cloneValue(settings.value);
      const res = await (response ??
        $fetch<SettingsApiGetResponse>('/api/settings', {
          method: 'GET',
        }));

      const remote = res?.data?.userSettings;
      if (
        !remote ||
        session.value?.id !== sessionId ||
        timestampMillis(remote.updatedAt) < acknowledgedRevision
      )
        return;
      const changed =
        editBase !== null ||
        JSON.stringify(before) !== JSON.stringify(settings.value);
      const remoteSettings = normalizeSettings({
        ...before,
        ...migrateIncoming(remote.settings as Partial<UserSettings>),
      });
      const merged = mergeConcurrentEdits(
        editBase ?? before,
        settings.value,
        remoteSettings,
      ) as UserSettings;
      if (changed) {
        settings.value = normalizeSettings(merged);
        editBase = cloneValue(remoteSettings);
        updatedAt.value = nextSettingsRevision(
          updatedAt.value,
          remote.updatedAt,
        );
        synced.value = false;
        debouncedPush();
      } else {
        applyRemoteSettings(merged, remote.updatedAt);
      }
    }

    /**
     * Apply remote settings without re-triggering network writes.
     * Use this for initial hydration and server responses.
     */
    function applyRemoteSettings(
      remote: Partial<UserSettings>,
      remoteUpdatedAt?: string | number | Date,
    ) {
      if (!remote || Object.keys(remote).length === 0) return;

      settings.value = normalizeSettings({
        ...settings.value,
        ...migrateIncoming(remote),
      });
      editBase = null;
      updatedAt.value =
        remoteUpdatedAt !== undefined
          ? new Date(timestampMillis(remoteUpdatedAt))
          : new Date();
      acknowledgedRevision = Math.max(
        acknowledgedRevision,
        timestampMillis(updatedAt.value),
      );
      synced.value = true;
    }

    /**
     * Debounced push to avoid spamming the API (e.g. sliders/range inputs).
     * Note: This only affects *network writes*; local state updates remain immediate.
     */
    const debouncedPush = useDebounceFn(flushPush, 400);

    /**
     * Force an immediate push (useful on "commit" style interactions).
     */
    async function flushPush() {
      try {
        await push();
      } catch (err) {
        // Keep unsynced so a later pull/push can reconcile.
        console.error('Failed to push user settings:', err);
      }
    }

    async function setDashboardBookHidden(bookId: string, hidden: boolean) {
      const choices = { ...settings.value.dashboardHiddenBooks };
      if (Object.hasOwn(choices, bookId) === hidden) return;

      editBase ??= cloneValue(settings.value);
      if (!hidden) delete choices[bookId];
      dashboardHiddenBookWrites.value++;
      settings.value = {
        ...settings.value,
        dashboardHiddenBooks: hidden ? { ...choices, [bookId]: true } : choices,
      };
      updatedAt.value = nextSettingsRevision(updatedAt.value);
      synced.value = false;
      try {
        await flushPush();
      } finally {
        dashboardHiddenBookWrites.value--;
      }
    }

    /** Sets the goal for a year, or removes it with `null`. */
    function setReadingGoal(year: number, goal: number | null) {
      const { [String(year)]: _, ...rest } = settings.value.readingGoals;
      return edit(
        {
          ...settings.value,
          readingGoals: goal === null ? rest : { ...rest, [year]: goal },
        },
        { immediate: true },
      );
    }

    async function saveKindleEmail(email: string) {
      editBase ??= cloneValue(settings.value);
      settings.value = { ...settings.value, kindleEmail: email };
      updatedAt.value = nextSettingsRevision(updatedAt.value);
      synced.value = false;
      await push();
      if (!synced.value) throw new Error('Could not save the Kindle email');
    }

    /**
     * Apply a local edit right away, then push it now or after a debounce.
     */
    function edit(next: UserSettings, opts?: { immediate?: boolean }) {
      editBase ??= cloneValue(settings.value);
      settings.value = normalizeSettings(next);
      updatedAt.value = nextSettingsRevision(updatedAt.value);
      synced.value = false;
      if (opts?.immediate) return flushPush();
      debouncedPush();
    }

    function setMobileEnabled(
      enabled: boolean,
      opts?: { immediate?: boolean },
    ) {
      const { mobile } = settings.value;
      void edit(
        {
          ...settings.value,
          mobile: {
            ...mobile,
            enabled,
            settings:
              enabled && !mobile.enabled
                ? cloneValue(getBaseSettings(settings.value))
                : mobile.settings,
          },
        },
        opts,
      );
    }

    async function updateMobileSettingsPatch(
      updated: Partial<BaseUserSettings>,
      opts?: { immediate?: boolean },
    ) {
      if (!updated || Object.keys(updated).length === 0) return;
      const { mobile, tabletDisplay } = settings.value;
      return edit(
        {
          ...settings.value,
          tabletDisplay: { ...tabletDisplay, ...updated.tabletDisplay },
          mobile: {
            ...mobile,
            settings: mergeRecord(mobile.settings, updated),
          },
        },
        opts,
      );
    }

    /**
     * Local user intent update: optimistic update + debounced push to server.
     */
    async function updateSettings(
      updated: Partial<BaseUserSettings>,
      opts?: { immediate?: boolean },
    ) {
      if (usingMobileOverrides.value) {
        return updateMobileSettingsPatch(updated, opts);
      }
      if (!updated || Object.keys(updated).length === 0) return;
      return edit(
        {
          ...settings.value,
          ...mergeRecord(getBaseSettings(settings.value), updated),
          mobile: settings.value.mobile,
        },
        opts,
      );
    }

    function updateSettingAtPath(
      path: string,
      value: unknown,
      opts?: { immediate?: boolean },
    ) {
      return updateSettings(buildSettingsPatch(path, value), opts);
    }

    function settingRef<T>(path: string, opts?: { immediate?: boolean }) {
      return computed<T>({
        get: () => getSettingValue<T>(activeSettings.value, path) as T,
        set: (value) => {
          void updateSettingAtPath(path, value, opts);
        },
      });
    }

    function mobileSettingRef<T>(path: string, opts?: { immediate?: boolean }) {
      if (path === 'enabled') {
        return computed<T>({
          get: () => settings.value.mobile.enabled as T,
          set: (value) => {
            setMobileEnabled(!!value, opts);
          },
        });
      }

      return computed<T>({
        get: () =>
          getSettingValue<T>(settings.value.mobile.settings, path) as T,
        set: (value) => {
          void updateMobileSettingsPatch(buildSettingsPatch(path, value), opts);
        },
      });
    }

    const updatedAt = ref<string | Date>(new Date(0));
    const synced = ref(true);

    function $reset() {
      editBase = null;
      acknowledgedRevision = 0;
      settings.value = getDefaultSettings();
      updatedAt.value = new Date(0);
      synced.value = true;
    }

    return {
      settings,
      activeSettings,
      usingMobileOverrides,
      updatedAt,
      synced,
      updateSettings,
      updateSettingAtPath,
      dashboardHiddenBooksSaving,
      setDashboardBookHidden,
      saveKindleEmail,
      setReadingGoal,
      settingRef,
      mobileSettingRef,
      setMobileEnabled,
      flushPush,
      applyRemoteSettings,
      pull,
      push,
      $reset,
    };
  },
  {
    persist: {
      afterHydrate: ({ store }) => {
        store.settings = normalizeSettings(store.settings);
      },
    },
  },
);
