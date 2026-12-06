# EPUB reader reference

The [reader page](../../../app/pages/books/[id]/read.vue) is a full-screen EPUB.js interface. The [user guide](../../using/reading.md) covers navigation and progress tasks.

## File access and controls

The book detail page offers Read when the file list contains an EPUB or PDF. EPUB remains preferred when both exist; the [PDF reader](pdf-reader.md) handles PDF-only books and the explicit Read PDF action. The EPUB reader requests `GET /api/books/:id/download?format=epub`, optionally identifying a file with `fileId`. The download handler checks the session and the book's visibility under the reader's tag visibility rules, then streams the stored file from the managed library.

The same page reads a [temporary link](library-access.md#temporary-links) at `/s/:token/read`. A source descriptor in [`readerFile.ts`](../../../app/utils/readerFile.ts) gives the page its metadata, download, and back URLs. For a temporary link, it downloads through `GET /api/shared/:token/download`, and the descriptor has no position or progress endpoints, so the reader neither loads nor saves them. The PDF reader uses the same descriptor.

The reader has pages/scroll modes, previous/next navigation, table of contents, left/right keyboard navigation, Escape to return, and font/appearance controls. Reader settings persist through account settings.

The current rendition disables scripted EPUB content with `allowScriptedContent: false`. This limits book scripts; it is not a claim that all EPUB input is trusted or that every publisher's interactive book remains compatible.

## Position and progress records

| Table                        | Fields used by the reader                                                                                  |
| ---------------------------- | ---------------------------------------------------------------------------------------------------------- |
| `user_book_reading_position` | User/book, serialized location, optional percentage, client session ID, client sequence, updated timestamp |
| `user_book_preferences`      | User/book progress-sync toggle, disabled by default                                                        |
| `user_book_progress_log`     | Historical percentage, optional page/location, source, occurrence date                                     |

A saved location is usually an EPUB CFI. It is not a page number. Position and progress history remain separate records.

Replacing a book's EPUB (either by uploading a replacement through `PUT /api/books/:id/files/:fileId` or by completing a MOBI/AZW3 conversion with `replaceExisting: true`) deletes all rows in `user_book_reading_position` for that book inside the same database commit transaction while keeping `user_book_status` and `user_book_progress_log` intact. Failed uploads or failed conversions leave the existing EPUB and saved positions untouched.

## Endpoints

| Request                               | Contract                                                    |
| ------------------------------------- | ----------------------------------------------------------- |
| `GET /api/books/:id/reading-position` | Current user's saved location/progress                      |
| `PUT /api/books/:id/reading-position` | Save location/progress; null or empty location clears it    |
| `PUT /api/books/:id/progress-sync`    | Enable/disable reader-to-history logging for this user/book |
| `GET /api/books/:id/progress-logs`    | Current user's history                                      |
| `POST /api/books/:id/progress-logs`   | Add a manual percentage/page entry                          |

Position writes accept `location`, optional `progress`, and optional `clientSessionId`/`clientSequence`. When either ordering field is supplied, both are required: the session ID has UUID format and the sequence is a positive safe integer. Clear requests omit the ordering fields. The persistence helper rejects older sequence writes within the same session. Different sessions are not globally ordered by that counter.

The reader debounces and queues position writes. On successful saves, enabled progress sync can append reader-sourced history entries subject to the handler's change/time thresholds. Manual logs and Finished status create their own history.

On open, the reader restores the saved CFI. With progress sync enabled, it also fetches the latest progress log. After generating EPUB locations, it can translate that logged percentage into a CFI and restore there if the user has not already navigated. A manual log does not directly write a position record, but it can therefore influence the next reader restoration.

## Sources and evidence

- [Position handler](../../../internal/books/reading_state.go) and [persistence helper](../../../internal/books/reading_state.go).
- [Progress-sync handler](../../../internal/books/reading_state.go) and [status transitions](../../../internal/books/reading_state.go).
- [Historical fullscreen investigation](../../archive/reader-fullscreen-fix.md).
- [Documentation verification](../documentation-status.md) for exercised controls and evidence limits.

## Bulk EPUB conversion

Editors, Admins, and the Owner can call `POST /api/books/convert-epub` with a nonempty `bookIds` array. Delb deduplicates IDs and counts missing or hidden entries in `skippedNotVisible`. The response reports `queued`, `skippedAlreadyHasEpub`, `skippedNoSource`, `skippedAlreadyPending`, and `total` in `data`.

The Admin or Owner can call `POST /api/settings/admin/convert-epub` with an empty body or JSON object to queue all books with a MOBI or AZW3 file and no EPUB. Its `total` counts only those candidates, including books that already have a conversion pending. Quick and deep health reports list the candidate count and a sample under `books.convertible-without-epub`.

Both operations prefer AZW3 over MOBI and queue the same background task as a single-book conversion. Bulk tasks always keep the source and skip replacing EPUB files, including an EPUB that is added before the worker writes its output.
