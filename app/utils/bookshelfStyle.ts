import type { BookshelfDesign, BookshelfStyle } from '~/stores/userSettings';

export const BOOKSHELF_DESIGN_LABELS: Record<BookshelfDesign, string> = {
  classic: 'Classic',
  traditional: 'Traditional',
  modern: 'Modern',
  industrial: 'Industrial',
  floating: 'Floating',
};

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
