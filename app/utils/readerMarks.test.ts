import assert from 'node:assert/strict';
import test from 'node:test';
import {
  epubAnchor,
  highlightsAsMarkdown,
  parseEpubAnchor,
  parsePdfAnchor,
  parsePdfBookmark,
  pdfAnchor,
  pdfBookmark,
  sameWords,
} from './readerMarks';

test('anchors keep their place and reject the other format', () => {
  const epub = epubAnchor('epubcfi(/6/2!/4/2/1:0)', 'epubcfi(/6/2!/4/2/1:9)');
  assert.deepEqual(parseEpubAnchor(epub), [
    'epubcfi(/6/2!/4/2/1:0)',
    'epubcfi(/6/2!/4/2/1:9)',
  ]);
  const pdf = pdfAnchor({ page: 3, from: 10, to: 24 });
  assert.deepEqual(parsePdfAnchor(pdf), { page: 3, from: 10, to: 24 });
  assert.equal(parsePdfAnchor(epub), null);
  assert.equal(parseEpubAnchor(pdf), null);
  assert.equal(parseEpubAnchor(''), null);
  assert.equal(parsePdfBookmark(pdfBookmark(12)), 12);
  assert.equal(parsePdfBookmark(pdf), null);
});

test('the same words match across line breaks and soft hyphens', () => {
  assert.ok(sameWords('one two\n\nthree', 'one two three'));
  assert.ok(sameWords('har\u00adbor', 'harbor'));
  assert.ok(!sameWords('harbor', 'harbour'));
});

test('highlights are copied as Markdown quotes with their notes', () => {
  assert.equal(
    highlightsAsMarkdown('Harbor Lights', [
      { text: 'First line\nsecond line', note: 'Why?', location: 'Chapter 1' },
      { text: 'Alone', note: '', location: '' },
    ]),
    '# Harbor Lights\n\n> First line\n> second line\n\n— Chapter 1\n\nWhy?\n\n> Alone\n',
  );
});
