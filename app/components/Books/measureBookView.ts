export function measureBookView(
  container: HTMLElement,
  content: HTMLElement | null,
) {
  let width = container.clientWidth;
  if (content) {
    const style = window.getComputedStyle(content);
    const left = Number.parseFloat(style.paddingLeft || '0') || 0;
    const right = Number.parseFloat(style.paddingRight || '0') || 0;
    const next = content.clientWidth - left - right;
    width = Number.isFinite(next) ? Math.max(0, next) : width;
  }
  return { width, height: container.clientHeight };
}
