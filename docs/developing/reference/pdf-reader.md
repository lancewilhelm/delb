# PDF reader reference

The [reader route](../../../app/pages/books/[id]/read.vue) prefers EPUB, then PDF, then [CBZ](comic-reader.md). An explicit `?format=pdf` selects PDF for books with both formats. Book details expose **Read book** for either format and a separate **Read PDF** action when both exist. Upload, dropbox, and Calibre ingestion all store PDF file records; uploaded PDFs use filename-based metadata extraction.

When a book has no EPUB, PDF, or CBZ, the route shows a message instead of a reader. If the book has a MOBI or AZW3 file, the source is a library book (not a temporary link), and `GET /api/books/:id` reports `canEdit`, the message offers **Convert to EPUB**. The button calls `POST /api/books/:id/conversions` with the AZW3 file when there is one, otherwise the MOBI file, and `replaceExisting: false`. It then polls `GET /api/books/:id/file-tasks` every 1.5 seconds. When the latest conversion succeeds, the route loads the book again and opens the new EPUB. A `409` with `epub_exists` loads the book again, and `conversion_in_progress` follows the running task. The route also follows a conversion that was already running when it opened. Book details show **Read book** for editors on MOBI and AZW3 books, so that they can reach this button. The conversion handler checks the editor role on its own; the button only offers the action.

## Rendering and access

The [PDF component](../../../app/components/Readers/PdfReader.vue) loads [Mozilla PDF.js](https://mozilla.github.io/pdf.js/) in the browser when opening a PDF. Its matching worker, CMaps, standard fonts, and image codecs are served locally by Vite in development and from the embedded Go binary (`embed_web.go`) in production. No document is sent to an external viewer or CDN.

The component requests `GET /api/books/:id/download?format=pdf&fileId=...`. The existing handler requires a session, checks book visibility and book/file association, confines the stored path to the managed library, and responds with `application/pdf`, attachment disposition, and `Cache-Control: private, no-store`. The PDF reader does not introduce another file-serving endpoint.

The [PDF component](../../../app/components/Readers/PdfReader.vue) uses the same chrome as the EPUB reader: the top and bottom bars, the docked or floating contents and search panel, the settings sheet, focus mode, and the screen wake lock. The shared styles are in [`reader-chrome.css`](../../../app/components/Readers/reader-chrome.css), and the segmented progress bar is [`ReaderProgress.vue`](../../../app/components/Readers/ReaderProgress.vue). The PDF-specific helpers are in [`pdfReader.ts`](../../../app/utils/pdfReader.ts).

### Layout

`reader.pdfDisplayMode` chooses the layout, with `scroll` as the default. In `scroll`, every page is in the document, and [each page](../../../app/components/Readers/PdfPage.vue) renders only near the viewport. In `pages`, the reader shows one page, or a spread when `reader.columns` is `double` and the reading area is at least `reader.minSpreadWidth` wide. Page 1 stays alone in a spread, and later spreads pair an even page with the next odd page, as a printed book does. Each page fits a box that is the reading area minus padding, split between the pages of a spread. Zoom scales that fit from 50% to 300%.

Canvases are capped at 16 million output pixels each. Distant canvases and text layers are released, obsolete renders are cancelled, resize recalculates fit, and unmount destroys the PDF loading task and worker. PDF scripting, annotation actions, attachments, and forms have no viewer integration. Password-protected and malformed files show an error with a download option.

### Outline, text, and search

The contents panel lists the PDF outline. `loadPdfOutline` flattens it to at most 10,000 entries and resolves each destination to a page number; an entry whose destination does not resolve is shown but cannot be selected. The header shows the last outline entry that starts on or before the current page. The progress bar has one segment for each top-level entry.

Each rendered page also gets a PDF.js text layer: transparent text positioned over the canvas. It makes text selectable, opens [definitions](epub-reader.md#rendering) of selected words, and gives assistive technology the page text. A scanned page without text has an empty layer.

Search reads the text content of each page in order, matches accent- and case-insensitively with the same folding as EPUB search, and stops after 500 results. `searchPdf` then returns the place of the next match, and **Search for more** continues from there. Results arrive in batches, and a new query cancels the old search. Opening a result shows its page and marks the match in the text layer with the CSS Custom Highlight API (`delb-pdf-search`). The mark is cleared when its page leaves the screen, the search panel closes, or a new search starts. A jump to a page leaves 16 pixels above it, less than the 24-pixel gap between pages, so no edge of the previous page shows.

### Theme

The theme colors the reader chrome and the area around the pages. The pages keep the colors of the PDF.

The `reader.textOpacity` and `reader.dimInterface` settings are shared with the [EPUB reader](epub-reader.md#settings). The page container has the `reader-content` class, so lower opacity fades the rendered pages toward the theme background.

## Position and progress

The existing [position endpoints](epub-reader.md#endpoints) store `pdf:<encoded-file-id>:<page-number>` in the current user's reading-position row. Restoration ignores EPUB locations and other file IDs, rejects invalid pages, and clamps pages beyond the current page count. EPUB restoration likewise ignores PDF positions. There is one position row per user/book, rather than one per format.

The page near the top third of the viewport determines the saved position while scrolling; page controls also schedule a position write. Writes are serialized and include a UUID client session and increasing sequence; same-session stale writes are rejected by the existing persistence helper. Leaving the route flushes pending saves. Page hide sends the latest position with `keepalive`. Failed saves show **Retry save** and stay pending, so page hide sends them again; failed position reads stop opening rather than silently replacing an unread position.

Progress is `displayed page / PDF page count * 100`. History sync remains opt-in through the existing book preference and position handler. When enabled, the latest logged percentage selects the opening page, rounded up and clamped to the PDF's range. The book's editable metadata page count is not changed.

## Verification

[Selection and location tests](../../../app/utils/readerFile.test.ts) and [spread, search text, and progress segment tests](../../../app/utils/pdfReader.test.ts) run in `pnpm test`. [PDF API checks](../../../review/pdf-reader-api.mjs) run in the disposable production integration suite. [The browser runner](../../../review/pdf-reader-browser.mjs) exercises a synthetic PDF and the ordinary EPUB in an isolated Chrome profile. The verify-delb `read-pdf` journey covers the outline, search, layouts, themes, focus mode, and conversion from the reader; see [documentation status](../documentation-status.md) for results and limits.
