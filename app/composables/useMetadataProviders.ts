import { computed, reactive } from 'vue';
import { useGlobalSettingsStore } from '~/stores/globalSettings';
import { useUserSettingsStore } from '~/stores/userSettings';
import type { MetadataProviderKey } from '~/utils/bookMetadata';

/**
 * The metadata providers that a search uses. The choice is an account setting.
 * Hardcover needs a token on the server, and one provider always stays on.
 */
export function useMetadataProviders() {
  const userSettingsStore = useUserSettingsStore();
  const globalSettingsStore = useGlobalSettingsStore();

  const state = reactive<Record<MetadataProviderKey, boolean>>({
    googleBooks: true,
    hardcover: false,
  });
  const hardcoverAvailable = computed(
    () => !!globalSettingsStore.capabilities?.hardcoverAvailable,
  );
  const active = computed(() =>
    (['googleBooks', 'hardcover'] as const).filter((key) => state[key]),
  );

  function ensureValid() {
    if (!hardcoverAvailable.value) state.hardcover = false;
    if (!state.googleBooks && !state.hardcover) state.googleBooks = true;
  }

  async function load() {
    await globalSettingsStore.pullLatest();
    const saved = userSettingsStore.activeSettings.metadataSearch?.providers;
    const chosen =
      Array.isArray(saved) && saved.length ? saved : ['googleBooks'];
    state.googleBooks = chosen.includes('googleBooks');
    state.hardcover = chosen.includes('hardcover');
    ensureValid();
  }

  async function toggle(key: MetadataProviderKey) {
    if (key === 'hardcover' && !hardcoverAvailable.value) return;
    state[key] = !state[key];
    ensureValid();
    await userSettingsStore.updateSettings({
      metadataSearch: { providers: active.value },
    });
  }

  return { state, active, hardcoverAvailable, load, toggle };
}
