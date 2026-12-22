const isMac =
  typeof navigator !== 'undefined' &&
  /Mac|iPod|iPhone|iPad/.test(navigator.platform);

/** Whether the platform's main shortcut key is down: Command on a Mac, else Ctrl. */
export function hasShortcutKey(
  event: Pick<KeyboardEvent, 'metaKey' | 'ctrlKey'>,
) {
  return isMac ? event.metaKey : event.ctrlKey;
}

/** A shortcut as this platform writes it, such as `⌘K` or `Ctrl+K`. */
export function shortcutLabel(key: string) {
  return isMac ? `⌘${key}` : `Ctrl+${key}`;
}
