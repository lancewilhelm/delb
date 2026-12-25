# OPDS catalog and e-reader connections

Delb serves an authenticated OPDS 1.2 catalog at `/opds`. Clients use HTTP Basic authentication with a username and password created for one e-reader connection. Each request resolves the owning account. The `visible_books` view applies that account's tag visibility rules to book listings, counts, search, covers, and downloads. Shelf and TBR responses use the connection owner's records.

[OPDS 1.2 specification](https://specs.opds.io/opds-1.2) · [Connect an e-reader](../../using/connect-an-ereader.md) · [Library access](library-access.md)

## Catalog routes

All routes support `GET` and `HEAD`. An unauthorized request returns `401` with `WWW-Authenticate: Basic realm="Delb OPDS", charset="UTF-8"`. Failed Basic authentication attempts are throttled per [client address](auth.md#client-address). During the throttle window, Delb includes `Retry-After` in the challenge response. Responses use `Cache-Control: private, no-store`.

| Route                                    | Response                                                                             |
| ---------------------------------------- | ------------------------------------------------------------------------------------ |
| `/opds`                                  | Root navigation, including the search description and links to each catalog section. |
| `/opds/opensearch.xml`                   | OpenSearch description with an absolute template for `/opds/search?q={searchTerms}`. |
| `/opds/books`                            | Acquisition feed ordered by title.                                                   |
| `/opds/recent`                           | Acquisition feed ordered by catalog creation date, newest first.                     |
| `/opds/search?q=...`                     | Matches against title, author, series, publisher, tag, genre, and ISBN.              |
| `/opds/authors` and `/opds/authors/{id}` | Author index with counts and the corresponding acquisition feeds.                    |
| `/opds/series` and `/opds/series/{id}`   | Series index with counts and acquisition feeds ordered by series index, then title.  |
| `/opds/shelves` and `/opds/shelves/{id}` | The reader's Shelves and their acquisition feeds.                                    |
| `/opds/tbr`                              | The reader's To Be Read queue in rank order.                                         |
| `/opds/tags` and `/opds/tags/{id}`       | Tag index with counts and the corresponding acquisition feeds.                       |
| `/opds/genres` and `/opds/genres/{id}`   | Genre index with counts and the corresponding acquisition feeds.                     |
| `/opds/books/{id}/cover`                 | Stored cover image. Add `?variant=thumb` for the thumbnail.                          |
| `/opds/books/{id}/download/{fileId}`     | Stored ebook with its format-specific media type and attachment filename.            |

Acquisition feeds have up to 50 entries per page and support the `page` parameter, starting at 1. Paging links preserve the search term. Each entry links to every attached EPUB, PDF, MOBI, AZW3, or CBZ file. Feeds and counts include visible books with at least one supported ebook file. Direct requests for hidden books and other accounts' Shelves return `404`.

## Connection management

Signed-in users manage their own connections through `/api/reader-connections`. POST and DELETE require a valid request origin. The API rejects impersonated sessions.

| Method   | Request               | Response                                                                      |
| -------- | --------------------- | ----------------------------------------------------------------------------- |
| `GET`    |                       | `200` with a list of `id`, `name`, `username`, `createdAt`, and `lastUsedAt`. |
| `POST`   | `{ name, username? }` | `201` with `id`, `name`, `username`, `password`, and `createdAt`.             |
| `DELETE` | `{ id }`              | `200` with `{ "success": true }`. Revocation applies to the caller's devices. |

Names are trimmed and limited to 80 characters. Usernames contain 3–64 characters from `a-z`, `0-9`, `.`, `_`, and `-`. Delb generates a username when the field is omitted. An already registered username returns `409`.

Delb returns the generated password in the creation response and stores its SHA-256 digest. It also stores the SHA-256 digest of the lowercase hexadecimal MD5 value used as a key by KOReader. The server records the first successful use and updates the timestamp at most once per five minutes. Revoking a connection or deleting its account removes the credential.

[Connection store](../../../internal/ereader) · [OPDS server](../../../internal/opds)
