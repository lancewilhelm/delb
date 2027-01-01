# EPUB reader reference

The [reader page](../../../app/pages/books/[id]/read.vue) chooses a file and renders the [EPUB reader component](../../../app/components/Readers/EpubReader.vue) or the [PDF reader](pdf-reader.md). Delb has its own EPUB engine. The server unpacks the publication, and the browser lays out one section at a time. The [user guide](../../using/reading.md) covers navigation and progress tasks.

## File access

The book detail page offers Read when the file list contains an EPUB or PDF. EPUB remains preferred when both exist; the [PDF reader](pdf-reader.md) handles PDF-only books and the explicit Read PDF action.

The reader never downloads the whole EPUB. It asks the server for a publication manifest and then requests each section and resource by its path inside the archive.

| Request                                                           | Contract                                                                    |
| ----------------------------------------------------------------- | --------------------------------------------------------------------------- |
| `GET /api/books/:id/files/:fileId/publication`                    | Publication manifest and the base URL for resources                         |
| `GET /api/books/:id/files/:fileId/publication/:version/:path`     | One entry from the EPUB archive                                             |
| `GET /api/shared/:token/files/:fileId/publication`                | The same manifest for a [temporary link](library-access.md#temporary-links) |
| `GET /api/shared/:token/files/:fileId/publication/:version/:path` | One entry, through a temporary link                                         |

The book routes require a session and check the book's visibility under the reader's tag visibility rules. The file must belong to the book and be an EPUB. The temporary link routes resolve the token instead, and they send `Cache-Control: no-store` and `Referrer-Policy: no-referrer`.

The same page reads a temporary link at `/s/:token/read`. A source descriptor in [`readerFile.ts`](../../../app/utils/readerFile.ts) gives the page its book API base, download, and back URLs. The EPUB reader builds the publication URLs from the book API base. For a temporary link, the descriptor has no position or progress endpoints, so the reader neither loads nor saves them. The PDF reader uses the same descriptor.

[`internal/epub/publication.go`](../../../internal/epub/publication.go) parses the package document once per file and caches the result by path, size, and modification time. The manifest lists:

- The spine, in reading order. Each section has its path, its `linear` flag, its size in bytes, any fixed-layout or spread properties, and `reference` when the book marks it with an `epub:type` such as `endnotes`, `index`, or `copyright-page`. The server reads only the first 8 KiB of each section for this.
- The table of contents, from the EPUB 3 navigation document or, if that is missing, from the NCX. Each entry names its spine section, or `-1` if the target is not in the spine.
- The title, language, page progression direction, and layout.
- `spineStep`, the CFI step of the `<spine>` element in the package document, so that saved positions use the same steps as before.
- `encrypted`, which is true when `META-INF/encryption.xml` names anything other than font obfuscation. The reader shows a DRM message instead of the book.

Resource responses:

- Reject paths that are not already normalized, including `..` segments, with 404. Entries larger than 64 MiB return 413. A damaged archive returns 422.
- Deobfuscate fonts that use the IDPF or Adobe font obfuscation, so that embedded fonts render.
- Send `Content-Security-Policy` with `script-src 'none'`, `connect-src 'none'`, `form-action 'none'`, and `frame-ancestors 'self'`. When a browser opens an entry as a top-level document, the policy adds `sandbox`. Responses also send `X-Content-Type-Options: nosniff` and `Cross-Origin-Resource-Policy: same-origin`.
- Use the manifest's media type. `?as=html` serves an XHTML entry as `text/html`, which the reader uses as a fallback for sections that are not well-formed XML.
- Carry a version in the URL that is derived from the file's path, size, and modification time. Book routes send an immutable cache header when the version matches the current file and `no-cache` otherwise, so replacing a file changes every resource URL.

## Rendering

[`app/utils/epub/view.ts`](../../../app/utils/epub/view.ts) loads each section into an iframe with `sandbox="allow-same-origin allow-scripts"`. The server's policy still blocks book scripts. `allow-scripts` lets WebKit run the listeners that the reader adds to the frame. The reader appends one style element to each section for the user's settings and leaves the book's own markup in place.

- **Pages** uses CSS columns on the section's root element. The frame is as wide as all of its pages, and a page turn moves it by one page width. When the reader chooses **Double** columns and the reading area is at least the minimum spread width (1100 pixels by default), each page shows two columns. Side margins grow with the window, from 32 to 80 pixels.
- **Scroll** shows one section as a scrolling document. Scrolling past the end or the start by a small margin opens the next or previous section.
- Pre-paginated (fixed-layout) sections are scaled to fit, using their viewport metadata or SVG `viewBox`.

The view finds the first visible word with a binary search over the text nodes and images in the section. It keeps that word as the anchor, so changes to the window size, font, or layout return to the same word.

Progress through the book uses section sizes: the bytes of the linear sections before the current one, plus the fraction of the current section. The reader therefore knows the progress at once, without generating locations first. Notes and an index count toward it. KOReader counts them too, so a percentage means the same place in both.

The text ends at the last linear section before the trailing reference sections. `lastTextSection` in [`publication.ts`](../../../app/utils/epub/publication.ts) uses the `reference` mark, and otherwise a list of English contents labels such as `Notes`, `Index`, and `About the Author`. Turning past that section, or past the last page of a PDF, opens [`ReaderFinish`](../../../app/components/Readers/ReaderFinish.vue), which posts to the status and rating endpoints. The offer needs a signed-in reader whose status is not Finished. The panel finds the next book with `nextInSeries` in [`series.ts`](../../../app/utils/series.ts), from the same endpoint as the [series page](library-layout.md#series-pages). A failed lookup only leaves that part out.

Search ([`search.ts`](../../../app/utils/epub/search.ts)) fetches and parses each section in the browser and matches text with accents and case folded. It stops after 500 matches and returns a cursor for the next one, and **Search for more** continues from there. It highlights a match with the CSS Custom Highlight API. The view clears the highlight when the match leaves the visible page, and the reader clears it when the search panel closes.

Contents entries, search results, links, and the progress bar are jumps. [`useReaderJumps`](../../../app/composables/useReaderJumps.ts) keeps the place that each jump left, up to 50, for the **Back to** button and the Backspace key. Going back keeps the place that it left for **Forward to** and Shift+Backspace, until the next jump. The PDF and comic readers use it too. The list lives in the open reader and is not saved.

A link to a note opens [a card](../../../app/components/Readers/ReaderCard.vue) over the page. [`notes.ts`](../../../app/utils/epub/notes.ts) treats a link as a note reference when the book marks it with `noteref`, or when its text is a short number or symbol. The target must be marked as a note, or be a short block that starts at the target and holds no heading. The card shows a copy of the note that is rebuilt from a fixed list of elements without attributes, because it is drawn in the app's page and not in the sandboxed frame. The reader follows the link when the target is not a note, or when it holds pictures, tables, or math.

A link can also lead to a file that is in the archive but not in the spine, such as an appendix or a large picture. That file has no CFI or progress, so the reader shows it in the same card instead of opening it as a section. A page is copied from the link's target on, with headings as bold text and the book's own pictures as `img` elements. An image file shows as an `img`. The card says so when the file is missing or has another type. **Open in new tab** opens the file itself, and the server's policy sandboxes it.

Selecting text opens a card with highlight colors, and a definition for a word. [`readerMarks.ts`](../../../app/utils/readerMarks.ts) defines how a highlight stores its place: an EPUB highlight has the CFIs of its first and last character, and a PDF highlight has a page and character offsets in the text layer of that page. The readers draw highlights with the CSS Custom Highlight API, so the book's markup does not change. They draw one only when the text at its place has the same words, because an editor can replace the file.

Selecting a word also shows its definition. [`textSelection.ts`](../../../app/utils/textSelection.ts) waits until the selection settles, and both readers use it. A selection of one to four words is looked up with `GET /api/dictionary?word=`. The [`dictionary`](../../../internal/dictionary/README.md) package reads an English word list that is embedded in the binary, so a lookup makes no outside request. It finds irregular forms in the list and regular endings by rule. The endpoint needs a session, so a reader on a temporary link has no dictionary.

Other links between sections open inside the reader. Links to other sites open in a new tab with `noopener` and `noreferrer`.

The bottom bar shows the reading time left in the section: its remaining words divided by the reader's pace. [`readingPace.ts`](../../../app/utils/readingPace.ts) learns the pace in Pages layout. Each turn to the next page moves it a tenth of the way toward the measured speed. Pages with fewer than 40 words, pages open for less than 4 seconds or more than 5 minutes, speeds outside 60 to 700 words per minute, and time behind a panel or in a hidden tab do not count. The reader saves the pace when the tab is hidden or the reader closes.

The bar can show the time left in the book instead. Only opened sections have a word count, so `createWordEstimate` estimates the rest from their file sizes. It starts at one word in seven bytes and learns the book's own ratio from each section that is opened. The count stops where [the text ends](../../../app/utils/epub/publication.ts), before notes and an index.

### Typefaces

The reader bundles three typefaces under the SIL Open Font License: Charis SIL (`@fontsource/charis-sil`), Literata (`@fontsource-variable/literata`), and Geist, which the app already uses. [`fonts.ts`](../../../app/utils/epub/fonts.ts) collects their `@font-face` rules. The reader adds the rules to each section's style element, and once to the page for the previews in the settings panel. The font files are served from the app's own origin, which the section policy's `default-src 'self'` allows. The rules include every subset with its `unicode-range`, so a browser downloads only the files that a book's text needs. **Original** leaves the book's own fonts in place and adds no rules.

The base font size is 18 pixels at 100%. The section stylesheet sets the root font size to that percentage, so a book's own relative sizes scale with it.

## Settings

Reader settings persist through account settings under `reader`:

| Key              | Values                                                         | Default     |
| ---------------- | -------------------------------------------------------------- | ----------- |
| `fontSize`       | Percent of the 18-pixel base size                              | `100`       |
| `spacing`        | `compact` (1.35), `normal` (1.55), or `relaxed` (1.8)          | `normal`    |
| `typeface`       | `charis`, `literata`, `geist`, or `publisher` (the book's own) | `charis`    |
| `theme`          | `app`, `light`, `sepia`, `gray`, or `shadow`                   | `app`       |
| `displayMode`    | `pages` or `scroll`                                            | `pages`     |
| `pdfDisplayMode` | `pages` or `scroll`; the layout of the PDF reader              | `scroll`    |
| `columns`        | `single` or `double`; applies in `pages` mode                  | `single`    |
| `minSpreadWidth` | Narrowest reading area, in pixels, that shows `double` columns | `1100`      |
| `textAlign`      | `publisher`, `start`, or `justify`                             | `publisher` |
| `pageWidth`      | `narrow`, `medium`, `wide`, or `full`                          | `medium`    |
| `textOpacity`    | Opacity of the book content, a whole percent from 30 to 100    | `100`       |
| `dimInterface`   | `true` dims the reader chrome by `textOpacity` too             | `false`     |
| `chapterStatus`  | `time`, `book`, or `pages`; what the bottom bar shows          | `time`      |
| `wordsPerMinute` | The learned reading pace, from 80 to 900                       | `250`       |

Unknown values load as the default, and `textOpacity` is rounded and clamped to its range. The `gray` and `shadow` themes override the book's text and background colors.

[`readerRootStyle`](../../../app/utils/epub/themes.ts) turns the theme and the dimming settings into the CSS variables of the reader's root element. The section iframe sits in an element with the `reader-content` class, whose opacity is `textOpacity`. The section's background is the theme background, so the text fades toward it, and the reader does not change the book's stylesheet. When `dimInterface` is `true`, `--reader-text` and `--reader-link` are mixed toward the theme background with `color-mix()`, so the bars, panels, and settings sheet dim but stay opaque. Earlier versions stored a numeric `lineHeight`. The reader no longer reads it, and the store keeps it unchanged.

## Position and progress records

| Table                        | Fields used by the reader                                                                                  |
| ---------------------------- | ---------------------------------------------------------------------------------------------------------- |
| `user_book_reading_position` | User/book, serialized location, optional percentage, client session ID, client sequence, updated timestamp |
| `user_book_preferences`      | User/book progress-sync toggle, disabled by default                                                        |
| `user_book_progress_log`     | Historical percentage, optional page/location, source, occurrence date                                     |

A saved location is an EPUB CFI. It is not a page number. [`cfi.ts`](../../../app/utils/epub/cfi.ts) writes and reads the same CFI form that earlier versions of Delb saved, so existing positions still open at the same place. Position and progress history remain separate records.

Replacing a book's EPUB (either by uploading a replacement through `PUT /api/books/:id/files/:fileId` or by completing a MOBI/AZW3 conversion with `replaceExisting: true`) deletes all rows in `user_book_reading_position` for that book inside the same database commit transaction while keeping `user_book_status` and `user_book_progress_log` intact. Failed uploads or failed conversions leave the existing EPUB and saved positions untouched.

## Endpoints

| Request                               | Contract                                                                            |
| ------------------------------------- | ----------------------------------------------------------------------------------- |
| `GET /api/books/:id/reading-position` | Current user's saved location/progress                                              |
| `PUT /api/books/:id/reading-position` | Save location/progress; null or empty location clears it                            |
| `PUT /api/books/:id/progress-sync`    | Enable/disable reader-to-history logging for this user/book                         |
| `GET /api/books/:id/progress-logs`    | Current user's history                                                              |
| `POST /api/books/:id/progress-logs`   | Add a manual percentage/page entry                                                  |
| `GET /api/dictionary?word=`           | Definitions of an English word or short phrase; an unknown word gives an empty list |

Position writes accept `location`, optional `progress`, and optional `clientSessionId`/`clientSequence`. When either ordering field is supplied, both are required: the session ID has UUID format and the sequence is a positive safe integer. Clear requests omit the ordering fields. The persistence helper rejects older sequence writes within the same session. Different sessions are not globally ordered by that counter.

The reader debounces and queues position writes. It also sends a pending write when the page is hidden or closed. On successful saves, enabled progress sync can append reader-sourced history entries subject to the handler's change and time thresholds. Manual logs and Finished status create their own history.

On open, the reader restores the saved CFI. With progress sync enabled, it also fetches the latest progress log. If that log has no CFI (for example, it came from KOReader or a manual entry) and differs from the saved percentage by at least one point, the reader opens at the logged percentage of the book instead. A manual log does not directly write a position record, but it can therefore influence the next reader restoration.

## Sources and evidence

- [Position handler](../../../internal/books/reading_state.go) and [persistence helper](../../../internal/books/reading_state.go).
- [Progress-sync handler](../../../internal/books/reading_state.go) and [status transitions](../../../internal/books/reading_state.go).
- [Historical fullscreen investigation](../../archive/reader-fullscreen-fix.md).
- [Documentation verification](../documentation-status.md) for exercised controls and evidence limits.

## Bulk EPUB conversion

Editors, Admins, and the Owner can call `POST /api/books/convert-epub` with a nonempty `bookIds` array. Delb deduplicates IDs and counts missing or hidden entries in `skippedNotVisible`. The response reports `queued`, `skippedAlreadyHasEpub`, `skippedNoSource`, `skippedAlreadyPending`, and `total` in `data`.

The Admin or Owner can call `POST /api/settings/admin/convert-epub` with an empty body or JSON object to queue all books with a MOBI or AZW3 file and no EPUB. Its `total` counts only those candidates, including books that already have a conversion pending. Quick and deep health reports list the candidate count and a sample under `books.convertible-without-epub`.

Both operations prefer AZW3 over MOBI and queue the same background task as a single-book conversion. Bulk tasks always keep the source and skip replacing EPUB files, including an EPUB that is added before the worker writes its output.
