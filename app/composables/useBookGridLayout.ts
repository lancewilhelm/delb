import { computed } from 'vue';
import { useUserSettingsStore } from '~/stores/userSettings';

/** The cover size, spacing, and columns that the reader chose for book grids. */
export function useBookGridLayout() {
  const store = useUserSettingsStore();

  const gapPx = computed<number>(() => {
    const raw = store.activeSettings.bookGrid?.gap;
    return Number.isFinite(raw) ? Math.max(0, Math.trunc(raw)) : 12;
  });

  const coverWidthPx = computed<number>(() => {
    const raw = store.activeSettings.bookGrid?.coverWidthPresetPx;
    return Number.isFinite(raw) ? Math.max(80, Math.trunc(raw)) : 172;
  });

  const gridStyle = computed<Record<string, string>>(() => {
    const w = coverWidthPx.value;
    const cols = store.activeSettings.bookGrid?.dynamicCoverSizing
      ? `repeat(auto-fill, minmax(${w}px, 1fr))`
      : `repeat(auto-fill, ${w}px)`;

    return {
      display: 'grid',
      gridTemplateColumns: cols,
      gap: `${gapPx.value}px`,
      alignItems: 'start',
    };
  });

  return { gapPx, coverWidthPx, gridStyle };
}
