<script setup lang="ts">
import {
  MAX_APP_TOP_PADDING,
  useAppTopPadding,
} from '~/composables/useAppTopPadding';
import { useIsMobileDevice } from '~/composables/useIsMobileDevice';
import { useThemeAppearance } from '~/composables/useThemeAppearance';
import { useUserSettingsStore } from '~/stores/userSettings';
import { computed } from 'vue';
import BooksViewFieldsSettings from '~/components/Books/BooksViewFieldsSettings.vue';
import BookshelfDesignPicker from '~/components/Settings/BookshelfDesignPicker.vue';
import SettingsAppearanceCustomTheme from '~/components/Settings/SettingsAppearanceCustomTheme.vue';
import SettingsAppearanceFonts from '~/components/Settings/SettingsAppearanceFonts.vue';
import SettingsUIGroup from '~/components/Settings/UI/SettingsUIGroup.vue';
import SettingsUIInput from '~/components/Settings/UI/SettingsUIInput.vue';
import SettingsUISlider from '~/components/Settings/UI/SettingsUISlider.vue';
import SettingsUISubGroup from '~/components/Settings/UI/SettingsUISubGroup.vue';
import SettingsUITheme from '~/components/Settings/UI/SettingsUITheme.vue';
import SettingsUIToggle from '~/components/Settings/UI/SettingsUIToggle.vue';
import SegmentedOptions from '~/components/ui/SegmentedOptions.vue';
import themesList from '~/assets/json/themes.json';
import { normalizeCustomTheme } from '~/utils/customTheme';
import type { NavigationLayout } from '~/utils/navItems';
import {
  DEFAULT_BOOKSHELF_COLOR,
  type BookshelfDesign,
  type BookshelfTexture,
} from '~/stores/userSettings';
import {
  CARD_ART_LABELS,
  CARD_ART_STYLES,
  type CardArtDefault,
  MAX_WALL_DRIFT_SPEED,
  MIN_WALL_DRIFT_SPEED,
  DEFAULT_CUSTOM_PILE_SIZE,
  MAX_PILE_SIZE,
  MAX_POUR_SPEED,
  MIN_POUR_SPEED,
  type LibraryArtStyle,
  type PilePourMode,
  type PileSize,
  type WallMotion,
} from '~/utils/dashboardArt';
import type { BaseUserSettings } from '~/stores/userSettings';
import { COVER_GLOSS_OPTIONS, type CoverGloss } from '~/utils/covers';
import {
  DEFAULT_APPEARANCE_CONTRAST,
  MIN_APPEARANCE_CONTRAST,
  MAX_APPEARANCE_CONTRAST,
  relativeLuminance,
} from '~/utils/appearanceContrast';

interface Theme {
  name: string;
  bgColor: string;
  mainColor: string;
  subColor: string;
  textColor: string;
}

const userSettingsStore = useUserSettingsStore();
const appearance = useThemeAppearance();
const isMobileDevice = useIsMobileDevice();
const contrast = userSettingsStore.settingRef<number>('appearanceContrast');
const bookshelfDesign = userSettingsStore.settingRef<BookshelfDesign>(
  'bookshelfStyle.design',
);
const bookshelfColor = userSettingsStore.settingRef<string>(
  'bookshelfStyle.color',
);
const bookshelfTexture = userSettingsStore.settingRef<BookshelfTexture>(
  'bookshelfStyle.texture',
);
// ------------------------------
// Navigation
// ------------------------------
const navigationLayout =
  userSettingsStore.settingRef<NavigationLayout>('navigation.layout');
const navigationLayoutOptions = [
  { value: 'top', label: 'Top bar' },
  { value: 'sidebar', label: 'Sidebar' },
] satisfies { value: NavigationLayout; label: string }[];

const textureOptions = [
  { value: 'wood', label: 'Wood grain' },
  { value: 'smooth', label: 'Smooth' },
] satisfies { value: BookshelfTexture; label: string }[];

// ------------------------------
// Dashboard
// ------------------------------
const libraryArtOptions = [
  { value: 'wall', label: 'Wall' },
  { value: 'pile', label: 'Pile' },
  { value: 'shelf', label: 'Shelf' },
] satisfies { value: LibraryArtStyle; label: string }[];

