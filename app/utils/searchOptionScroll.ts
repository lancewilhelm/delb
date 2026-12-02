export function scrollSearchOptionIntoView({
  container,
  option,
}: {
  container: HTMLElement | null;
  option: HTMLElement | undefined;
}) {
  if (!container || !option) return;

  const headerHeight = 84;
  const optionTop = option.offsetTop;
  const optionBottom = optionTop + option.offsetHeight;
  const visibleTop = container.scrollTop + headerHeight;
  const visibleBottom = container.scrollTop + container.clientHeight;

  if (optionTop < visibleTop) container.scrollTop = optionTop - headerHeight;
  else if (optionBottom > visibleBottom)
    container.scrollTop = optionBottom - container.clientHeight;
}
