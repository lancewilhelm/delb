import { useLocalStorage } from '@vueuse/core';
import { watchEffect } from 'vue';

export const MAX_APP_TOP_PADDING = 48;

/**
 * Extra space, in pixels, above the top bars of the installed app. iOS blurs
 * a band at the top of Home Screen web apps
 * (https://bugs.webkit.org/show_bug.cgi?id=301994). The band depends on the
 * phone, so the value stays on this device and does not sync to the account.
 */
const topPadding = useLocalStorage('delb.appTopPadding', 0);

export function useAppTopPadding() {
  return topPadding;
}

/** Pass the padding to main.css, which adds it to `--top-inset`. */
export function initTopPadding() {
  watchEffect(() => {
    const px = Math.min(
      Math.max(topPadding.value || 0, 0),
      MAX_APP_TOP_PADDING,
    );
    document.documentElement.style.setProperty('--app-top-padding', `${px}px`);
  });
}
