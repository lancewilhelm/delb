export type BulkConversionSummary = {
  queued: number;
  skippedAlreadyHasEpub: number;
  skippedNoSource: number;
  skippedAlreadyPending: number;
  skippedNotVisible?: number;
};

export function formatBulkConversionSummary(result: BulkConversionSummary) {
  const {
    queued,
    skippedAlreadyHasEpub,
    skippedNoSource,
    skippedAlreadyPending,
  } = result;
  const noun = queued === 1 ? 'book' : 'books';
  const messages = [
    queued
      ? `Queued EPUB conversion for ${queued} ${noun}.`
      : 'No EPUB conversions were queued.',
  ];
  if (skippedAlreadyHasEpub) {
    const verb = skippedAlreadyHasEpub === 1 ? 'has' : 'have';
    messages.push(`${skippedAlreadyHasEpub} already ${verb} an EPUB.`);
  }
  if (skippedNoSource) {
    const verb = skippedNoSource === 1 ? 'has' : 'have';
    messages.push(`${skippedNoSource} ${verb} no MOBI or AZW3 file.`);
  }
  if (skippedAlreadyPending) {
    const verb = skippedAlreadyPending === 1 ? 'has' : 'have';
    messages.push(
      `${skippedAlreadyPending} already ${verb} a conversion in progress.`,
    );
  }
  if (result.skippedNotVisible) {
    const verb = result.skippedNotVisible === 1 ? 'is' : 'are';
    messages.push(
      `${result.skippedNotVisible} ${verb} no longer available in your selection.`,
    );
  }
  return messages.join(' ');
}
