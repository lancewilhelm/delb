# Kindle delivery and Kindle view

Send to Kindle attaches the selected EPUB or PDF to an email for a single `@kindle.com` address. The read-only catalog checks apply to every send. Delb reports when the mail server accepts the message. Amazon handles document conversion and device delivery.

Two senders implement `kindle.Sender` in `internal/kindle`. Each one reports its `From` address, takes a `kindle.Delivery`, which is one file for one recipient, and refuses a recipient that `kindle.ValidAddress` rejects. Both build the message with the same MIME writer. Both are server-wide, so every reader's deliveries come from the same address.

| Sender      | Configuration                                              | Attachment limit  |
| ----------- | ---------------------------------------------------------- | ----------------- |
| Gmail OAuth | **Settings → Admin → Kindle → Gmail OAuth**                | 23 MiB            |
| SMTP        | **Settings → Admin → Kindle → SMTP** or server environment | 17 MiB by default |

`kindleSender` in `internal/books/kindle_gmail.go` chooses one sender for each delivery. A relay saved in Delb takes precedence over a relay from the environment. The delivery preference selects SMTP when an admin saves it or switches to it. Without an SMTP preference, connected Gmail takes priority. If the preferred sender is absent, Delb uses the other configured sender. There is no automatic retry through another sender after a delivery fails. When neither sender is available, a send returns 503.

| Endpoint                                                               | Behavior                                                                                                                                                                                                                                      |
| ---------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET /api/kindle`                                                      | For any signed-in account: `available`, `sender` (`gmail`, `smtp`, or empty), `senderAddress` to approve in Amazon, and `maxAttachmentBytes`. The last two are empty or zero when there is no sender.                                         |
| `GET /api/settings/admin/kindle-gmail`                                 | Admins only. Whether the server can store Gmail credentials, the connection status, address, client ID, the redirect URI to register, and `smtpConfigured`.                                                                                   |
| `POST /api/settings/admin/kindle-gmail`                                | Admins only. Accepts a JSON object with `address`, `clientId`, and `clientSecret`, and returns Google's consent `url`. An empty `clientSecret` reuses the saved secret. Changing the Gmail address or client ID requires disconnecting first. |
| `GET /api/settings/admin/kindle-gmail/callback`                        | Admins only. Receives Google's redirect, finishes the connection, and redirects to `/settings/admin/kindle?gmail=` with `connected`, `denied`, `scope`, `expired`, or `failed`.                                                               |
| `DELETE /api/settings/admin/kindle-gmail`                              | Admins only. Revokes the server's grant at Google when it can, deletes the stored credentials, and returns `revoked`.                                                                                                                         |
| `GET /api/settings/admin/kindle-smtp`                                  | Admins only. Returns saved relay fields including password status, any environment relay address, and the active sender.                                                                                                                      |
| `PUT /api/settings/admin/kindle-smtp`                                  | Admins only. Saves a relay and selects SMTP. A blank password reuses the saved one for the same host, port, and username.                                                                                                                     |
| `DELETE /api/settings/admin/kindle-smtp`                               | Admins only. Removes relay settings saved in Delb. The SMTP relay from the environment remains available.                                                                                                                                     |
| `PUT /api/settings/admin/kindle-smtp/preference`                       | Admins only. Accepts `{"preferSMTP": true}` to prefer SMTP or `{"preferSMTP": false}` to prefer Gmail OAuth.                                                                                                                                  |
| `POST /api/books/{id}/send-to-kindle`                                  | Accepts a JSON object with `fileId` and an optional `email`. Uses the account's saved address when the email is empty.                                                                                                                        |
| `POST /kindle/books/{id}/send`                                         | Runs the same delivery operation from an HTML form.                                                                                                                                                                                           |
| `GET /kindle/sign-in`, `POST /kindle/sign-in`, `POST /kindle/sign-out` | Use the same account credentials, session cookie, origin checks, and sign-in rate limit as the app.                                                                                                                                           |

`httpapi.RequireAdminFunc` guards the admin routes. It returns 401 to a guest and 403 to a Reader or Editor before the handler runs, so the callback never finishes a connection for a session that isn't an Admin's or the Owner's, even with a valid `state`.

## SMTP delivery

`kindle.SMTPSettings` stores the relay and delivery preference in one `global_secrets` row under `kindleSMTP`. It encrypts the password with `internal/secretbox` using a key derived from `BETTER_AUTH_SECRET`. Admin responses show whether a password is saved. If the key changes, an admin can replace the saved password. All SMTP connections verify the server certificate and require TLS before credentials or messages are sent.

## Gmail delivery

An admin connects the server's Gmail account with an OAuth client that they create in their own Google Cloud project, because a self-hosted server can't ship a Google-verified app. `kindle.Gmail` in `internal/kindle/gmail.go` runs the connection and the sender. Its methods take no user ID. `Start` and `Finish` take a `kindle.Admin`, which is the admin's user and session IDs.

Delb limits the connection to sending at each layer:

- **Request.** The consent URL asks for `https://www.googleapis.com/auth/gmail.send` alone. It sets `access_type=offline` and `prompt=consent` to receive a refresh token, and it doesn't set `include_granted_scopes`.
- **Grant.** Delb parses the `scope` field of every token response, from the code exchange and from each refresh. When the set of scopes is not exactly `gmail.send`, Delb refuses the tokens and revokes that grant at Google. After an exchange, it stores nothing. After a refresh, it deletes the stored connection and doesn't send.
- **Code.** Only the Kindle delivery operation calls the Gmail sender. The sender accepts a `kindle.Delivery`, not an arbitrary message, and refuses any recipient outside `@kindle.com`.

