# Reading status

Each account sets its own reading status for a book: To be read, Reading, Finished, DNF, or No status. Delb fills in start, finish, and DNF dates. Statuses filter the Books view and feed the dashboard's Reading view and To be read queue. Reading data belongs only to the reader who sets it.

## Sub-features

- `status-details`: the **Your status** select on the book details page.
- `status-menu`: right-click a cover in the grid or list, then choose **Reading status** and a status.
- `status-dates`: Reading sets `startedAt`, Finished also sets `finishedAt`, and DNF sets `dnfAt`.
- `status-filter`: `/books?status=<value>` shows only matching books and drops a book whose status changes.
- `status-private`: another account does not see this account's status.
- `status-failure`: a failed save shows `Failed to save reading status`, and a retry succeeds.

## How to get to it (user POV)

- Open a book's details page and use the status select next to **Read**.
- Right-click (or long-press) a cover in Books, on the dashboard, or in a filtered list.
- From the dashboard's **Your reading** cards, open the Books view filtered by status.

## Driving it with cdp.mjs

Preconditions:

- A signed-in account and at least one book. A reference-only book is enough for status. Create one with `POST /api/books` and `{title, authors, pages}` as the owner.

- **Details select.** `ui.navigate('/books/<id>')`. Focus `byLabel('Your status')` with `ui.click`, then use `ui.press('ArrowDown')` until the status that you want is selected. Confirm the change with `ui.api('/api/books/<id>/status')`.
- **Context menu.** On `/books`, `ui.click(<cover expression>, 'right')`. Wait for `[role=menuitem]` with text `Reading status`, click it, then click the `[role=menuitemradio]` that you want. The menu closes, and the chosen item has `aria-checked="true"` when you open it again.
- **Dates.** `GET /api/books/<id>/status` returns `data.status` with `startedAt`, `finishedAt`, or `dnfAt` as described in `status-dates`.
- **Filter.** `ui.navigate('/books?status=to_be_read')`, change the book to Finished through the menu, and wait until its cover is gone without a reload.
- **Failure.** Use `Fetch.enable` on `*/api/books/<id>/status`, fulfill the request with a 500, and wait for `[role=alert]` to contain `Failed to save reading status`.
- **Proof.** `proof()` with the menu open, and after the change. `review/book-status-browser.mjs` is a full reference implementation of these steps.

## Gotchas

- **Your status** is a native `<select>`. Headless Chrome does not render its popup, so use keyboard steps (`ArrowDown`, `ArrowUp`) on the focused select, which fire `change` the way a user's keyboard does.
- Covers inside `aria-hidden="true"` containers are decorative copies. Filter them out of your cover expression, as `book-status-browser.mjs` does.
- The dashboard Reading view can cover a cover with another element. Check `document.elementFromPoint` at the cover's center before you right-click.
- Status values in the API are `to_be_read`, `reading`, `finished`, `dnf`, and `null`.
