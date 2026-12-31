import test from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import type { AddressInfo } from 'node:net';
import { FetchError, ofetch } from 'ofetch';
import { getSpineGenerationErrorMessage } from './spineGeneration.ts';

const fallback = 'Could not generate a spine. Try again.';

/** The error that a real blob request throws for this answer. */
async function failedRequest(
  answer: { status: number; body: string } | 'hang up',
): Promise<unknown> {
  const server = createServer((request, response) => {
    if (answer === 'hang up') return request.socket.destroy();
    response.writeHead(answer.status).end(answer.body);
  });
  await new Promise<void>((resolve) =>
    server.listen(0, '127.0.0.1', () => resolve()),
  );
  const { port } = server.address() as AddressInfo;
  try {
    await ofetch(`http://127.0.0.1:${port}`, {
      method: 'POST',
      responseType: 'blob',
    });
  } catch (cause: unknown) {
    assert.ok(cause instanceof FetchError);
    return cause;
  } finally {
    server.close();
  }
  assert.fail('The request succeeded');
}

test("shows Delb's own reason", async () => {
  const cause = await failedRequest({
    status: 503,
    body: JSON.stringify({ statusMessage: 'ChatGPT reached a usage limit.' }),
  });
  assert.equal(
    await getSpineGenerationErrorMessage(cause, fallback),
    'ChatGPT reached a usage limit.',
  );
});

test('explains a proxy error page by its status', async () => {
  for (const [status, expected] of [
    [504, /read timeout/],
    [524, /read timeout/],
    [413, /upload limit/],
    [502, /HTTP 502 without a reason/],
  ] as const) {
    const cause = await failedRequest({ status, body: '<html>Oops</html>' });
    assert.match(
      await getSpineGenerationErrorMessage(cause, fallback),
      expected,
    );
  }
});

test('explains a dropped connection', async () => {
  const cause = await failedRequest('hang up');
  assert.match(
    await getSpineGenerationErrorMessage(cause, fallback),
    /connection to Delb closed/,
  );
});

test('uses the fallback for a failure outside the request', async () => {
  assert.equal(
    await getSpineGenerationErrorMessage(new Error('No preview'), fallback),
    fallback,
  );
});
