import assert from 'node:assert/strict';
import test from 'node:test';

test('ID pages retain filters and ordering and stop on a repeated cursor', async (t) => {
  const urls: URL[] = [];
  const mock = t.mock.method(globalThis, 'fetch', async (request: string) => {
    urls.push(new URL(request, 'http://example.invalid'));
    const first = urls.length === 1;
    return Response.json({
      success: true,
      data: {
        books: [{ id: first ? 'b' : 'a' }],
        nextCursor: first ? 'next' : null,
      },
    });
  });
  const { fetchBookIds } = await import('./fetchBookIds.ts');
  assert.deepEqual(
    await fetchBookIds('/api/books?shelfId=one', 'pages', 'desc'),
    ['b', 'a'],
  );
  assert.equal(urls.length, 2);
  for (const { searchParams } of urls) {
    assert.equal(searchParams.get('shelfId'), 'one');
    assert.equal(searchParams.get('idsOnly'), '1');
    assert.equal(searchParams.get('limit'), '20000');
    assert.equal(searchParams.get('sort'), 'pages');
    assert.equal(searchParams.get('sortDir'), 'desc');
  }
  assert.equal(urls[1]!.searchParams.get('cursor'), 'next');
  mock.mock.mockImplementation(async () =>
    Response.json({ success: true, data: { books: [], nextCursor: 'same' } }),
  );
  await assert.rejects(fetchBookIds('/api/books'), /finish loading/);
});
