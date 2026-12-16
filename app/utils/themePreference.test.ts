import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';
import { transformSync } from 'esbuild';
import { computed, reactive, ref, watch } from 'vue';
import {
  defaultThemePreference,
  normalizeFavoriteThemes,
  normalizeThemePreference,
  resolveTheme,
} from './themePreference';
import { buildSpaBootScript } from './spaBootScript';
import { faviconDataUrl } from './favicon';
import themes from '../assets/json/themes.json';

function themeMainColor(name: string) {
  const theme = themes.find((entry) => entry.name === name);
  assert.ok(theme, `unknown theme ${name}`);
  return theme.mainColor;
}

test('system changes, previews, fixed selection and resuming system resolve through one watcher', () => {
  const store = reactive({
    activeSettings: {
      themePreference: defaultThemePreference(),
      customTheme: undefined,
    },
    updateSettings(patch: {
      themePreference: ReturnType<typeof defaultThemePreference>;
    }) {
      this.activeSettings.themePreference = patch.themePreference;
    },
  });
  const composableSource = readFileSync(
    new URL('../composables/useThemeAppearance.ts', import.meta.url),
    'utf8',
  );
  const composableModule = {
    exports: {} as typeof import('../composables/useThemeAppearance'),
  };
  runInNewContext(
    transformSync(composableSource, { loader: 'ts', format: 'cjs' }).code,
    {
      module: composableModule,
      exports: composableModule.exports,
      require: (name: string) => {
        if (name === 'vue') return { computed, ref };
        if (name === '~/stores/userSettings')
          return { useUserSettingsStore: () => store };
        if (name === '~/utils/themePreference') return { resolveTheme };
        throw new Error(`Unexpected import: ${name}`);
      },
    },
  );
  const appearance = composableModule.exports.useThemeAppearance();
  let change!: (event: { matches: boolean }) => void;
  const media = {
    matches: false,
    addEventListener: (_name: string, fn: typeof change) => {
      change = fn;
    },
  };
  const applied: string[] = [];
  const pluginSource = readFileSync(
    new URL('../plugins/init-theme.ts', import.meta.url),
    'utf8',
  );
  const pluginModule = {
    exports: {} as {
      initTheme: () => void;
    },
  };
  runInNewContext(
    transformSync(pluginSource, { loader: 'ts', format: 'cjs' }).code,
    {
      module: pluginModule,
      exports: pluginModule.exports,
      require: (name: string) => {
        if (name === 'vue') return { watch };
        if (name === '~/stores/userSettings')
          return { useUserSettingsStore: () => store };
        if (name === '~/composables/useThemeAppearance')
          return { useThemeAppearance: () => appearance };
        if (name === '~/utils/theme') {
          return {
            loadTheme: (theme: string) => {
              applied.push(theme);
              return Promise.resolve();
            },
          };
        }
        throw new Error(`Unexpected import: ${name}`);
      },
      window: { matchMedia: () => media },
      console,
    },
  );
  assert.equal(applied.length, 0);
  pluginModule.exports.initTheme();
  assert.equal(applied.at(-1), 'guage_light');
  change({ matches: true });
  assert.equal(applied.at(-1), 'guage_dark');
  appearance.assignSlot('dark', 'custom');
  assert.equal(applied.at(-1), 'custom');
  appearance.preview.value = 'paper';
  assert.equal(applied.at(-1), 'paper');
  change({ matches: false });
  assert.equal(applied.at(-1), 'paper');
  appearance.preview.value = null;
  assert.equal(applied.at(-1), 'guage_light');
  appearance.selectFixed('paper');
  change({ matches: true });
  assert.equal(applied.at(-1), 'paper');
  assert.equal(store.activeSettings.themePreference.dark, 'custom');
  appearance.useSystem();
  assert.equal(applied.at(-1), 'custom');
});

