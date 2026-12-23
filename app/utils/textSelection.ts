/**
 * Report the text that a reader selected in a document, once they have
 * finished selecting it, and null when nothing is selected any more.
 */
export function watchSelection(
  doc: Document,
  onSelect: (range: Range | null) => void,
): () => void {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let dragging = false;
  let reported = false;

  function check() {
    const selection = doc.getSelection();
    const range =
      selection && !selection.isCollapsed && selection.toString().trim()
        ? selection.getRangeAt(0)
        : null;
    if (!range && !reported) return;
    reported = range != null;
    onSelect(range);
  }
  function settle() {
    clearTimeout(timer);
    // A double click may still become a triple click, and touch screens move
    // the ends of a selection without pointer events.
    if (!dragging) timer = setTimeout(check, 250);
  }
  const onPointerDown = (event: PointerEvent) => {
    dragging = event.pointerType === 'mouse';
  };
  const onPointerEnd = () => {
    dragging = false;
    settle();
  };
  doc.addEventListener('selectionchange', settle);
  doc.addEventListener('pointerdown', onPointerDown, true);
  doc.addEventListener('pointerup', onPointerEnd, true);
  doc.addEventListener('pointercancel', onPointerEnd, true);
  return () => {
    clearTimeout(timer);
    doc.removeEventListener('selectionchange', settle);
    doc.removeEventListener('pointerdown', onPointerDown, true);
    doc.removeEventListener('pointerup', onPointerEnd, true);
    doc.removeEventListener('pointercancel', onPointerEnd, true);
  };
}

/** The word or short phrase to look up in a selection, or null if it is longer. */
export function lookupTerm(text: string): string | null {
  const term = text
    .replace(/­/g, '')
    .replace(/\s+/g, ' ')
    .replace(/^[^\p{L}\p{N}]+|[^\p{L}\p{N}]+$/gu, '');
  if (!/\p{L}/u.test(term) || term.length > 60) return null;
  return term.split(' ').length <= 4 ? term : null;
}
