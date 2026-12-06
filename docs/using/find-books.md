# Browse and find books

Sign in and select **Books** in the navigation. The Books view shows every book in the library that you can see.

![Books view with sorting and view controls](../images/books.png)

## Browse the catalog

1. Select **Books**, **Authors**, **Series**, **Publishers**, **Genres**, or **Tags** in the navigation.
2. Open a book or an entity to see its available books.
3. In book grids and lists, use the sort control to choose an order.

If the navigation has less room, open **More** to find Authors, Series,
Publishers, Genres, and Tags. On the narrowest screens, select the current
view's name or **Browse** to open the menu. Select **Delb** in the header to
return to the dashboard.

Book grids and lists support title, page count, publication date, date-added, and date-finished sorting in either direction. Date finished uses your own finish dates; books without one come last. The separate series presentation has its own layout.

### Choose a card style

On Shelves, Authors, Series, Publishers, Genres, or Tags, use **Card style**
above the grid. Choose Collage, Fan, Stack, Shelf, Pile, or Wall to change all
cards on that page. Delb remembers the choice separately for each page.

## Search across the library

1. Select **Open global search** in the header.
2. Enter a title, author, series, publisher, genre, tag, or stored ISBN.
3. Select a result to open it.

Global search covers every book that you can see. Search is distinct from the command palette, which performs application actions and changes settings.

## Filter the Books view

Open **Filters** and enter text in **Filter by title** to narrow the current Books view as you type. The title filter works with the other filters in both grid and list views. Clear the text to restore those results. While the title filter is active, select books individually for bulk actions.

Open the Books filter controls to narrow by reading status, date added, finish date, file presence, or physical and audiobook copy marks. The finish-date range shows your finished books with a finish date in that range, such as everything you finished in 2024. Status filters use your personal status, including **No status**. Copy filters use shared marks; **Not marked** does not mean no copy exists. The dashboard's status links and tiles also open filtered Books views.

Select **Browse all books** on the dashboard to clear status, date-added, finish-date, file-presence, and copy filters. Your sort order, grid or list choice, and view settings stay the same.

