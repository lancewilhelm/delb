import { useAuth } from '~/composables/useAuth';
import {
  useGlobalSettingsStore,
  type GlobalSettingsApiGetResponse,
} from '~/stores/globalSettings';
import {
  useUserSettingsStore,
  type SettingsApiGetResponse,
} from '~/stores/userSettings';
import { $fetch } from '~/utils/apiFetch';

let inFlight: { sessionId: string; done: Promise<void> } | null = null;

async function pull() {
  const response = $fetch<
    SettingsApiGetResponse & GlobalSettingsApiGetResponse
  >('/api/settings', { method: 'GET' });
  await Promise.all([
    useUserSettingsStore().pull(response),
    useGlobalSettingsStore().pullLatest(response),
  ]);
}

/**
 * Fills the user and global settings stores from one response. Callers that
 * overlap within a session, such as sign-in and the session watcher, share
 * one request.
 */
export async function pullSettings(): Promise<void> {
  const sessionId = useAuth().session.value?.id;
  if (!sessionId) return;
  if (inFlight?.sessionId !== sessionId) {
    const started = { sessionId, done: pull() };
    inFlight = started;
    const finish = () => {
      if (inFlight === started) inFlight = null;
    };
    started.done.then(finish, finish);
  }
  return inFlight.done;
}
