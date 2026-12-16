# Read a PDF

A reader opens a book's PDF in Delb's reader, scrolls or turns pages, jumps through the PDF outline, searches the text, changes the layout and theme, and returns to the details page. Delb saves the page for that reader. On a book with only MOBI or AZW3 files, an editor converts the book to EPUB from the reader.

The `scripts/journeys/read-pdf.mjs` journey covers all of this. It builds an 8-page PDF with an outline in the journey, and two MOBI files with `go run` and `internal/testfixture` inside the run's worktree. It registers the owner itself, so run it on a fresh launch. `review/pdf-reader-browser.mjs` covers page controls, zoom, phone width, failed saves, and a malformed PDF.

## Sub-features

- `pdf-open`: **Read book** opens `/books/<id>/read`. On a book with an EPUB too, **Read PDF** opens `/books/<id>/read?format=pdf`.
- `pdf-turn`: **Next page** and **Previous page** in the bottom bar, the page-number field, and the arrow keys. In Pages layout, Page Up, Page Down, the space bar, edge buttons, taps near the edge, and swipes also turn pages.
- `pdf-toc`: **Table of contents** lists the outline, nested entries included. Choosing one opens its page, and the header shows the current entry.
- `pdf-search`: **Search in book** (or `/`) lists matches with the page and outline entry, opens the page, and highlights the match in the text layer.
- `pdf-settings`: **Reader settings** changes the theme, the layout (`reader.pdfDisplayMode`: Pages or Scroll), and columns (`reader.columns`, shown only in a wide window). On a phone, it also holds the zoom buttons.
- `pdf-focus`: F hides the toolbars, and F or Escape brings them back.
- `pdf-position`: reopening restores the saved page and layout.
- `pdf-convert`: on a MOBI or AZW3 book, an editor sees **Convert to EPUB**, and the EPUB reader opens when the conversion succeeds. A Reader sees a message without the button.

## Driving it with cdp.mjs

Handles:

- Toolbar: `Back to book`, `Zoom out`, `Reset zoom` (its text is the zoom percent), `Zoom in`, `Table of contents`, `Search in book`, `Reader settings`, `Focus mode`. Bottom bar: `Previous page`, `Page number`, `Next page`, and the `Book progress` slider.
- Each page is `[data-pdf-page="N"]`, with a `canvas` and a `.pdf-text-layer`. In Scroll layout every page is in the document. In Pages layout only the shown pages are.
- A page is ready when its canvas is wider than 100 pixels, `Page number` has its value, and the reading area's `aria-busy` is `false`.
- The search field is `Search in PDF`, and each result is a `.reader-result` button. The highlight is `CSS.highlights.get('delb-pdf-search')`.

Checks:

- **Position.** `GET /api/books/<id>/reading-position` returns `location` as `pdf:<file-id>:<page>`.
- **Conversion.** After conversion, `GET /api/books/<id>` lists an `epub` file next to the MOBI.

## Gotchas

- The PDF reader runs in the page itself, not in an iframe, so `document.querySelector` reaches the text layer.
- Escape first closes the settings sheet, then the panel, then focus mode. Only then does it leave the reader.
- At phone width the header has no zoom buttons. Open **Reader settings** to reach them.
- Later sign-ups become Readers, who can read but cannot upload or convert.
