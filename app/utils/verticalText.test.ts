import assert from 'node:assert/strict';
import test from 'node:test';
import { verticalTextOrientation } from './verticalText';

test('text in rotated scripts turns as a whole, with its punctuation', () => {
  for (const text of [
    'The Clockmaker’s Apprentice',
    '‘Quiet’ “Harbor” – a — b…',
    '9½ Weeks × 2 · №5 ©',
    'Čapek’s Été',
    'Война’и мир',
    '',
  ])
    assert.equal(verticalTextOrientation(text), 'sideways', text);
});

test('text with upright characters keeps them upright', () => {
  for (const text of [
    '吾輩は猫である',
    'ノルウェイの森',
    'ひらがな',
    '中国“故事”',
    '채식주의자',
    '𠮷野家',
    'ＡＢＣ',
    'Tokyo’s 東京',
    'Moon 🌙',
  ])
    assert.equal(verticalTextOrientation(text), 'mixed', text);
});
