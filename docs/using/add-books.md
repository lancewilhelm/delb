# Add books

Sign in before adding a book. Adding books requires the Editor or Admin [server role](library-access.md#server-roles). Readers do not see **Add book**.

Open **Add book** in the header. The **Add books** window has four tabs: **Upload**, **Search**, **Scan**, and **Manual**. Every new book goes into the shared library. The window stays open until you select **Done**, so you can add several books.

Each tab lists what it did with each book. **Undo** beside a book deletes the entry that you just added, with its file. If Delb only marked an existing book as a physical copy, **Undo** removes that mark and keeps the book. A replaced file has no **Undo**. The lists clear when you close the window, but anything that still needs you stays.

## Upload ebook files

1. Select **Upload**.
2. Drop files into the upload area, or select it to choose EPUB, PDF, MOBI, AZW3, CBZ, CBR, CB7, or CBT files.

The files upload right away, one after another. You can close the window while they upload. A file that fails stays in the list with the reason, and the others continue. Reloading or closing Delb stops uploads that have not finished.

Delb extracts embedded metadata and covers from EPUB, MOBI, AZW3, and comic uploads, and it stores all uploaded files in its managed library. Review the imported details after upload.

### Add comics

A comic is a CBZ, CBR, CB7, or CBT file: a ZIP, RAR, 7z, or tar archive with one image for each page. Delb converts the other three to CBZ when you add them, with the same images, and does not keep the original file. A comic with the wrong extension, such as a RAR archive named `.cbz`, works too. An archive with a password cannot be added. Delb reads JPEG, PNG, WebP, GIF, AVIF, and BMP pages. If the archive has a `ComicInfo.xml` file, Delb takes the title, series, number, first writer, genres, summary, date, and language from it. Otherwise the book gets the name of the file. The cover is the page that `ComicInfo.xml` marks as the front cover, or the first page.

An ebook or comic file can be up to 512 MiB. If you saved a list of file extensions for the Dropbox folder before Delb supported these comics, add `.cbz`, `.cbr`, `.cb7`, and `.cbt` to it under **Settings → Admin → Dropbox**.

## After you add a book

If a book finishes after you close the window, a notice at the bottom of the screen confirms it, such as "Added _Title_". Select **Open book** in the notice to open the new book. When several books finish, the notice counts them instead, such as "Added 3 books". It closes after a few seconds and stays open while the pointer or focus is on it.

The dashboard's **Recently added** row and Library art show the new book right away, and so does the Books page. Other pages keep what they show until you open them again.

## Search for a book

This tab needs outbound access to an enabled metadata provider. Google Books uses a public API and supports an optional administrator-configured API key to avoid shared quota limits. Hardcover requires an administrator-configured token. When Hardcover is available, you can choose which providers to search.

1. Select **Search**.
2. Enter a title, author, or ISBN, and select **Search**.
3. Select **Add** beside the right book.

Select **I have a physical copy** first if you own the book on paper. The choice applies to every book that you add until you close the window.

Select the bookmark button beside a result to put it on [your wishlist](wishlist.md) instead. Select it again to take it off.

A result that is already in your library says so. It offers **View**, or **Mark physical** if you selected **I have a physical copy** and the book has no mark yet.

This creates a catalog entry, not a downloadable ebook. A downloaded cover does not count as an ebook file. Delb imports the selected record as a whole. The editor's metadata search supports selecting individual fields.

## Scan physical books

1. Select **Scan**, then **Add to library**. The other choice, **Do we have it?**, [checks a book](wishlist.md#check-a-book-in-a-shop) without adding it. Delb remembers your last choice.
2. On a phone, select **Start camera**, allow the camera, and point it at the barcode on the back of the book. You can also use a handheld scanner that sends Enter, or type the ISBN and press Enter.
3. Scan the next book. You do not need to wait for the first one. The newest scan is at the top with its details.

Every scanned book is recorded as a physical copy:

- If the library has the book, Delb marks it. This also works when the metadata provider is unavailable.
- If the library does not have it, Delb asks the default metadata provider and adds the book from its record. If the default provider has no record, Delb asks the other provider when it is configured.
- If the library has a book that might be the same, choose **Same book** or **Different book**. Select **Review** first if the scan is further down the list.
- If no provider has the ISBN, select **Search by title** or **Enter details**.
- If the book is on your wishlist, Delb takes it off. **Undo** puts it back.
- If there is no signal, Delb saves the ISBN and adds the book when you are back online.

The camera needs Delb to be open over HTTPS. It works in the browser and in the installed app. The picture stays on your phone; only the ISBN goes to your Delb server. If the barcode is not an ISBN, look for one that starts with 978 or 979. Some paperbacks have it inside the front cover. The camera turns off when you leave the tab or the app. If the picture stops, select **Start camera** again.

A number on the **Scan** tab counts the scans that need you. They stay in this browser after you close the window or reload the page, until you resolve or remove them. Signing out clears them.

## Enter a book manually

1. Select **Manual**.
2. Enter at least a title and an author. Separate several authors with commas.
3. Select **Add book**.

The form clears for the next book. Select **More fields** to continue in the full editor with what you typed. That editor creates the book when you select **Create**. A manual entry can represent a physical book without an ebook file.

## Resolve a possible duplicate

When a book might already be in the library, its row shows **Review**. Compare it with the matches that you can see, and choose one:

- **Same book** keeps the existing entry. For a physical book, Delb also marks it.
- **Same book, replace file** appears for uploads. It replaces the existing entry's file and details with the upload.
- **Different book** adds a separate entry.
- **Skip** adds nothing.

Administrative health checks report possible duplicates without merging or deleting them.

If your role changes to Reader while the window is open, Delb rejects the request. For storage errors after an interrupted operation, use the [storage recovery guide](../hosting/storage-recovery.md).

Continue with [finding books](find-books.md). See [ingestion request flows](../developing/core-workflows.md#add-a-book) and the [metadata reference](../developing/reference/metadata.md) for backend behavior.
