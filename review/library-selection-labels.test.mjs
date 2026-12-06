import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';

const source = readFileSync(
  new URL('../app/components/Books/LibraryView.vue', import.meta.url),
  'utf8',
);

test('selection buttons expose the same label as their responsive caption', () => {
  const buttons = source.matchAll(/<button\b[^>]*>[\s\S]*?<\/button>/g);
  const markup = Array.from(buttons, ([button]) => button);

  for (const [action, label] of [
    ['toggleSelectMode', 'selectModeLabel'],
    ['toggleSelectAllInScope', 'selectAllLabel'],
  ]) {
    const button = markup.find((entry) => entry.includes(`@click="${action}"`));
    assert.ok(button, `Expected the ${action} button`);
    assert.ok(button.includes(`:aria-label="${label}"`));
    assert.ok(button.includes(`{{ ${label} }}`));
  }
});
