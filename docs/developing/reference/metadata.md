# Metadata providers and imports

Delb searches Google Books and Hardcover through server endpoints. The Add books window imports complete records; the book editor can apply selected fields. See [Add books](../../using/add-books.md) for user steps.

The book details route opens the shared editor in place with `?edit=1`. Existing links to `/books/:id/edit` redirect there. Metadata saves send only changed fields. Editing keeps the existing cover and spine storage workflows and unsaved-change guard. Reading data uses its own endpoints.

`POST /api/books/:id/files` adds an absent format. `PUT /api/books/:id/files/:fileId` replaces the selected file with a file of the same format. Both require catalog edit access and one multipart file. Successful writes use the book storage lock and journal, assign a new file ID, and preserve the other formats and catalog metadata.

On the book page, selecting **Edit** opens **Files and copies** with the per-book EPUB, PDF, MOBI, and AZW3 metadata sync status and controls. The editor loads that status from `GET /api/books/:id/metadata-sync` and refreshes it when a file is added, replaced, or converted.

Catalog saves, duplicate merges, and bulk edits queue the same book-level task. The bulk edit option keeps its existing `syncEpubMetadata` request field and applies to all four formats. Manual sync uses `POST /api/books/:id/metadata-sync`.

PDF updates append a revision with an Info dictionary, an XMP stream, and a catalog object that points to the stream. They preserve the original bytes, file ID, and saved reading positions. Delb rejects encrypted and digitally signed PDFs and keeps their bytes intact. Metadata writes use the storage journal for all four formats, and the task records errors so that editors can retry. Other writable files on the same book can still sync if one file fails.

MOBI and AZW3 updates rewrite the catalog fields in the EXTH block, the full title, and the language in the MOBI header. For a combo file, Delb updates both headers and recalculates the PalmDB record offsets. Content, images, and other EXTH records remain intact. Inspecting a combo file uses the KF8 metadata for comparison. DRM-protected files and files with unsupported encodings are reported as failures. MOBI and AZW3 have no interoperable series fields, so the series name and number stay in the catalog and are excluded from file comparison.