const dashboardLibraryArt = userSettingsStore.settingRef<LibraryArtStyle>(
  'dashboard.libraryArt',
);
const readingBackdropOpacity = userSettingsStore.settingRef<number>(
  'dashboard.readingBackdropOpacity',
);
const dashboardPileSize =
  userSettingsStore.settingRef<PileSize>('dashboard.pileSize');
const dashboardShelfSpinesOnly = userSettingsStore.settingRef<boolean>(
  'dashboard.shelfSpinesOnly',
);
/** The custom size, for the slider; only shown while the size is not Auto. */
const dashboardCustomPileSize = computed<number>({
  get: () =>
    typeof dashboardPileSize.value === 'number'
      ? dashboardPileSize.value
      : DEFAULT_CUSTOM_PILE_SIZE,
  set: (value) => {
    dashboardPileSize.value = value;
  },
});
const pileSizeModes = [
  { value: 'auto', label: 'Auto' },
  { value: 'custom', label: 'Custom' },
] as const;
const dashboardPourSpeed = userSettingsStore.settingRef<number>(
  'dashboard.pourSpeed',
);
const dashboardPilePourMode = userSettingsStore.settingRef<PilePourMode>(
  'dashboard.pilePourMode',
);
const pilePourOptions: { value: PilePourMode; label: string }[] = [
  { value: 'staggered', label: 'Staggered' },
  { value: 'together', label: 'All at once' },
  { value: 'none', label: 'No pour' },
];
const dashboardWallMotion = userSettingsStore.settingRef<WallMotion>(
  'dashboard.wallMotion',
);
const wallMotionOptions = [
  { value: 'off', label: 'Off' },
  { value: 'up', label: 'Drift up' },
] satisfies { value: WallMotion; label: string }[];
const dashboardWallDriftSpeed = userSettingsStore.settingRef<number>(
  'dashboard.wallDriftSpeed',
);
const dashboardCardArt = userSettingsStore.settingRef<CardArtDefault>(
  'dashboard.cardArt.default',
);
const cardArtOptions: { value: CardArtDefault; label: string }[] = [
  { value: 'auto', label: 'Auto' },
  ...CARD_ART_STYLES.map((style) => ({
    value: style,
    label: CARD_ART_LABELS[style],
  })),
];
const cardArtOverrideCount = computed(
  () =>
    Object.keys(userSettingsStore.activeSettings.dashboard.cardArt.overrides)
      .length,
);
function resetCardArtOverrides() {
  const overrides = Object.fromEntries(
    Object.keys(
      userSettingsStore.activeSettings.dashboard.cardArt.overrides,
    ).map((key) => [key, null]),
  );
  void userSettingsStore.updateSettings({
    dashboard: { cardArt: { overrides } },
  } as unknown as Partial<BaseUserSettings>);
}

// ------------------------------
// Mobile settings
// ------------------------------
const separateMobileSettings =
  userSettingsStore.mobileSettingRef<boolean>('enabled');

const mobileSearchButton = userSettingsStore.mobileSettingRef<boolean>(
  'mobileSpecific.searchButton',
);
const appTopPadding = useAppTopPadding();

// ------------------------------
// Cover Style controls
// ------------------------------
const coverGloss = userSettingsStore.settingRef<CoverGloss>('coverStyle.gloss');
const detailSpineGloss = userSettingsStore.settingRef<boolean>(
  'coverStyle.detailSpineGloss',
);
const showDetailSpine = userSettingsStore.settingRef<boolean>(
  'coverStyle.showDetailSpine',
);

const coverStyleRoundedRight = userSettingsStore.settingRef<boolean>(
  'coverStyle.roundedRight',
);

const coverCopyIndicators = userSettingsStore.settingRef<boolean>(
  'coverStyle.showCopyIndicators',
);
const coverStyleGrayscale = userSettingsStore.settingRef<boolean>(
  'coverStyle.grayscale',
);

const coverReadingStatus = userSettingsStore.settingRef<boolean>(
  'coverStyle.showReadingStatus',
);

const authorsMaxCovers = userSettingsStore.settingRef<number>(
  'coverStyle.authorsMaxCovers',
);

const seriesMaxCovers = userSettingsStore.settingRef<number>(
  'coverStyle.seriesMaxCovers',
);

