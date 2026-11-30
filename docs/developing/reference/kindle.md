# Kindle delivery and Kindle view

Send to Kindle attaches the selected EPUB or PDF to an email for a single `@kindle.com` address. The read-only catalog checks apply to every send. The sender streams the file through a TLS-protected SMTP relay and reports when the relay accepts the message. Amazon handles document conversion and device delivery.

| Endpoint                                                               | Behavior                                                                                                               |
| ---------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| `GET /api/kindle`                                                      | Reports the configured attachment limit in bytes to a signed-in reader. Zero means that SMTP delivery is disabled.     |
| `POST /api/books/{id}/send-to-kindle`                                  | Accepts a JSON object with `fileId` and an optional `email`. Uses the account's saved address when the email is empty. |
| `POST /kindle/books/{id}/send`                                         | Runs the same delivery operation from an HTML form.                                                                    |
| `GET /kindle/sign-in`, `POST /kindle/sign-in`, `POST /kindle/sign-out` | Use the same account credentials, session cookie, origin checks, and sign-in rate limit as the app.                    |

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

The root URL opens the Vue app. Its inline boot script sets `data-kindle` when the browser reports a Kindle e-reader token. This includes the `Kindle Build/` signature used by some e-readers that also identify as Silk. The app uses a viewport fallback where dynamic viewport units are unavailable, skips decorative dashboard motion, and opens search with a solid background on identified Kindles.

The server applies the same rule (`internal/kindle/browser.go`). A `GET` from an identified Kindle e-reader to `/`, `/login`, `/books`, `/books/{id}`, `/to-be-read`, `/shelves`, or `/shelves/{id}` redirects to the matching Kindle view page, unless the request carries the `delb-full-app` cookie. Any Kindle view page clears that cookie, so the view that the reader opened last stays the default. The full app's loading screen links to `/kindle` on identified Kindles. Readers using firmware with a generic user agent can enter `/kindle` directly.

Catalog queries and delivery join `visible_books` for the signed-in reader. A delivery also verifies that the requested file belongs to the selected book. POST requests enforce the same trusted-origin rules as sign-in. The relay has a 60-second timeout, accepts two concurrent sends, and limits sustained send attempts to ten per minute per server process. Delb does not retry sending or store a delivery queue.

See the [hosting configuration](../../hosting/README.md#send-to-kindle) and [reader setup](../../using/reading.md#send-a-book-to-kindle).
