/** Scripts, fullwidth forms, and emoji that stand upright in vertical text. */
const UPRIGHT =
  /[\p{sc=Han}\p{sc=Hiragana}\p{sc=Katakana}\p{sc=Hangul}\p{sc=Bopomofo}\p{sc=Yi}\p{sc=Canadian_Aboriginal}\p{Emoji_Presentation}\u3000-\u30ff\uff01-\uffee]|\ufe0f/u;

/**
 * The CSS `text-orientation` for a line of vertical text. With `mixed`, Chromium
 * stands curly quotes upright in a full-height cell, which leaves a gap inside
 * "Clockmaker’s". Text without upright characters turns as a whole instead.
 */
export function verticalTextOrientation(text: string): 'mixed' | 'sideways' {
  return UPRIGHT.test(text) ? 'mixed' : 'sideways';
}
