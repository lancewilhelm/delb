import type { CachedBookFile } from './bookPreviewCache';
import { readDownloadFilename } from './downloadFilename';

type FileFormat = Pick<CachedBookFile, 'format' | 'relativePath'>;

function getFileFormatLabel(file: FileFormat) {
  const format = (file.format || '').trim().toLowerCase();
  if (format) return format.toUpperCase();

  const fromPath = (file.relativePath || '')
    .split('.')
    .pop()
    ?.trim()
    .toLowerCase();
  return (fromPath || 'FILE').toUpperCase();
}

export function getBookDownloadChoices<File extends FileFormat>(
  files: readonly File[],
) {
  const totals = new Map<string, number>();
  for (const file of files) {
    const label = getFileFormatLabel(file);
    totals.set(label, (totals.get(label) ?? 0) + 1);
  }

  const seen = new Map<string, number>();
  return files.map((file) => {
    const label = getFileFormatLabel(file);
    const number = (seen.get(label) ?? 0) + 1;
    seen.set(label, number);

    return {
      file,
      label: (totals.get(label) ?? 1) > 1 ? `${label} (${number})` : label,
    };
  });
}

export async function fetchBookDownload({
  path,
  fileId,
}: {
  path: string;
  fileId?: string;
}) {
  const url = new URL(path, window.location.origin);
  if (fileId) {
    url.searchParams.set('fileId', fileId);
  }

  const response = await fetch(url.toString(), { method: 'GET' });
  if (!response.ok) throw new Error(`Download failed (${response.status})`);

  const blob = await response.blob();
  const filename = readDownloadFilename(
    response.headers.get('content-disposition') || '',
  );
  return { blob, filename };
}

export function saveDownloadBlob(blob: Blob, filename: string) {
  const blobUrl = URL.createObjectURL(blob);
  try {
    const anchor = document.createElement('a');
    anchor.href = blobUrl;
    anchor.download = filename;
    anchor.style.display = 'none';
    document.body.appendChild(anchor);
    anchor.click();
    anchor.remove();
  } finally {
    URL.revokeObjectURL(blobUrl);
  }
}