[Bulk EPUB conversion](epub-reader.md#bulk-epub-conversion) adds an EPUB and keeps the source files. Metadata sync updates the files already attached to the book.

## Provider availability

| Provider     | Search endpoint                                  | Configuration                                               |
| ------------ | ------------------------------------------------ | ----------------------------------------------------------- |
| Google Books | `GET /api/books/metadata/search?q=...`           | Public API through the server proxy; optional admin API key |
| Hardcover    | `GET /api/books/metadata/hardcover/search?q=...` | Admin-configured server-side token                          |

The search modal can enable multiple providers and remembers choices in account settings. Hardcover is unavailable to the client when the server's capability flag says no token is configured. Google Books works without a key but can hit shared anonymous quota limits (`429 RESOURCE_EXHAUSTED`); administrators can configure a Google Books API key in Admin Settings → Metadata. Secrets remain on the server and are not returned as account settings.

## Creation and selective editing

`POST /api/books/metadata-import/create` accepts a provider item or query. The handler checks the session and the Editor or Admin role, resolves a record, detects possible duplicates, and creates or links catalog data.

The optional `hasPhysicalCopy` boolean marks a newly created entry as physical. When resolving a duplicate, `true` also marks the authorized existing entry; `false` or an omitted value leaves its current mark unchanged.

The current backend maps title, authors, description, identifiers, language, publication data, page count, categories/genres, publisher, and available series information. It resolves related entity rows, writes author/genre/identifier links, and can fetch a cover without overwriting manual book tags. These paths are implemented; older phase notes incorrectly marked backend mapping as pending.

The editor's metadata modal returns the selected fields to [BookEditor](../../../app/components/Books/BookEditor.vue). Applying fields to the form is distinct from persisting the edited book through Save. Review the form before saving changes to shared metadata.

Metadata-only creation does not download an ebook. Canonical directory/cover work can occur without a `book_files` entry. Some filesystem and remote-cover steps are best-effort after database work, so a catalog entry can exist without a fetched cover.

## Scan an ISBN

`POST /api/books/scan` takes `{ "isbn": "..." }` and records that the library has a physical copy of that book. It requires the Editor or Admin role. It accepts an ISBN-10 or an ISBN-13 with a valid check digit, and it drops the price digits that some scanners append. Any other input returns `400`.

| Outcome     | Meaning                                                                                                                                     |
| ----------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| `already`   | A visible book already has the mark. Nothing changed.                                                                                       |
| `marked`    | A visible book has the same ISBN, or it is the only candidate and has the same title and first author. It is now marked as a physical copy. |
| `added`     | The library had no candidate, so the scan created a catalog entry with the scanned ISBN and the mark.                                       |
| `review`    | A candidate might be the same book. Nothing changed. The response has `provider`, `item`, and `candidates`.                                 |
| `not_found` | No available provider has a record of this ISBN.                                                                                            |

The handler checks the library first, so a known ISBN works while the provider is unavailable. It then asks the default provider and skips records that list only other ISBNs. If that provider has no record, it asks the other one by the same rule. Hardcover takes part only when its token is configured. `provider` names the one that had the record. To resolve a review, send `provider` and `item` to `POST /api/books/metadata-import/create` with `hasPhysicalCopy: true` and a `duplicateAction`. Errors from the default provider keep their own status, so a client can retry. An error from the second provider is logged and counts as no record.

## Match search results

`POST /api/books/metadata/matches` takes `{ "items": [volumeInfo, ...] }`, with at most 100 provider records. It returns `matches`, a list in the same order with the visible book that each record describes, or `null`. It uses the same rule as an automatic scan mark, and it changes nothing. It requires the Editor or Admin role. The Search tab uses it to show which results are already in the library.

## Duplicate decisions

Uploads, imports, and scans look for candidates with a matching identifier, or with a similar title and author. A title that differs only by a subtitle after a colon counts as similar. Two titles with different subtitles do not.

| Action           | Result                                                              |
| ---------------- | ------------------------------------------------------------------- |
| Cancel           | Leave the pending import unapplied                                  |
| Use existing     | Keep the visible candidate; optionally mark it as a physical copy   |
| Replace selected | An Editor or Admin replaces the selected existing record's metadata |
| Add new entry    | Create a separate catalog entry                                     |

A replacement preserves the book ID and associated personal reading identity. Updating shared metadata affects everyone who can see the record. The Add books window offers replacement only for uploads. The editor's metadata search changes the details of an existing entry.

## Field mapping

| Provider record                                              | Delb records                                         |
| ------------------------------------------------------------ | ---------------------------------------------------- |
| Title, description, language, publication fields, page count | `books`                                              |
| Authors                                                      | `authors` and ordered `book_authors` links           |
| Categories                                                   | `genres` and `book_genres` links                     |
| Publisher and available series                               | Related shared entities and book foreign keys        |
| ISBN and other identifiers                                   | `book_identifiers`                                   |
| Remote image                                                 | Managed cover/thumbnail files and book cover pointer |

Hardcover results are mapped into the shape consumed by the shared import flow. Provider coverage depends on the returned record; missing fields are not evidence of a failed import.

## Cover delivery

External images pass through [server image handling](../../../internal/books/external_image.go). The current contract accepts decoded JPEG, PNG, and WebP input, normalizes output to PNG for metadata delivery, and bounds input/output size, pixels, redirects, and elapsed time. Active SVG input is rejected.

Each stored cover has a thumbnail named `thumb.webp`, at most 320 pixels wide. New thumbnails hold a JPEG at quality 85, or a lossless WebP when the cover has transparent pixels. Older ones hold a lossless WebP. The cover endpoints and OPDS read the media type from the file's first bytes, not from its name.

Reading an uploaded EPUB decompresses only its container, package document, and cover. An upload with a corrupt chapter is therefore accepted, while later changes that rewrite the file, such as a cover or metadata update, fail.

Cover storage and ebook embedding are separate operations. A stored cover can be delivered through the authorized book-cover endpoint; supported EPUB cover updates use the independent [EPUB package](../../../internal/epub/epub.go) and Delb's storage coordination.

## Sources and evidence

- [Search modal](../../../app/components/BookMetadataSearchModal.vue), [Add books window](../../../app/components/Books/BookAddModal.vue), and [editor](../../../app/components/Books/BookEditor.vue).
- [Metadata creation](../../../internal/books/books_metadata.go) and [metadata proxy endpoints](../../../internal/books/books_metadata.go).
- [Hardcover secret handling](../../../internal/settings/handlers.go).
- [Core request flows](../core-workflows.md#add-a-book) and [verification record](../documentation-status.md).

The synthetic demo blocks outbound requests. Source inspection and supplied-record imports do not establish successful live Google Books/Hardcover searches or cover downloads.

The book detail response includes the date each file was added and its size when the file is readable. The details page displays both beside the filename.
