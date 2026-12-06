import { $fetch } from '~/utils/apiFetch';

export type KindleAvailability = {
  available: boolean;
  maxAttachmentBytes: number;
  senderAddress: string;
};

type KindleResponse = {
  available?: boolean;
  maxAttachmentBytes?: number;
  senderAddress?: string;
};

const UNAVAILABLE: KindleAvailability = {
  available: false,
  maxAttachmentBytes: 0,
  senderAddress: '',
};

const CACHE_TTL_MS = 60_000;

let cached: { value: KindleAvailability; expiresAt: number } | null = null;
let inflight: Promise<KindleAvailability> | null = null;

export function resetKindleAvailabilityCache() {
  cached = null;
  inflight = null;
}

export async function getKindleAvailability(
  fetcher: (path: string) => Promise<KindleResponse> = (path) =>
    $fetch<KindleResponse>(path),
): Promise<KindleAvailability> {
  const now = Date.now();
  if (cached && now < cached.expiresAt) return cached.value;
  if (inflight) return inflight;

  inflight = (async () => {
    try {
      const result = await fetcher('/api/kindle');
      const maxAttachmentBytes =
        typeof result?.maxAttachmentBytes === 'number' &&
        result.maxAttachmentBytes > 0
          ? result.maxAttachmentBytes
          : 0;
      const value: KindleAvailability = {
        available: Boolean(result?.available) && maxAttachmentBytes > 0,
        maxAttachmentBytes,
        senderAddress:
          typeof result?.senderAddress === 'string' ? result.senderAddress : '',
      };
      cached = { value, expiresAt: Date.now() + CACHE_TTL_MS };
      return value;
    } catch {
      return UNAVAILABLE;
    } finally {
      inflight = null;
    }
  })();

  return inflight;
}
