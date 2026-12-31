# Dashboard

The dashboard describes the books in the library that the authenticated reader can see. Tag visibility rules apply to every count, list, and card.

## Layout

A **Library | Reading | Year** toggle at the top of the dashboard chooses which view leads. The choice is saved as `dashboard.view` in the active device profile, so the dashboard opens on the reader's last choice. New accounts start on Library.

The toggle uses the same option buttons as Appearance. In the shared header, **Search and commands** is a keyboard-operable button, and Settings is a link.

| Section        | Library view                                                                                             | Reading view                                                                                                                            |
| -------------- | -------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| Hero           | Total books, author and series counts, **Browse all books**, and Library art                             | Books in progress, the year in reading, the To be read queue size, and up to three books in progress in front of the dimmed Library art |
| Below the hero | **Recently added**: the eight newest books with the day each was added                                   | **Up next**: the top five books of the ranked To be read queue                                                                          |
| Your reading   | Reading, To be read, and Finished cards                                                                  | To be read and Finished cards; the hero already shows the books in progress                                                             |
| Your shelves   | The first three personal shelves, then **New shelf**; **Show all … shelves** appears when there are more | The same                                                                                                                                |

The Year view replaces the hero and the section below it (see [Year view](#year-view)). **Your reading** and **Your shelves** follow as in the Library view.

The hero has no card or border. Its text sits on the page background, and the art fades out at its edges. On narrow screens the text comes first and the art or the books in progress follow below it; the Reading view hides the dimmed art there.

The wide layout reserves the same space for text and art in both views. In browsers with View Transitions, the dashboard crossfades when the reader selects either view. The switch is immediate with reduced motion enabled.

**Appearance → Dashboard → Reading backdrop** sets the opacity of the softened Library art behind books in progress. The active device profile saves the percentage as `dashboard.readingBackdropOpacity`, which defaults to 18. A value of 0 makes the backdrop transparent. Narrow layouts omit the backdrop.

When the Add books window adds, replaces, or keeps a book, the dashboard reloads the overview, so **Recently added** and the Library art show the new book without a page reload. If the newest book changed, the dashboard drops the older cover pages that it loaded for the wall or shelf and asks for them again from the new offsets. The [added books store](../../../app/stores/addedBooks.ts) carries the signal. See [Add books](../../using/add-books.md#after-you-add-a-book) for the notice that the reader sees.

The **Dashboard** control on book details writes the reader's private `dashboardHiddenBooks` preference. The preference applies to both device profiles. Overview lists, recent pages, and dashboard shelf art filter these IDs before limiting or sampling entries. Totals, facts, and year-in-reading summaries count all books the reader can see under their tag visibility rules. Books, search, the To be read queue, and personal Shelf pages retain the book.

The author and series counts come from the books that the reader can see. A count of zero is left out. The year in reading counts the times that the reader finished a book in the current calendar year, in the server's timezone, and the total pages. [Past reads](reading-status-progress.md#past-reads) count too.

Each book in progress shows its cover, title, authors, when progress was last recorded, and its progress. The book opens its detail page. A **Read** button appears only when the book has an ebook file. When nothing is in progress, the Reading view shows the top three books of the To be read queue with their queue positions instead.

DNF and No status have no cards on the dashboard; the Books view filters by every status. The **Delb** link in the header always opens the dashboard. **Browse all books** clears the persisted Books filters before navigating; the status cards keep them. All counts, including To be read, describe the books that the reader can see.

### Year view

The Year view loads `GET /api/dashboard/year` when it opens and when the reader chooses another year. It has three parts:

- **Count and facts:** the finishes and pages of the year, the days in a row, and the usual number of days for a book. A fact without data is left out. Buttons step between the first year with reading data and the current year.
- **Shelf:** the finished books as spines, oldest finish first. Each spine opens its book. A book finished twice stands there twice. The layout uses as few shelves as fit the space, and shrinks the spines down to 55% before it grows taller. Books hidden from the dashboard have no spine but still count.
- **Days you read:** one square per day, in weeks from Sunday, through today. Three shades mark a day with fewer than 20 pages or an unknown amount, 20 pages or more, and 50 pages or more.

A goal is optional and belongs to one year. **Set a goal** saves it in the private `readingGoals` setting. With a goal, the count reads "of 12 books" and numbered open places fill the rest of the last shelf. They never add a shelf, so a large goal shows only some of them. Without a goal, the view shows no target and no open places. Only the current year's goal can be changed; earlier years keep theirs.

### Library art

The **⋯** menu in the Library view, or **Appearance → Dashboard → Library art**, chooses **Pile** (the default), **Wall**, or **Shelf**.

Pile drops books picked at random from the library into a draggable pile: 24 by default (20 on narrow screens), or the reader's **Pile size**, using the same physics as Pile tiles. The books stay to the right of the text, or below it on narrow screens. A pile suits any size, so it is used whenever the reader can see at least one book.

Shelf stands the most recently added books, newest first, in one row on a plain ground drawn from the theme's colors. The row fades out at every edge. It draws the bookshelf's own spines (spine artwork, a spine drawn from the cover, or a colored spine for a book without a cover), sized the way the bookshelf sizes them, and never larger than on the bookshelf. On wide screens the row is aligned to its right edge, so a longer row looks like it continues; on narrow screens the row is centered, and a longer row runs past both edges. The page loads more books while the row has room. **Spine art only**, shown while Shelf is chosen, limits the shelf to books with spine artwork; a library without any says so in the hero.

**Appearance → Dashboard → Wall motion** can set the Wall to **Drift up** (default **Off**). The grid then moves slowly upward along its columns, at a **Drift speed** from 1 to 10 (default 3, about 9 pixels per second). Each time a row leaves the top, a new row of older covers arrives at the bottom. The page fetches the next 45 covers about three rows before they are needed, and loops back to the newest once every visible book has been shown. Copies never touch, including where the list wraps. Drift stays off when the system asks for reduced motion. It pauses in Reading, while the hero is off screen, or while the tab is hidden. Returning to Library resumes from the same spot. The ⋯ menu does not offer motion; the setting and the search window's **Wall drift** switch do.

Wall depends on how many recent covers the reader can see, so a small library never looks broken:

| Covers | Art                                                                        |
| ------ | -------------------------------------------------------------------------- |
| 16+    | A tilted 9-column wall of covers with an even gap                          |
| 4–15   | A 7-column wall of larger covers; repeats never touch a copy of themselves |
| 1–3    | The books face-out, slightly tilted                                        |
| 0      | Faint dashed outlines of a loose pile, where the first books will land     |

With fewer than four books, Owners, Admins, and Editors also get **Add books** in the hero. An empty library's hero reads **No books yet** in place of the total, in every art style. It tells Owners, Admins, and Editors to add a book or import a folder, and tells a Reader to ask an Editor or Admin to add some.

Both wall layouts choose a random starting cover from the overview's first page when the dashboard opens. The Wall waits for the first overview request before showing covers. With drift on, new pages extend the sequence as rows enter the grid.

Books without a cover image, or whose image fails to load, use the generated title cover.

### Card art

Status cards and shelf tiles draw their art in one of six styles: Collage, Fan, Stack, Shelf, Pile, or Wall. Each tile's **⋯** menu picks a style for that tile; **Use default** removes the choice. **Appearance → Dashboard → Default card art** sets the default for the rest. **Auto**, the default, gives each list its own style:

| List       | Auto style |
| ---------- | ---------- |
| Reading    | Stack      |
| To be read | Fan        |
| Finished   | Shelf      |
| DNF        | Stack      |
| No status  | Pile       |
| Shelves    | Fan        |

Shelf art sizes each spine the way the bookshelf does: a width set by hand on the bookshelf is kept, and otherwise the width follows the book's current page count (from 22 to 55 units). Heights are the stored height that each book gets when it is created.

Spines without artwork are [drawn from the cover](library-layout.md#library-bookshelf), with white or dark lettering to suit it. A book without a cover gets white lettering on a dark palette. Both keep the title and author readable with spine gloss enabled.

Every style works from a single cover up. Pile tiles hold books picked at random from the list, ten by default or the reader's **Pile size**; the other styles show the start of the list in its order. Wall fills 25 slots: lists with 25 or more books show no repeats, smaller lists repeat covers in a pattern where no copy touches another, and lists under four books draw as Fan. Shelf stands the list's books as spines in one row, in list order, the same way as the Library art's Shelf. A row that fits is centered. A list with more books than fit runs past both edges of the tile, so the cut spines show that it holds more.

**Appearance → Dashboard → Pile size** sets how many books every pile holds: **Auto** (the defaults above), or **Custom** with a number from 1 to 250. The Library hero uses smaller covers above its default count. In card art, covers stay the same size. One book lands in the center, and the landing area grows until it reaches its full spread at ten books. **Pile pour** offers **Staggered**, **All at once**, and **No pour**, which is the default. All at once starts every book's fall together. No pour places books directly in the pile, where they can still be dragged. In Staggered mode, **Pour speed** ranges from 1 to 10 and defaults to 5. Level 10 takes half the default time, and level 1 takes five times as long.

Pile picks its books and lands in a new random scatter every time the page loads. With **No pour**, the default, the books start in place. In **Staggered** mode at the default **Pour speed**, the books pour in one after another, at most 0.07 seconds apart, and a whole pour takes at most 2.5 seconds. The initial layout runs once per pile. A sample of the wrong size, from a cache made before the reader changed **Pile size**, is not shown; the pile waits for a fitting sample instead. When fresh data replaces the cached dashboard, each pile keeps its books unless its list changed size. If the books do change, the books that stay keep their places and only new books follow the configured pour. Readers can drag a book in a pile: it lifts, tilts with the motion, then drops, slides a short way, and settles. Books overlap rather than collide. A drag does not open the tile. With reduced motion, books are placed without the drop-in or tilt.

## Dashboard API

`GET /api/dashboard/overview` loads the whole dashboard in one request.

| Parameter | Values           | Default |
| --------- | ---------------- | ------- |
| `pile`    | Pile size, 1–250 | Auto    |

The response contains `data.counts`, `data.facts`, `data.year`, `data.recent`, `data.lists`, and `data.piles`. `facts` holds `authors`, `series`, `genres`, `physicalCopies`, and `formats` (books per lowercase file format). `year` holds the current `year` and the number of books `finished` in it, with their total `pages`. `recent` holds up to 45 visible books, newest first. `lists` holds up to 25 books for each of `reading`, `to_be_read`, `finished`, `dnf`, and `none`. `piles` holds a new random sample on every request: up to 24 visible books under `all`, and up to 10 books from each status list under the same keys as `lists`. With `pile`, every sample holds up to that many books. Any other `pile` value returns 400. Each book includes its ID, title, cover pointer, update timestamp, progress, `finishedDate` calendar date, `spineRevision` (set when the book has spine artwork), `pages`, `shelfWidth` (a spine width set by hand on the bookshelf, otherwise null), `shelfHeight` (the stored spine height, or null), `authorNames` in credit order, `addedAt` (when the entry was created), `progressAt` (when the latest progress was recorded, or null), and `hasFile` (whether the book has an ebook file). The `dnf` and `none` lists and piles are still returned, although the dashboard no longer shows them. The shared response type is [DashboardOverview](../../../shared/types/dashboard.ts).

| List       | Order                                                       |
| ---------- | ----------------------------------------------------------- |
| Reading    | Saved-position update, then status update, newest first     |
| To be read | Queue rank, then unranked books                             |
| Finished   | Finish date, newest first; books without a finish date last |
| DNF        | Status update, newest first                                 |
| No status  | Date added, newest first                                    |

Book ID resolves equal sort values. The API converts the stored finish date into a `YYYY-MM-DD` calendar date in the server's timezone; the browser formats it without a timezone conversion.

Unauthenticated requests return 401. An account whose tag visibility rules hide every book gets zero counts, zero facts, and empty lists. Responses use `Cache-Control: private, no-store`.

`GET /api/dashboard/recent?offset=&spines=` pages through the same newest-first books after the overview's first 45, for a drifting wall or a Shelf. `spines=1` lists only books with spine artwork, from offset 0, for **Spine art only**. Each page holds up to 45 books, and a null `nextOffset` ends the list. An invalid offset, or a `spines` value other than `0` or `1`, returns 400.

`GET /api/dashboard/year?year=` describes one calendar year in the server's timezone. `year` defaults to the current year. A year that is not a valid number, or that is in the future, returns 400. The response data holds:

| Field         | Value                                                                                                                                                     |
| ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `year`        | The year described                                                                                                                                        |
| `firstYear`   | The earliest year with a finish or a reading day                                                                                                          |
| `today`       | The server's date                                                                                                                                         |
| `finished`    | Finishes in the year, with past reads                                                                                                                     |
| `pages`       | Total pages of those books                                                                                                                                |
| `streak`      | Days in a row up to today or yesterday; for an earlier year, its longest run                                                                              |
| `typicalDays` | Median days from start to finish, or null with fewer than three finishes that have both dates                                                             |
| `books`       | One entry per finish, oldest first, with the fields that a spine needs and `finishedDate`                                                                 |
| `days`        | Each reading day with its `date` and approximate `pages`, or null when the amount is unknown. See [Reading days](reading-status-progress.md#reading-days) |

The overview's `previewCounts` describes the books eligible for dashboard lists and samples. The original `counts` describes the books the reader can access.

The shelf tiles use `GET /api/shelves?dashboard=1&previews=25&pile=10`, with the reader's **Pile size** in place of 10. `dashboard=1` filters the personal exclusions from previews and piles and returns the number of eligible books in `previewCount`. The shelf's `count` still includes every visible member. `previews=25` fills a Wall tile's 25 slots. `previews` accepts 1–25 and defaults to 4 (the Shelves page). Each preview includes the book's `spineRevision`, `pages`, `shelfWidth`, and `shelfHeight`. `pile` accepts 1–250. When it is present, each shelf with eligible books includes a random sample in `pile`.

`GET /api/dashboard?shelf=&offset=` still returns counts and one paged shelf (`reading`, `finished` with a date, or `tbr`), twelve books per page. The dashboard page no longer uses it.

## Client behavior

The page paints the last overview for the same user from local cache while it fetches fresh data. Pile art keeps the sample that it painted first (see [Card art](#card-art)), so a pile does not swap books or drop in again when the fresh overview arrives. A pile from an overview cached before `piles` existed, or cached at another pile size, stays empty until fresh data arrives. A new request cancels the previous one, and a late response cannot replace the current one. A failed load offers Retry.

The cards for books in progress expose the shared book actions menu (from right-click, long-press on touch devices, or `Shift+F10`), including **Reading status**. A change that moves a book out of Reading reloads the overview so every count and card stays consistent. Overviews cached before `facts` and `year` existed show the hero without those lines until fresh data arrives.

## Sources and verification

- [Overview query and handler](../../../internal/books/dashboard.go)
- [Paged shelf handler](../../../internal/books/reading_state.go)
- [Dashboard page](../../../app/pages/index.vue) and [components](../../../app/components/Dashboard)
- [Card art rules](../../../app/utils/dashboardArt.ts) and [pile physics](../../../app/utils/pilePhysics.ts)
- [SQLite behavior tests](../../../internal/books/books_test.go)
- [Card art unit tests](../../../app/utils/dashboardArt.test.ts) and [summary line tests](../../../app/utils/dashboardSummary.test.ts)
- [Component interaction checks](../../../review/dashboard.test.mjs)
- [Production API checks](../../../review/dashboard-api.mjs), included in `pnpm test:integration`
