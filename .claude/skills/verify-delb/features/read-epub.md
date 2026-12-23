# Read an EPUB

A reader opens a book's EPUB in Delb's reader, turns pages, jumps through the table of contents, searches, follows links, changes reader settings, and returns to the details page. Delb saves the reading position and progress for that reader.

The `scripts/journeys/read-epub.mjs` journey covers all of this on a desktop window and on a phone. It registers the owner itself, so run it on a fresh launch.

## Sub-features

- `read-open`: **Read book** on the details page opens `/books/<id>/read` at the saved position.
- `read-turn`: **Next page** and **Previous page**, the arrow keys, Page Up and Page Down, and the space bar turn pages. On a touch screen, edge taps and swipes turn pages, and a center tap shows or hides the toolbars.
- `read-toc`: **Table of contents** lists nested entries. Choosing one jumps to it, and the header shows the current chapter.
- `read-search`: **Search in book** (or `/`) finds text in any chapter, ignores accents, and highlights the match.
- `read-define`: double-clicking a word opens its definition in a card (`.reader-definition`). A click on the page or Escape closes it. PDFs do the same.
- `read-highlight`: selecting text opens a card with four colors, **Note**, and **Copy** (`.reader-selection`). A click on a highlight opens its card. **Highlights and bookmarks** lists everything, and B bookmarks the page. PDFs do the same. `scripts/journeys/highlights.mjs` covers it.
- `read-links`: footnote links open the note in a card (`.reader-card`), and **Go to note** opens its page. Links to websites open in a new tab.
- `read-back`: after a jump, **Back to N%** in the bottom bar and Backspace return.
- `read-time`: the bottom bar shows the minutes left in the chapter. Selecting them shows the pages left. The pace is saved as `reader.wordsPerMinute`.
- `read-finish`: turning past the end of the text offers **Mark as finished**, then a rating. `scripts/journeys/finish-book.mjs` covers it.
- `read-settings`: **Reader settings** (the **Aa** button) changes typeface, theme, size, line spacing, layout (Pages or Scroll), columns (Single or Double, shown only in a wide window), and, under **More options**, alignment and line length. The choices persist in account settings under `reader`.
- `read-focus`: F hides the toolbars, and F or Escape brings them back.
- `read-position`: leaving and reopening the reader restores the saved position.
- `read-exit`: **Back to book** or Escape returns to the details page.

## How to get to it (user POV)

- Open a book with an EPUB file and select **Read book** (`aria-label="Read book"`), or **Read** in the details masthead.
- From the dashboard's Reading view, select **Read** on a book in progress.

## Driving it with cdp.mjs

Preconditions:

- A signed-in owner or Editor and an uploaded EPUB. `review/demo/long.epub` (title `Synthetic long book`) has six chapters of numbered paragraphs (`Paragraph 3.41.`), nested contents entries, a footnote, an endnote that the book does not mark, an external link to `example.invalid`, an SVG figure, the word `lighthousekeeper` in paragraph 4.77, and `Ångström` in paragraph 5.33. `review/demo/ordinary.epub` has two short chapters.

Handles:

- Toolbar buttons: `Back to book`, `Search in book`, `Table of contents`, `Reader settings`, `Focus mode`, `Previous page`, `Next page`. The progress slider is `Book progress`.
- The settings panel is `[role=dialog][aria-label="Reader settings"]`. Its choices are radio inputs whose labels are visible spans, so use `byText('span', 'Scroll')`.
- The book is in an iframe inside `.reader-host`. During a section change, two frames exist and the new one has `style.visibility === 'hidden'`. Pick the visible one: `[...document.querySelectorAll('.reader-host iframe')].find(f => f.style.visibility !== 'hidden')`.

Checks:

- **Position.** `GET /api/books/<id>/reading-position` returns `location` as an EPUB CFI such as `epubcfi(/6/2[c1]!/4/...)` and `progress` as a percentage.
- **Visible text.** In Pages layout, the frame is wider than the window and moves with a transform. To find the first visible paragraph, compare each element's client rect, offset by the frame's bounding rect, with `.reader-host`'s rect. `read-epub.mjs` has a `FIRST_VISIBLE` expression for this.
- **Proof.** `proof()` before and after each decisive action. The journey saves `01-open` through `15-reopened`, and `01-phone-open` through `04-phone-settings`.

## Gotchas

- Wrap the frame text expression in parentheses before you call a method on it. `x ?? ''.includes(...)` parses as `x ?? (''.includes(...))` and is always truthy.
- `ui.until` does not await promises, and a pending promise counts as truthy. Poll the API from Node with `ui.api` instead.
- The toolbars slide in over about 160 ms, and the reading area resizes over 150 ms before the reader lays out again. Wait about 250 ms before you click a toolbar that just appeared, and about 400 ms before you measure the page after focus mode.
- A link near the end of a page can sit on the next page at large font sizes. Turn pages until its rect is inside `.reader-host` before you click it.
- Settings save to the server after a 400 ms pause. A later journey with a new browser profile reads the server copy, so wait for the save before the browser closes.
- Escape first closes an open panel and then leaves focus mode. Only then does it leave the reader.
- PDF reading has its own feature file: [Read a PDF](./read-pdf.md).
