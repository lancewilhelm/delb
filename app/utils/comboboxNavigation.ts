export type ComboboxKeyAction =
  | { type: 'highlight'; index: number; open?: boolean }
  | { type: 'select'; index: number }
  | { type: 'close' }
  | { type: 'submit' }
  | { type: 'none' };

export function resolveComboboxKey(args: {
  key: string;
  open: boolean;
  count: number;
  highlightedIndex: number;
}): ComboboxKeyAction {
  const { key, open, count, highlightedIndex } = args;

  if (key === 'ArrowDown') {
    if (count <= 0) return { type: 'none' };
    if (!open) return { type: 'highlight', index: 0, open: true };
    const next = highlightedIndex < 0 ? 0 : (highlightedIndex + 1) % count;
    return { type: 'highlight', index: next };
  }

  if (key === 'ArrowUp') {
    if (!open || count <= 0) return { type: 'none' };
    const prev = highlightedIndex <= 0 ? count - 1 : highlightedIndex - 1;
    return { type: 'highlight', index: prev };
  }

  if (key === 'Enter') {
    if (open && highlightedIndex >= 0 && highlightedIndex < count) {
      return { type: 'select', index: highlightedIndex };
    }
    return { type: 'submit' };
  }

  if (key === 'Escape') {
    return open ? { type: 'close' } : { type: 'none' };
  }

  return { type: 'none' };
}
