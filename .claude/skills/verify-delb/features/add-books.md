# Add books

Owners, Admins, and Editors add books to the shared library from the **Add book** dialog in the header. They can upload ebook files, enter a book manually, or import a record from a metadata provider. Delb stores uploaded files in its managed library and asks for review when a book might be a duplicate.

## Sub-features

- `add-upload`: Upload files accepts EPUB, PDF, MOBI, and AZW3 files, extracts metadata, and stores the file.
- `add-manual`: Manual entry opens a blank editor and creates a book with **Create**.
- `add-metadata`: By metadata looks up an ISBN or title and adds the top result or a chosen one.
- `add-duplicate`: an upload or entry that resembles an existing book opens a duplicate review.
- `add-role`: Readers do not see **Add book**, and the API rejects their requests.

## How to get to it (user POV)

- Select the **Add book** icon in the header (`aria-label="Add book"`), then choose **Upload files**, **By metadata**, or **Manual entry**.
- Drop files onto the upload area, or click it to browse.

## Driving it with cdp.mjs

Preconditions:

- A signed-in owner or Editor. A fresh run has none, so register first.
- `<worktree>/review/demo/ordinary.epub` exists. Get the path from `worktree` exported by `cdp.mjs`.

- **Open dialog.** `ui.click(byLabel('Add book'))`, then `ui.until(byText('span', 'Upload files'))`.
- **Upload.** `ui.click(byText('span', 'Upload files'))`, `ui.setFiles(q('input[type="file"]'), [epubPath])`, then wait for `byText('div', 'ordinary.epub')` under **Pending uploads**. Click `byText('button', 'Upload')`. The dialog closes when every file succeeds.
- **Upload side effects.** `ui.api('/api/books')` lists `Synthetic ordinary book`. An in-page `fetch('/api/books/<id>/download')` returns `application/epub+zip` with the same bytes as the source. Exactly one `.epub` exists under `<worktree>/library/Synthetic Author/`.
- **Manual entry.** Click `byText('span', 'Manual entry')`, open the blank editor, fill the title and author, and click `byText('button', 'Create')`. Confirm the result with `GET /api/books`.
- **Duplicate.** Upload `ordinary.epub` a second time. The dialog shows `Possible duplicate detected. Review required.` and offers **Upload anyway**.
- **Proof.** `proof()` with the pending upload, after the dialog closes, and on `/books/<id>`. `register-and-upload.mjs` does all of this for `add-upload`.

## Gotchas

- `add-metadata` cannot pass in a verification run. Chrome and the demo block outbound requests, so Google Books and Hardcover are unreachable. Report it as not verifiable here. Do not stub Delb's own metadata endpoint.
- The file input is hidden (`class="hidden"`). Use `setFiles` on it; do not click it, because that opens a native file picker that headless Chrome cannot use.
- An upload that fails stays in the dialog with an error message instead of closing. Wait for the dialog to close _and_ check the API; neither check alone is enough.
- The manual editor's submit button reads **Create**, although the dialog's text says "save".
