# Add books

Owners, Admins, and Editors add books to the shared library from the **Add books** window. They can upload ebook files, search a metadata provider, scan ISBNs, or enter a book manually. Delb asks for review when a book might be a duplicate.

## Sub-features

- `add-upload`: files upload as soon as they are chosen, and **Undo** deletes the new book.
- `add-search`: Search finds provider records and adds the chosen one.
- `add-scan`: Scan marks a known book as a physical copy, or adds an unknown one.
- `add-check`: **Do we have it?** on the Scan tab answers without saving. The newest scan is a card, and earlier ones are rows.
- `add-wishlist`: **Want it** saves to the reader's private wishlist, at `/wishlist`.
- `add-manual`: Manual adds a book in the window. **More fields** opens the full editor.
- `add-duplicate`: a book that resembles an existing one waits for **Review**.
- `add-role`: Readers do not see **Add book**. Their Wishlist opens the scanner with checks only, and the API rejects their requests.

## How to get to it (user POV)

- Select the **Add book** icon in the header (`aria-label="Add book"`), then **Upload**, **Search**, **Scan**, or **Manual**.
- Drop files onto the upload area, or click it to browse.

## Driving it with cdp.mjs

Preconditions:

- A signed-in owner or Editor. A fresh run has none, so register first.
- `<worktree>/review/demo/ordinary.epub` exists. Get the path from `worktree` exported by `cdp.mjs`.

- **Open the window.** `ui.click(byLabel('Add book'))`, then `ui.until(byText('h2', 'Add books'))`. It opens on Upload.
- **Upload.** `ui.setFiles(q('input[type="file"]'), [epubPath])`, then wait for `byLabel('Undo Synthetic ordinary book')`.
- **Upload side effects.** `ui.api('/api/books')` lists `Synthetic ordinary book`. An in-page `fetch('/api/books/<id>/download')` returns `application/epub+zip` with the same bytes as the source. Exactly one `.epub` exists under `<worktree>/library/Synthetic Author/`.
- **Duplicate.** Upload `ordinary.epub` a second time. Its row offers **Review**, then **Same book, replace file**, **Different book**, and **Skip**.
- **Manual.** Click `byText('button', 'Manual')`, fill the title and author, and click `byText('button', 'Add book')`.
- **Scan.** Add a book with an ISBN first, then scan that ISBN. Send each digit and a final `\r` as key events, as a handheld scanner does.
- **Camera.** Only phones show **Start camera**. `camera-scan.mjs` plays generated barcodes as the camera. It cannot show how iOS handles permission, focus, or a paused app.
- **Wishlist.** `wishlist.mjs` checks known ISBNs, drops the network with `Network.emulateNetworkConditions`, and signs in a Reader.
- **Proof.** `add-books.mjs` does all of this on a desktop and a phone. `register-and-upload.mjs` checks the stored file.

## Gotchas

- `add-search` and scans of unknown ISBNs ask a real provider from the Go server. Do not run them in a journey. Report them as not verified here, or test the handlers with Go tests, which use a fake provider.
- The file input is hidden (`class="hidden"`). Use `setFiles` on it; do not click it, because that opens a native file picker that headless Chrome cannot use.
- Hidden tabs stay in the page. The same book can have an **Undo** in two tabs, so match visible elements only.
- `ui.press('Enter')` does not submit a form, because it sends no text.
