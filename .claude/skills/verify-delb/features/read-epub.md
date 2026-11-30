# Read an EPUB

A reader opens a book's EPUB in Delb's reader, turns pages with buttons or arrow keys, jumps through the table of contents, adjusts reader settings, and returns to the details page. Delb saves the reading position and progress for that reader.

## Sub-features

- `read-open`: **Read book** on the details page opens `/books/<id>/read`.
- `read-turn`: **Next page** and **Previous page**, and the right and left arrow keys, turn pages.
- `read-toc`: **Table of contents** lists both chapters, and choosing one jumps to it.
- `read-settings`: **Reader settings** changes **Font size** and **Line height**.
- `read-position`: leaving and reopening the reader restores the saved position.
- `read-exit`: **Back to book** or Escape returns to the details page.

## How to get to it (user POV)

- Open a book with an EPUB file and select **Read book** (`aria-label="Read book"`), or **Read** in the details masthead.
- From the dashboard's Reading view, select **Read** on a book in progress.

## Driving it with cdp.mjs

Preconditions:

- A signed-in account and an uploaded `ordinary.epub`. Upload it through the API as setup (see `review/http-smoke.mjs`), or run the upload steps from `add-books.md`.

- **Open.** On `/books/<id>`, `ui.click(byLabel('Read book'))`. Wait for `location.pathname.endsWith('/read')` and for the reader iframe to contain `Chapter 1`. Read it with `[...document.querySelectorAll('iframe')].some(f => f.contentDocument?.body?.innerText.includes('Chapter 1'))`.
- **Turn.** `ui.click(byLabel('Next page'))` or `ui.press('ArrowRight')`. The visible paragraph changes. Record `GET /api/books/<id>/reading-position` before and after the turn.
- **TOC.** `ui.click(byLabel('Table of contents'))`, then click the `Chapter 2` entry. The iframe shows `Chapter 2`. Close it with `byLabel('Close table of contents')`.
- **Settings.** `ui.click(byLabel('Reader settings'))`, then change `byLabel('Font size')`. The iframe's computed font size changes, and it persists after a reload.
- **Position.** Leave with `byLabel('Back to book')`, open the reader again, and wait until the iframe shows the same chapter. `GET /api/books/<id>/reading-position` matches.
- **Proof.** `proof()` at the first page, after the turn, after the TOC jump, and after reopening the reader.

## Gotchas

- The book renders in an `epubjs` iframe. Text checks must read `iframe.contentDocument`, not `document.body`. The iframe is same-origin, so you can read it.
- Location generation is asynchronous. A page turn right after opening can happen before the locations are ready, so wait for the first chapter text before you turn.
- Escape first closes an open TOC or settings panel. Only a second Escape leaves the reader.
- The demo EPUB has only two short chapters. A small viewport gives more pages to turn through.
- PDF reading has its own recipe in `review/pdf-reader-browser.mjs`.
