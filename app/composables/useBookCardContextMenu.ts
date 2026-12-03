import { useBookReadingStatusMenu } from '~/composables/useBookReadingStatusMenu';
import { $fetch } from '~/utils/apiFetch';
import type { CoverMenuItem } from '~/utils/coverMenu';
import {
  fetchBookDownload,
  getBookDownloadChoices,
  saveDownloadBlob,
} from '~/utils/bookDownload';
import type { CachedBookFile } from '~/utils/bookPreviewCache';

type BookFilesResponse = {
  success: true;
  data: { files: CachedBookFile[] };
};

function guessDownloadFilename(title: string, file?: CachedBookFile | null) {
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
  async function downloadBookFile(file?: CachedBookFile | null) {
    const id = options.bookId();
    if (!id) return;

    const { blob, filename } = await fetchBookDownload({
      path: `/api/books/${encodeURIComponent(id)}/download`,
      fileId: file?.id,
    });
    saveDownloadBlob(
      blob,
      filename || guessDownloadFilename(options.bookTitle?.() ?? '', file),
    );
  }

  let fileCache: CachedBookFile[] | undefined;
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

      items.push({
        key: 'download',
        label: 'Download',
        children: getBookDownloadChoices(files).map((opt) => ({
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
