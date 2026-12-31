import { FetchError } from 'ofetch';
import type { SeriesSpineReference } from '~~/shared/spine-series-references';
import { $fetch } from '~/utils/apiFetch';

export function requestSpineGeneration({
  bookId,
  prompt,
  seriesReferences,
  previous,
}: {
  bookId: string;
  prompt: string;
  seriesReferences: readonly Pick<
    SeriesSpineReference,
    'bookId' | 'revision'
  >[];
  previous: File | null;
}): Promise<Blob> {
  const body = new FormData();
  body.append('prompt', prompt);
  body.append(
    'seriesReferences',
    JSON.stringify(
      seriesReferences.map(({ bookId, revision }) => ({ bookId, revision })),
    ),
  );
  if (previous) body.append('previous', previous);

  return $fetch<Blob, 'blob'>(
    `/api/books/${encodeURIComponent(bookId)}/spine-generate`,
    { method: 'POST', body, responseType: 'blob' },
  );
}

function statusMessage(data: unknown): string | undefined {
  if (
    typeof data === 'object' &&
    data !== null &&
    'statusMessage' in data &&
    typeof data.statusMessage === 'string'
  ) {
    return data.statusMessage;
  }
}

async function readBlobErrorMessage(
  data: Blob,
  fallback: string,
): Promise<string> {
  try {
    const payload: unknown = JSON.parse(await data.text());
    return statusMessage(payload) ?? fallback;
  } catch {
    return fallback;
  }
}

/**
 * Explain a failure that carries no message from Delb. Delb always sends one,
 * so the answer came from a reverse proxy, or no answer arrived.
 */
function describeUnexplainedFailure(cause: unknown, fallback: string): string {
  if (!(cause instanceof FetchError)) return fallback;
  const { status } = cause;
  if (status === undefined)
    return 'The connection to Delb closed before the spine was ready. Check that Delb is running, then try again.';
  if (status === 408 || status === 504 || status === 524)
    return `The spine took longer than the reverse proxy in front of Delb allows (HTTP ${status}). Ask the host to raise the proxy's read timeout to at least 5 minutes.`;
  if (status === 413)
    return 'The reverse proxy in front of Delb refused the images as too large (HTTP 413). Ask the host to raise its upload limit to at least 11 MB.';
  return `${fallback} The server answered HTTP ${status} without a reason, which usually means that a reverse proxy sent the error instead of Delb.`;
}

/** Reading the error only suspends the caller when the response body is a Blob. */
export function getSpineGenerationErrorMessage(
  cause: unknown,
  fallback: string,
): string | Promise<string> {
  const data =
    typeof cause === 'object' && cause !== null && 'data' in cause
      ? cause.data
      : undefined;
  const message =
    statusMessage(data) ?? describeUnexplainedFailure(cause, fallback);
  return data instanceof Blob ? readBlobErrorMessage(data, message) : message;
}
