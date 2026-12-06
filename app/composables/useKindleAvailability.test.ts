import assert from 'node:assert/strict';
import test from 'node:test';
import {
  getKindleAvailability,
  resetKindleAvailabilityCache,
} from './useKindleAvailability';

test('getKindleAvailability caches responses and deduplicates concurrent requests', async () => {
  resetKindleAvailabilityCache();
  let calls = 0;
  const fetcher = async () => {
    calls++;
    return {
      available: true,
      maxAttachmentBytes: 25 * 1024 * 1024,
      senderAddress: 'library@example.invalid',
    };
  };

  const [first, second] = await Promise.all([
    getKindleAvailability(fetcher),
    getKindleAvailability(fetcher),
  ]);
  const third = await getKindleAvailability(fetcher);

  assert.equal(calls, 1);
  assert.deepEqual(first, {
    available: true,
    maxAttachmentBytes: 25 * 1024 * 1024,
    senderAddress: 'library@example.invalid',
  });
  assert.deepEqual(second, first);
  assert.deepEqual(third, first);
});

test('getKindleAvailability returns unavailable without caching errors', async () => {
  resetKindleAvailabilityCache();
  let calls = 0;

  const failed = await getKindleAvailability(async () => {
    calls++;
    throw new Error('network error');
  });
  assert.deepEqual(failed, {
    available: false,
    maxAttachmentBytes: 0,
    senderAddress: '',
  });

  const recovered = await getKindleAvailability(async () => {
    calls++;
    return {
      available: true,
      maxAttachmentBytes: 10 * 1024 * 1024,
      senderAddress: 'sender@example.invalid',
    };
  });
  assert.equal(calls, 2);
  assert.equal(recovered.available, true);
  resetKindleAvailabilityCache();
});
