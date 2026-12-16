import { computed } from 'vue';
import themeList from '~/assets/json/themes.json';
import { useThemeAppearance } from '~/composables/useThemeAppearance';
import { useUserSettingsStore } from '~/stores/userSettings';
import { normalizeCustomTheme } from '~/utils/customTheme';
import { faviconDataUrl } from '~/utils/favicon';

export function useDynamicFavicon() {
  const userSettings = useUserSettingsStore();
  const appearance = useThemeAppearance();

  return computed(() => {
    const themeName = appearance.resolved.value;
    const mainColor =
      themeName === 'custom'
        ? normalizeCustomTheme(userSettings.activeSettings.customTheme)
            .mainColor
        : themeList.find((t) => t.name === themeName)?.mainColor || '#dddddd';
    return faviconDataUrl(mainColor);
  });
}
