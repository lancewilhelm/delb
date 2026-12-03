import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';

export async function fetchAuth(url, options) {
  for (let attempt = 0; ; attempt++) {
    const response = await fetch(url, options);
    if (response.status !== 429 || attempt === 2) return response;
    const seconds = Number(response.headers.get('X-Retry-After'));
    assert.ok(seconds > 0 && seconds <= 15, 'bounded auth rate-limit delay');
    await response.body?.cancel();
    await new Promise((resolve) => setTimeout(resolve, seconds * 1000 + 100));
  }
}

export function sessionCookieHeader(headers) {
  return headers
    .getSetCookie()
    .map((value) => value.split(';')[0])
    .join('; ');
}

export async function signUpBrowserAccount(base, { name, emailPrefix }) {
  const response = await fetchAuth(base + '/api/auth/sign-up/email', {
    method: 'POST',
    headers: { Origin: base, 'Content-Type': 'application/json' },
    body: JSON.stringify({
      name,
      email: `${emailPrefix}-${randomBytes(5).toString('hex')}@example.invalid`,
      password: randomBytes(20).toString('hex'),
    }),
  });
  assert.equal(response.status, 200, await response.clone().text());
  return sessionCookieHeader(response.headers);
}