The consent request uses PKCE with `S256`. Its `state` is random, works once, expires after ten minutes, and belongs to the admin's session. The redirect URI is `BETTER_AUTH_URL`'s origin, or the request's origin when it is unset, followed by `/api/settings/admin/kindle-gmail/callback`.

The `kindle_gmail_sender` table holds at most one row, because its `id` must be 1. The row has the sender address, client ID, encrypted client secret, encrypted refresh token, granted scope, `connected_by`, and timestamps. `connected_by` points to the admin who connected the account. Its foreign key sets it to NULL when that account is deleted, so the server keeps its connection. `internal/secretbox` encrypts each credential with AES-256-GCM under a key derived from `BETTER_AUTH_SECRET`, with `kindle-gmail/client_secret` or `kindle-gmail/refresh_token` as additional data. The server caches one access token in memory. No API response contains the client secret or a token.

Migration `0004_kindle_gmail_sender` dropped the per-reader `kindle_gmail_connections` table from `0002`. A migration can't revoke those grants at Google, so the user guide tells readers who had connected Gmail to remove Delb on Google's third-party connections page.

The Gmail sender uploads the message to `users.messages.send` with `uploadType=media` and `Content-Type: message/rfc822`, and it sets the exact `Content-Length`. The message `From` is the address that the admin entered. Gmail sends from the signed-in account, so the admin guidance says to enter that account's address. The limit is 23 MiB because personal Gmail accounts can send 25 MB of attachments and the API accepts messages up to 35 MB. A base64 message for a 23 MiB file is about 33 MB. Personal accounts can also send about 500 messages a day, and every reader's sends count against that one account.

Gmail answers that need an admin to act map to API errors that tell the reader to ask an admin. A refresh that Google rejects with `invalid_grant`, or a send that returns 401 or 403, means that an admin must reconnect. A refresh with a changed scope removes the connection. A 400 says that Gmail refused the book. Each server process allows two concurrent Gmail sends and limits sustained attempts to ten per minute.

`DELB_TEST_GOOGLE_URL` sends the auth, token, revoke, and send requests to the same paths under another origin. Tests use `internal/kindle/googletest`, and the `kindle-gmail.mjs` verify-delb journey runs its own fake.

## Kindle view

The Kindle view at `/kindle` is a server-rendered version of Delb's main pages for E Ink browsers. Go renders each page from `internal/books/kindle/`: one shared layout and one template per page. Every page works with JavaScript disabled. Guests go to `/kindle/sign-in`.