const publishersMaxCovers = userSettingsStore.settingRef<number>(
  'coverStyle.publishersMaxCovers',
);

const tagsMaxCovers = userSettingsStore.settingRef<number>(
  'coverStyle.tagsMaxCovers',
);

// ------------------------------
// Book grid appearance controls
// ------------------------------
const gridCoverDynamicSizing = userSettingsStore.settingRef<boolean>(
  'bookGrid.dynamicCoverSizing',
);

const gridCoverSizeValue = userSettingsStore.settingRef<number>(
  'bookGrid.coverWidthPresetPx',
);

const gridCoverGapValue = userSettingsStore.settingRef<number>('bookGrid.gap');

// ------------------------------
// Book list appearance controls
// ------------------------------
const listRowHeightValue = userSettingsStore.settingRef<number>(
  'bookList.rowHeightPx',
);

// ------------------------------
// Reader settings
// ------------------------------
const readerMinSpreadWidth = userSettingsStore.settingRef<number>(
  'reader.minSpreadWidth',
);

// ------------------------------
// Theme items
// ------------------------------

function compareThemes(a: Theme, b: Theme) {
  const order = sortedByName.value
    ? a.name.localeCompare(b.name)
    : relativeLuminance(a.bgColor) - relativeLuminance(b.bgColor);
  return reverseSort.value ? -order : order;
}

const allThemes = computed(() => [...themesList].sort(compareThemes));

const favoriteThemes = computed(() =>
  [
    ...themesList,
    {
      name: 'custom',
      ...normalizeCustomTheme(userSettingsStore.activeSettings.customTheme),
    },
  ]
    .filter((theme: Theme) => {
      if (!userSettingsStore.activeSettings.favoriteThemes) return false;
      return userSettingsStore.activeSettings.favoriteThemes.includes(
        theme.name,
      );
    })
    .sort(compareThemes),
);

const sortedByName = computed(
  () => userSettingsStore.activeSettings.themeSorting.sortedByName,
);
const reverseSort = computed(
  () => userSettingsStore.activeSettings.themeSorting.reverseSort,
);

/** Picking the active sort flips its direction; picking the other switches to it. */
function handleSortChange(byName: boolean) {
  userSettingsStore.updateSettings({
    themeSorting: {
      sortedByName: byName,
      reverseSort:
        byName === sortedByName.value ? !reverseSort.value : reverseSort.value,
    },
  });
}
</script>

