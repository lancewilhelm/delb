import { watch } from 'vue';
import { headElement } from '~/composables/useHead';
import { useUserSettingsStore } from '~/stores/userSettings';
import { defaultFontFamily } from '~/utils/fontFamilies';

export function initFont() {
  const userSettings = useUserSettingsStore();
  watch(
    () => userSettings.activeSettings.fontFamily,
    (family) => {
      headElement('style', 'currentFontFamilyStyle').textContent =
        `body, html { font-family: ${family || defaultFontFamily} !important; }`;
    },
    { immediate: true },
  );
}
