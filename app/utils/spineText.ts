/** The largest and smallest title size, in bookshelf units (CSS pixels at 100%). */
const TITLE_SIZE = 12;
const MIN_TITLE_SIZE = 9;
/** Below this size, a shorter author gives the title more room. */
const COMFORTABLE_TITLE_SIZE = 10;
const AUTHOR_SIZE = 8;
const AUTHOR_SPACING = 0.05;
const GAP = 5;
/** Room for fonts that run a little wider than measured. */
const SLACK = 1.05;
/** A spine this thick holds two lines at the smallest size. */
const TWO_LINE_THICKNESS = 28;

type Measure = (text: string, font: string) => number;

let context: CanvasRenderingContext2D | null | undefined;
const measureText: Measure = (text, font) => {
  context ??= document.createElement('canvas').getContext('2d');
  if (!context) return text.length * parseFloat(font.replace(/^\D+/, '')) * 0.6;
  context.font = font;
  return context.measureText(text).width;
};

/** The surname in a sort name such as "Le Guin, Ursula K.", if it has one. */
function surname(author: string, authorSort?: string | null): string {
  const name = authorSort?.includes(',')
    ? (authorSort.split(',')[0] ?? '').trim()
    : '';
  return name && author.includes(name) ? name : '';
}

/**
 * Fits a spine's title on one line: it shrinks the title, then shortens the
 * author to a surname, then leaves the author out. A title that is still too
 * long wraps on a thick spine and is cut off on a thin one.
 */
export function fitSpineText(
  spine: {
    title: string;
    author: string;
    authorSort?: string | null;
    /** Space along the spine for the text. */
    length: number;
    thickness: number;
  },
  measure: Measure = measureText,
): { size: number; author: string; wrap: boolean } {
  const titleWidth =
    measure(spine.title, `bold ${TITLE_SIZE}px Georgia, serif`) * SLACK;
  const sizeBeside = (author: string) => {
    const authorWidth = author
      ? measure(author, `${AUTHOR_SIZE}px sans-serif`) * SLACK +
        author.length * AUTHOR_SIZE * AUTHOR_SPACING +
        GAP
      : 0;
    const fitting =
      (TITLE_SIZE * (spine.length - authorWidth)) / Math.max(1, titleWidth);
    return Math.min(TITLE_SIZE, Math.floor(fitting * 4) / 4);
  };

  const short = surname(spine.author, spine.authorSort);
  const choices: [author: string, smallest: number][] = [
    [spine.author, short ? COMFORTABLE_TITLE_SIZE : MIN_TITLE_SIZE],
    ...(short ? [[short, MIN_TITLE_SIZE] as [string, number]] : []),
    ['', MIN_TITLE_SIZE],
  ];
  for (const [author, smallest] of choices) {
    const size = sizeBeside(author);
    if (size >= smallest) return { size, author, wrap: false };
  }
  return {
    size: MIN_TITLE_SIZE,
    author: '',
    wrap: spine.thickness >= TWO_LINE_THICKNESS,
  };
}