<template>
  <div class="w-full">
    <SettingsUIGroup title="Device Settings" icon="lucide:smartphone">
      <SettingsUIToggle
        v-model="separateMobileSettings"
        title="Separate mobile settings"
      />
      <div
        v-if="separateMobileSettings && isMobileDevice"
        class="text-sm italic text-(--contrast-sub-color)"
      >
        Editing mobile settings
      </div>
    </SettingsUIGroup>
    <SettingsUIGroup
      title="Navigation"
      anchor="navigation"
      icon="lucide:panel-left"
    >
      <div class="bookshelf-appearance">
        <div class="bookshelf-texture-choice">
          <span><strong>Layout</strong></span>
          <SegmentedOptions
            class="shrink-0 whitespace-nowrap"
            label="Navigation layout"
            :selected="navigationLayout"
            :options="navigationLayoutOptions"
            @select="navigationLayout = $event"
          />
        </div>
      </div>
    </SettingsUIGroup>
    <SettingsUIGroup title="Bookshelf" anchor="bookshelf" icon="lucide:library">
      <div class="bookshelf-appearance">
        <BookshelfDesignPicker
          :current="userSettingsStore.activeSettings.bookshelfStyle"
          @select="bookshelfDesign = $event"
        />
        <label class="bookshelf-color-choice">
          <span><strong>Color</strong></span>
          <input
            v-model="bookshelfColor"
            type="color"
            aria-label="Bookshelf color"
          />
        </label>
        <div class="bookshelf-texture-choice">
          <span><strong>Texture</strong></span>
          <SegmentedOptions
            label="Bookshelf texture"
            :selected="bookshelfTexture"
            :options="textureOptions"
            @select="bookshelfTexture = $event"
          />
        </div>
        <button
          v-if="
            bookshelfDesign !== 'classic' ||
            bookshelfColor !== DEFAULT_BOOKSHELF_COLOR ||
            bookshelfTexture !== 'wood'
          "
          type="button"
          class="bookshelf-reset"
          @click="
            bookshelfDesign = 'classic';
            bookshelfColor = DEFAULT_BOOKSHELF_COLOR;
            bookshelfTexture = 'wood';
          "
        >
          Reset bookshelf appearance
        </button>
      </div>
    </SettingsUIGroup>
    <SettingsUIGroup
      title="Dashboard"
      anchor="dashboard"
      icon="lucide:layout-dashboard"
    >
      <div class="bookshelf-appearance">
        <div class="bookshelf-texture-choice">
          <span><strong>Library art</strong></span>
          <SegmentedOptions
            label="Library art"
            :selected="dashboardLibraryArt"
            :options="libraryArtOptions"
            @select="dashboardLibraryArt = $event"
          />
        </div>
        <SettingsUISlider
          v-model="readingBackdropOpacity"
          title="Reading backdrop"
          :min="0"
          :max="100"
          suffix="%"
          value-input
        />
        <SettingsUIToggle
          v-if="dashboardLibraryArt === 'shelf'"
          v-model="dashboardShelfSpinesOnly"
          title="Spine art only"
        />
        <div class="bookshelf-texture-choice">
          <span><strong>Pile size</strong></span>
          <SegmentedOptions
            class="flex-wrap"
            label="Pile size"
            :selected="dashboardPileSize === 'auto' ? 'auto' : 'custom'"
            :options="pileSizeModes"
            @select="
              dashboardPileSize =
                $event === 'auto' ? 'auto' : dashboardCustomPileSize
            "
          />
        </div>
        <SettingsUISlider
          v-if="dashboardPileSize !== 'auto'"
          v-model="dashboardCustomPileSize"
          title="Books per pile"
          :min="1"
          :max="MAX_PILE_SIZE"
          :step="1"
          :value-input="true"
        />
        <div class="bookshelf-texture-choice">
          <span><strong>Pile pour</strong></span>
          <SegmentedOptions
            class="flex-wrap"
            label="Pile pour"
            :selected="dashboardPilePourMode"
            :options="pilePourOptions"
            @select="dashboardPilePourMode = $event"
          />
        </div>
        <SettingsUISlider
          v-if="dashboardPilePourMode === 'staggered'"
          v-model="dashboardPourSpeed"
          title="Pour speed"
          :min="MIN_POUR_SPEED"
          :max="MAX_POUR_SPEED"
          :step="1"
          :value-input="true"
        />
        <div class="bookshelf-texture-choice">
          <span><strong>Wall motion</strong></span>
          <SegmentedOptions
            label="Wall motion"
            :selected="dashboardWallMotion"
            :options="wallMotionOptions"
            @select="dashboardWallMotion = $event"
          />
        </div>
        <SettingsUISlider
          v-if="dashboardWallMotion === 'up'"
          v-model="dashboardWallDriftSpeed"
          title="Drift speed"
          :min="MIN_WALL_DRIFT_SPEED"
          :max="MAX_WALL_DRIFT_SPEED"
          :step="1"
          :value-input="true"
        />
        <div class="bookshelf-texture-choice">
          <span><strong>Default card art</strong></span>
          <SegmentedOptions
            class="flex-wrap"
            label="Default card art"
            :selected="dashboardCardArt"
            :options="cardArtOptions"
            @select="dashboardCardArt = $event"
          />
        </div>
        <button
          v-if="cardArtOverrideCount"
          type="button"
          class="bookshelf-reset"
          @click="resetCardArtOverrides"
        >
          Reset {{ cardArtOverrideCount }}
          {{ cardArtOverrideCount === 1 ? 'card' : 'cards' }} to the default
        </button>
      </div>
    </SettingsUIGroup>
    <SettingsUIGroup
      title="Cover Style"
      anchor="cover-style"
      icon="lucide:book-image"
    >
      <div class="bookshelf-texture-choice w-full mb-4">
        <span>
          <strong>Cover gloss</strong>
        </span>
        <SegmentedOptions
          label="Cover gloss"
          :selected="coverGloss"
          :options="COVER_GLOSS_OPTIONS"
          @select="coverGloss = $event"
        />
      </div>
      <SettingsUIToggle v-model="detailSpineGloss" title="Spine gloss" />
      <SettingsUIToggle
        v-model="showDetailSpine"
        title="Show spine on book details"
      />
      <SettingsUIToggle
        v-model="coverStyleRoundedRight"
        title="Rounded right edge"
      />
      <SettingsUIToggle
        v-model="coverStyleGrayscale"
        title="Grayscale covers and spines"
      />
      <SettingsUIToggle
        v-model="coverReadingStatus"
        title="Reading status badges"
      />
      <SettingsUIToggle
        v-model="coverCopyIndicators"
        title="Physical and audiobook badges"
      />
      <SettingsUIInput
        v-model="authorsMaxCovers"
        title="Covers per author (up to 25)"
      />
      <SettingsUIInput
        v-model="seriesMaxCovers"
        title="Covers per series (up to 25)"
      />
      <SettingsUIInput
        v-model="publishersMaxCovers"
        title="Covers per publisher (up to 25)"
      />
      <SettingsUIInput
        v-model="tagsMaxCovers"
        title="Covers per tag or genre (up to 25)"
      />
    </SettingsUIGroup>

    <SettingsUIGroup
      title="Book Grid"
      anchor="book-grid"
      icon="lucide:layout-grid"
    >
      <SettingsUIToggle
        v-model="gridCoverDynamicSizing"
        title="Stretch covers to fill each row"
      />
      <SettingsUISlider
        v-model="gridCoverSizeValue"
        title="Cover size"
        :min="100"
        :max="250"
        :value-input="true"
        :suffix="'px'"
      />
      <SettingsUISlider
        v-model="gridCoverGapValue"
        title="Cover gap"
        :min="2"
        :max="100"
        :value-input="true"
        :suffix="'px'"
      />
      <BooksViewFieldsSettings mode="grid" />
    </SettingsUIGroup>

    <SettingsUIGroup title="Book List" anchor="book-list" icon="lucide:list">
      <SettingsUISlider
        v-model="listRowHeightValue"
        title="Row height"
        :min="56"
        :max="160"
        :value-input="true"
        :suffix="'px'"
      />
      <BooksViewFieldsSettings mode="list" />
    </SettingsUIGroup>

    <SettingsUIGroup title="Mobile" icon="lucide:smartphone">
      <SettingsUIToggle
        v-model="mobileSearchButton"
        title="Search button at the bottom right"
      />
      <SettingsUISlider
        v-model="appTopPadding"
        title="Extra top padding"
        description="For a blurred top bar in the installed iOS app. Saved on this device only."
        :min="0"
        :max="MAX_APP_TOP_PADDING"
        :step="2"
        :value-input="true"
        suffix="px"
      />
    </SettingsUIGroup>

    <SettingsUIGroup title="Reader" anchor="reader" icon="lucide:book-open">
      <SettingsUISlider
        v-model="readerMinSpreadWidth"
        title="Minimum width for two columns"
        :min="400"
        :max="5000"
        :value-input="true"
        :suffix="'px'"
      />
    </SettingsUIGroup>

    <SettingsUIGroup title="Font" anchor="font" icon="ri:font-family">
      <SettingsAppearanceFonts />
    </SettingsUIGroup>
    <SettingsUIGroup title="Themes" anchor="themes" icon="lucide:palette">
      <div class="flex w-full flex-col items-start gap-2 mb-4">
        <SettingsUISlider
          v-model="contrast"
          title="Contrast"
          :min="MIN_APPEARANCE_CONTRAST"
          :max="MAX_APPEARANCE_CONTRAST"
          :step="5"
          :display-value="true"
          suffix="%"
        />
        <button
          v-if="contrast !== DEFAULT_APPEARANCE_CONTRAST"
          type="button"
          class="self-start rounded-lg px-3 py-1 bg-(--sub-alt-color)"
          @click="contrast = DEFAULT_APPEARANCE_CONTRAST"
        >
          Reset contrast to {{ DEFAULT_APPEARANCE_CONTRAST }}%
        </button>
      </div>
      <div class="flex flex-wrap items-center gap-3 mb-4 text-sm">
        <span>{{
          userSettingsStore.activeSettings.themePreference.mode === 'system'
            ? 'Following system appearance'
            : 'Fixed theme'
        }}</span>
        <button
          v-if="
            userSettingsStore.activeSettings.themePreference.mode === 'fixed'
          "
          type="button"
          class="rounded-lg px-3 py-1 bg-(--sub-alt-color)"
          @click="appearance.useSystem()"
        >
          Follow system appearance
        </button>
        <span class="text-(--contrast-sub-color)"
          >Right-click or long-press a theme to use it for system light or
          dark.</span
        >
      </div>
      <div class="w-full flex gap-2 mb-4">
        <button
          :class="[
            'flex w-full items-center justify-center p-2 rounded-lg cursor-pointer hover:opacity-80',
            sortedByName ? 'bg-(--main-color)' : 'bg-(--sub-alt-color)',
          ]"
          @click="handleSortChange(true)"
        >
          <Icon
            :name="
              reverseSort ? 'lucide:arrow-down-z-a' : 'lucide:arrow-down-a-z'
            "
            :class="[
              'scale-150',
              sortedByName
                ? 'text-(--contrast-inverse-color)'
                : 'text-(--contrast-text-color)',
            ]"
          />
        </button>
        <button
          :class="[
            'flex w-full items-center justify-center p-2 rounded-lg cursor-pointer hover:opacity-80',
            !sortedByName ? 'bg-(--main-color)' : 'bg-(--sub-alt-color)',
          ]"
          @click="handleSortChange(false)"
        >
          <Icon
            :name="
              reverseSort
                ? 'lucide:arrow-down-wide-narrow'
                : 'lucide:arrow-down-narrow-wide'
            "
            :class="[
              'scale-150',
              !sortedByName
                ? 'text-(--contrast-inverse-color)'
                : 'text-(--contrast-text-color)',
            ]"
          />
        </button>
      </div>
      <SettingsUISubGroup
        v-if="favoriteThemes.length"
        title="Favorite Themes"
        icon="lucide:star"
      >
        <div class="grid grid-cols-2 md:grid-cols-3 gap-2 w-full">
          <SettingsUITheme
            v-for="theme in favoriteThemes"
            :key="theme.name"
            :theme="theme"
            :is-favorite="true"
          />
        </div>
      </SettingsUISubGroup>
      <SettingsUISubGroup title="Themes" icon="lucide:palette">
        <div class="grid grid-cols-2 md:grid-cols-3 gap-2 w-full">
          <SettingsUITheme
            v-for="theme in allThemes"
            :key="theme.name"
            :theme="theme"
            :is-favorite="
              userSettingsStore.activeSettings.favoriteThemes?.includes(
                theme.name,
              )
            "
          />
        </div>
      </SettingsUISubGroup>
      <SettingsUISubGroup title="Custom Theme" icon="lucide:paintbrush">
        <SettingsAppearanceCustomTheme />
      </SettingsUISubGroup>
    </SettingsUIGroup>
  </div>
</template>

<style scoped>
.bookshelf-appearance {
  display: grid;
  gap: 12px;
  width: 100%;
  padding: 8px 0 12px;
}
.bookshelf-color-choice,
.bookshelf-texture-choice {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}
.bookshelf-color-choice span,
.bookshelf-texture-choice span {
  display: grid;
  gap: 3px;
  color: var(--contrast-main-color);
}
.bookshelf-color-choice input {
  width: 42px;
  height: 38px;
  padding: 3px;
  border: 1px solid var(--contrast-border-color);
  border-radius: 8px;
  cursor: pointer;
  background: var(--bg-color);
}
.bookshelf-reset {
  justify-self: start;
  padding: 7px 10px;
  border: 1px solid var(--contrast-border-color);
  border-radius: 6px;
  color: var(--contrast-main-color);
  font-size: 12px;
  cursor: pointer;
}
.bookshelf-color-choice input:focus-visible,
.bookshelf-reset:focus-visible {
  outline: 2px solid var(--contrast-main-color);
  outline-offset: 2px;
}
@media (max-width: 480px) {
  .bookshelf-texture-choice {
    align-items: flex-start;
    flex-direction: column;
    gap: 8px;
  }
}
</style>
