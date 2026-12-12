import assert from 'node:assert/strict';
import test from 'node:test';
import { googleThumbnail } from './bookMetadata';

test('googleThumbnail prefers the thumbnail and drops the page curl', () => {
  assert.equal(
    googleThumbnail({
      volumeInfo: {
        imageLinks: {
          thumbnail: 'https://books.example.invalid/c?id=1&edge=curl&zoom=1',
          smallThumbnail: 'https://books.example.invalid/small',
        },
      },
    }),
    'https://books.example.invalid/c?id=1&zoom=1',
  );
  assert.equal(
    googleThumbnail({
      volumeInfo: {
        imageLinks: { smallThumbnail: 'https://books.example.invalid/small' },
      },
    }),
    'https://books.example.invalid/small',
  );
  assert.equal(googleThumbnail({ volumeInfo: {} }), '');
});
