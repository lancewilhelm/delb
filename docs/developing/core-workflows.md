# Core request flows

These flows connect the [user guides](../README.md#use-delb) to the implementation. Source inspection establishes the described paths. The [verification record](documentation-status.md) states which paths were exercised in the demo.

## Account initialization

The [registration page](../../app/pages/register.vue) validates fields and calls `POST /api/auth/sign-up/email`. The [auth handlers](../../internal/auth/handlers.go) allow the first account and create new self-registered accounts with the `reader` role. Later sign-ups succeed only when the global `allowRegistration` setting is saved as `true`. A missing settings row, a missing or non-boolean value, and unreadable settings JSON all keep registration closed. When the server starts with no accounts, it logs a warning that the first account to register becomes the Owner.

Inside the same SQLite transaction in [auth/store.go](../../internal/auth/store.go), owner bootstrap inserts the durable `owner-bootstrap` marker in `system_state` and promotes the first account to `owner`. Later accounts stay `reader` until an Admin changes their role.

The client then fetches the new session and pulls account and global settings before navigation. Vue Router guards control navigation; API authorization remains enforced in every Go handler.

## Add a book

The [Add book modal](../../app/components/Books/BookAddModal.vue) is available to Editors and Admins and has four tabs.

| Path   | Request                                                            | Database and file effects                                                                                                          |
| ------ | ------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------- |
| Upload | `POST /api/books/upload`, multipart files                          | Extract metadata, review duplicates, coordinate stored-file creation/replacement, write book/file/author records                   |
| Search | `POST /api/books/metadata-import/create`, selected provider record | Resolve shared entities, create book metadata, optionally store a cover; no ebook download                                         |
| Scan   | `POST /api/books/scan`, one ISBN                                   | Mark a known book as a physical copy, or create an entry from the default provider (falling back to the other configured provider) |
| Manual | `POST /api/books` from the Manual tab or the blank editor          | Validate title/authors, resolve shared entities, and write book records without an ebook file                                      |

Each creation handler requires the Editor or Admin role, and the final database write rechecks it. Every new book goes into the library.

The [add books store](../../app/stores/addBooks.ts) runs the uploads and the scans, each one at a time, so that a later book can find an earlier one as its duplicate. The store lives outside the window, so the work continues after the window closes. It saves the scans in the browser, and `resume` restarts lookups that a reload stopped. Undo sends `DELETE /api/books/{id}` for a new book, or removes the physical mark through `POST /api/books/bulk/copies`.

After each book succeeds, the store reports it to the [added books store](../../app/stores/addedBooks.ts). That store increases a revision number that the dashboard and the Books page watch in order to reload their lists, and, if the window is closed, it sets the notice that [BooksAddedToast.vue](../../app/components/Books/BooksAddedToast.vue) shows from `app.vue`. The blank editor does not use these stores.

A scan made with **Do we have it?** calls `GET /api/wishlist/check` instead and saves nothing. **Buying it now** then uses the same import and mark requests as the other tabs. When a request gets no answer, the store marks the waiting scans as offline and retries every 10 seconds and on the browser's `online` event. See the [wishlist reference](reference/wishlist.md).

On phones, the Scan tab reads barcodes with [useBarcodeCamera](../../app/composables/useBarcodeCamera.ts). Safari has no barcode API, so the app loads `zxing-wasm` on first use from its own assets, never from a CDN. A barcode counts once until it is out of view for 1.5 seconds. The camera stops with the tab or the page, and a picture that freezes returns to **Start camera**, because iOS can freeze it without an error.

### Upload coordination

```mermaid
sequenceDiagram
    participant UI as Add books window
    participant API as Upload handler
    participant FS as Library and journal
    participant DB as SQLite
    UI->>API: Files
    API->>DB: Check session and editor role
    API->>API: Bound input, extract metadata, detect duplicates
    API->>FS: Stage files and record operation journal
    API->>DB: Commit book records and operation decision
    API->>FS: Finalize committed operation
    API-->>UI: Per-file results
```

The [upload handler](../../internal/books/books_files.go) uses [stored-create operations](../../internal/storage/create.go) and database decisions to coordinate files and rows. A replacement also uses the per-book lock and preserves the existing book identity. User reading records attached to that identity remain distinct from replaced content.

Batch results require per-file inspection. Duplicate review can stop an individual import and request an explicit decision. Replacement requires the Editor or Admin role and a visible existing entry. A visible match can also be reused, or the import can create an independent entry or cancel.

The [manual handler](../../internal/books/books_crud.go), [metadata handler](../../internal/books/books_metadata.go), and upload handler have different sequencing. Do not infer that all creation paths use the same database transaction or storage journal. Metadata cover fetches and canonical-directory work include best-effort steps after record creation.

## Browse and search

The [Books page](../../app/pages/books/index.vue) combines filters, sort settings, and view preferences. Grid/list components request pages and render the visible portion of the list.

The dashboard's **Browse all books** link calls the [Books filter store](../../app/stores/booksIndexFilters.ts) to clear its persisted status, date-added, finish-date, file-presence, and copy filters before navigation. Sort settings and view preferences remain unchanged. Dashboard status links open the Books view with their status query parameters. The **To be read** tile opens the dedicated personal queue.

The [dashboard overview query](../../internal/books/dashboard.go) counts the books that the reader can see (including **To be read**), lists the most recently added books, previews each status list, and picks random samples for Pile art. Continue reading uses the reader's saved progress. Finished uses the reader's finish dates. Tag visibility rules apply to counts and every list. [The dashboard reference](reference/dashboard.md) describes the request, order, and card art rules.

[Book listing](../../internal/books/books_crud.go) joins the `visible_books` view for the authenticated reader. Status filters join the reader's personal status records. Stable sort keys and cursors keep pagination consistent for a chosen ordering. The response enriches the page with the metadata selected by book views.

[Entity list queries](../../internal/books/catalog.go) serve book lists under authors, series, publishers, genres, and tags. The [search window](reference/global-search.md) searches across visible records, including stored identifiers, and the reader's own Shelves. Its visibility scope is not an automatic copy of every Books-page filter.

Tag deletion and merging require system admin/owner authorization. They mutate shared catalog links in a transaction and preserve book records. Deletion is refused while a tag visibility rule uses the tag, and merging moves the rules to the destination tag.

Changing a view field updates account settings, not the book's metadata. The virtualized UI and cursor-paginated API solve different problems: the client limits rendered elements; the server limits requested records.

## Accounts, roles, and tag rules

The first account becomes the Owner. Later accounts are Readers until an Admin changes their role through the [admin user endpoints](../../internal/auth/handlers.go). Admins edit an Editor's or Reader's [tag visibility rules](../../internal/users/tag_rules.go) in the same user editor. Rule changes take effect on the account's next request because every query joins `visible_books`. Account deletion keeps the books that the account added; their provenance columns become null.

Book deletion uses [the editor role check and storage coordination](../../internal/storage/delete.go). Read the [library access reference](reference/library-access.md) for the role matrix.

## Reading and personal data

The [book detail page](../../app/pages/books/[id]/index.vue) loads metadata/files and the current user's status and preferences. Read supports EPUB and PDF, preferring EPUB when both exist. Read PDF explicitly selects a PDF alongside an EPUB. The [reader page](../../app/pages/books/[id]/read.vue) opens the selected EPUB through the authorized publication endpoints, which serve one archive entry at a time, and restores the saved position. The [EPUB reader reference](reference/epub-reader.md) describes the engine. The [PDF reference](reference/pdf-reader.md) describes its canvas rendering and page-based locations.

Relocation sends `PUT /api/books/:id/reading-position`. The request can include `clientSessionId` and an increasing `clientSequence`. [Position persistence](../../internal/books/reading_state.go) ignores older sequence writes from the same reader session. This is not a global conflict-resolution protocol between devices; a different reader session is accepted independently.

Progress-history sync is opt-in per user/book. Position updates can append reader-sourced progress entries when enabled. On open, the enabled reader can also restore from the latest logged percentage when that log has no saved location and differs from the saved position. Manual progress logs and Finished status create their own entries. A historical percentage remains a separate record from an EPUB location even when this restoration converts between them.

Grid cards, list rows, and dashboard Continue reading cards expose a consolidated **Actions** menu (via right-click on desktop, long-press on touch devices, or `Shift+F10` from the keyboard). The [shared book actions menu](../../app/components/Books/BookActionsMenu.vue) reads `GET /api/books/:id/status` whenever the menu opens and saves a **Reading status** choice with `POST` to the same endpoint, alongside **Add to shelf**, **Download**, **Send to Kindle**, and role-gated **Edit metadata** and **Delete book** actions hosted by [BookQuickActionsHost.vue](../../app/components/Books/BookQuickActionsHost.vue). Successful status saves emit the saved book ID and status. The containing view updates that loaded record in place, or removes it if it no longer matches the status filter. Loaded pages, pagination cursors, and scroll position are retained. The dashboard reloads its overview when a Continue reading book changes status. Failed saves keep the menu open for retry, and bulk selection mode disables the card actions menu.

[Status transitions](../../internal/books/reading_state.go) apply date and To be read ordering rules. The [bulk status endpoint](../../internal/books/books_bulk.go) accepts explicit book IDs and applies the current user's status only to visible records. It does not accept all-in-scope selection semantics. Personal ratings use a user/book record with a half-star integer value. Sharing the book leaves each user's records separate.

## Settings and background work

[Settings persistence](reference/settings.md) explains acknowledgement revisions, stale responses, retries, and client boot theme selection. UI persistence does not grant access to global settings.

The Dropbox watcher waits for [storage recovery](../hosting/storage-recovery.md), polls local input, claims supported files, and ingests them into configured targets. Failed files and error sidecars remain available for investigation. [Calibre import](../hosting/calibre-import.md) is an administrator-triggered request flow rather than the Dropbox watcher.

External metadata and image requests stay in server handlers. The [metadata reference](reference/metadata.md) describes token availability, result mapping, and cover normalization. The [hosting guide](../hosting/README.md) connects the operational configuration.
