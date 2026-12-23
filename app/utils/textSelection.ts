/**
 * Report the text that a reader selected in a document, once they have
 * finished selecting it, and null when nothing is selected any more.
 */
export function watchSelection(
  doc: Document,
  onSelect: (selected: { range: Range; text: string } | null) => void,
): () => void {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let dragging = false;
  let reported = false;

  function check() {
    const selection = doc.getSelection();
    const text = selection?.isCollapsed ? '' : selection?.toString().trim();
    if (!text && !reported) return;
    reported = Boolean(text);
    onSelect(text ? { range: selection!.getRangeAt(0), text } : null);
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

/**
 * The first and last selected characters. A range can start or end at an
 * element, such as the start of the paragraph after a triple click.
 */
export function selectedText(
  range: Range,
): { start: [Text, number]; end: [Text, number] } | null {
  const doc = range.startContainer.ownerDocument!;
  const root = range.commonAncestorContainer;
  const walker = doc.createTreeWalker(root, 4 /* SHOW_TEXT */);
  let start: [Text, number] | null = null;
  let end: [Text, number] | null = null;
  let node: Node | null =
    root.nodeType === 3 /* TEXT_NODE */ ? root : walker.nextNode();
  for (; node; node = walker.nextNode()) {
    if (!range.intersectsNode(node)) {
      if (end) break;
      continue;
    }
    const text = node as Text;
    const from = node === range.startContainer ? range.startOffset : 0;
    const to = node === range.endContainer ? range.endOffset : text.length;
    if (!text.data.slice(from, to).trim()) continue;
    start ??= [text, from];
    end = [text, to];
  }
  return start && end ? { start, end } : null;
}

/** Whether a point is on the text of a range, in the range's own window. */
export function rangeContains(range: Range, x: number, y: number): boolean {
  return [...range.getClientRects()].some(
    (r) => x >= r.left && x <= r.right && y >= r.top && y <= r.bottom,
  );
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
