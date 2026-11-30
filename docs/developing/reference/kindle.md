# Kindle delivery and browser view

Send to Kindle attaches the selected EPUB or PDF to an email for a single `@kindle.com` address. The read-only catalog checks apply to every send. The sender streams the file through a TLS-protected SMTP relay and reports when the relay accepts the message. Amazon handles document conversion and device delivery.

| Endpoint                                                               | Behavior                                                                                                               |
| ---------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| `GET /api/kindle`                                                      | Reports the configured attachment limit in bytes to a signed-in reader. Zero means that SMTP delivery is disabled.     |
| `POST /api/books/{id}/send-to-kindle`                                  | Accepts a JSON object with `fileId` and an optional `email`. Uses the account's saved address when the email is empty. |
| `GET /kindle`                                                          | Lists visible books in pages of 24 and searches titles and authors.                                                    |
| `GET /kindle/books/{id}`                                               | Shows the book's title, authors, files, and the send form when delivery is available.                                  |
| `POST /kindle/books/{id}/send`                                         | Runs the same delivery operation from an HTML form.                                                                    |
| `GET /kindle/sign-in`, `POST /kindle/sign-in`, `POST /kindle/sign-out` | Use the same account credentials, session cookie, origin checks, and sign-in rate limit as the app.                    |

The root URL opens the Vue app. Its inline boot script sets `data-kindle` when the browser reports a Kindle e-reader token. This includes the `Kindle Build/` signature used by some e-readers that also identify as Silk. The app uses a viewport fallback where dynamic viewport units are unavailable, skips decorative dashboard motion, and opens search with a solid background on identified Kindles.

The basic Kindle view at `/kindle` renders in Go and works with standard forms and links. The full app's loading screen links to it on identified Kindles. Readers using firmware with a generic user agent can enter `/kindle` directly.

Catalog queries and delivery join `visible_books` for the signed-in reader. A delivery also verifies that the requested file belongs to the selected book. POST requests enforce the same trusted-origin rules as sign-in. The relay has a 60-second timeout, accepts two concurrent sends, and limits sustained send attempts to ten per minute per server process. Delb does not retry sending or store a delivery queue.

See the [hosting configuration](../../hosting/README.md#send-to-kindle) and [reader setup](../../using/reading.md#send-a-book-to-kindle).
