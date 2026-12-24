import assert from 'node:assert/strict';
import test from 'node:test';
import { fitSpineText } from './spineText';

// Every character is 6 units wide in the title and 4 in the author.
const measure = (text: string, font: string) =>
  text.length * (font.startsWith('bold') ? 6 : 4);
const fit = (
  title: string,
  author: string,
  authorSort: string | null = null,
  thickness = 24,
) =>
  fitSpineText({ title, author, authorSort, length: 150, thickness }, measure);

test('a short title keeps its full size and the full author', () => {
  assert.deepEqual(fit('Glasshouse', 'L. Merrow', 'Merrow, L.'), {
    size: 12,
    author: 'L. Merrow',
    wrap: false,
  });
});

test('a longer title shrinks before the author shortens', () => {
  const text = fit('The Cartographers', 'L. Merrow', 'Merrow, L.');
  assert.equal(text.author, 'L. Merrow');
  assert.equal(text.wrap, false);
  assert.ok(text.size >= 10 && text.size < 12, String(text.size));
});

test('the author shortens to the surname to make room', () => {
  const text = fit(
    'The Orchard of Glass',
    'Ursula K. Le Merrow',
    'Le Merrow, Ursula K.',
  );
  assert.equal(text.author, 'Le Merrow');
  assert.ok(text.size >= 9, String(text.size));
});

test('without a known surname the author gives way instead', () => {
  assert.equal(fit('The Orchard of Glass', 'Ursula K. Le Merrow').author, '');
});

test('a title too long for one line wraps only on a thick spine', () => {
  const long = 'A Very Long History of Small Harbors';
  assert.deepEqual(fit(long, 'I. Vale', null, 40), {
    size: 9,
    author: '',
    wrap: true,
  });
  assert.equal(fit(long, 'I. Vale', null, 22).wrap, false);
});
