import { useBookReadingStatusMenu } from '~/composables/useBookReadingStatusMenu';
import { $fetch } from '~/utils/apiFetch';
import type { CoverMenuItem } from '~/utils/coverMenu';
import { readDownloadFilename } from '~/utils/downloadFilename';

type BookFile = {
  id: string;
  format: string;
  relativePath: string;
};

type BookFilesResponse = {
  success: true;
  data: { files: BookFile[] };
};

function getFileFormatLabel(file: BookFile) {
  const fmt = (file.format || '').trim().toLowerCase();
  if (fmt) return fmt.toUpperCase();

  const fromPath = (file.relativePath || '')
    .split('.')
    .pop()
    ?.trim()
    .toLowerCase();
  return (fromPath || 'FILE').toUpperCase();
}

function guessDownloadFilename(title: string, file?: BookFile | null) {
  const safeTitle = (title || 'book')
    .trim()
    .replace(/[\\/:*?"<>|]+/g, '_')
    .replace(/\s+/g, ' ');

  const ext = (file?.format || 'epub').trim().toLowerCase() || 'epub';
  return `${safeTitle}.${ext}`;
}

export function useBookCardContextMenu(
  options: Parameters<typeof useBookReadingStatusMenu>[0],
) {
  async function downloadBookFile(file?: BookFile | null) {
    const id = options.bookId();
    if (!id) return;

    const url = new URL(
      `/api/books/${encodeURIComponent(id)}/download`,
      window.location.origin,
    );
    if (file?.id) {
      url.searchParams.set('fileId', file.id);
    }

    const res = await fetch(url.toString(), { method: 'GET' });
    if (!res.ok) throw new Error(`Download failed (${res.status})`);

    const blob = await res.blob();

    const contentDisposition = res.headers.get('content-disposition') || '';
    const filename =
      readDownloadFilename(contentDisposition) ||
      guessDownloadFilename(options.bookTitle?.() ?? '', file ?? null);

    const blobUrl = URL.createObjectURL(blob);
    try {
      const a = document.createElement('a');
      a.href = blobUrl;
      a.download = filename;
      a.style.display = 'none';
      document.body.appendChild(a);
      a.click();
      a.remove();
    } finally {
      URL.revokeObjectURL(blobUrl);
    }
  }

  let fileCache: BookFile[] | undefined;
  const { getReadingStatusMenuItem } = useBookReadingStatusMenu(options);

  return async function getContextMenuItems(): Promise<CoverMenuItem[]> {
    const items: CoverMenuItem[] = [
      { key: 'view', label: 'View', to: `/books/${options.bookId()}` },
      await getReadingStatusMenuItem(),
    ];

    try {
      if (fileCache === undefined) {
        const res = await $fetch<BookFilesResponse>(
          `/api/books/${encodeURIComponent(options.bookId())}/files`,
        );
        fileCache = res?.data?.files ?? [];
      }

      const files = fileCache;
      if (!files.length) return items;

      if (files.length === 1) {
        items.push({
          key: 'download',
          label: 'Download',
          onSelect: async () => {
            try {
              await downloadBookFile(files[0] ?? null);
            } catch (e) {
              console.error(e);
            }
          },
        });
        return items;
      }

      const totals = new Map<string, number>();
      for (const f of files) {
        const key = getFileFormatLabel(f);
        totals.set(key, (totals.get(key) ?? 0) + 1);
      }

      const seen = new Map<string, number>();
      const choices = files.map((file) => {
        const label = getFileFormatLabel(file);
        const next = (seen.get(label) ?? 0) + 1;
        seen.set(label, next);

        const total = totals.get(label) ?? 1;
        const displayLabel = total > 1 ? `${label} (${next})` : label;

        return { file, label: displayLabel };
      });

      items.push({
        key: 'download',
        label: 'Download',
        children: choices.map((opt) => ({
          key: `download:${opt.file.id}`,
          label: opt.label,
          onSelect: async () => {
            try {
              await downloadBookFile(opt.file);
            } catch (e) {
              console.error(e);
            }
          },
        })),
      });
    } catch {
      return items;
    }

    return items;
  };
}
