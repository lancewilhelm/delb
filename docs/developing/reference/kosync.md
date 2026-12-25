# KOReader Progress Sync

Delb serves the KOReader Progress Sync protocol (KOSync) under `/api/kosync`. Clients authenticate with `x-auth-user` and `x-auth-key`. The key is the lowercase hexadecimal MD5 of the e-reader connection password. Delb hashes that key with SHA-256 and compares it with the digest from the connection. Requests use the connection's owning account and require only those headers. Failed credential checks are rate-limited per [client address](auth.md#client-address). Missing, invalid, and revoked credentials return `401` with `{"message":"Unauthorized"}`.

[Connect an e-reader](../../using/connect-an-ereader.md) · [Connection management](opds.md#connection-management) · [Upstream protocol](https://github.com/koreader/koreader-sync-server)

## Routes

| Method and path                             | Result                                                                                                       |
| ------------------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| `POST /api/kosync/users/create`             | `403` with instructions to create a connection in Delb.                                                      |
| `GET /api/kosync/users/auth`                | `200` with `{"authorized":"OK"}` for an active connection.                                                   |
| `PUT /api/kosync/syncs/progress`            | Accepts `document`, `progress`, `percentage`, `device`, and `device_id`. Returns `document` and `timestamp`. |
| `GET /api/kosync/syncs/progress/{document}` | `200` with the five progress fields plus `timestamp`, or `{}` when progress is unavailable.                  |

`document` is a 32-character lowercase hexadecimal MD5 digest. `progress` is a string containing a KOReader XPointer or page number. `percentage` is a number from 0 to 1. The device fields default to empty strings. Both progress routes return timestamps as integer Unix seconds.

## Document matching

Delb checks files for books in the account's `visible_books` view. It compares the document digest with the KOReader partial MD5 of each file. The checksum samples up to 1024 bytes at offsets 0, 1024, 4096, and successive powers of four through 1 GiB. Delb caches the digest in `book_file_koreader_hashes` and recalculates it when the file size or nanosecond modification time changes.

If no files match by partial MD5, Delb checks the MD5 of the download filename and the managed file's basename. A digest that matches multiple visible books at the same precedence remains unlinked.

## Progress and visibility

`kosync_progress` stores the latest update per account and document. Unmatched documents can sync across KOReader devices. If the stored record refers to a book that is now hidden, GET returns `{}` and PUT leaves the hidden record in place.

For a visible match, PUT records the percentage in the reader's Delb progress history when it changes. Delb starts the book when the percentage is positive and its status is **No status** or **To be read**. GET returns newer progress from Delb's history with `device: "Delb"`, `device_id: "delb-web"`, and an empty `progress` string. At equal timestamps, GET uses the stored KOReader update. A percentage from Delb has no KOReader location.

Merging a book moves its progress associations to the retained entry. Deleting a book clears the association and preserves the reader's latest KOReader update for that document. Deleting an account removes its KOSync progress.

[Reading status and progress](reading-status-progress.md) · [Library access](library-access.md) · [KOSync server](../../../internal/kosync)
