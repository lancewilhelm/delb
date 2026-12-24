# Comic reader reference

The [comic package](../../../internal/comic/comic.go) reads CBZ files, and the [comic component](../../../app/components/Readers/ComicReader.vue) shows them. The [reader route](../../../app/pages/books/[id]/read.vue) prefers EPUB, then PDF, then CBZ.

## Import

A page is an entry with a `.jpg`, `.jpeg`, `.jpe`, `.jfif`, `.png`, `.webp`, `.gif`, `.avif`, or `.bmp` name. Folders, hidden files, and `__MACOSX` entries are skipped. Pages sort by path, and numbers in names compare as numbers, so `page2` comes before `page10`. An archive without pages, or with more than 5,000, is refused.

`ComicInfo.xml` supplies `Title`, `Series`, `Number` (or `Volume`), the first `Writer` (or `Penciller`), `Genre`, `Summary`, `Year`, `Month`, `Day`, `LanguageISO`, and a `GTIN` that is an ISBN. Without a title, the book is named after its series and number, or after its file. Broken metadata does not stop an import. Comics are the only uploads that set the series.

A CBR, CB7, or CBT becomes a CBZ before Delb stores it, on every import path ([`convert.go`](../../../internal/comic/convert.go)). RAR, 7z, and tar have no quick way to reach one page. The content decides the archive type, not the extension, and a tar archive may be packed with gzip or bzip2. The conversion keeps the page images and `ComicInfo.xml` byte for byte and drops everything else. It refuses archives that are damaged, need a password, or hold more than 512 MiB. A file that is really a ZIP archive is stored as it is. A `.cbz` file that is really another archive is converted, except in a Calibre import, which copies it. A cover that is a BMP is stored as PNG. [rardecode](https://github.com/nwaples/rardecode), under the BSD 2-Clause license, reads the RAR format. Delb reads 7z archives itself ([`sevenzip.go`](../../../internal/comic/sevenzip.go)), because the Go libraries reserve as much memory as a file asks for. It supports the methods that 7-Zip uses for images: store, LZMA, LZMA2, PPMd, Deflate, and BZip2, and the x86 filter that some tools add. [xz](https://github.com/ulikunitz/xz) (BSD 3-Clause) and [ppmd](https://github.com/stangelandcl/ppmd) (MIT) unpack LZMA and PPMd data.

CBZ is not in `MetadataSyncFormatsSQL`, so catalog edits do not change the file.

## Endpoints

| Endpoint                                                    | Response                                            |
| ----------------------------------------------------------- | --------------------------------------------------- |
| `GET /api/books/:id/files/:fileId/comic`                    | Page sizes, bookmarks, `rightToLeft`, and `baseUrl` |
| `GET /api/books/:id/files/:fileId/comic/:version/:page`     | One page image, counted from 1                      |
| `GET /api/shared/:token/files/:fileId/comic`                | The same for a temporary link                       |
| `GET /api/shared/:token/files/:fileId/comic/:version/:page` | The same for a temporary link                       |

The first two require a session and check that the book is visible. `version` changes with the file, so a page can be cached for a week. A page over 64 MiB is refused. Page images carry the same restrictive content security policy as EPUB resources, and cross-site requests are rejected.

`rightToLeft` is true when `Manga` is `YesAndRightToLeft`. Bookmarks come from the `Bookmark` attribute of the `Page` elements. A size of 0 means that the server could not read the image, and the reader assumes a page of 2 by 3.

## Layout

[`comicReader.ts`](../../../app/utils/comicReader.ts) groups pages into spreads. The first page and every page that is wider than tall stand alone, and the rest pair up in order. Two pages show when `reader.comicColumns` is `double` and the reading area is at least 700 pixels wide and wider than tall. The pages of a pair share one height.

| Setting                   | Values                         | Default  |
| ------------------------- | ------------------------------ | -------- |
| `reader.comicDisplayMode` | `pages`, `panels`, or `scroll` | `pages`  |
| `reader.comicColumns`     | `single`, `double`             | `double` |
| `reader.comicFit`         | `page` or `width`              | `page`   |

In the `scroll` layout, pages touch and are up to 900 pixels wide at 100% zoom, and images load as they come near. The direction applies to the `pages` and `panels` layouts. A reader's own choice is in `localStorage` under `delb:comic-direction:<fileId>`.

### Panels

[`comicPanels.ts`](../../../app/utils/comicPanels.ts) finds panels in the browser, from a copy of the page that is at most 480 pixels wide. It takes the paper color from the edge of the page, then cuts the page along empty rows and columns, again and again, until no part has a gutter. Rows come first, and columns follow the reading direction. Parts under 1% of the page are dropped as page numbers and specks.

The page shows whole when its edge has no plain light or dark color, when there are fewer than 2 or more than 24 panels, or when the panels cover less than 60% of the drawing. Panels whose art crosses the gutter join into one. The saved position is the page, not the panel.

## Position

The saved location is `cbz:<fileId>:<page>`, and progress is the last page on screen divided by the page count. As in the [PDF reader](pdf-reader.md), a location from another file opens page 1, and progress sync restores from the newest logged percentage.
