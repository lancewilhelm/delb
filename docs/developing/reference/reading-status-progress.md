# Reading status and progress rules

This document describes how per-user status dates and progress logs work.

## Status metadata

Status metadata lives on `user_book_status` and is user-scoped:

- `status`: `to_be_read | reading | finished | dnf`
- `startedAt`: first read date (historical)
- `finishedAt`: finished date
- `dnfAt`: did-not-finish date
- `tbrRank`: ordering value for `to_be_read`

### Behavior rules

Every date is optional. A reader can record no dates, some dates, or all dates.

- Entering `reading` sets `startedAt` to today if it is empty, unless the request includes `startedAt`. Entering `finished` does the same for `finishedAt`, and entering `dnf` does the same for `dnfAt`. A request can send `null` for that date to record the status without a date.
- Choosing the status that a book already has fills no dates.
- Entering `finished` or `dnf` never fills `startedAt`.
- Clearing any date (sending `null`) keeps the status.
- Leaving `finished` clears `finishedAt`; leaving `dnf` clears `dnfAt`.
- Switching to `to_be_read` clears `startedAt`, `finishedAt`, and `dnfAt`.
- `startedAt` is kept as historical data when status changes away from reading, except when a [past read](#past-reads) takes it.
- Setting a date sets the matching status:
  - Setting `finishedAt` sets status to `finished`.
  - Setting `dnfAt` sets status to `dnf`.
  - Setting `startedAt` sets status to `reading` when the current status is `to_be_read` or unset.
- When both are set, `finishedAt` and `dnfAt` must be on or after `startedAt`.
- DNF does not create a progress log.
- Finished with a finish date creates or updates a 100% progress log on that date. Clearing the finish date removes that log entry.
- Setting a TBR rank keeps the list contiguous:
  - Moving a book down shifts intermediate ranks up.
  - Moving a book up shifts intermediate ranks down.
  - Removing a ranked TBR book shifts higher ranks down.
  - Ranks are capped to the current TBR list size.
  - The queue contains only books that the reader can see.
  - Newly added and re-added books append at the end.
  - A book hidden by a tag visibility rule leaves every queue response. Each renumbering gives visible books ranks 1 through N and moves hidden queued books after them in their previous order, so ranks never repeat. A book that becomes visible again rejoins at the end of the queue.

## Past reads

`user_book_status` holds the current or last reading of a book. `user_book_reads` holds the finished readings before it, with optional `started_at` and `finished_at`.

Changing `finished` to `reading` or `to_be_read` moves both dates to a new past read. The next reading starts today unless the request includes `startedAt`. If the finish date is today, the change is a correction instead: Delb stores no past read, keeps the start date, and deletes the `status-finished` progress log. Changing `finished` to `dnf` or clearing the status also stores no past read. When a Goodreads import sets a book to `finished` with `readCount > 1`, it adds undated rows to `user_book_reads` until `readCount - 1` past reads exist (capped at 100) and reports the count in `pastReadsAdded`. Rows with an empty Goodreads exclusive shelf set no status.

Progress follows the reading:

- The past read's 100% log changes its source to `status-finished-before`, so the next finish gets its own `status-finished` log. Editing the past read moves the log, and deleting the read deletes it.
- Entering `reading` when the latest log is 100% or more adds a 0% log with the source `status-started`. It moves with `startedAt`, but never to before the last past read.
- The chart of a book in progress uses only the logs after the last `status-started` log.

The year in reading and a share card's "Book N of YYYY" count each past read with a finish date. Finish-date filters and sorting use only `user_book_status`.

| Endpoint                                | Effect                                                                             |
| --------------------------------------- | ---------------------------------------------------------------------------------- |
| `GET /api/books/{id}/reads`             | Lists the reader's past reads, newest first, with `startedDate` and `finishedDate` |
| `POST /api/books/{id}/reads`            | Adds a past read. `startedAt` and `finishedAt` are optional                        |
| `PUT /api/books/{id}/reads/{readId}`    | Replaces both dates                                                                |
| `DELETE /api/books/{id}/reads/{readId}` | Removes the past read                                                              |

Every endpoint requires current book visibility. Another reader's past read returns 404. A book merge moves past reads to the primary entry.

## TBR rationale and visibility

`user_book_rationale` stores one private plain-text rationale per user and book, independently of `user_book_status`. Clearing status retains the rationale. Reads and writes require current book visibility and use the authenticated user's identity.

The dedicated TBR page loads the full ranked queue. `GET /api/tbr` returns the same book fields as `GET /api/books`, plus `rank` and `rationale`. The page shows the queue as details, a grid, a list, or a pile. Its inline editor and book details use the same rationale endpoints. On the dashboard, all counts, including **To be read**, describe the books that the reader can see.

The status transition service handles numeric moves and single/bulk status changes transactionally. The pre-1.0 migration `0022_single_library` removed the earlier access-change triggers, which compacted ranks when collection membership changed; tag visibility rules change through ordinary queries instead.

## Reviews, notes, and quotes

`user_book_reviews` stores one private review per user and book, with a `contains_spoilers` flag. `PUT /api/books/{id}/review` saves the review, and saving blank text deletes it. `book_notes` stores any number of private notes per user and book, through `GET` and `POST /api/books/{id}/notes` and `PUT` and `DELETE /api/books/{id}/notes/{noteId}`. `book_quotes` stores any number of private quotes per user and book. Each quote has its text (1 to 10,000 UTF-16 code units after trimming) and an optional `location` of up to 100 UTF-16 code units, such as `p. 41` or `Chapter 3`. A highlight is a quote with an `anchor` (its place in the file), a `color` (`yellow`, `green`, `blue`, or `pink`), and a `progress` percentage. Any quote can have a `note`. `GET /api/books/{id}/quotes` lists highlights in reading order and then the other quotes, oldest first, `GET /api/quotes` lists all of the reader's quotes from visible books, grouped by book, with the book that has the newest quote first. `POST /api/books/{id}/quotes` saves one, `PUT /api/books/{id}/quotes/{quoteId}` replaces its text and location, and its color and note when the request has them. The text of a highlight never changes. And `DELETE /api/books/{id}/quotes/{quoteId}` removes it. `book_bookmarks` stores the pages that a reader marked, each with a `location`, a `label`, and a `progress` percentage, through `GET` and `POST /api/books/{id}/bookmarks` and `DELETE /api/books/{id}/bookmarks/{bookmarkId}`. Another reader's quote returns 404 `Quote not found`, the same as a missing one. Every endpoint requires current book visibility and uses the authenticated user's identity. Reviews, notes, and quotes are independent of status, so clearing a status keeps them.

## Goodreads import

The import in `internal/goodreads` reads a Goodreads library export (CSV). It has three endpoints:

- `POST /api/import/goodreads/preview` parses the file and matches each row against the books that the user can see. Matching uses a recorded `goodreads` identifier first, then the ISBN (an ISBN-10 is compared in its ISBN-13 form), then the fuzzy title and author score from duplicate detection. A score of at least 0.95 is a match, a score of at least 0.82 asks the user to confirm, and lower candidates are offered but not chosen. The response includes the user's existing status, rating, and review for every candidate. It writes nothing.
- `POST /api/import/goodreads/books` creates up to 50 catalog entries per request in the library. It requires the Editor or Admin role and returns 403 for Readers. Each entry carries `isbn13`, `isbn10`, and `goodreads` identifiers. With `enrich`, the default metadata provider supplies the description, cover, and other missing fields when its top result matches the title and author. A row whose Goodreads ID already exists on a visible book reuses that book.
- `POST /api/import/goodreads/apply` writes statuses, ratings, reviews, and notes in one transaction through `books.ApplyImportedReading`. Then, for Editors and Admins only, it records Goodreads IDs on matched visible books, and it adds books to personal shelves.

`ApplyImportedReading` differs from the status transition service:

- It never fills a missing date with today's date. Goodreads exports no start dates, so an existing start date is kept only when it is not after the imported finish or DNF date.
- An existing value that differs from the imported one is kept unless the item sets `overwrite`. A missing value is always filled in. Finish and DNF dates are compared by calendar day.
- A finished status with a date creates or updates the `status-finished` progress log, like a manual status change.
- Newly queued To be read books are ranked after the existing visible queue. They are ordered by Goodreads queue position, then by the Goodreads date added, then by export order. A book that stays To be read keeps its rank.
- A note is skipped when the book already has a note with identical text.

## Cover context menu

Book grid cards, list rows, and dashboard Continue reading cards offer a consolidated actions menu (opened by right-clicking on desktop, long-pressing on touch devices, or pressing `Shift+F10`). Its **Reading status** section includes **To be read**, **Reading**, **Finished**, **DNF**, and **No status**. Choices apply to the signed-in user, including on reference-only books.

Opening the menu fetches the current status. Saving uses the single-book status endpoint and the transition rules above. The menu marks the current choice, disables actions while saving, and retains errors for retry. A successful save updates the loaded book and its badge in place. A book that no longer matches a status filter is removed locally. Loaded pages, pagination cursors, and scroll position remain intact. Dashboard counts and the selected shelf update locally. Bulk selection mode keeps its existing separate status action.

## Progress logging

Progress logs live in `user_book_progress_log` to support charting and history.

- Manual entries accept percent or page number.
- Page-number logging requires `books.pages` to be set so percent can be computed.
- Reader sync is per book and off by default; when enabled it appends
  `source=reader` logs.
- [KOSync](kosync.md) adds `source=kosync` entries for changed percentages on matching books.
- `PUT /api/books/{id}/progress-logs/{logId}` replaces the entry's value. Supply `occurredAt` to change its date or time.
  using the same payload as POST. It keeps the entry ID and creation time and
  records the correction as manual. `DELETE` on the same path removes one entry.
  Both require current book visibility and entry ownership. The saved reader
  position, sync preference, and reading status persist.
- `DELETE /api/books/{id}/progress` clears the signed-in reader's logs and
  the percentage from their saved reader position in one transaction, along
  with the book's [reading days](#reading-days). The
  endpoint requires book visibility and retains the saved location, sync
  preference, and status. Future saves can record progress again when sync is enabled.

### Reading days

The dashboard's [Year view](dashboard.md#year-view) shows the days on which the reader read. A day comes from either source:

- A progress log on that date. The 0% entry that marks a restart does not count. A finish by itself counts as a day with an unknown amount.
- A row in `user_reading_days`. The reader adds one when it saves a new location for a book that already had one, whether or not progress sync is on. Opening a book for the first time does not count. The row keeps the first and last percentage of the day.

Pages come from the percentage read and the book's page count. When both sources have the same book and day, the larger amount counts. Reading days are private to the reader and follow book visibility. A book merge moves them to the primary entry; when both entries have the same day, the primary's row stays.

## Date fields

The Started, Finished, and DNF fields on the book details page use `UiDateInput` (`app/components/ui/UiDateInput.vue`). Browsers report a partly typed date as soon as it is valid; for example, typing the first digit of a year gives year 0002. So the field keeps its own draft while it has focus. It saves on blur, on Enter, or after a short pause once the date is complete (a four-digit year of at least 1000), which also covers dates chosen from the calendar. An incomplete date reverts on blur. The field stays enabled while a save runs, and a saved value does not replace a draft that the reader is still editing. Each field has a clear button. The Books page date filters use the same field.

## UI/UX entry points

- Book detail page: edit status and dates, log manual progress, toggle sync.
- To be read page: reorder with mouse/touch handles or row arrows in the details and list views, or select a rank in any view to enter a position. Edit private rationale inline.

## Implementation references

- Schema: [`.drizzle/migrations`](../../../.drizzle/migrations)
- Status, reading position, progress logs, and progress sync APIs: [`internal/books/reading_state.go`](../../../internal/books/reading_state.go)
- Reviews and notes APIs: [`internal/books/reviews.go`](../../../internal/books/reviews.go)
- Quotes API: [`internal/books/quotes.go`](../../../internal/books/quotes.go)
- Quotes UI: [`app/components/Books/BookQuotes.vue`](../../../app/components/Books/BookQuotes.vue) on the book page, and [`app/pages/highlights.vue`](../../../app/pages/highlights.vue) for every book. The Highlights page loads all quotes at once and searches them in the browser.
- Finish summary API: [`internal/books/finish_summary.go`](../../../internal/books/finish_summary.go)
- Book detail UI: [`app/pages/books/[id]/index.vue`](../../../app/pages/books/[id]/index.vue)
- Reader sync: [`app/pages/books/[id]/read.vue`](../../../app/pages/books/[id]/read.vue)

## Finish summary

`GET /api/books/{id}/finish-summary` uses the full reading window for finished books and the latest 50 entries for Currently reading and DNF books. Share cards draw from it. See the [share cards reference](share-cards.md#finish-summary-endpoint) for its fields and rules.

## Displayed progress

The book details **My reading** section shows the latest progress and up to 50 recent history entries. The book details bar, dashboard, Kindle view, and MCP use the latest log with sync off. With sync on, they also consider the saved reader percentage. The most recent reading event wins, and a manual entry wins a tie with a reader save. Earlier entries stay in history regardless of their percentage. The book details page hides the bar while the status is Finished. The history still shows every entry.

Manual entries use the save time when the request omits the occurrence time or supplies today's date without a time. Backdated entries use the supplied date or timestamp. Older date-only entries for the day they were saved still rank by their creation time. Progress history and reader positions belong to the signed-in reader.
