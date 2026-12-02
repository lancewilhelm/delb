import { v4 as uuidv4 } from 'uuid';

type PositionWrite = {
  location: string;
  progress?: number;
  clientSessionId: string;
  clientSequence: number;
};

export function createReadingPositionQueue({
  debounceMs,
  getEndpoint,
  save,
}: {
  debounceMs: number;
  getEndpoint: () => string | undefined;
  save: (endpoint: string, position: PositionWrite) => Promise<void | 'retry'>;
}) {
  const clientSessionId = uuidv4();
  let latest: PositionWrite | null = null;
  let hasPending = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let tail = Promise.resolve();

  function schedule(location: string, progress: number | null) {
    if (!getEndpoint()) return;
    latest = {
      location,
      ...(progress == null ? {} : { progress }),
      clientSessionId,
      clientSequence: (latest?.clientSequence ?? 0) + 1,
    };
    hasPending = true;
    clearTimeout(timer);
    timer = setTimeout(() => void flush(), debounceMs);
  }

  function flush() {
    clearTimeout(timer);
    const position = hasPending ? latest : null;
    hasPending = false;
    const endpoint = getEndpoint();
    if (position && endpoint) {
      tail = tail.then(async () => {
        if (
          (await save(endpoint, position)) === 'retry' &&
          latest === position
        ) {
          hasPending = true;
        }
      });
    }
    return tail;
  }

  function sendOnPageHide(mode: 'pending' | 'latest') {
    const endpoint = getEndpoint();
    const position = mode === 'latest' || hasPending ? latest : null;
    if (!endpoint || !position) return;
    return fetch(endpoint, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(position),
      keepalive: true,
    });
  }

  return { schedule, flush, sendOnPageHide };
}
