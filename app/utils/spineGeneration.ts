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

/** Reading the error only suspends the caller when the response body is a Blob. */
export function getSpineGenerationErrorMessage(
  cause: unknown,
  fallback: string,
): string | Promise<string> {
  const data =
    typeof cause === 'object' && cause !== null && 'data' in cause
      ? cause.data
      : undefined;
  const message = statusMessage(data) ?? fallback;
  return data instanceof Blob ? readBlobErrorMessage(data, message) : message;
}
