# Library access, server roles, and tag visibility rules

Delb has one shared library that the server owns. Server roles decide who can change the catalog. Per-user tag visibility rules decide which books an account can see. Reading data (status, dates, ratings, progress, reviews, notes, quotes, the TBR queue, the Wishlist, and Shelves) belongs only to the reader. The one exception is a reader who opts in to share reading state on the [tablet display](#tablet-display) (see the [tablet display reference](tablet-display.md#opt-in-settings)). The accepted design is [ADR 0005](../../adr/0005-single-library-roles-and-tag-visibility.md). See the [user guide](../../using/library-access.md) for procedures.

## Server roles

`users.role` holds one of four values.

| Capability                                                      | `owner` | `admin` | `editor` | `reader` |
| --------------------------------------------------------------- | ------- | ------- | -------- | -------- |
| Export visible books                                            | Yes     | Yes     | Yes      | Yes      |
| Read visible books and manage private reading data              | Yes     | Yes     | Yes      | Yes      |
| Add books, edit metadata and tags, replace files, merge, delete | Yes     | Yes     | Yes      | No       |
| Rearrange the library bookshelf (without tag rules)             | Yes     | Yes     | Yes      | No       |
| Create Goodreads, Calibre, or Dropbox catalog entries           | Yes     | Yes     | Yes¹     | No       |
| Manage accounts, roles, tag rules, and server settings          | Yes     | Yes     | No       | No       |
| Rename or merge catalog names, delete tags and genres           | Yes     | Yes     | No       | No       |
| Subject to tag visibility rules                                 | No      | No      | Yes      | Yes      |
| Role can be changed, account can be deleted                     | No      | Yes     | Yes      | Yes      |

¹ Calibre import runs from the Admin settings, so in practice an Admin starts it. The Dropbox importing user must be an Editor or Admin.

The first account becomes `owner` during bootstrap. Sign-up and `POST /api/auth/admin/create-user` create `reader` accounts unless an Admin chooses `admin`, `editor`, or `reader`. The legacy `user` value is rejected. Creator provenance (`books.created_by_user_id`, `books.added_by_user_id`) records who added a book and grants no privileges.

[`internal/library`](../../../internal/library/access.go) holds the checks. `RequireCatalogEditor` returns 403 for readers. `AssertBookEditor` returns 404 when the book is hidden from the account and 403 when the account cannot change the catalog. Handlers call these inside the transaction that writes, so a role change between the check and the write cannot slip through. Hiding a control in the UI is never the authorization.

## Tag visibility rules

`user_tag_rules(user_id, tag_id, mode, created_at)` stores one row per account and tag, with `mode` either `allow` or `block`. The `visible_books(user_id, book_id)` view applies the rules:

- An `owner` or `admin` account sees every book.
- Otherwise, a book is hidden if it has any tag with a `block` rule for the account.
- Otherwise, if the account has any `allow` rule, the book is visible only when it has at least one allowed tag.
- Otherwise, the book is visible.

Every query that lists, counts, loads, downloads, or writes books joins `visible_books` on `(user_id, book_id)`, or uses `library.VisibleBookFilter`. That covers the book list and detail, files and covers, search, the dashboard, entity indexes (authors, series, publishers, genres, tags), Shelves, the TBR queue, finish summaries, Goodreads matching, and every MCP tool. A hidden book returns 404, the same as a missing one.

Rule integrity:

- `user_tag_rules.tag_id` uses `ON DELETE RESTRICT`. `DELETE /api/tags/{id}` returns 409 while a rule uses the tag, and the cleanup that removes unused tags skips tags that rules use. This prevents a deleted allow tag from silently widening an account's view to the whole library.
- `POST /api/tags/{id}/merge` moves rules to the destination tag. When an account has both modes after the merge, `block` wins.
- Rules on `owner` and `admin` accounts are refused with 409. A demoted Admin's old rules, if any, start applying again.
- Wishes are stored per reader and are open to every role. A check or a wish never reveals a hidden book: Delb answers as if the library did not have it.
- TBR ranks are stored per reader. Hidden books are left out of every TBR response. Each renumbering ranks the visible queue first and moves hidden queued books after it, so a book that becomes visible again rejoins at the end.

## Library bookshelf

The shared Bookshelf view layout is stored in `bookshelf_layouts` with `scope_kind = 'library'` and `scope_id = 'main'`. Personal Shelves use `scope_kind = 'personal'` with the Shelf ID. Pictures use the same scope in `shelf_picture_assets`.

`GET /api/library/bookshelf` returns only the books that the account can see, and `canEdit` is true only for Editors and Admins without tag rules. `PUT /api/library/bookshelf` requires that same condition, because the layout must place every book in the library.

## Endpoints

| Endpoint                                       | Responsibility                                                    |
| ---------------------------------------------- | ----------------------------------------------------------------- |
| `GET /api/auth/get-session`                    | The signed-in account, including `role`                           |
| `POST /api/auth/admin/create-user`             | Create an account with `role` `admin`, `editor`, or `reader`      |
| `POST /api/auth/admin/set-role`                | Change a non-owner account's role                                 |
| `GET /api/settings/admin/users/{id}/tag-rules` | An account's `allowTags` and `blockTags` (Admin only)             |
| `PUT /api/settings/admin/users/{id}/tag-rules` | Replace an account's rules with `allowTagIds` and `blockTagIds`   |
| `POST /api/books/export`                       | Download visible ebook files or catalog data                      |
| `POST /api/books/merge`                        | Merge visible catalog entries into a primary book                 |
| `GET /api/library/bookshelf`                   | The visible library bookshelf, its revision, token, and `canEdit` |
| `PUT /api/library/bookshelf`                   | Save the library bookshelf (Editors and Admins without tag rules) |
| `/api/bookshelf-pictures/library/main`         | Library bookshelf pictures                                        |

`PUT .../tag-rules` returns 400 when a tag appears in both lists or does not exist, 403 for non-admins, 404 for an unknown account, and 409 for rules on an `owner` or `admin` account.

## Tablet Display

The Tablet Display endpoints let a signed-in account show its own reading data and the reading data of readers who opt in. They are the only endpoints that return one reader's status, progress, rating, and queue to another account. The opt-in is `tabletDisplay` in the reader's [account settings](settings.md#tablet-display), which only that reader can change. A server role grants no access here.

| Endpoint                                            | Responsibility                                                                                                                 |
| --------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| `GET /api/tablet/state`                             | The signed-in account first, and then each reader with `shareReading`: books being read, queue, and finished count             |
| `GET /api/tablet/covers?limit=&offset=`             | Visible books with cover colors, books with covers first                                                                       |
| `GET /api/tablet/books?q=&limit=&offset=&readerId=` | Visible books, by title or author, with one reader's data. Returns 403 unless that reader has `shareReading`                   |
| `PUT /api/tablet/readers/{userId}/books/{bookId}`   | Change status, progress, or rating. For another reader, returns 403 unless both `shareReading` and `allowRemoteUpdates` are on |

For another reader, every query joins `visible_books` twice, so a book appears or changes only when both accounts can see it. Any other book returns 404. Queue ranks are renumbered over those books, because a gap would reveal a hidden book. The `PUT` endpoint requires a trusted request origin, and it checks access and saves all its fields in one transaction. An empty `status` clears the status, and a null `rating` clears the rating; other null fields change nothing.

[`tablet.go`](../../../internal/books/tablet.go) holds the endpoints, and [`tablet_color.go`](../../../internal/books/tablet_color.go) reads cover colors from thumbnails and caches them in memory.

## Book exports

`POST /api/books/export` requires a session and a trusted request origin. Every signed-in role can export its visible books. The request takes either `bookIds` or `allVisible: true`, and a `format` of `zip`, `csv`, or `json`. Delb omits hidden books even when the caller supplies their IDs. Status, rating, and progress come from the caller's own reading data.

A ZIP contains managed ebook bytes and a `catalog.json` manifest that lists the exported filenames and any skipped files. Use `fileFormat` to limit the archive to `epub`, `pdf`, `mobi`, `azw3`, or `cbz`. The default is `all`. A ZIP request that exceeds 2 GiB of ebook files returns 413. The number of books has no limit. A request that has no visible books or no downloadable files for a ZIP returns 404.

## Catalog names

Authors, series, publishers, tags, and genres share one set of handlers in [`catalog.go`](../../../internal/books/catalog.go). All of them require the `admin` or `owner` role.

| Endpoint                                                       | Effect                                                                              |
| -------------------------------------------------------------- | ----------------------------------------------------------------------------------- |
| `PATCH /api/{authors,series,publishers,tags,genres}/{id}`      | Renames the entry. Returns 409 when another entry has the name, ignoring ASCII case |
| `POST /api/{authors,series,publishers,tags,genres}/{id}/merge` | Moves the books and saved filters to `targetId`, and deletes the source             |
| `DELETE /api/{tags,genres}/{id}`                               | Removes the entry from its books                                                    |

Renaming an author also rebuilds its sort name. When a book credits both authors of a merge, the destination takes the earlier of the two places. A rename or merge sets `updated_at` on each affected book and queues a file metadata update for it. As with bulk edits, files stay in their current folders; the next edit of the book's title or authors moves them.

### Similar names

[`similar_names.go`](../../../internal/books/similar_names.go) finds authors, series, and publishers that may be one entry with two names. Both endpoints require the `admin` or `owner` role.

| Endpoint                                         | Effect                                                                             |
| ------------------------------------------------ | ---------------------------------------------------------------------------------- |
| `GET /api/settings/admin/similar-names`          | Returns `groups`, each with a `kind` and its `names`, most books first             |
| `POST /api/settings/admin/similar-names/dismiss` | Records that `ids` of one `kind` differ. With `id`, records only the pairs with it |

Every two names in a group are alike, so an initial that fits two authors joins only one of them. If that pair is dismissed, the next load offers the other. The page merges with the merge endpoint above, once for each name that goes away.

`dismissed_similar_names` stores one row per pair, with the smaller ID first. A merge moves the source's pairs to the destination. Pairs whose names no longer exist are removed at the next dismissal.

## Book merges

`POST /api/books/merge` takes a `primaryBookId` and a nonempty `secondaryBookIds` array. Delb checks the session, request origin, and edit access to every entry. It deduplicates secondary IDs and returns 400 for a self-merge.

The response includes `primaryBookId`, `mergedBookIds`, `filesAdded`, and `readingRecordsMoved` in `data`. The reading record count includes rows moved for every reader and excludes temporary links. Existing temporary links follow the merged entry and still require visibility for the link creator. Delb queues metadata sync when the resulting book has an EPUB.

## Temporary links

A temporary link gives anyone who has it read-only access to one book, with no session. `book_share_links` stores one row per link: `id`, `token_hash`, `book_id`, `created_by_user_id`, `created_at`, `expires_at`, and `revoked_at`, with times in Unix seconds. The raw token is 32 random bytes in unpadded base64url. Only its SHA-256 hash is stored, so the create response is the only place that the full URL appears.

A link is live when `revoked_at` is null, `expires_at` is in the future, and its creator can still see the book through `visible_books`. A link therefore never grants more than its creator can see. Any change that hides the book from its creator, such as a new block rule or a demotion from Admin to an account with rules, ends it. Deleting the book or the creator's account deletes the row.

[`resolveShareToken`](../../../internal/books/share_links.go) is the only gate for the public endpoints. It returns the same 404 for an unknown, expired, revoked, or otherwise dead token. Public responses set `Cache-Control: private, no-store` and `Referrer-Policy: no-referrer`, and the access log writes `[REDACTED]` in place of the token. They contain catalog facts only: no reading data, no edit capabilities, and no internal IDs except file IDs.

| Endpoint                                           | Responsibility                                                                                                                     |
| -------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| `POST /api/books/{id}/share-links`                 | Create a link with `expiresInMinutes` from 1 to 1440. Returns `data` with `id`, `url` (`/s/<token>`), `createdAt`, and `expiresAt` |
| `GET /api/books/{id}/share-links`                  | Live links on the book: the caller's own, or every link for an Owner or Admin. Never includes tokens                               |
| `DELETE /api/books/{id}/share-links/{linkId}`      | Revoke a link. The creator, an Owner, or an Admin may revoke it, and repeating the request changes nothing                         |
| `GET /api/shared/{token}`                          | The book's title, authors, series, publisher, published date, pages, language, description, files, and expiry                      |
| `GET /api/shared/{token}/cover?variant=`           | The cover, as `thumb` or `source`                                                                                                  |
| `GET /api/shared/{token}/download?fileId=&format=` | One book file, chosen the same way as `GET /api/books/{id}/download`                                                               |

Any account that can see the book can create a link. The session endpoints return 404 when the book is hidden from the caller, and `DELETE` returns 403 when the caller is neither the creator nor an administrator. The public endpoints accept only `GET`. The web app serves the read-only book page at `/s/{token}` and the reader at `/s/{token}/read`. The reader neither loads nor saves a reading position for a temporary link.

## Imports

- **Dropbox** records the configured importing user (or the Owner) as the creator. That user must be an Editor or Admin. A retained claim keeps its importing user across restarts; legacy claim records that also list `collectionIds` still load.
- **Calibre** creates and rescans entries in the library. Rescans update the source-linked entry in place.
- **Goodreads** matches rows against the books that the importer can see. Only Editors and Admins can create missing entries or link Goodreads IDs to existing entries; Readers can apply reading data to matched books.

## Upgrade from collections

The pre-1.0 migration `0022_single_library` collapsed every collection into the library. Servers upgrading from collections must run a release that includes it before running a release that starts from the `0000_initial.sql` baseline. See [Upgrade to a single library](../../hosting/single-library-upgrade.md) for the exact mapping. [ADR 0004](../../adr/0004-exclusive-collections-and-shared-default.md) describes the earlier collection model and is superseded.
