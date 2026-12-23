import assert from 'node:assert/strict';
import test from 'node:test';
import { coverSpineInk, coverSpineSrc } from './coverSpine';

test('a cover spine uses the version from either kind of book', () => {
  const src = '/api/books/b%2F1/cover?variant=spine&v=1767225600000';
  assert.equal(coverSpineSrc({ id: 'b/1', coverVersion: 1767225600 }), src);
  assert.equal(
    coverSpineSrc({
      id: 'b/1',
      coverImagePath: 'library/b/cover.webp',
      updatedAt: '2026-01-01T00:00:00Z',
    }),
    src,
  );
});

test('a book without a cover has no cover spine', () => {
  assert.equal(coverSpineSrc({ id: 'b', coverVersion: null }), null);
  assert.equal(
    coverSpineSrc({ id: 'b', coverImagePath: null, updatedAt: 1 }),
    null,
  );
});

test('the image width selects the text color', () => {
  assert.equal(coverSpineInk({ naturalWidth: 96 }), 'light');
  assert.equal(coverSpineInk({ naturalWidth: 97 }), 'dark');
});
