import assert from 'node:assert/strict';
import test from 'node:test';
import {
  countWords,
  createPaceTracker,
  createWordEstimate,
  formatReadingTime,
  normalizeWordsPerMinute,
} from './readingPace';

function tracker(start = 250) {
  let time = 0;
  const pace = createPaceTracker(start, () => time);
  return {
    pace,
    /** Stay on the page that is open, then open another one. */
    after(seconds: number, page: number, section = 0) {
      time += seconds * 1000;
      pace.show({ section, page, pages: 10, words: 3000 });
    },
  };
}

test('the pace moves toward how fast pages are read', () => {
  const { pace, after } = tracker(250);
  after(0, 0);
  // 300 words in 36 seconds is 500 words per minute.
  after(36, 1);
  assert.equal(pace.wordsPerMinute, 275);
  for (let page = 2; page < 10; page++) after(36, page);
  assert.ok(pace.wordsPerMinute > 380 && pace.wordsPerMinute < 500);
});

test('skipped, abandoned, and revisited pages do not change the pace', () => {
  const { pace, after } = tracker(250);
  after(0, 0);
  after(2, 1); // Skipped.
  after(12, 2); // 1500 words per minute.
  after(600, 3); // Left open.
  after(36, 2); // Turned back.
  after(36, 8); // Jumped.
  after(36, 0, 1); // Another section.
  assert.equal(pace.wordsPerMinute, 250);
  pace.pause();
  after(36, 1, 1);
  assert.equal(pace.wordsPerMinute, 250, 'time behind a menu is not reading');
});

test('words are counted with and without spaces between them', () => {
  assert.equal(countWords('  The quick — brown fox’s den, 1984. '), 6);
  assert.equal(countWords('吾輩は猫である'), 4);
  assert.equal(countWords(''), 0);
});

test('reading time rounds up to whole minutes', () => {
  assert.equal(formatReadingTime(10, 250), '1 min');
  assert.equal(formatReadingTime(1100, 250), '5 min');
  assert.equal(formatReadingTime(15000, 250), '1 h');
  assert.equal(formatReadingTime(17500, 250), '1 h 10 min');
});

test('a stored pace is kept within sensible limits', () => {
  assert.equal(normalizeWordsPerMinute(undefined), 250);
  assert.equal(normalizeWordsPerMinute('fast'), 250);
  assert.equal(normalizeWordsPerMinute(5), 80);
  assert.equal(normalizeWordsPerMinute(9000), 900);
});

test('the words in unopened sections follow the size of the book’s files', () => {
  const sections = [70_000, 70_000, 70_000, 700].map((size) => ({ size }));
  const estimate = createWordEstimate(sections);
  assert.equal(Math.round(estimate.wordsAfter(0, 2)), 20_000);
  assert.equal(estimate.wordsAfter(2, 2), 0);

  // This book has twice the markup, so half the words for its size.
  estimate.measure(0, 5_000);
  const learned = estimate.wordsAfter(0, 2);
  assert.ok(learned > 10_000 && learned < 13_000, String(learned));

  // A section that was opened counts as measured.
  estimate.measure(2, 100);
  assert.ok(estimate.wordsAfter(1, 2) === 100);
});
