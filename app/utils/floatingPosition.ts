export type RectLike = {
  left: number;
  right: number;
  top: number;
  bottom?: number;
};

export function clampFixedPosition(args: {
  x: number;
  y: number;
  panelWidth: number;
  panelHeight: number;
  viewportWidth: number;
  viewportHeight: number;
  padding?: number;
}): { x: number; y: number } {
  const padding = args.padding ?? 8;
  const maxX = Math.max(
    padding,
    args.viewportWidth - args.panelWidth - padding,
  );
  const maxY = Math.max(
    padding,
    args.viewportHeight - args.panelHeight - padding,
  );
  return {
    x: Math.min(Math.max(padding, args.x), maxX),
    y: Math.min(Math.max(padding, args.y), maxY),
  };
}

export function computeSubmenuPosition(args: {
  anchorRect: RectLike;
  panelWidth: number;
  panelHeight: number;
  viewportWidth: number;
  viewportHeight: number;
  padding?: number;
}): { x: number; y: number } {
  const padding = args.padding ?? 8;
  const opensRightOverflow =
    args.anchorRect.right + args.panelWidth + padding > args.viewportWidth;
  const desiredX = opensRightOverflow
    ? args.anchorRect.left - args.panelWidth
    : args.anchorRect.right;
  return clampFixedPosition({
    x: desiredX,
    y: args.anchorRect.top,
    panelWidth: args.panelWidth,
    panelHeight: args.panelHeight,
    viewportWidth: args.viewportWidth,
    viewportHeight: args.viewportHeight,
    padding,
  });
}

export type MenuNavigationKey = 'ArrowDown' | 'ArrowUp' | 'Home' | 'End';

export function getNextMenuIndex(
  currentIndex: number,
  count: number,
  key: MenuNavigationKey,
): number {
  if (count <= 0) return -1;
  switch (key) {
    case 'Home':
      return 0;
    case 'End':
      return count - 1;
    case 'ArrowDown':
      return currentIndex < 0 ? 0 : (currentIndex + 1) % count;
    case 'ArrowUp':
      return currentIndex <= 0 ? count - 1 : currentIndex - 1;
  }
}
