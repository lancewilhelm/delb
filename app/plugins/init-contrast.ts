import { watchEffect } from 'vue';
import themes from '~/assets/json/themes.json';
import { headElement } from '~/composables/useHead';
import { useThemeAppearance } from '~/composables/useThemeAppearance';
import { useUserSettingsStore } from '~/stores/userSettings';
import {
  appearanceContrastTarget,
  appearanceContrastVariables,
} from '~/utils/appearanceContrast';
import { defaultCustomTheme, normalizeCustomTheme } from '~/utils/customTheme';
import { resolveTheme } from '~/utils/themePreference';

export function initContrast() {
  const store = useUserSettingsStore();
  const appearance = useThemeAppearance();

  function targetRule(theme: string) {
    const palette =
      theme === 'custom'
        ? normalizeCustomTheme(store.activeSettings.customTheme)
        : (themes.find(({ name }) => name === theme) ?? defaultCustomTheme);
    return `:root{--appearance-contrast-target:${appearanceContrastTarget(palette.bgColor)};--appearance-contrast-inverse-target:${appearanceContrastTarget(palette.mainColor)};--appearance-contrast-error-inverse-target:${appearanceContrastTarget(palette.errorColor)}}`;
  }

  watchEffect(() => {
    const settings = store.activeSettings;
    const preference = settings.themePreference;
    const preview = appearance.preview.value;
    for (const [name, value] of Object.entries(
      appearanceContrastVariables(settings.appearanceContrast),
    )) {
      document.documentElement.style.setProperty(name, value);
    }
    headElement('style', 'appearanceContrastTarget').textContent =
      preview !== null
        ? targetRule(preview)
        : preference.mode === 'system'
          ? `${targetRule(resolveTheme(preference, false))}@media(prefers-color-scheme:dark){${targetRule(resolveTheme(preference, true))}}`
          : targetRule(resolveTheme(preference, false));
  });
}
