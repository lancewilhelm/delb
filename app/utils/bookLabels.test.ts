import assert from 'node:assert/strict';
import test from 'node:test';
import { fileSizeLabel, languageLabel } from './bookLabels';

test('fileSizeLabel picks B, KB, or MB with one decimal at most', () => {
  assert.equal(fileSizeLabel(512), '512 B');
  assert.equal(fileSizeLabel(1024), '1 KB');
  assert.equal(fileSizeLabel(2 * 1024 ** 2), '2 MB');
});

test('languageLabel falls back to the code when it is not a language', () => {
  assert.equal(languageLabel('not a language'), 'not a language');
});
