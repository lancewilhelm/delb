# Add books

Sign in before adding a book. Adding books requires the Editor or Admin [server role](library-access.md#server-roles). Readers do not see **Add book**.

Open **Add book** in the header. The dialog has **Upload files**, **By metadata**, and **Manual entry** modes. Every new book goes into the shared library.

## Upload ebook files

1. Select **Upload files**.
2. Drop files into the upload area, or browse for EPUB, PDF, MOBI, AZW3, CBZ, CBR, CB7, or CBT files.
3. Select **Upload**.

Delb extracts embedded metadata and covers from EPUB, MOBI, AZW3, and comic uploads, and it stores all uploaded files in its managed library. Review the imported details after upload.

### Add comics

A comic is a CBZ, CBR, CB7, or CBT file: a ZIP, RAR, 7z, or tar archive with one image for each page. Delb converts the other three to CBZ when you add them, with the same images, and does not keep the original file. A comic with the wrong extension, such as a RAR archive named `.cbz`, works too. An archive with a password cannot be added. Delb reads JPEG, PNG, WebP, GIF, AVIF, and BMP pages. If the archive has a `ComicInfo.xml` file, Delb takes the title, series, number, first writer, genres, summary, date, and language from it. Otherwise the book gets the name of the file. The cover is the page that `ComicInfo.xml` marks as the front cover, or the first page.

A file can be up to 100 MiB. If you saved a list of file extensions for the Dropbox folder before Delb supported these comics, add `.cbz`, `.cbr`, `.cb7`, and `.cbt` to it under **Settings → Admin → Dropbox**.

Uploads run sequentially in the dialog. The dialog closes after the last file. If a file fails, the dialog stays open with the error and keeps that file and the files after it.

## After you add a book

A notice at the bottom of the screen confirms each book that you add from any page, such as "Added _Title_". Select **Open book** in the notice to open the new book. When you upload several files, the notice counts them instead, such as "Added 3 books". The notice also reports a replaced entry or an existing entry that you chose to keep after a duplicate review. It closes after a few seconds and stays open while the pointer or focus is on it.

The dashboard's **Recently added** row and Library art show the new book right away, and so does the Books page. Other pages keep what they show until you open them again.

## Add a book from metadata

This mode needs outbound access to an enabled metadata provider. Google Books uses a public API and supports an optional administrator-configured API key to avoid shared quota limits. Hardcover requires an administrator-configured token.

1. Select **By metadata**.
2. Enter an ISBN, title, or author query.
3. Select **Add top result** to accept the best match, or **Search results** to choose a result.
4. Review the imported book details.

This creates a catalog entry, not a downloadable ebook. A downloaded cover does not count as an ebook file. The Add book flow imports the selected record as a whole. The editor's metadata search supports selecting individual fields.

To scan physical books, select **Mark as a physical copy** and **Keep open and refocus after each add**. Scan an ISBN with a barcode scanner that sends Enter, or type it and press Enter. Delb adds the top result and keeps the physical-copy option selected for the next book. The option resets when you close the dialog. It also applies when you choose a search result or resolve a duplicate; leaving it unchecked does not remove a mark from an existing book.

## Enter a book manually

1. Select **Manual entry**.
2. Open the blank editor.
3. Enter at least a title and an author.
4. Select **Create**.

The entry is created when you select Create. The dialog describes this as saving, but the blank editor's button is labeled Create. Leaving the blank editor before submission does not create a book. A manual entry can represent a physical book without an ebook file.

## Resolve a possible duplicate

Review the matches that you can see before creating an independent entry. You can use the existing entry, replace it, create an independent entry, or cancel. Independent entries may represent the same title. Administrative health checks report possible duplicates without merging or deleting them.

If your role changes to Reader while the dialog is open, Delb rejects the request. For storage errors after an interrupted operation, use the [storage recovery guide](../hosting/storage-recovery.md).

Continue with [finding books](find-books.md). See [ingestion request flows](../developing/core-workflows.md#add-a-book) and the [metadata reference](../developing/reference/metadata.md) for backend behavior.
