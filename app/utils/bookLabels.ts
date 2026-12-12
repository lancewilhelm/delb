const languageNames = new Intl.DisplayNames(undefined, { type: 'language' });

/** The display name of a language code, or the code when it has none. */
export function languageLabel(code: string) {
  try {
    return languageNames.of(code) ?? code;
  } catch {
    return code;
  }
}

/** A file size in B, KB, or MB with at most one decimal place. */
export function fileSizeLabel(bytes: number) {
  const [divisor, unit] =
    bytes >= 1024 ** 2
      ? [1024 ** 2, 'MB']
      : bytes >= 1024
        ? [1024, 'KB']
        : [1, 'B'];
  const n = new Intl.NumberFormat(undefined, {
    maximumFractionDigits: 1,
  }).format(bytes / divisor);
  return `${n} ${unit}`;
}
