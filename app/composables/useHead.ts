import { toValue, watchEffect, type MaybeRefOrGetter } from 'vue';

export function useHead({
  title,
}: {
  title: MaybeRefOrGetter<string | undefined>;
}) {
  watchEffect(() => {
    const resolved = toValue(title);
    document.title = resolved ? `${resolved} | Delb` : 'Delb';
  });
}

// Finds the head element with this id, or adds one. The boot script creates
// some of these before the app mounts, so reusing them avoids duplicates.
export function headElement<Tag extends 'style' | 'link'>(
  tag: Tag,
  id: string,
): HTMLElementTagNameMap[Tag] {
  const existing = document.getElementById(id);
  if (existing) return existing as HTMLElementTagNameMap[Tag];
  const element = document.createElement(tag);
  element.id = id;
  document.head.appendChild(element);
  return element;
}
