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
  normalizeDashboardSettings,
  type DashboardSettings,
} from '~/utils/dashboardArt';
import {
  normalizeBrowseCardArt,
  type BrowseCardArtSettings,
} from '~/utils/browseCards';
import {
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

export type BookDeleteMode = 'db_only' | 'everything';

export const funboxModes = ['confetti', 'snow'];
export type FunboxMode = (typeof funboxModes)[number];

export type ReaderTheme = 'system' | 'light' | 'gray' | 'shadow' | 'app';
export const DEFAULT_BOOKSHELF_COLOR = '#895b3b';
export type BookshelfTexture = 'wood' | 'smooth';

export interface BaseUserSettings {
  themePreference: ThemePreference;
  appearanceContrast: number;
  bookshelfStyle: { color: string; texture: BookshelfTexture };
  customTheme?: CustomTheme;
  fontFamily: FontFamily;
  bookTitleFont: BookTitleFont;
  favoriteThemes: string[];
  themeSorting: {
    sortedByName: boolean;
    reverseSort: boolean;
  };
  funboxModes: FunboxMode[];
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
   * Reader settings
   */
  reader: {
    fontSize: number;
    lineHeight: number;
    fontFamily: string;
    displayMode: 'pages' | 'scroll';
    theme: ReaderTheme;
    minSpreadWidth: number;
  };
}

export interface MobileSettingsConfig {
  enabled: boolean;
  searchButton: boolean;
  settings: BaseUserSettings;
}

export interface UserSettings extends BaseUserSettings {
  /** Dashboard-only book exclusions shared across device profiles. */
  dashboardHiddenBooks: Record<string, true>;
  kindleEmail: string;
  mobile: MobileSettingsConfig;
}

function getBaseDefaults(): BaseUserSettings {
  return {
    themePreference: defaultThemePreference(),
    appearanceContrast: DEFAULT_APPEARANCE_CONTRAST,
    bookshelfStyle: { color: DEFAULT_BOOKSHELF_COLOR, texture: 'wood' },
    fontFamily: 'Nunito',
    bookTitleFont: 'interface',
    favoriteThemes: [],
    themeSorting: {
      sortedByName: false,
      reverseSort: false,
    },
    funboxModes: [],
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
    dashboard: defaultDashboardSettings(),
    browseCardArt: normalizeBrowseCardArt(),
    shareCard: {
      promptOnFinish: true,
    },
    reader: {
      fontSize: 100,
      lineHeight: 120,
      fontFamily: 'Serif',
      displayMode: 'pages',
      theme: 'app',
      minSpreadWidth: 1100,
    },
  };
}

function getDefaultSettings(): UserSettings {
  const base = getBaseDefaults();
  return {
    ...base,
    dashboardHiddenBooks: {},
    kindleEmail: '',
    mobile: {
      enabled: false,
      searchButton: true,
      settings: cloneValue(base),
    },
  };
}

type SettingsApiGetResponse = {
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

function mergeRecord(
  base: Record<string, unknown>,
  overrides: Record<string, unknown>,
): Record<string, unknown> {
  const merged: Record<string, unknown> = { ...base };

  for (const [key, overrideValue] of Object.entries(overrides)) {
    const baseValue = base[key];
    if (isPlainObject(baseValue) && isPlainObject(overrideValue)) {
      merged[key] = mergeRecord(baseValue, overrideValue);
      continue;
    }
    merged[key] = overrideValue;
  }

  return merged;
}

function applyOverrides(
  base: BaseUserSettings,
  overrides: Partial<BaseUserSettings>,
): BaseUserSettings {
  return mergeRecord(
    base as unknown as Record<string, unknown>,
    overrides as unknown as Record<string, unknown>,
  ) as unknown as BaseUserSettings;
}

function normalizeReaderTheme(theme: unknown): ReaderTheme {
  if (theme === 'dark') return 'gray';
  if (theme === 'system') return 'system';
  if (theme === 'light') return 'light';
  if (theme === 'gray') return 'gray';
  if (theme === 'shadow') return 'shadow';
  if (theme === 'app') return 'app';
  return 'app';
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
    dashboard: normalizeDashboardSettings(settings.dashboard),
    browseCardArt: normalizeBrowseCardArt(settings.browseCardArt),
    shareCard: {
      promptOnFinish: settings.shareCard?.promptOnFinish !== false,
    },
    reader: {
      ...settings.reader,
      theme: normalizeReaderTheme(settings.reader?.theme),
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
  const merged = mergeRecord(
    defaults as unknown as Record<string, unknown>,
    migrateIncoming(remote) as unknown as Record<string, unknown>,
  ) as unknown as UserSettings;

  const mobileBase = isPlainObject(merged.mobile)
    ? merged.mobile
    : defaults.mobile;

  const base = getBaseSettings(merged);
  const normalizedBase = normalizeProfileSettings(base);
  const legacyOverrides = isPlainObject(
    (mobileBase as unknown as Record<string, unknown>).overrides,
  )
    ? ((mobileBase as unknown as Record<string, unknown>)
        .overrides as Partial<BaseUserSettings>)
    : null;

  const incomingMobile = isPlainObject(remote.mobile)
    ? remote.mobile
    : undefined;
  const hasLegacyOverrides =
    incomingMobile && isPlainObject(incomingMobile.overrides);
  const mobileSettings =
    !hasLegacyOverrides && isPlainObject(mobileBase.settings)
      ? (mergeRecord(
          cloneValue(baseDefaults) as unknown as Record<string, unknown>,
          mobileBase.settings as unknown as Record<string, unknown>,
        ) as unknown as BaseUserSettings)
      : legacyOverrides
        ? applyOverrides(normalizedBase, legacyOverrides)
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
    mobile: {
      enabled: !!mobileBase.enabled,
      searchButton: !!mobileBase.searchButton,
      settings: normalizeProfileSettings(mobileSettings),
    },
  };
}

function getBaseSettings(settings: UserSettings): BaseUserSettings {
  const { dashboardHiddenBooks, kindleEmail, mobile, ...base } = settings;
  return base;
}

function getSettingValue<T>(
  settings: BaseUserSettings,
  path: string,
): T | undefined {
  if (!path) return undefined;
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
  const keys = path.split('.');
  let patch: unknown = value;
  for (let i = keys.length - 1; i >= 0; i -= 1) {
    const key = keys[i] as string;
    patch = { [key]: patch };
  }
  return patch as Partial<BaseUserSettings>;
}

function mergeConcurrentEdits(
  base: unknown,
  local: unknown,
  remote: unknown,
): unknown {
  if (JSON.stringify(base) === JSON.stringify(local)) return remote;
  if (
    base &&
    local &&
    remote &&
    typeof base === 'object' &&
    typeof local === 'object' &&
    typeof remote === 'object' &&
    !Array.isArray(base) &&
    !Array.isArray(local) &&
    !Array.isArray(remote)
  ) {
    const b = base as Record<string, unknown>;
    const l = local as Record<string, unknown>;
    const r = remote as Record<string, unknown>;
    return Object.fromEntries(
      [
        ...new Set([...Object.keys(b), ...Object.keys(l), ...Object.keys(r)]),
      ].map((key) => [key, mergeConcurrentEdits(b[key], l[key], r[key])]),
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
    const activeSettings = computed<BaseUserSettings>(() => {
      const base = getBaseSettings(settings.value);
      if (settings.value.mobile.enabled && isMobile.value) {
        return settings.value.mobile.settings;
      }
      return base;
    });

    /** Returns whether the user is on mobile and using mobile overrides */
    const usingMobileOverrides = computed(
      () => settings.value.mobile.enabled && isMobile.value,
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
     * Server is the source of truth on load.
     */
    async function pull() {
      const { session } = useAuth();
      if (!session.value) return;

      const sessionId = session.value.id;
      const before = cloneValue(settings.value);
      const res = await $fetch<SettingsApiGetResponse>('/api/settings', {
        method: 'GET',
      });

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
    const debouncedPush = useDebounceFn(async () => {
      try {
        await push();
      } catch (err) {
        // Keep unsynced so a later pull/push can reconcile.
        console.error('Failed to push user settings:', err);
      }
    }, 400);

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

    async function saveKindleEmail(email: string) {
      editBase ??= cloneValue(settings.value);
      settings.value = { ...settings.value, kindleEmail: email };
      updatedAt.value = nextSettingsRevision(updatedAt.value);
      synced.value = false;
      await push();
      if (!synced.value) throw new Error('Could not save the Kindle email');
    }

    function commitSettings(next: UserSettings) {
      settings.value = normalizeSettings(next);
      updatedAt.value = nextSettingsRevision(updatedAt.value);
      synced.value = false;
    }

    function setMobileEnabled(
      enabled: boolean,
      opts?: { immediate?: boolean },
    ) {
      editBase ??= cloneValue(settings.value);
      const baseSettings = getBaseSettings(settings.value);
      const nextMobileSettings =
        enabled && !settings.value.mobile.enabled
          ? (cloneValue(baseSettings) as BaseUserSettings)
          : settings.value.mobile.settings;

      commitSettings({
        ...settings.value,
        mobile: {
          ...settings.value.mobile,
          enabled,
          settings: nextMobileSettings,
        },
      });

      if (opts?.immediate) {
        void flushPush();
        return;
      }
      debouncedPush();
    }

    async function updateMobileSettingsPatch(
      updated: Partial<BaseUserSettings>,
      opts?: { immediate?: boolean },
    ) {
      if (!updated || Object.keys(updated).length === 0) return;

      editBase ??= cloneValue(settings.value);
      const nextMobileSettings = mergeRecord(
        settings.value.mobile.settings as unknown as Record<string, unknown>,
        updated as unknown as Record<string, unknown>,
      ) as unknown as BaseUserSettings;

      commitSettings({
        ...settings.value,
        mobile: {
          ...settings.value.mobile,
          settings: nextMobileSettings,
        },
      });

      if (opts?.immediate) {
        await flushPush();
        return;
      }
      debouncedPush();
    }

    /**
     * Local user intent update: optimistic update + debounced push to server.
     */
    async function updateSettings(
      updated: Partial<BaseUserSettings>,
      opts?: { immediate?: boolean },
    ) {
      if (!updated || Object.keys(updated).length === 0) return;

      editBase ??= cloneValue(settings.value);
      const baseSettings = getBaseSettings(settings.value);

      const nextBaseSettings = usingMobileOverrides.value
        ? baseSettings
        : (mergeRecord(
            baseSettings as unknown as Record<string, unknown>,
            updated as unknown as Record<string, unknown>,
          ) as unknown as BaseUserSettings);

      const nextMobileSettings = usingMobileOverrides.value
        ? (mergeRecord(
            settings.value.mobile.settings as unknown as Record<
              string,
              unknown
            >,
            updated as unknown as Record<string, unknown>,
          ) as unknown as BaseUserSettings)
        : settings.value.mobile.settings;

      commitSettings({
        ...settings.value,
        ...nextBaseSettings,
        mobile: {
          ...settings.value.mobile,
          settings: nextMobileSettings,
        },
      });

      if (opts?.immediate) {
        await flushPush();
        return;
      }
      debouncedPush();
    }

    function updateSettingAtPath(
      path: string,
      value: unknown,
      opts?: { immediate?: boolean },
    ) {
      const patch = buildSettingsPatch(path, value);
      if (Object.keys(patch).length === 0) return;
      return updateSettings(patch, opts);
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
          const patch = buildSettingsPatch(path, value);
          if (Object.keys(patch).length === 0) return;
          void updateMobileSettingsPatch(patch, opts);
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
