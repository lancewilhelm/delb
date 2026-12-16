import { defaultCustomTheme } from './customTheme.ts';
import { faviconColorToken, faviconTemplate } from './favicon.ts';
import { defaultFontFamily, fontFamilyOptions } from './fontFamilies';
import { defaultThemePreference, themeNamePattern } from './themePreference.ts';
import themes from '../assets/json/themes.json';

const presetCanvasColors = Object.fromEntries(
  themes.map(({ name, bgColor, textColor, mainColor }) => [
    name,
    [bgColor, textColor, mainColor],
  ]),
);

/**
 * Builds the synchronous inline `<head>` script that applies persisted theme,
 * favicon, and font preferences from `localStorage` before first paint in SPA
 * mode. Each value must match what the app applies after it mounts, or the
 * page visibly changes when the app takes over.
 *
 * The generated script runs independently of the app bundle.
 */
export function buildSpaBootScript(): string {
  return `(function () {
  var ua = typeof navigator === 'undefined' ? '' : (navigator.userAgent || '');
  var kindleBuild = /(^|[ (;])Kindle Build\\/[0-9]/i.test(ua);
  var kindleProduct = /(^|[ (;])Kindle(\\/[0-9]|[ );]|$)/i.test(ua);
  if (kindleBuild || (kindleProduct && !/Silk\\/|Kindle Fire/i.test(ua))) {
    document.documentElement.setAttribute('data-kindle', '');
  }
  try {
    var safeTheme = ${themeNamePattern};
    var hex6 = /^#[\\da-f]{6}$/i;
    var hex3 = /^#[\\da-f]{3}$/i;
    var mobileRe = /Android|webOS|iPhone|iPad|iPod|BlackBerry|IEMobile|Opera Mini|Mobi/i;
    var defaults = ${JSON.stringify(defaultThemePreference())};
    var defaultCustom = ${JSON.stringify(defaultCustomTheme)};
    var allowedFonts = ${JSON.stringify(fontFamilyOptions)};
    var presetCanvasColors = ${JSON.stringify(presetCanvasColors)};
    var faviconTemplate = ${JSON.stringify(faviconTemplate)};
    var parsed = null;
    try {
      var raw = localStorage.getItem('delb.userSettings');
      parsed = raw ? JSON.parse(raw) : null;
    } catch (_parseErr) {
      parsed = null;
    }
    var base = parsed && typeof parsed === 'object' && parsed.settings && typeof parsed.settings === 'object'
      ? parsed.settings
      : {};
    var isMobile = mobileRe.test(ua);
    var active = (isMobile && base.mobile && base.mobile.enabled && base.mobile.settings && typeof base.mobile.settings === 'object')
      ? Object.assign({}, base, base.mobile.settings)
      : base;

    var isKnownTheme = function (name) {
      return typeof name === 'string' && safeTheme.test(name) && (name === 'custom' || Object.prototype.hasOwnProperty.call(presetCanvasColors, name));
    };

    var pref = defaults;
    if (typeof active.theme === 'string' && active.theme && !active.themePreference) {
      pref = isKnownTheme(active.theme)
        ? Object.assign({}, defaults, { mode: 'fixed', fixed: active.theme })
        : defaults;
    } else if (active.themePreference && typeof active.themePreference === 'object') {
      var tp = active.themePreference;
      pref = {
        mode: tp.mode === 'fixed' ? 'fixed' : 'system',
        fixed: isKnownTheme(tp.fixed) ? tp.fixed : defaults.fixed,
        light: isKnownTheme(tp.light) ? tp.light : defaults.light,
        dark: isKnownTheme(tp.dark) ? tp.dark : defaults.dark
      };
    }

    var isDark = typeof matchMedia === 'function'
      ? matchMedia('(prefers-color-scheme: dark)').matches
      : false;
    var theme = pref.mode === 'fixed' ? pref.fixed : (isDark ? pref.dark : pref.light);

    var normHex = function (v, fb) {
      if (typeof v !== 'string') return fb;
      var s = v.trim();
      if (hex6.test(s)) return s.toLowerCase();
      if (hex3.test(s)) return ('#' + s[1] + s[1] + s[2] + s[2] + s[3] + s[3]).toLowerCase();
      return fb;
    };

    var head = document.head;
    if (head) {
      var fallback = presetCanvasColors[isDark ? defaults.dark : defaults.light];
      var canvas = Object.prototype.hasOwnProperty.call(presetCanvasColors, theme)
        ? presetCanvasColors[theme]
        : fallback;
      var canvasBg = normHex(canvas[0], fallback[0]);
      var canvasText = normHex(canvas[1], fallback[1]);
      var iconColor = normHex(canvas[2], fallback[2]);
      var existingTheme = document.getElementById('currentTheme');
      if (existingTheme) existingTheme.remove();
      if (theme === 'custom') {
        var src = active.customTheme && typeof active.customTheme === 'object' ? active.customTheme : {};
        var bg = normHex(src.bgColor, defaultCustom.bgColor);
        var text = normHex(src.textColor, defaultCustom.textColor);
        canvasBg = bg;
        canvasText = text;
        var main = normHex(src.mainColor, defaultCustom.mainColor);
        iconColor = main;
        var sub = normHex(src.subColor, defaultCustom.subColor);
        var subAlt = normHex(src.subAltColor, defaultCustom.subAltColor);
        var err = normHex(src.errorColor, defaultCustom.errorColor);
        var styleEl = document.createElement('style');
        styleEl.id = 'currentTheme';
        styleEl.textContent = ':root{--bg-color:' + bg + ';--text-color:' + text + ';--main-color:' + main + ';--sub-color:' + sub + ';--sub-alt-color:' + subAlt + ';--error-color:' + err + ';}';
        head.appendChild(styleEl);
      } else {
        var linkEl = document.createElement('link');
        linkEl.id = 'currentTheme';
        linkEl.rel = 'stylesheet';
        linkEl.href = '/css/themes/' + theme + '.css';
        linkEl.setAttribute('data-boot-loading', '');
        linkEl.onload = linkEl.onerror = function () {
          linkEl.removeAttribute('data-boot-loading');
        };
        head.appendChild(linkEl);
      }

      var canvasEl = document.createElement('style');
      canvasEl.id = 'startupCanvas';
      canvasEl.textContent =
        'html{background:var(--bg-color, ' + canvasBg + ');color:var(--text-color, ' + canvasText + ')}' +
        'html:has(#currentTheme[data-boot-loading]) #app{visibility:hidden}';
      head.appendChild(canvasEl);

      var existingIcon = document.getElementById('favicon');
      if (existingIcon) existingIcon.remove();
      var iconEl = document.createElement('link');
      iconEl.id = 'favicon';
      iconEl.rel = 'icon';
      iconEl.type = 'image/svg+xml';
      iconEl.href = 'data:image/svg+xml;base64,' + btoa(faviconTemplate.replace(${JSON.stringify(faviconColorToken)}, iconColor));
      head.appendChild(iconEl);

      var font = allowedFonts.includes(active.fontFamily)
        ? active.fontFamily
        : ${JSON.stringify(defaultFontFamily)};
      var existingFont = document.getElementById('currentFontFamilyStyle');
      if (existingFont) existingFont.remove();
      var fontEl = document.createElement('style');
      fontEl.id = 'currentFontFamilyStyle';
      fontEl.textContent = 'body, html { font-family: ' + font + ' !important; }';
      head.appendChild(fontEl);
    }
  } catch (_e) {}
  // Without a themed icon, fall back to the static mark rather than none.
  if (document.head && !document.getElementById('favicon')) {
    var staticIcon = document.createElement('link');
    staticIcon.id = 'favicon';
    staticIcon.rel = 'icon';
    staticIcon.type = 'image/svg+xml';
    staticIcon.href = '/favicon.svg';
    document.head.appendChild(staticIcon);
  }
})();`;
}