Clear applied filters when a book seems to be missing. Empty results can mean that no books match, or that an administrator hid the book from your account with [tag visibility rules](library-access.md#tag-visibility-rules).

The sidebar's shelf, tag multi-select, and rating controls marked **coming soon** are disabled placeholders. They are not active filters.

## Merge duplicate books

Editors, Admins, and Owners can merge entries for the same book.

1. In **Books**, choose the grid or list view and select **Select**.
2. Select two or more entries for the same book.
3. Open **Actions > Merge books**.
4. Compare the entries and choose the primary book. Select **Merge books** to confirm.

Delb keeps the primary entry and its files, adds missing file formats, and fills blank metadata. It combines authors, tags, genres, and identifiers, then removes the duplicate entries. If two entries have different values for the same identifier type, Delb keeps the primary entry’s value.

Each reader keeps their notes, quotes, progress history, and Shelf memberships. When a reader has records for the same field on both entries, Delb keeps their primary record. This applies to reading status, ratings, reviews, saved positions, reading preferences, and TBR rationale.

Admins and Owners can also start a merge from [Library health checks](../hosting/health-checks.md#review-and-merge-duplicates).

## Edit or delete selected books

In **Books**, choose **Select**, pick the books, and open **Actions**. If you use **Select all**, Delb includes the books that match the current filters, including books that have yet to load. Deselect any books that you want to exclude.

Editors, Admins, and the Owner can change the catalog:

- Choose **Edit metadata** to change tags, genres, authors, series, publisher, or language. Each field starts at **Leave unchanged**. For tags, genres, and authors, choose **Add or remove** or **Replace all**. Type a name and press Enter or select the plus button to add it to the list. When you remove authors, Delb keeps at least one on each book. Setting a series keeps each book's series number. Clearing a series also clears its number.
- Delb queues updates to the metadata inside EPUB, PDF, MOBI, and AZW3 files by default. To skip queuing file updates for this edit, clear **Sync updated metadata to book files in the background** before saving.
- Choose **Convert to EPUB** to queue background conversion for the selected books with a MOBI or AZW3 file and no EPUB. Delb prefers AZW3 when both formats are present, keeps the original files, and skips conversions that are already queued or running.
- Choose **Delete selected** and check the count in the confirmation. Deleting removes the book entries, their files in the library, and everyone's reading history for those books. You cannot undo this action.

## Export books

Anyone signed in can export books that they can see. In **Books**, choose the grid or list view, select **Select**, and pick at least one book. Open **Actions > Export…**. Choose **Selected books** to export your selection or **All visible books** to export your entire visible catalog, regardless of the current filters.

- **Ebook files (ZIP)** downloads managed ebook files and a `catalog.json` manifest that lists the exported filenames and any skipped files. Choose **All formats** or filter to EPUB, PDF, MOBI, or AZW3. Each ZIP can contain up to 200 books and 512 MiB of ebook files.
- **Catalog spreadsheet (CSV)** downloads catalog fields for a spreadsheet.
- **Catalog data (JSON)** downloads the same catalog fields as structured data.

Exports respect your tag visibility rules and include only your own reading status, rating, and progress.

## Arrange your bookshelf

Select **Bookshelf View** in the Books view switcher. The library has one shared bookshelf. Book filters dim nonmatching books without moving them.

Bookshelf view supports up to 20,000 books. Larger libraries can use grid or list view.

Editors and Admins can select the pencil button (**Edit shelves**) to move books. Drag the handle at the top of a shelf upward to make it taller, or downward to make it shorter. The bottom of the shelf stays in place. Drag the side handle to change the whole bookcase width. Readers can browse the shelf. An Editor whose account has tag visibility rules can also only browse it, because the shared arrangement includes books hidden from them. A bookcase cannot be narrower than its books. Select a book to change its shared spine size. Pull an upright book down to lay it flat when there is room. To add a book to a stack, drag it onto the center of a sideways spine. Slide a sideways book along the shelf to keep it flat. Lift it to stand it upright. Use the stack handle to move the whole stack.

To move several books, hold Control and drag a box around them in edit mode. On a Mac, you can also hold Command. Drag any selected book to another shelf. The selected books keep their spacing, and the move is canceled if they do not all fit. Click an empty space or press Escape to clear the selection. Select a book in a stack and use **Left** or **Right** in its options to shift it within the stack.

To change the bookshelf's color or finish, open **Settings → Appearance → Bookshelf**. The setting applies to your account and does not change another reader's bookshelf appearance. Choose the color swatch for a custom color, and select **Wood grain** or **Smooth** for the finish.

To decorate the bookshelf, select **Add picture** in edit mode and choose an image from your device. Drag the picture anywhere on the bookshelf. Select it to change its size or rotation, or to remove it. Pictures appear in front of books and are shared with everyone who views the library bookshelf. Personal Shelf pictures are private to the Shelf owner. Delb accepts static JPEG, PNG, WebP, and AVIF files up to 10 MB and 24 megapixels.

In edit mode, use the plus button on a shelf to add a shelf directly above it. Use the trash button to remove an empty shelf. An empty bookcase has a trash button beside its top handle. The bookshelf menu adds a bookcase to the right. Drag a bookcase by its top handle to change its order, or focus that handle and use the left and right arrow keys. Select the pencil button again (**Done editing shelves**) to lock the arrangement.

Bookcases sit on one continuous floor. Hold the right mouse button or hold Space and drag to move freely around the view. On a touch screen, swipe to move around. Focus the bookshelf and use the arrow keys to pan; while a book is focused, use Alt and an arrow key. Select **Center bookshelf** to return to the starting position. Use the zoom controls, scroll wheel, or a two-finger pinch to change the display size without changing book dimensions. Scroll-wheel zoom centers on the pointer. Hold Shift while using the scroll wheel to move vertically. The question-mark button in the shelf toolbar shows these navigation tips.

Delb saves the arrangement for everyone. Readers do not see the books that are hidden from them. If a save fails, use **Retry save**. If another editor has a newer arrangement, choose **Load newer arrangement** to discard your unsaved changes and load it. Books without spine artwork use a colored title and author placeholder. Artwork loads as you pan toward it.

To add spine artwork, open a book and select **Edit book details**, then **Edit spine** beside the cover. Upload an image and adjust the crop. Select **Done** to close the editor, then **Save** the book to apply the changes. Delb keeps the original upload so you can adjust it later. The spine appears to the left of the cover on the book detail page and on the bookshelf. Editors and Admins can change or remove it; the artwork is shared with everyone who can see the book.

Use the zoom controls or scroll over the preview to inspect it. Drag a zoomed image to pan, or hold Shift while scrolling to move through it. Select **Crop image** and drag an edge or corner handle to crop the original. Use the arrow keys on a focused handle for fine adjustments, or hold Shift for larger steps. Select **Done cropping** to see the result. Zoom and panning only change the editor view.

Under **Settings → Appearance → Cover Style → Cover gloss**, choose **Off**, **Classic**, or **Rounded**. Classic gives the cover a narrow highlight along the left edge. Rounded gives it the softer curve from the dashboard piles. The same choice applies to the dashboard, Books grid and list, and book detail pages.

Use **Spine gloss** to change the highlight on bookshelf spines and spine artwork on the book detail page. To hide or show spine artwork next to the cover on book detail pages without changing bookshelves or the book editor, use **Show spine on book details**. The **Grayscale** setting applies to covers and spines.

To generate a spine, an administrator must first connect a ChatGPT account under **Settings → Admin → Spine generation**. All book editors use that shared connection. The book must have a saved cover. In **Edit spine**, select **Generate preview**. Delb sends the saved cover and your instructions to OpenAI. To change the result, add instructions and select **Update preview**. Adjust the crop, select **Done**, and save the book to share the result. Generation is experimental and depends on the connected account's access to the Codex image service. The image dimensions may differ from the requested shape. An administrator can edit the shared prompt template under **Settings → Admin → Spine generation**. Changes apply to future previews and updates.

When the saved book belongs to a series, Delb shows the other series spines that you can access. Scroll across the spines and select the ones to send to OpenAI as visual references. You can select up to 15 for a new preview, or 14 when updating one because the existing preview also counts as an image. Refresh the list if the series artwork has changed.

## Make a personal Shelf

Select **Shelves** in the navigation, then select **Create Shelf** and enter a name. Your Shelves are private. A Shelf starts empty and can contain any book that you can see. The same book can appear on more than one Shelf.

Open a Shelf and select **Add books**. Search by title, author, or ISBN, or browse your library. You can select books across searches before adding them. Books already on the Shelf are marked. You can also select books in the Books view and choose **Actions > Add to Shelf**.

On a book's detail page, open **My reading**. Under **Shelves**, each of your personal Shelves appears as a button, and the Shelves that contain the book show a check mark. Select a Shelf to add or remove the book. **New shelf** creates a Shelf with the book on it, and **Manage** opens your Shelves.

Use the view controls to switch between a grid, a list, and a visual bookshelf. New books are placed after the existing books in the visual view. Select **Edit shelves** to arrange them. Positions and orientations belong to the Shelf. A book's spine size and artwork belong to the book and are shared wherever it appears. Only Editors and Admins can change its size.

Select **Remove books** to remove entries from a Shelf. The books remain in the library. If a book is hidden from your account, it is hidden from your Shelves and its placement is remembered. When access returns, Delb restores the position if it fits; otherwise it places the book in the next available space.

## Change the grid or list

1. Use the grid/list switch in the book view.
2. Open the adjacent view-settings button.
3. Choose the fields to show and change their order.

Changes apply immediately and save through your account settings. Grid and list preferences are independent. Covers remain visible even when you hide all metadata fields. Grid cards omit missing values. List cells show a dash for missing values and limit long content to three lines.

Open book details to read a full description or other truncated values. If a separate mobile profile is enabled, mobile field choices can differ from desktop choices.

Continue with [library access](library-access.md). See [browse and search request flows](../developing/core-workflows.md#browse-and-search), [view preferences](../developing/reference/library-layout.md#navigation-and-book-views), and [settings synchronization](../developing/reference/settings.md).
