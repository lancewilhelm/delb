# Browse and find books

Sign in and select **Books** in the navigation. The Books view shows every book in the library that you can see.

![Books view with sorting and view controls](../images/books.png)

## Browse the catalog

1. Select **Books**, **Authors**, **Series**, **Publishers**, **Genres**, or **Tags** in the navigation.
2. Open a book or an entity to see its available books.
3. In book grids and lists, use the sort control to choose an order.

If the navigation has less room, open **More** to find the views that do not
fit. On the narrowest screens, select the current
view's name or **Browse** to open the menu. Select **Delb** in the header to
return to the dashboard.

Book grids and lists support title, page count, publication date, date-added, and date-finished sorting in either direction. Date finished uses your own finish dates; books without one come last.

Delb keeps your place in a grid or list. When you go back from a book, you return to the same spot with the same title filter, and Delb then updates the books in case anything changed. Resizing the window or turning your phone keeps the same books in view. Opening the page from the navigation, reloading it, or changing the filters or sort order starts at the top.

### See what a series is missing

A series page shows its books in order, with your reading status under each one. When Delb has books on both sides of a missing number, a dashed space marks it, and the line under the series name lists the missing numbers. Four or more missing numbers in a row share one space.

Delb looks only at the numbers of the books that you can see. It doesn't know how long a series is, so it never marks books after the last one that you have. Books without a number come last.

Admins and Editors can select **Add book** in a space. The next book that you add from that window goes into the series with that number.

### Choose a card style

On Shelves, Authors, Series, Publishers, Genres, or Tags, use **Card style**
above the grid. Choose Collage, Fan, Stack, Shelf, Pile, or Wall to change all
cards on that page. Delb remembers the choice separately for each page.

## Search and run commands

One window finds books, opens pages, and changes settings.

1. Press **Command+K** on a Mac or **Ctrl+K** on another computer, or select **Search and commands** in the header.
2. Enter a title, author, series, Shelf, publisher, genre, tag, or ISBN. You can also enter the name of a page or a setting, such as **backups** or **contrast**.
3. Press **Enter** to open the highlighted result, or select another one. The bottom of the window names what **Enter** does.

The best match comes first. An author's name comes before their books when you type it exactly, and a first or last name on its own is enough. A setting comes first only when you type its full name or when nothing else fits. You can press **Enter** as soon as you finish typing, or scan an ISBN with a scanner that sends Enter. Delb waits for the results before it opens the book.

Before you type, the window offers the books that you are reading. The library results cover every book that you can see and your own Shelves.

### Preview a book

Highlight a book and press **Command+I** or **Ctrl+I**, or select the eye button in its row. The preview shows the description, your reading status, the series, your Shelves, the publication date, and the page count. Select an author, the series, a Shelf, or the status to open its page.

While the preview is open, the arrow keys work inside it:

- **Up** and **Down** move through the links and then scroll the description. **Enter** opens the highlighted link. With no link highlighted, it opens the book.
- **Left** and **Right** show the previous and the next book in the results.
- Typing changes the search and closes the preview. **Escape** closes it and returns to the results.

### Show commands only

