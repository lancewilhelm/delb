# Comic reader reference

The [comic package](../../../internal/comic/comic.go) reads CBZ files, and the [comic component](../../../app/components/Readers/ComicReader.vue) shows them. The [reader route](../../../app/pages/books/[id]/read.vue) prefers EPUB, then PDF, then CBZ.

## Import

A page is an entry with a `.jpg`, `.jpeg`, `.png`, `.webp`, `.gif`, or `.avif` name. Folders, hidden files, and `__MACOSX` entries are skipped. Pages sort by path, and numbers in names compare as numbers, so `page2` comes before `page10`. An archive without pages, or with more than 5,000, is refused.

`ComicInfo.xml` supplies `Title`, `Series`, `Number` (or `Volume`), the first `Writer` (or `Penciller`), `Genre`, `Summary`, `Year`, `Month`, `Day`, `LanguageISO`, and a `GTIN` that is an ISBN. Without a title, the book is named after its series and number, or after its file. Broken metadata does not stop an import. Comics are the only uploads that set the series.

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

| Setting                   | Values              | Default  |
| ------------------------- | ------------------- | -------- |
| `reader.comicDisplayMode` | `pages` or `scroll` | `pages`  |
| `reader.comicColumns`     | `single`, `double`  | `double` |
| `reader.comicFit`         | `page` or `width`   | `page`   |

In the `scroll` layout, pages touch and are up to 900 pixels wide at 100% zoom, and images load as they come near. The direction applies only to the `pages` layout. A reader's own choice is in `localStorage` under `delb:comic-direction:<fileId>`.

## Position

The saved location is `cbz:<fileId>:<page>`, and progress is the last page on screen divided by the page count. As in the [PDF reader](pdf-reader.md), a location from another file opens page 1, and progress sync restores from the newest logged percentage.
