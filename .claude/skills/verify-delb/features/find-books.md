# Find books

Readers browse the shared library in the Books view, search across books, authors, and other entities from the header, filter by status and other fields, sort, and switch between grid and list views. Results include only the books that the account can see under tag visibility rules.

## Sub-features

- `find-search`: the search window finds books by title, author, or ISBN, previews them, opens pages, and changes settings. The journey `search-window.mjs` covers it.
- `find-filter`: the Books view's filters, including status and date ranges (`Added on or after`, `Finished on or before`), narrow the list.
- `find-sort`: sort keys and directions reorder the list, across pagination.
- `find-view`: **Details View**, **List View**, and **Grid View** show the same books. The journey `tbr-views.mjs` covers Details, and the queue's own views.
- `find-visibility`: a book that is hidden by a tag visibility rule does not appear in search or Books for that account.

## How to get to it (user POV)

- Select **Search and commands** in the header, or press Command+K or Ctrl+K, and type a query.
- Select **Books** in the navigation, then use the filter and sort controls.
- Select **Browse all books** on the dashboard.

## Driving it with cdp.mjs

Preconditions:

- A signed-in account and at least two books with different titles. Create reference-only books with `POST /api/books` as the owner. For `find-visibility`, a second account and a tag rule, as in `review/http-smoke.mjs` (`tagBook`, `setTagRules`).

- **Search.** `ui.click(byLabel('Search and commands'))`, then type into `.search-window input`, which has focus. Wait until a result with the book's title is visible, then select it. The path becomes `/books/<id>`.
- **Filter.** `ui.navigate('/books?status=reading')`, or use the filter controls. Only matching covers remain. Compare them with `GET /api/books?status=reading`.
- **Sort.** Change the sort control and read the order of visible titles. It matches the API's order for the same query.
- **View.** `ui.click(byLabel('List View'))`. It has `aria-pressed="true"`, and the same titles appear as rows.
- **Visibility.** As the restricted account, search for the hidden book's title. No result appears, and `GET /api/books/<id>` returns 404.
- **Proof.** `proof()` of the query with results, of the filtered list, and of the restricted account's empty result.

## Gotchas

- The library search is debounced. Wait until `#search-window-options` has `aria-busy="false"`, not for a fixed delay.
- The Books view uses cursor pagination and virtual scrolling. A book far down the list is not in the DOM until you scroll; use a narrow filter or a search instead.
- Tag visibility rules apply only to non-owner accounts. The owner sees every book, so use a Reader for `find-visibility`.
- `review/tag-features-browser.mjs` and `review/bookshelf-load-browser.mjs` cover sorting and large libraries in depth.