Type **>** in the empty window, or press **Command+Shift+P** or **Ctrl+Shift+P**, to leave out the library. **Backspace** in the empty field returns to all results. See [Change appearance from the search window](get-started.md#change-appearance-from-the-search-window).

## Filter the Books view

Open **Filters** and enter text in **Filter by title** to narrow the current Books view as you type. The title filter works with the other filters in both grid and list views. Clear the text to restore those results. While the title filter is active, select books individually for bulk actions.

The panel has a section for each filter: **Status**, **Genre**, **Tag**, **Author**, **Series**, **Length**, **File**, **Added**, **Finished**, and **Copies**. Open a section to see its options. The number beside an option is how many books it would show together with your other filters.

- Options in one section widen the results: **Science Fiction** and **Fantasy** together show books in either genre.
- Different sections narrow them: add **To be read** under **Status** to see only the unread ones.
- Each section can also find books without a value, such as **No status**, **Not in a series**, or **Unknown length**.
- Genres, tags, authors, and series list the 50 options with the most books. Use the search box in the section to find the rest.
- **Finished** shows your finished books with a finish date in the range, such as everything you finished in 2024.
- **Copies** uses marks that everyone shares. **Not marked** does not mean that no copy exists.

A row above the books shows how many books match and every filter that is set. Select the **X** on a filter to remove it, or **Clear** to remove them all. The dashboard's status links and tiles also open filtered Books views.

Select **Browse all books** on the dashboard to clear every filter except the title. Your sort order, grid or list choice, and view settings stay the same.

### Save filters

1. Set the filters that you want to keep, and select **Save filters** in the panel.
2. Enter a name and select **Save**. If you already use the name, the new filters replace the old ones.

Your saved filters appear at the top of the panel, and only you can see them. Select one to replace the current filters with it. A saved filter keeps the title text too, but not the sort order. To delete one, select its trash button twice. You can save up to 50.

When an administrator merges two authors, series, genres, or tags, your saved filters follow the merge. If a saved genre, tag, author, or series no longer exists or is hidden from you, the filter shows **Unavailable** for it.

Clear applied filters when a book seems to be missing. Empty results can mean that no books match, or that an administrator hid the book from your account with [tag visibility rules](library-access.md#tag-visibility-rules).

## Rename or merge authors, series, and other names

Admins and Owners can fix a name that has two spellings, such as `Maren Oldacre` and `Oldacre, Maren`.

1. Open **Authors**, **Series**, **Publishers**, **Genres**, or **Tags**.
2. Open the actions menu. On an author, series, or publisher card, select the ellipsis button beside the name. On any card, you can also right-click it, or press **Shift+F10** while it has focus. The same menu is beside the name on its own page.
3. Select **Rename** to correct the name, or **Merge** to move its books to another name that already exists.

A rename changes the name on every book. A merge moves the books to the destination and deletes the old name. Books are never deleted, and a book keeps its number in a merged series. If the new name already exists, Delb asks you to merge instead. Neither change can be undone in one step.

Delb then updates the metadata inside the book files in the background, as it does after [other catalog changes](reading.md#keep-file-metadata-in-sync-with-the-catalog). A later import or edit that uses the old name creates it again.

Genres and tags can also be deleted. Every book needs an author, so Delb offers no **Delete** for authors, series, and publishers.

### Review similar names

Delb can find most of these for you. Open **Settings → Admin → Similar names**. Each group has two or more names that look like the same author, series, or publisher.

1. Select the name to keep. Delb first selects the one with the most books.
2. Select **Merge**. The other names' books move to it, with the same effects as a merge from the actions menu.

If the names belong to different people or things, select **Not the same**. Delb does not suggest them together again. In a group of three or more, select the **×** beside one name to take only that name out. You can still merge names that you took out from the actions menu.

Delb ignores capitals, accents, punctuation, and the difference between `&` and “and”. It also matches:

- Authors in either order, with initials, or without middle names: `Oldacre, Maren`, `M. Oldacre`, and `Maren Oldacre`.
- Series with or without a leading “The” or a final “Series”.
- Publishers with or without endings such as “Books”, “Press”, or “Ltd”.

It does not find misspelled names, genres, or tags.

## Merge duplicate books

Editors, Admins, and Owners can merge entries for the same book.

1. In **Books**, choose the grid or list view and select **Select**.
2. Select two or more entries for the same book.
3. Open **Actions > Merge books**.
4. Compare the entries and choose the primary book. Select **Merge books** to confirm.

Delb keeps the primary entry and its files, adds missing file formats, and fills blank metadata. It combines authors, tags, genres, and identifiers, then removes the duplicate entries. If two entries have different values for the same identifier type, Delb keeps the primary entry’s value.

Each reader keeps their notes, quotes, progress history, past reads, and Shelf memberships. When a reader has records for the same field on both entries, Delb keeps their primary record. This applies to reading status, ratings, reviews, saved positions, reading preferences, and TBR rationale.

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

- **Ebook files (ZIP)** downloads managed ebook files and a `catalog.json` manifest that lists the exported filenames and any skipped files. Choose **All formats** or filter to EPUB, PDF, MOBI, AZW3, or CBZ. Each ZIP can contain up to 2 GiB of ebook files, with no limit on the number of books.
- **Catalog spreadsheet (CSV)** downloads catalog fields for a spreadsheet.
- **Catalog data (JSON)** downloads the same catalog fields as structured data.

Exports respect your tag visibility rules and include only your own reading status, rating, and progress.

## Arrange your bookshelf

Select **Bookshelf View** in the Books view switcher. The library has one shared bookshelf. Book filters dim nonmatching books without moving them.

The bookshelf shows up to 20,000 books. In a larger library it shows the 20,000 books that were added first, and a notice gives the total. Use the links in the notice to open **All books**, where you can filter the whole library, or **Shelves**, where you can arrange a smaller set. A Shelf can also hold up to 20,000 books.

### Choose a view

The view menu in the bookshelf toolbar changes how the books are arranged. **Custom** is the arrangement made by hand. The other views place every book by rule, and they never change the custom arrangement:

- **By genre**, **By author**, and **By series** put related books together and label each group. A book with several genres stands with the first one in alphabetical order.
- **Skyline** orders the books from tallest to shortest.
- **Styled** groups the books by genre, leaves space between the groups, and lays some books flat.

Choose a view, then change its grouping, order, spacing, or labels in the same menu. **Start each group on a new shelf** keeps groups apart. A view uses the bookcases of the custom arrangement and adds more when it needs them. Pictures appear only in Custom.

Everyone who can see the bookshelf can choose a view, including Readers. Your choice affects only you. Delb remembers it in this browser, separately for the library and for each personal Shelf. To return, choose **Custom**.

If you can arrange the bookshelf, **Use as custom arrangement…** replaces the custom arrangement with the view that you see. In the library, this changes the arrangement for everyone. You can undo it until you leave the page. Select the pencil button in any view to return to Custom and edit it.

### Edit the custom arrangement

Editors and Admins can select the pencil button (**Edit shelves**) to arrange the bookshelf. Readers can browse it. An Editor whose account has tag visibility rules can also only browse it, because the shared arrangement includes books hidden from them.

### Move books

Drag a book to another place on any shelf. The other books move as you drag, so you can see the result before you let go. When a shelf has no room, Delb moves books from its end to the nearest free space and marks them with a dashed outline. If no shelf has room, Delb adds a bookcase. Press Escape to cancel a drag.

Pull an upright book down to lay it flat when there is room. To add a book to a stack, drag it onto the center of a sideways spine. Slide a sideways book along the shelf to keep it flat. Lift it to stand it upright. Use the stack handle to move the whole stack.

Select **Undo** or **Redo** in the toolbar to step through your last 20 changes. You can also use Control+Z and Control+Shift+Z, or Command on a Mac. The history ends when you leave the page or when the library gets new books.

### Select and arrange several books

- Select a book, then hold Shift and select another one to include everything between them.
- Hold Control, or Command on a Mac, and select a book to add or remove it.
- Drag across an empty space to draw a box around several books. Hold Shift to keep the books that are already selected. To start the box on top of a book, hold Control or Command.
- On a touch screen or with a keyboard, turn on **Select more**, then select each book.

Drag any selected book to move all of them. Select an empty space or press Escape to clear the selection.

The bar below the bookshelf shows what you can do with the selection:

- **Gather series** or **Gather author** brings the other books of the selected book's series or author next to it, in order. With several books selected, **Gather together** puts them side by side.
- **Put in order…** sorts the selected books by author, title, series, date published, height, or thickness. They stay in the places that they already use.
- **Lay flat** puts the selected books in one stack. **Stand up** puts them back upright.
- **Left** and **Right** shift one book within its stack.
- **Select shelf** selects every book on the same shelf.

### Change sizes

Drag the top of a selected book to change its height, or its side to change its thickness. For a book that lies flat, the side changes the height and the top changes the thickness. The size snaps to the books beside it, and a label names the book that it matches. Hold Control, or Command on a Mac, to ignore the books beside it and choose any size. When several books are selected, the handle gives all of them the same height. You can also focus a handle and use the arrow keys, with Shift for larger steps. Sizes are shared with everyone, and in a personal Shelf only an Editor or Admin can change them.

Drag the top edge of a shelf to change its height. The bottom of the shelf stays in place. Drag the side of a bookcase to change its width. A bookcase cannot be narrower than its books, and a shelf cannot be shorter than they are. Double-click either edge to fit it to the books.

### Set up all bookcases at once

In edit mode, select **Bookcases** in the toolbar to give every bookcase the same shape. This is the quickest way to arrange a large library. Set the number of shelves in each bookcase, the height of the shelves, and the width of the bookcases. The bookshelf shows the result while you move the sliders, and the panel shows how many bookcases it needs.

**Fill each shelf** closes the gaps between books and moves books up, so you need fewer bookcases. The books keep their order, sizes, and stacks. Turn it off to keep the books on each shelf together, with their gaps. A shelf never becomes smaller than the tallest or widest book.

Select **Apply** to save the result for everyone who sees this bookshelf, or **Cancel** to go back. **Undo** restores the earlier arrangement. Bookcases that become empty are removed. Pictures stay where they are, so you might need to move them.

When a library needs another bookcase, for example after an import, the new one copies the shape of the last one.

### Decorate and change the furniture

To change how the bookcases look, open **Settings → Appearance → Bookshelf**. The setting applies to your account and does not change another reader's bookshelf appearance. Choose one of these designs:

- **Classic** has a wooden frame and a light back panel.
- **Traditional** has dark wood panels and a cornice along the top.
- **Modern** has a pale frame around a back panel in your color.
- **Industrial** has steel posts, wooden shelves, and an open back.
- **Floating** shows only the shelves, without a frame or a back panel.

Choose the color swatch for a custom color, and select **Wood grain** or **Smooth** for the finish. Each preview shows your color and finish. A design never changes the size or the arrangement of the books.

To decorate the bookshelf, select **Add picture** in edit mode and choose an image from your device. Drag the picture anywhere on the bookshelf. Select it to change its size or rotation, or to remove it. Pictures appear in front of books and are shared with everyone who views the library bookshelf. Personal Shelf pictures are private to the Shelf owner. Delb accepts static JPEG, PNG, WebP, and AVIF files up to 10 MB and 24 megapixels.

In edit mode, point at a shelf to show its buttons. The plus button adds a shelf directly above it. The trash button removes an empty shelf. An empty bookcase has a trash button beside its top handle. To add one bookcase to the right, select **Bookcases > Add bookcase**. Drag a bookcase by its top handle to change its order, or focus that handle and use the left and right arrow keys. Select the pencil button again (**Done editing shelves**) to lock the arrangement.

### Look around and save

Bookcases sit on one continuous floor. Hold the right mouse button or hold Space and drag to move freely around the view. On a touch screen, swipe to move around. Focus the bookshelf and use the arrow keys to pan; while a book is focused, use Alt and an arrow key. Select **Center bookshelf** to return to the starting position, or **Fit to window** to see as much of the bookshelf as possible. Use the zoom controls, scroll wheel, or a two-finger pinch to change the display size without changing book dimensions. Scroll-wheel zoom centers on the pointer. Hold Shift while using the scroll wheel to move vertically. The question-mark button in the shelf toolbar shows these tips.

Delb saves the arrangement for everyone. Readers do not see the books that are hidden from them. If a save fails, use **Retry save**. If another editor has a newer arrangement, choose **Load newer arrangement** to discard your unsaved changes and load it. A book without spine artwork wears its own cover: the cover's left edge wraps around the spine, tinted so that the title and author stay readable. Pale covers stay pale, with dark text; all others are darkened, with white text. A long title shrinks to fit on one line, and the author may shorten to a surname to make room. A book without a cover gets a plain colored spine. Artwork loads as you pan toward it.

### Add spine artwork

To add spine artwork, open a book and select **Edit book details**, then **Edit spine** beside the cover. Upload an image and adjust the crop. Select **Done** to close the editor, then **Save** the book to apply the changes. Delb keeps the original upload so you can adjust it later. The spine appears to the left of the cover on the book detail page and on the bookshelf. Editors and Admins can change or remove it; the artwork is shared with everyone who can see the book.

Use the zoom controls or scroll over the preview to inspect it. Drag a zoomed image to pan, or hold Shift while scrolling to move through it. Select **Crop image** and drag an edge or corner handle to crop the original. Use the arrow keys on a focused handle for fine adjustments, or hold Shift for larger steps. Select **Done cropping** to see the result. Zoom and panning only change the editor view.

Under **Settings → Appearance → Cover Style → Cover gloss**, choose **Off**, **Classic**, or **Rounded**. Classic gives the cover a narrow highlight along the left edge. Rounded gives it the softer curve from the dashboard piles. The same choice applies to the dashboard, Books grid and list, and book detail pages.

Use **Spine gloss** to change the highlight on bookshelf spines and spine artwork on the book detail page. To hide or show spine artwork next to the cover on book detail pages without changing bookshelves or the book editor, use **Show spine on book details**. **Grayscale covers and spines** applies to both.

The **Covers per author**, **series**, **publisher**, and **tag or genre** settings in the same group limit the preview covers on each browse card, up to 25. Under **Book Grid**, turn on **Stretch covers to fill each row** to let covers grow past the chosen **Cover size**, or turn it off to keep a fixed width.

To generate a spine, an administrator must first connect a ChatGPT account under **Settings → Admin → Spine generation**. All book editors use that shared connection. The book must have a saved cover. In **Edit spine**, select **Generate preview**. Delb sends the saved cover and your instructions to OpenAI. To change the result, add instructions and select **Update preview**. Adjust the crop, select **Done**, and save the book to share the result. Generation is experimental and depends on the connected account's access to the Codex image service. The image dimensions may differ from the requested shape. An administrator can edit the shared prompt template under **Settings → Admin → Spine generation**. Changes apply to future previews and updates.

If a preview fails, the message in the editor says what went wrong, such as a usage limit, a rejected connection, or a request that took too long. An administrator can find the failed step and the underlying reason under **Settings → Admin → Logs**. Search for `spine generation failed`.

When the saved book belongs to a series, Delb shows the other series spines that you can access. Scroll across the spines and select the ones to send to OpenAI as visual references. You can select up to 15 for a new preview, or 14 when updating one because the existing preview also counts as an image. Refresh the list if the series artwork has changed.

## Make a personal Shelf

Select **Shelves** in the navigation, then select **Create Shelf** and enter a name. Your Shelves are private. A Shelf starts empty and can contain any book that you can see. The same book can appear on more than one Shelf.

Open a Shelf and select **Add books**. Search by title, author, or ISBN, or browse your library. You can select books across searches before adding them. Books already on the Shelf are marked. You can also select books in the Books view and choose **Actions > Add to Shelf**.

On a book's detail page, open **My reading**. Under **Shelves**, each of your personal Shelves appears as a button, and the Shelves that contain the book show a check mark. Select a Shelf to add or remove the book. **New shelf** creates a Shelf with the book on it, and **Manage** opens your Shelves.

Use the view controls to switch between details, a grid, a list, and a visual bookshelf. New books are placed after the existing books in the visual view. Select **Edit shelves** to arrange them. Positions and orientations belong to the Shelf. A book's spine size and artwork belong to the book and are shared wherever it appears. Only Editors and Admins can change its size.

Select **Remove books** to remove entries from a Shelf. The books remain in the library. If a book is hidden from your account, it is hidden from your Shelves and its placement is remembered. When access returns, Delb restores the position if it fits; otherwise it places the book in the next available space.

## Change the view

Use the view switch on **Books**, a Shelf, or an author, publisher, genre, or tag page. These pages share one choice:

- **Details** shows a large cover with the title, authors, and the start of the description.
- **Grid** shows covers with the fields that you choose.
- **List** shows one row for each book, with a column for each field.

[To be read](reading.md#order-your-to-be-read-queue) has the same three views and a **Pile**, and it remembers its own choice.

## Change the grid or list

1. Select **Grid View** or **List View**.
2. Open the adjacent view-settings button.
3. Choose the fields to show and change their order.

Changes apply immediately and save through your account settings. Grid and list preferences are independent. Covers remain visible even when you hide all metadata fields. Grid cards omit missing values. List cells show a dash for missing values and limit long content to three lines.

Open book details to read a full description or other truncated values. If a separate mobile profile is enabled, mobile field choices can differ from desktop choices.

Continue with [library access](library-access.md). See [browse and search request flows](../developing/core-workflows.md#browse-and-search), [view preferences](../developing/reference/library-layout.md#navigation-and-book-views), and [settings synchronization](../developing/reference/settings.md).
