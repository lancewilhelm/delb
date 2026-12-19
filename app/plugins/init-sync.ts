import { watch } from 'vue';
import { useAuth } from '~/composables/useAuth';
import { pullSettings } from '~/utils/pullSettings';

/**
 * Settings sync is intentionally lightweight:
 * - Pull once when the app has a session (initial load OR just after login)
 * - Push only when settings change (inside the settings stores)
 */
export function initSync() {
  const { loggedIn } = useAuth();

  watch(
    loggedIn,
    async (isLoggedIn) => {
      if (!isLoggedIn) return;
      try {
        await pullSettings();
      } catch (err) {
        console.error('Failed to pull settings after login:', err);
      }
    },
    { immediate: true },
  );
}