| Page                                              | Content                                                                                                                                      |
| ------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET /kindle`                                     | Home: the library's book, author, and series counts, then Currently reading with progress, Up next, and Recently added.                      |
| `GET /kindle/books`                               | Covers in pages of 12. `q` searches titles and authors. `sort` is `added` (the default, newest first) or `title`. `page` selects the page.   |
| `GET /kindle/books/{id}`                          | The book's cover, series, title, authors, My reading, description as plain text, genres, tags, edition facts, downloads, and Send to Kindle. |
| `POST /kindle/books/{id}/status`                  | Sets the reader's status from the form field `status`, or clears it when the field is empty.                                                 |
| `POST /kindle/books/{id}/rating`                  | Sets the reader's rating from the form field `rating`, in half stars from 1 to 10. `0` clears it.                                            |
| `GET /kindle/to-be-read`                          | The reader's TBR queue in rank order, in pages of 12.                                                                                        |
| `GET /kindle/shelves`, `GET /kindle/shelves/{id}` | The reader's Shelves with up to four covers each, and one Shelf's books in pages of 12. Another reader's Shelf returns 404.                  |
| `GET /kindle/full-app`                            | Sets the `delb-full-app` cookie and redirects to `/`.                                                                                        |

Home, like the dashboard, leaves books that the reader hid from the dashboard out of its lists. The status form calls the same status transition as `POST /api/books/{id}/status`, so reading dates and the TBR queue change the same way. The rating form and `POST /api/books/{id}/rating` share one write. After a form, the book page shows a confirmation.

Covers load from `GET /api/books/{id}/cover` in the thumbnail size. The pages allow images and form posts only to the same origin, and they load no scripts or web fonts. Text uses Geist when the device has it and a system sans-serif otherwise.

## Kindle reading and catalog pages

These routes extend the Kindle view. They use the same layout, session check, and origin check as its other pages and forms.

| Route                                                                                     | Behavior                                                                                                                                                                           |
| ----------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `POST /kindle/books/{id}/progress`                                                        | Logs progress from `value`, `unit` (`page` or `percent`), and `date` (`YYYY-MM-DD`, today when empty). It checks the value like the app's form, then calls `RecordManualProgress`. |
| `POST /kindle/books/{id}/review`                                                          | Saves `text` and the `spoilers` checkbox through the same write as `PUT /api/books/{id}/review`. Empty text clears the review.                                                     |
| `POST /kindle/books/{id}/notes`                                                           | Adds a note from `text` and an optional `page`. A page is stored as `p. 41 — ` in front of the text, as the app's note form does.                                                  |
| `POST /kindle/books/{id}/notes/{noteId}`, `POST /kindle/books/{id}/notes/{noteId}/delete` | Replaces a note's `text` or deletes the note through the same writes as `PUT` and `DELETE /api/books/{id}/notes/{noteId}`. Another reader's note returns 404.                      |
| `GET /kindle/more`                                                                        | Links to the five catalog views, like the full app's **More** menu.                                                                                                                |
| `GET /kindle/{authors,series,publishers,genres,tags}`                                     | Terms in pages of 12 as cover cards with book counts. `q` filters by name. The list and counts come from the query behind `GET /api/{kind}`.                                       |
| `GET /kindle/{authors,series,publishers,genres,tags}/{id}`                                | The term's books, newest first. A series lists its books by series position. A term with no visible books returns 404.                                                             |

The book page shows the reader's latest progress, the Log your page form, up to 50 history entries, the review, and the reader's notes. Reviews and notes are plain text that the templates escape. The forms change CRLF line breaks to LF, so text saved from the Kindle matches text saved from the app. Each form redirects to its section of the book page. The review and note editors are `<details>` elements, so they open without JavaScript.

The catalog views use `visible_books` for the lists, the counts, and the term pages. A term whose books are all hidden from the reader does not appear. The top navigation adds **More** as a fifth item, which matches the full app's layout on narrow screens.

## Kindle detection

The root URL opens the Vue app. Its inline boot script sets `data-kindle` when the browser reports a Kindle e-reader token. This includes the `Kindle Build/` signature used by some e-readers that also identify as Silk. On identified Kindles, the app skips decorative dashboard motion and opens search with a solid background. In every browser, layout heights use `--viewport-height` from [`main.css`](../../../app/assets/css/main.css), which is `100dvh` where dynamic viewport units are available and `100vh` elsewhere.

The server applies the same rule (`internal/kindle/browser.go`). A `GET` from an identified Kindle e-reader to `/`, `/login`, `/books`, `/books/{id}`, `/to-be-read`, `/shelves`, or `/shelves/{id}` redirects to the matching Kindle view page, unless the request carries the `delb-full-app` cookie. Any Kindle view page clears that cookie, so the view that the reader opened last stays the default. The full app's loading screen links to `/kindle` on identified Kindles. Readers using firmware with a generic user agent can enter `/kindle` directly.

Catalog queries and delivery join `visible_books` for the signed-in reader. A delivery also verifies that the requested file belongs to the selected book. POST requests enforce the same trusted-origin rules as sign-in. The SMTP relay has a 60-second timeout, accepts two concurrent sends, and limits sustained send attempts to ten per minute per server process. Delb does not retry sending or store a delivery queue.

See the [hosting configuration](../../hosting/README.md#send-to-kindle) and [reader setup](../../using/reading.md#send-a-book-to-kindle).
