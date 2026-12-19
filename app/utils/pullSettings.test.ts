import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { transformSync } from 'esbuild';

const code = transformSync(
  readFileSync(new URL('./pullSettings.ts', import.meta.url), 'utf8'),
  { loader: 'ts', format: 'cjs' },
).code;

function setup() {
  const session = { value: { id: 'first-session' } as { id: string } | null };
  const requests: { url: string; respond: (response: string) => void }[] = [];
  const received: string[] = [];
  const receive = (store: string) => async (response: Promise<string>) => {
    received.push(`${store}: ${await response}`);
  };
  const modules: Record<string, unknown> = {
    '~/composables/useAuth': { useAuth: () => ({ session }) },
    '~/stores/userSettings': {
      useUserSettingsStore: () => ({ pull: receive('user') }),
    },
    '~/stores/globalSettings': {
      useGlobalSettingsStore: () => ({ pullLatest: receive('global') }),
    },
    '~/utils/apiFetch': {
      $fetch: (url: string) =>
        new Promise<string>((respond) => requests.push({ url, respond })),
    },
  };
  const module = { exports: {} as typeof import('./pullSettings') };
  new Function('require', 'module', 'exports', code)(
    (name: string) => modules[name],
    module,
    module.exports,
  );
  return { ...module.exports, session, requests, received };
}

test('overlapping settings pulls share one request that fills both stores', async () => {
  const { pullSettings, requests, received } = setup();
  const pulls = [pullSettings(), pullSettings()];
  assert.deepEqual(
    requests.map((request) => request.url),
    ['/api/settings'],
  );
  requests[0]!.respond('settings');
  await Promise.all(pulls);
  assert.deepEqual(received.sort(), ['global: settings', 'user: settings']);

  const later = pullSettings();
  assert.equal(requests.length, 2);
  requests[1]!.respond('settings');
  await later;
});

test('a new session does not share the request of the one before it', async () => {
  const { pullSettings, session, requests } = setup();
  const first = pullSettings();
  session.value = { id: 'second-session' };
  const second = pullSettings();
  assert.equal(requests.length, 2);
  requests.forEach((request) => request.respond('settings'));
  await Promise.all([first, second]);
});

test('nothing is requested without a session', async () => {
  const { pullSettings, session, requests } = setup();
  session.value = null;
  await pullSettings();
  assert.equal(requests.length, 0);
});