test('SPA boot script applies stored preset, system, custom, mobile, and font preferences synchronously', () => {
  type FakeElement = {
    tagName: string;
    id: string;
    rel: string;
    href: string;
    textContent: string;
    attributes: Set<string>;
    setAttribute: (name: string, value: string) => void;
    removeAttribute: (name: string) => void;
    onload?: () => void;
    onerror?: () => void;
    remove: () => void;
  };

  function runBoot({
    stored,
    dark = false,
    userAgent = 'Mozilla/5.0 (Macintosh)',
    pathname = '/',
  }: {
    stored?: string | null;
    dark?: boolean;
    userAgent?: string;
    pathname?: string;
  }) {
    const elements: FakeElement[] = [];
    const head = {
      appendChild(el: FakeElement) {
        elements.push(el);
      },
    };
    const rootAttributes = new Set<string>();
    const document = {
      documentElement: {
        setAttribute(name: string) {
          rootAttributes.add(name);
        },
      },
      head,
      getElementById(id: string) {
        return elements.find((el) => el.id === id) ?? null;
      },
      createElement(tag: string): FakeElement {
        const el: FakeElement = {
          tagName: tag.toUpperCase(),
          id: '',
          rel: '',
          href: '',
          textContent: '',
          attributes: new Set(),
          setAttribute(name) {
            this.attributes.add(name);
          },
          removeAttribute(name) {
            this.attributes.delete(name);
          },
          remove() {
            const idx = elements.indexOf(el);
            if (idx >= 0) elements.splice(idx, 1);
          },
        };
        return el;
      },
    };
    runInNewContext(buildSpaBootScript(), {
      localStorage: {
        getItem: (key: string) =>
          key === 'delb.userSettings' ? (stored ?? null) : null,
      },
      matchMedia: () => ({ matches: dark }),
      window: {
        matchMedia: () => ({ matches: dark }),
      },
      navigator: { userAgent },
      location: { pathname },
      document,
      btoa,
    });
    return {
      kindle: rootAttributes.has('data-kindle'),
      themeEl: elements.find((el) => el.id === 'currentTheme'),
      fontEl: elements.find((el) => el.id === 'currentFontFamilyStyle'),
      canvasEl: elements.find((el) => el.id === 'startupCanvas'),
      iconEl: elements.find((el) => el.id === 'favicon'),
    };
  }

  const kindleBoot = runBoot({
    userAgent:
      'Mozilla/5.0 (X11; Linux armv7l) AppleWebKit/535 Safari/535 Kindle/5.0',
  });
  assert.equal(kindleBoot.kindle, true);
  assert.equal(kindleBoot.themeEl?.href, '/css/themes/guage_light.css');
  assert.equal(
    runBoot({ userAgent: 'Mozilla/5.0 Silk/130 Kindle Fire' }).kindle,
    false,
  );
  assert.equal(
    runBoot({
      userAgent:
        'Mozilla/5.0 (Linux; Android 9; Kindle Build/1.0) AppleWebKit/537.36 (KHTML, like Gecko) Silk/80.4.14 like Chrome/80.0.3987.119 Safari/537.36',
    }).kindle,
    true,
  );
  assert.equal(
    runBoot({
      userAgent:
        'Mozilla/5.0 (Linux; Android 11; KFTRWI Build/RS8321) AppleWebKit/537.36 Silk/130.3 Safari/537.36',
    }).kindle,
    false,
  );
  assert.equal(runBoot({}).kindle, false);

  // Default system mode (light + dark)
  assert.equal(
    runBoot({ dark: false }).themeEl?.href,
    '/css/themes/guage_light.css',
  );
  assert.equal(
    runBoot({ dark: true }).themeEl?.href,
    '/css/themes/guage_dark.css',
  );

  // System mode with custom light theme + preset dark theme
  const customStored = JSON.stringify({
    settings: {
      themePreference: {
        mode: 'system',
        fixed: 'paper',
        light: 'custom',
        dark: 'guage_dark',
      },
      customTheme: { bgColor: '#123456' },
      fontFamily: 'Inter',
    },
  });
  const lightCustom = runBoot({ stored: customStored, dark: false });
  assert.equal(lightCustom.themeEl?.tagName, 'STYLE');
  assert.ok(lightCustom.themeEl?.textContent.includes('--bg-color:#123456;'));
  assert.ok(lightCustom.fontEl?.textContent.includes('font-family: Inter'));

  const darkPreset = runBoot({ stored: customStored, dark: true });
  assert.equal(darkPreset.themeEl?.tagName, 'LINK');
  assert.equal(darkPreset.themeEl?.href, '/css/themes/guage_dark.css');
  assert.match(
    darkPreset.canvasEl?.textContent ?? '',
    /var\(--bg-color, #1b1b1b\)/,
  );
  assert.match(
    lightCustom.canvasEl?.textContent ?? '',
    /var\(--bg-color, #123456\)/,
  );
  assert.equal(darkPreset.themeEl?.attributes.has('data-boot-loading'), true);
  darkPreset.themeEl?.onload?.();
  assert.equal(darkPreset.themeEl?.attributes.has('data-boot-loading'), false);
  const failedPreset = runBoot({ dark: true });
  failedPreset.themeEl?.onerror?.();
  assert.equal(
    failedPreset.themeEl?.attributes.has('data-boot-loading'),
    false,
  );

  // The favicon uses the resolved theme's main color, as the app does.
  assert.equal(
    runBoot({ dark: true }).iconEl?.href,
    faviconDataUrl(themeMainColor('guage_dark')),
  );
  assert.equal(
    runBoot({
      stored: JSON.stringify({
        settings: {
          themePreference: { mode: 'fixed', fixed: 'custom' },
          customTheme: { mainColor: '#ABC' },
        },
      }),
    }).iconEl?.href,
    faviconDataUrl('#aabbcc'),
  );

  // Auth routes use the saved font, as the app does after it mounts.
  const loginBoot = runBoot({ stored: customStored, pathname: '/login' });
  assert.ok(loginBoot.fontEl?.textContent.includes('font-family: Inter'));
  // Without saved settings, the font matches the app's default.
  assert.ok(runBoot({}).fontEl?.textContent.includes('font-family: Nunito'));

  // Fixed mode + mobile override
  const mobileStored = JSON.stringify({
    settings: {
      themePreference: {
        mode: 'fixed',
        fixed: 'paper',
        light: 'guage_light',
        dark: 'guage_dark',
      },
      fontFamily: 'Allo',
      mobile: {
        enabled: true,
        settings: {
          themePreference: {
            mode: 'fixed',
            fixed: 'nord',
            light: 'guage_light',
            dark: 'guage_dark',
          },
          fontFamily: 'Katagami Text',
        },
      },
    },
  });
  const desktopBoot = runBoot({ stored: mobileStored });
  assert.equal(desktopBoot.themeEl?.href, '/css/themes/paper.css');
  assert.match(
    desktopBoot.fontEl?.textContent ?? '',
    /font-family: Allo !important/,
  );

  const mobileBoot = runBoot({
    stored: mobileStored,
    userAgent: 'Mozilla/5.0 (iPhone)',
  });
  assert.equal(mobileBoot.themeEl?.href, '/css/themes/nord.css');
  assert.match(
    mobileBoot.canvasEl?.textContent ?? '',
    /var\(--bg-color, #242933\)/,
  );
  assert.match(
    mobileBoot.fontEl?.textContent ?? '',
    /font-family: Katagami Text !important/,
  );

  // Corrupted localStorage falls back cleanly without throwing
  assert.equal(
    runBoot({ stored: '{not-valid-json', dark: false }).themeEl?.href,
    '/css/themes/guage_light.css',
  );

  // Removed preset themes fall back to defaults instead of requesting missing CSS
  const removedFixedStored = JSON.stringify({
    settings: {
      themePreference: {
        mode: 'fixed',
        fixed: 'chaos_theory',
        light: 'frozen_llama',
        dark: 'stealth',
      },
    },
  });
  assert.equal(
    runBoot({ stored: removedFixedStored, dark: false }).themeEl?.href,
    '/css/themes/guage_light.css',
  );

  const removedSystemStored = JSON.stringify({
    settings: {
      themePreference: {
        mode: 'system',
        fixed: 'paper',
        light: 'frozen_llama',
        dark: 'stealth',
      },
    },
  });
  assert.equal(
    runBoot({ stored: removedSystemStored, dark: true }).themeEl?.href,
    '/css/themes/guage_dark.css',
  );

  const removedLegacyStored = JSON.stringify({
    settings: {
      theme: 'chaos_theory',
    },
  });
  assert.equal(
    runBoot({ stored: removedLegacyStored, dark: true }).themeEl?.href,
    '/css/themes/guage_dark.css',
  );
});

test('removed preset names fall back to defaults and drop out of favorites', () => {
  assert.deepEqual(
    normalizeThemePreference({
      mode: 'fixed',
      fixed: 'chaos_theory',
      light: 'frozen_llama',
      dark: 'night_fairy',
    }),
    {
      mode: 'fixed',
      fixed: 'guage_light',
      light: 'guage_light',
      dark: 'night_fairy',
    },
  );
  assert.deepEqual(
    normalizeThemePreference(undefined, 'chaos_theory'),
    defaultThemePreference(),
  );
  assert.deepEqual(normalizeThemePreference(undefined, 'viridescent'), {
    ...defaultThemePreference(),
    mode: 'fixed',
    fixed: 'viridescent',
  });
  assert.deepEqual(
    normalizeFavoriteThemes([
      'night_fairy',
      'chaos_theory',
      'custom',
      'night_fairy',
      'camping',
      123,
    ]),
    ['night_fairy', 'custom', 'camping'],
  );
});
