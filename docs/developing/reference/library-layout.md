# Library navigation and layout

Delb separates library access, library navigation, and book presentation. This page describes the current layout. Earlier layout proposals have been replaced by the implementation-backed explanation below.

## Library scope

Every page operates on the one shared library, limited to the books that the signed-in account's tag visibility rules allow. There is no scope picker in the header. See [library access](library-access.md).

Separate entries can represent the same title. Each reader has separate ratings, status, reading position, and progress history. See [Delb's data model](../data-model.md).

## Navigation and book views

The navigation exposes Dashboard, Books, Shelves, To be read, Wishlist, Authors, Series, Publishers, Genres, Tags, and Highlights. Within supported book listings, details, grid, and list are separate book views. Grid and list have independent visible fields and ordering. Details always shows the cover, title, authors, and description.

Books, author, publisher, genre, and tag book listings use the shared grid and list field preferences. Series has its own [presentation](#series-pages). These pages also share one stored view (`booksViewMode` in the UI store). To be read uses the same rows, cards, and field preferences, but stores its own view (`tbrViewMode`, details by default) and adds a pile. It has no sort control, because rank sets the order.

The view-settings button sits beside the view switch when a grid or list is active. Changes apply immediately through account settings, including the mobile profile when enabled.

Grid cards keep selected values on one line and omit missing metadata. List cells wrap to at most three lines and use a dash for missing values. Covers remain fixed first. See [book view design record](../../archive/book-view-settings.md) and [the user guide](../../using/find-books.md).

Details, grid, and list components virtualize rendered items while the server paginates records with stable sort keys and cursors. Those are different limits. Virtualization does not mean the client downloads the entire library.

### Responsive navigation

The **Delb** wordmark opens the dashboard. The toolbar shows all ten library
tabs when they fit. At smaller widths, it shows as many as fit, and **More**
holds the rest. Books, Shelves, To be read, and Wishlist always stay visible. When that
row cannot fit, a single dropdown contains the ten tabs. Its button
shows the current view or **Browse** when no tab is active.

### Library bookshelf

Bookshelf view shows the library's one shared arrangement. `GET /api/library/bookshelf` supplies the visible catalog and the arrangement in one compact response. Applied book filters fetch matching IDs through the authorized Books endpoint without changing the arrangement. Each book's precomputed spine dimensions belong to the book entry and appear wherever the book is shown.

The catalog holds at most 20,000 books, the oldest by creation date. `totalBookCount` is the number of books that the account can see, and `truncated` is true when the catalog leaves some of them out. BookshelfView then shows [a notice](../../../app/components/Books/BookshelfTruncatedNotice.vue). Saving covers only the books in the catalog. An arrangement has at most 1,000 bookcases; after that, catalog reconciliation adds shelves to the bookcases with the fewest shelves. Adding books to a personal Shelf that would pass 20,000 returns 400.

[BookshelfView](../../../app/components/Books/BookshelfView.vue) owns loading, local edits, saves, and camera controls. Editors and Admins without tag visibility rules can save; everyone else can browse. Each [bookcase](../../../app/components/Books/BookshelfBookcase.vue) retains shelf geometry and drop targets while rendering nearby books. Spine artwork loads asynchronously, with title text visible while an image is pending.

A book without spine artwork gets a spine from its cover. `GET /api/books/{id}/cover?variant=spine` draws a small JPEG from the upper left of the stored thumbnail, about 240 pixels tall, so a bookshelf never downloads full covers. [The drawing](../../../internal/books/cover_spine.go) keeps every pixel dark enough for white text or pale enough for dark text, at 4.5:1 contrast with spine gloss on. Only a strip with a mean luminance above 0.45 becomes a pale spine, because lightening mid-toned art washes it out. Other strips are darkened as a whole, which keeps their light and shade. The image width tells [the browser](../../../app/utils/coverSpine.ts) which text color to use: 96 pixels for a dark spine and 97 for a pale one. Nothing is stored on disk; the ETag follows the cover file. Both bookshelf catalogs send `coverVersion`, the cover's cache key, or `null` for a book without a cover. That book, or one whose cover fails to load, keeps a plain colored spine.

[The text fit](../../../app/utils/spineText.ts) shrinks a long title from 12 pixels to as little as 9 to keep it on one line. When that is not enough, the author shortens to the surname from `authorSort`, then gives way. Only then does the title wrap, on a spine wide enough for two lines, or get cut off. On an upright spine, [the text orientation](../../../app/utils/verticalText.ts) turns a title or author as a whole, so that curly quotes leave no gaps. Text that contains upright characters, such as Japanese, keeps them upright.

The catalog also carries the fields that order books: `titleSort`, `authorSort`, `series`, `seriesIndex`, `published`, and `genre`. They do not affect the catalog token, so changing them does not conflict with an open editor.

Every arranging tool is a pure function in [bookshelf-arrange](../../../shared/bookshelf-arrange.ts). It takes a layout and returns a new one with the IDs of the books that it displaced, or `null` when the change cannot fit. The view shows that result as a preview during a drag and saves the same result on release. The [ordering rules](../../../shared/bookshelf-order.ts) put books without a value last. [BookshelfDock](../../../app/components/Books/BookshelfDock.vue) holds the actions for the selection. Undo history stays in the browser. It is cleared when the view loads a newer arrangement, because an older layout might not contain every book.

[Bookcase setup](../../../shared/bookshelf-setup.ts) gives every bookcase one shape and places the books again. The result is an ordinary layout, so no shape is stored separately. The browser and [catalog reconciliation](../../../internal/bookshelf/types.go) both copy the last bookcase when they add one, and a copied shelf grows when the next book is too tall for it.

An [automatic view](../../../shared/bookshelf-views.ts) is computed in the browser from the catalog, the shape of the custom bookcases, and the spine dimensions. It is never saved, so it needs no server state and cannot conflict with another editor. `localStorage` keeps the chosen rules for each account and shelf. **Use as custom arrangement** saves the computed layout through the normal save request, which needs the same permission as any other change.

### Personal Shelves

A Shelf is a private selection of book entries from the library. Its owner can add, remove, and arrange visible books. [Personal Shelf operations](../../../internal/bookshelf/shelves.go) store membership and placement separately from shelf geometry. Reads project only currently visible members and retain hidden placements for later restoration. Changing shared spine dimensions requires the Editor or Admin role. The grid, list, and visual bookshelf reuse the existing book view components.

## Filters and search

[LibraryFilters.vue](../../../app/components/Books/LibraryFilters.vue) is the Filters panel, and [LibraryFilterChips.vue](../../../app/components/Books/LibraryFilterChips.vue) is the row of active filters. Both work on the `BookFilters` object in [`bookFilters.ts`](../../../app/utils/bookFilters.ts), which the filter store keeps in local storage. The title belongs to the history entry instead. Dashboard status counts navigate to the corresponding Books filters.

`bookFiltersQuery` turns the filters into the query of `GET /api/books`. `status`, `genres`, `tags`, `authors`, `series`, `lengths`, and `files` take comma-separated values, up to 200 each. A book matches any value of one parameter and must match every parameter. `none` selects books without a value. Genres, tags, authors, and series are IDs. [`book_filters.go`](../../../internal/books/book_filters.go) parses them and builds the SQL for every endpoint below.

- `GET /api/books/facets` takes the same filters and returns `total` and `labels`, the names of the selected IDs that the reader can see. With `facet=<parameter>` it also returns `options` with counts. The counts apply every filter except the facet's own. `q` searches the names of a catalog facet, which returns up to 50 options. All counts cover only books that the reader can see and the reader's own statuses.
- `GET /api/saved-filters` lists the reader's saved filters. `POST` saves a `name` and a `query`, and replaces the query when the reader already uses the name. `DELETE /api/saved-filters/{id}` removes one. A query can hold only filter parameters, so a Shelf or a sort order is refused. Merging a genre or tag replaces its ID in every saved query.

The search window finds visible books and entities, including stored ISBNs, and does not inherit page filters. [Search window](global-search.md) names the relevant source files.

## Selection

Books selection supports explicit IDs and all-in-scope with exclusions. The client resolves the selection to explicit IDs before opening the metadata or delete dialog. Bulk actions on shared catalog data require the Editor, Admin, or Owner role. Bulk status changes affect only the reader's own data.

`POST /api/books/bulk/metadata` requires a session and a trusted origin. It applies the requested changes to visible books in one transaction. The result counts modified books, skipped books that were hidden or missing, books queued for file metadata sync, and books on which a removal preserved the last author. Changes to the catalog commit before Delb attempts to queue file metadata sync. The request can disable that step with `syncEpubMetadata: false`.

`POST /api/books/bulk/delete` requires a session and a trusted origin. It checks that the editor can see each book and uses the same storage lock and delete journal as single-book deletion. It counts deleted, skipped, and failed books separately. Each book has its own transaction, so one failed deletion does not roll back successful deletions.

## List position

Book grids and lists load pages as the reader scrolls and render only the rows near the viewport. An anchor, which is a book's index and the distance scrolled past the top of its row, keeps the view in place when the width or row height changes. The anchor is released when the reader scrolls.

Each browser history entry has its own [state in memory](../../../app/utils/historyEntryState.ts), found through an ID in `history.state`. Leaving a page saves the loaded books, cursor, anchor, and title filter there. Going back shows the saved books at once and then requests the same number of books again. A change that the reader makes to a book during that refresh cancels it. Delb keeps the ten most recently used entries, and clears them on sign-out and when the account changes.

## Browse card art

Shelves, Authors, Series, Publishers, Genres, and Tags share the dashboard's
tile renderer. Each page applies its own saved **Card style** to the whole
grid. [Browse cards](../ui/browse-cards.md) describes the settings and preview
data.

## Add and edit books

The header button opens the Add books window with the Upload, Search, Scan, and Manual tabs. It is available to Editors and Admins, and every new book goes into the library. Each tab uses its own [backend path](../core-workflows.md#add-a-book). **More fields** in the Manual tab opens the blank editor, which creates the record when the user selects Create.

Shared metadata changes affect the existing book for everyone who can see it. A separate personal rating uses `book_ratings.rating`, with integers 1 through 10 representing half-star steps from 0.5 to 5 stars. Rating reads and writes select the current user.

## Sources

- [Header](../../../app/components/AppHeader.vue).
- [Books page](../../../app/pages/books/index.vue), [filter store](../../../app/stores/booksIndexFilters.ts), and [selection store](../../../app/stores/bookSelection.ts).
- [Shared grid](../../../app/components/Books/BooksInfiniteGrid.vue), [list](../../../app/components/Books/BooksInfiniteList.vue), [view settings](../../../app/components/Books/BooksViewSettings.vue), [paging](../../../app/composables/useBookPaging.ts), and [scroll position](../../../app/components/Books/useBookViewViewport.ts).
- [Core request flows](../core-workflows.md) for the backend connections.

## Series pages

[`GET /api/series/{id}/books`](../../../internal/books/catalog.go) returns every visible book of a series, ordered by number, title, and ID, with unnumbered books last. It has no paging, because a partial list would report false gaps. Each book has the shared list fields plus `progressPercent`, the reader's own latest progress, which is null unless their status is Reading.

`seriesEntries` in [`series.ts`](../../../app/utils/series.ts) places the missing whole numbers between consecutive numbers. It uses no outside data, and nothing counts as missing before the first or after the last number. A decimal number such as 2.5 doesn't fill a whole number. A run of more than three missing numbers becomes one range.

A book that [tag visibility](library-access.md) hides counts as missing, the same as a book that doesn't exist, so the page doesn't reveal that it exists.

**Add book** in a gap opens the Add book window with `addBookSeriesSlot` set in the UI store. The first book that the window adds gets the series and number through `PUT /api/books/{id}`. A duplicate that the person resolves by keeping or replacing an existing entry leaves that entry's series alone. The Manual tab starts with both values, and **More fields** carries them to `/books/new` in the query.
