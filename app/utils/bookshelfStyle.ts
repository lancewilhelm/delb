import type { BookshelfStyle } from '~/stores/userSettings';

/** The variables that bookcase.css reads. */
export function bookshelfVariables({ color, texture }: BookshelfStyle) {
  return {
    '--shelf-color': color,
    '--shelf-grain':
      texture === 'wood'
        ? 'repeating-linear-gradient(4deg, transparent 0 5px, #ffffff0d 6px, transparent 8px 15px, #00000012 16px, transparent 19px)'
        : 'none',
  };
}
