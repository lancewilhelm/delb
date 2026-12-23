import assert from 'node:assert/strict';
import test from 'node:test';
import { lookupTerm } from './textSelection';

test('a selected word or short phrase is looked up without its punctuation', () => {
  assert.equal(lookupTerm('“lantern,” '), 'lantern');
  assert.equal(lookupTerm('hot\n  dog.'), 'hot dog');
  assert.equal(lookupTerm('har­bor'), 'harbor');
  assert.equal(lookupTerm('sailor’s'), 'sailor’s');
});

test('numbers, punctuation, and longer passages are not looked up', () => {
  assert.equal(lookupTerm(' … '), null);
  assert.equal(lookupTerm('1984'), null);
  assert.equal(lookupTerm('the quiet harbor at night'), null);
  assert.equal(lookupTerm('a'.repeat(80)), null);
});
