# Read books and track progress

Sign in and open a visible book's detail page. Reading status, ratings, reviews, notes, quotes, position, and progress belong to your account, even when the book is shared.

Use **Book** below the jacket for the description, edition details, files, and copies. **My reading** shows your progress history, dates, rating, review, notes, quotes, and shelves. A book marked **Reading** opens in **My reading**. You can read, download, share, change status, or log progress from either view.

Editors can select **Edit**, after **Share** in the book's actions, to change catalog fields in place. **Save** applies the draft. **Cancel** lets you discard it or keep editing. Personal reading actions save independently. Under **Files and copies**, **Add a format** attaches a file and **Replace** changes the selected file in the same format. Both ask for confirmation. Replacing an EPUB clears exact saved reading positions for all readers of the book while keeping their reading status and progress history.

Choose **Settings → Appearance → Font → Book title font** to use PT Serif or Noto Serif for titles on the details page. You can also search for **book title font** in the search window. The default follows your interface font.

## Read an EPUB

1. Open a book with an EPUB file.
2. Select **Read book**. The reader opens at your saved place.
3. Turn pages with the arrow buttons, the left and right arrow keys, Page Up and Page Down, or the space bar. On a touch screen, tap near the left or right edge or swipe.
4. Select **Table of contents** to jump to a chapter. The header shows the chapter that you are in.
5. Press Escape to close an open panel. Press it again to return to the book details.

The bar at the bottom shows how much reading time is left in the chapter and how far you are through the book. Delb learns your pace as you turn pages in the Pages layout, and only you can see it. Select the time to show the time left in the whole book, and select it again to show the pages left in the chapter. The time for the book is an estimate, and leaves out notes and an index at the end. The progress bar has one segment for each chapter. Drag it to jump to another part of the book.

When you jump to another part of the book from the contents, a search result, a link, or the progress bar, the bottom bar shows **Back to** with the place that you left. Select it, or press Backspace, to return. After you go back, **Forward to**, or Shift+Backspace, returns to the later place until your next jump. Delb remembers each jump until you close the reader. Turning a page is not a jump.

In a window at least 1024 pixels wide, the contents and search panel opens beside the text, so you can keep reading while it is open. In a narrower window, it opens over the page.

![EPUB reader showing one column of text, the chapter name, and a progress bar with one segment for each chapter](../images/reader.png)

Double-click a word, or press and hold it on a touch screen, to see its definition in a card. You can also select a phrase of up to four words. The same card has buttons to [highlight](#highlight-text-and-bookmark-pages) and copy the text. The dictionary is English, is based on [Open English WordNet](https://en-word.net/), and comes with Delb, so it works without an internet connection. It has nouns, verbs, adjectives, and adverbs, but not words such as `the` or `whom`. Select elsewhere on the page or press Escape to close the card.

Select **Search in book**, or press `/`, to find a word or phrase. Results appear as you type, and search ignores accents, so `angstrom` finds `Ångström`. Select a result to open its page with the match highlighted. The highlight goes away when you turn the page or close search. After 500 matches, select **Search for more** at the end of the list to continue.

When you turn past the end of the book, Delb offers to mark it as finished and then to rate it. If notes, an index, or similar pages follow the text, the offer comes before them, and **Continue to the notes** opens them. If the book has a number in a series, the finished message also shows the next book that you can see, and tells you when numbers between the two are not in the library. Select **Read next** to open it. Delb never changes the status on its own, and it asks once each time that you open the book. Books that are already finished, and [temporary links](#share-a-temporary-link), have no offer.

Links inside the book work as they do in other readers. A footnote link opens the note in a card over the page. Select **Go to note** to open the page that it is on, or press Escape to close the card. If a note has pictures or tables, or Delb does not recognize it as a note, the link opens its page instead. Some books link to an appendix or a large picture that is not part of the reading order. It also opens in a card, and **Open in new tab** shows the original file. Links to websites open in a new browser tab.

Select **Reader settings** (the **Aa** button) to change how the book looks. Your choices are saved to your account:

- **Typeface**: Charis, Literata, Geist, or **Original**, which uses the book's own fonts. Delb includes these fonts, so the book looks the same on every device.
- **Theme**: Light, Sepia, Gray, Shadow, or App, which follows your app theme. The dark themes also recolor text that the book styles itself.
- **Text opacity**: fades the book's text toward the page color, from 100% down to 30%. With a dark theme, this makes the screen dimmer for reading at night. Select **Dim toolbars and menus too** to fade the toolbars, the contents and search panel, and the settings by the same amount.
- **Size** of the text.
- **Line spacing**: Compact, Normal, or Relaxed.
- **Layout**: **Pages** turns pages like a printed book. **Scroll** shows one chapter as a long page; scroll past the end to move to the next chapter.
- **Columns**: in Pages layout, **Single** shows one column of text and **Double** shows two pages side by side. The **Columns** choice appears only when the window is wide enough for two pages.
- Under **More options**: **Alignment** (the book's own alignment, left-aligned, or justified with hyphenation) and **Line length** (narrow, medium, wide, or the full width of the window).

With a mouse, select **Focus mode**, or press F, to hide the toolbars. Press F or Escape to bring them back. On a touch screen, the toolbars start hidden, and a tap in the middle of the page shows or hides them.

The reader keeps the screen awake while it is open, where the browser supports this. It saves your place as you read and again when you switch tabs or close the window.

The reader cannot open an EPUB that is protected with DRM. Upload a DRM-free copy instead.

For MOBI or AZW3, you can download the file for an external reader, or an editor can convert it to EPUB. A reference-only entry has no file to read or download.

### Highlight text and bookmark pages

1. Select text on the page. A card opens beside it.
2. Select a color to highlight the text, or **Note** to highlight it and write a note.
3. Select a highlight to change its color, edit its note, copy it, or delete it. After you delete one, **Undo** brings it back for a few seconds.

Select the bookmark button, or press **B**, to mark the page. Do it again to remove the bookmark.

**Highlights and bookmarks** lists both in reading order. Select one to open its page. **Copy highlights as Markdown** copies every highlight with its note. Highlights also appear on the book page, under **My reading** and **Quotes**, where **Open in reader** returns to the passage.

This works in EPUB and PDF files. A highlight in a PDF must stay within one page, and a scanned PDF without text has nothing to select. Only you can see your highlights, notes, and bookmarks. A temporary link has none of these.

If an editor replaces the book file, your highlights and notes stay in the list. Delb draws a highlight on the page only where the new file has the same words in the same place.

### Convert MOBI or AZW3 to EPUB

Editors and Admins can convert an unencrypted MOBI or AZW3 file into an EPUB directly inside Delb. The quickest way is from the reader: on a book that has only MOBI or AZW3 files, select **Read book**, then select **Convert to EPUB**. The reader opens the new EPUB when the conversion finishes. Readers who cannot edit the book see a message that asks them to have an editor convert it.

To choose the source file or replace an existing EPUB, use the book page:

1. Open the book detail page and go to **Files and copies**.
2. Select **Convert to EPUB** (if the book has both AZW3 and MOBI files, choose which source file to convert).
3. If the book already has an EPUB, confirm the replacement dialog.

Conversion runs in the background and continues even if you leave the book page. Returning to the book page shows whether the conversion is queued, running, ready, or failed, with a **Retry** button after a failure. Conversion leaves the original MOBI or AZW3 file unchanged and attaches the new EPUB to the same book entry.

To convert several books, open **Books → Select**, pick the books, and choose **Actions → Convert to EPUB**. Delb shows how many conversions it queued and how many books it skipped. Bulk conversion prefers AZW3 when both formats are present, keeps the source files, and skips books that already have an EPUB. Open **Files and copies** on an individual book to see its conversion status. Admins and the Owner can also [queue eligible books across the library](../hosting/health-checks.md#convert-mobi-and-azw3-files).

DRM-protected MOBI and AZW3 files cannot be converted and show a clear error message. When conversion replaces an existing EPUB, Delb keeps the existing file until the new EPUB is ready and then clears exact saved reading positions for all readers of that book while preserving reading status and progress history. If a conversion fails, the existing EPUB and saved reading positions stay intact.

### Keep file metadata in sync with the catalog

When an editor saves catalog changes, Delb queues a background update for the book's EPUB, PDF, MOBI, and AZW3 files. Delb writes the catalog title, authors, description, publisher, publication date, language, genres and tags, and ISBN. EPUB and PDF also support series. A catalog save succeeds even if a file update fails, for example when a MOBI or AZW3 has DRM or a PDF is signed, encrypted, or damaged. Metadata-only updates preserve exact saved reading positions for all readers.

Open the book and select **Edit**. Under **Files and copies**, Delb checks each EPUB, PDF, MOBI, and AZW3 against the catalog.

- When fields differ, expand **Catalog vs. File** to see the differences for each format. Select **Sync metadata to file** or **Sync metadata to files** to write the catalog values.
- When the files match, select **Check metadata** to compare them again.
- When an update fails, Delb keeps the error visible across reloads and restarts and offers **Retry**.

To check older books across the library, an Admin or Owner can select **Run deep checks** under **Settings → Admin → Library**, then select **Sync out-of-sync book files** to queue updates for mismatched EPUB, PDF, MOBI, and AZW3 files.

## Read a PDF

1. Open a book with a PDF file and select **Read book**. If the book also has an EPUB, select **Read PDF**.
2. Scroll through the pages, or use the arrow buttons, the left and right arrow keys, or the page-number field in the bottom bar.
3. Select **Table of contents** to jump to a chapter, if the PDF has an outline. The header shows the chapter that you are in, and the progress bar has one segment for each chapter.
4. Press Escape to close an open panel. Press it again to return to the book details.

The PDF reader shares the look and controls of the EPUB reader, including the **Back to** button after a jump. The contents and search panel opens beside the page in a wide window, focus mode hides the toolbars, and the reader keeps the screen awake while it is open.

Select **Search in book**, or press `/`, to find a word or phrase. Results show the page and chapter of each match. Select a result to open its page with the match highlighted. The highlight goes away when you move to another page or close search. After 500 matches, select **Search for more** at the end of the list to continue. You can also select and copy the text on a page. Selecting a word shows its definition, as it does in an EPUB. Search and selection work only when the PDF contains text; a scanned PDF without a text layer has nothing to find.

Use the plus and minus buttons in the header to zoom, and select the zoom percentage to fit the page again. On a phone, the zoom buttons are in **Reader settings**. The settings also offer:

- **Theme**: colors the area around the page. The page itself keeps the colors of the PDF.
- **Text opacity**: fades the pages toward the theme color, so a white page turns gray on a dark theme. **Dim toolbars and menus too** fades the reader's controls as well. These choices are shared with the EPUB reader.
- **Layout**: **Scroll** shows the pages one after another. **Pages** shows one page at a time and fits it to the window.
- **Columns**: in Pages layout, **Double** shows two pages side by side, like an open book. The **Columns** choice appears only when the window is wide enough. This choice is shared with the EPUB reader.
- **Download PDF**, which opens the file in another reader.

PDFs open in Scroll layout until you choose Pages. The layout choice for PDFs is separate from the one for EPUBs.

Turning past the last page offers to mark the book as finished and shows the next book in its series, as in the EPUB reader.

The PDF reader saves your page for your account and restores it when you return. Progress sync uses the displayed page divided by the PDF's actual page count; when enabled, the latest logged percentage can also select the opening page. Replacing the file starts at page 1 unless progress sync supplies a position. A book has one saved position, so switching between EPUB and PDF replaces that position.

Annotations, interactive forms, and password-protected files are not supported. See the [PDF reader reference](../developing/reference/pdf-reader.md) for file access and persistence details.

![PDF reader with the contents panel beside a page, and a progress bar with one segment for each chapter](../images/pdf-reader.png)

## Read a comic

Delb reads CBZ comics and manga in the browser. Open the book and select **Read**.

- **Turn pages** with the arrow keys, the buttons at the sides, or a swipe. **Space** moves down a page that is taller than the screen, then turns it. On a touch screen, tap near the left or right edge to turn the page, and tap the middle to show or hide the toolbars.
- **Two pages** appear side by side when the window is wide enough. The cover and drawings that span two pages stay alone.
- **Zoom** with the buttons at the top, or with **+**, **−**, and **0**.
- **Contents** appears in the toolbar when the file names its chapters.

Open **Reader settings** to change how comics look:

| Setting                     | What it does                                                                                                         |
| --------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| **Layout**                  | **Pages** turns pages. **Panels** shows one panel at a time. **Scroll** joins them into one strip, as webtoons need. |
| **Show**                    | One page or two pages at a time.                                                                                     |
| **Fit**                     | Fit the whole page on the screen, or fill the width and scroll down.                                                 |
| **Direction of this comic** | Left to right, or right to left for manga.                                                                           |

**Panels** suits a small screen. Each turn moves to the next panel, and then to the next page. Delb finds the panels by the empty space between them. A page without clear gaps, such as a full-page drawing, shows whole. Delb can miss a panel or join two of them, so switch to **Pages** when something looks wrong.

Manga opens from right to left when its `ComicInfo.xml` says so. For other files, choose the direction yourself. This browser remembers it for that comic. The other settings apply to every comic and follow your account.

Delb saves your page, as it does for other books. Highlights, bookmarks, and search are not available in comics. Delb does not write metadata changes into CBZ files, and it cannot send them to a Kindle. See the [comic reader reference](../developing/reference/comic-reader.md) for details.

## Send a book to Kindle

Delb sends books to your Kindle by email. An admin chooses a server-wide sender in **Settings → Admin → Kindle**. Delb can send through an SMTP relay or a Gmail OAuth connection. Every reader's books come from that sender's address.

1. Find your device's Send to Kindle email under **Manage Your Content and Devices → Preferences → Personal Document Settings** in Amazon.
2. In Delb, open **Settings → Connections → Kindle** and save your device's email address.
3. The same page shows the address that Delb sends from. Select **Copy**, and add that address to the **Approved Personal Document E-mail List** in Amazon's Personal Document Settings. See [Amazon's instructions](https://digprjsurvey.amazon.com/csad/help/node/GX9XLEVV8G4DB28H). If the page says **Ask a Delb admin to set up Send to Kindle**, no sender is set up yet.
4. Open a book with an EPUB or PDF and select **Send to Kindle**. Choose the file and confirm the address.
5. When Delb says that the mail server accepted the book, connect your Kindle to Wi-Fi and sync. Amazon can take time to process the file and may email you if it needs confirmation.

Gmail OAuth sends files up to 23 MiB. The SMTP relay has its own limit, which the **Send to Kindle** dialog shows. For larger files, download the EPUB or PDF on a phone or computer and upload it through [Amazon Send to Kindle](https://www.amazon.com/sendtokindle).

Earlier versions of Delb let each reader connect their own Gmail account. This upgrade removes those connections from Delb. Any active grants stay in Google until you revoke them. If you connected your Gmail before, remove Delb on [Google's third-party apps and services page](https://myaccount.google.com/connections).

### Set up SMTP sending (admins)

1. Open **Settings → Admin → Kindle** and select **SMTP**.
2. For Gmail, select **Use Gmail settings** to fill in `smtp.gmail.com` and port `465`. Enable 2-Step Verification and create a [Google App Password](https://myaccount.google.com/apppasswords). Enter your full Gmail address as the sender and username, then paste the App Password.
3. For another provider, enter its SMTP host, port, and authorized sender address. Delb uses implicit TLS on port `465` and requires STARTTLS on other ports. If the relay requires a login, enter its username and password.
4. Select **Save and use SMTP**. The change applies to the next delivery. Ask readers to approve the address shown under **Active sender** in Amazon.

When both methods are configured, open the other method and select **Use SMTP for deliveries** or **Use Gmail OAuth for deliveries**. Delb keeps both sets of settings. If you change the active sender address, readers need to approve the new address in Amazon.

### Set up Gmail sending (admins)

An admin connects one Gmail account on the **Gmail OAuth** panel in **Settings → Admin → Kindle**. When Gmail OAuth is active, Delb sends every reader’s Kindle deliveries from that account. You create the Google sign-in yourself in a free Google Cloud project. Delb then asks Google for one permission, `gmail.send`, and nothing else.

Before you connect, know these things:

- Google's `gmail.send` permission lets an app send any email as the account that you connect. Delb asks for that permission alone, so it can't read the account's mail.
- Delb uses the account only to send books that readers choose to their own Kindle addresses.
- Every reader's deliveries come from this one address. Create a Gmail account just for Delb deliveries instead of connecting your personal account.
- A personal Gmail account can send about 500 emails a day, and each book counts as one email. See [Gmail sending limits](https://support.google.com/mail/answer/22839).
- Delb stores the client secret and Gmail token encrypted on the Delb server. Anyone who runs the server and holds its secret key could use them.
- You can revoke access at any time with **Disconnect Gmail** in Delb, or on [Google's third-party apps and services page](https://myaccount.google.com/connections) while you are signed in to the connected account.
- Delb isn't affiliated with Google or Amazon.

To connect Gmail:

1. [Create a Google Cloud project](https://console.cloud.google.com/projectcreate).
2. In that project, [enable the Gmail API](https://console.cloud.google.com/apis/library/gmail.googleapis.com).
3. In [Google Auth Platform](https://console.cloud.google.com/auth/overview), set up the consent screen with the user type **External**. Add the Gmail address that you will connect as a test user.
4. On the [Audience page](https://console.cloud.google.com/auth/audience), select **Publish app** so that the publishing status is **In production**. While the status is **Testing**, Google ends the connection after 7 days. In production, Google shows an "unverified app" warning when you connect. That warning is expected for an app that only this server uses.
5. On the [Data access page](https://console.cloud.google.com/auth/scopes), add only the `https://www.googleapis.com/auth/gmail.send` scope.
6. On the [Clients page](https://console.cloud.google.com/auth/clients), create a client with the application type **Web application**. Under **Authorized redirect URIs**, add the address that Delb shows in **Settings → Admin → Kindle**. Select **Copy** in Delb to copy it.
7. In Delb, enter the Gmail address, the client ID, and the client secret. Select **Connect Gmail**.
8. Sign in to Google with the same Gmail account. On the unverified app warning, select **Advanced** and continue. Allow Delb to send email.

Delb returns you to **Settings → Admin → Kindle**, which shows **Connected as** the Gmail address. Gmail sends from the account that you signed in with, so enter that account's address in Delb. Readers then see the address under **Settings → Connections → Kindle** and approve it in Amazon.

Check **Active sender** after you connect Gmail. If SMTP is active, select **Use Gmail OAuth for deliveries** to switch. If you disconnect the active Gmail connection, Delb uses the configured SMTP relay when one is available. If Google rejects an expired Gmail grant, an admin can switch to SMTP or reconnect Gmail.

If Google grants any permission besides `gmail.send`, Delb revokes it, refuses the connection, and saves nothing. Remove the extra scopes from your Google Cloud project and connect again. If readers report that Gmail access expired or was revoked, select **Reconnect Gmail**. Leave the client secret empty to reuse the saved one.

To stop sending from Gmail or change the Gmail address or client ID, select **Disconnect Gmail**. Delb asks Google to revoke its access and deletes the saved client secret and token. The connection belongs to the server, so it stays in place when the admin who connected it is deleted.

### Use the Kindle browser

On your Kindle, open **Web Browser** from the home menu and enter your Delb address. Delb opens the Kindle view, a simpler version of Delb made for E Ink screens. Sign in with your usual Delb account. You can bookmark the address.

The Kindle view has the main parts of Delb:

- **Home** shows the books that you are reading, your next books to read, and recently added books.
- **Books** shows covers that you can search by title or author and sort by date added or title. Use **Previous** and **Next** to move between pages.
- A book's page shows its details. Under **My reading**, choose a status and a rating. Download the EPUB or PDF, or send it to your Kindle.
- **To be read** lists your TBR queue in order.
- **Shelves** lists your Shelves and their books.

To use the usual Delb app on the Kindle, select **Full app**. Delb then keeps opening the full app on that Kindle. To go back, open the **Open the Kindle view** link on the full app's loading screen or enter `/kindle` after your Delb address. Some Kindles cannot run the full app. When the browser identifies itself as a Kindle, the full app starts the dashboard without the cover drop and wall animations.

If your Kindle opens the full app without asking, its browser doesn't identify itself as a Kindle. Add `/kindle` to your Delb address to open the Kindle view.

### Track your reading on the Kindle

A book's page in the Kindle view has the same reading tools as the full app. Only you can see what you enter.

- Under **My reading**, enter a page under **Log your page** and select **Save**. Change **of 342** to **%** to log a percentage instead. The date starts at today. Your latest progress and your progress history appear above and below the form.
- Under **Rating and review**, select **Write a review** or **Edit review**. Select **Contains spoilers** if the review reveals the plot. To remove the review, clear the text and select **Save review**.
- Under **Notes**, select **Add note**. The page starts at the last page that you logged. Select **Edit** on a note to change its text or to delete it.

Reviews and notes are plain text. After you save, the page opens at the section that you changed. Quotes are available only in the full app.

### Browse the catalog on the Kindle

Select **More** in the Kindle view's top bar to open **Authors**, **Series**, **Publishers**, **Genres**, or **Tags**. Each list shows how many of its books you can see, and you can filter it by name. Select a name to see its books. A series lists its books in series order.

On a book's page, the series, authors, publisher, genres, and tags link to these lists.

## Mark available copies

On the book details page, use the physical copy and audiobook copy switches under **Files and copies**. Editors and Admins can change these marks. Everyone who can see the book sees the same marks. An unmarked copy does not mean that no copy exists. These marks do not add files or audiobook playback.

To update several books, select them in **Books**, then choose **Actions → Set copies**. For each copy type, choose **Mark available**, **Clear mark**, or **Leave unchanged**, then select **Apply**. Delb reports how many books it skipped because you could not edit them.

To show copy icons on covers, enable **Physical and audiobook badges** under **Settings → Appearance → Cover Style**. The setting is personal and starts disabled.

## Set a reading status

1. Open the book detail page.
2. Choose **To be read**, **Reading**, **Finished**, **DNF**, or **No status** under **Status**.
3. Review the dates and edit them if needed.

Choosing Reading, Finished, or DNF fills in today's date for that status: the start date, the finish date, or the stop date. Delb doesn't invent other dates. For example, finishing a book doesn't set a start date. Every date is optional. Select the clear button next to a date to remove it, and the status stays the same. This is useful when you don't remember when you started or finished a book.

To enter a date, type it or choose it from the calendar. Delb saves the date when you leave the field, press Enter, or pause after completing it. If you leave a date half typed, the field goes back to the saved date.

Finished with a finish date creates a 100% progress entry on that date. DNF records a stop date without creating a progress entry. Returning to To be read clears the reading dates. Clearing status removes the status record. For a book that you finished before, see [Read a book again](#read-a-book-again).

### Read a book again

To start a finished book again, change its status to **Reading**, or to **To be read** to queue it first. Delb moves the finished dates to **Past reads** under **My reading**, sets a new start date, and restarts your progress at 0%. Every read counts in your year on the dashboard. If you finished the book today, Delb treats the change as a correction and keeps no past read.

Under **Past reads** you can also:

- Select **Add** to record an earlier read, for example from before you used Delb. Both dates are optional, but only a read with a finish date counts in a year.
- Select **Edit** or **Delete** beside a read to correct it.

Your rating, review, notes, and quotes belong to the book, not to one read. Your saved place in the reader also stays, so go back to the beginning when you open the book. In **Books**, finish-date filters and sorting use only the latest read, and only while the book is marked **Finished**.

To change status or run quick actions while browsing, right-click a book cover (or long-press on touch devices, or press `Shift+F10` from the keyboard). Choose a status under **Reading status** (or **No status** to clear it); a check marks your current choice. From the same menu you can add the book to Shelves, download its files, send it to Kindle, and (for editors and administrators) edit metadata or delete the book. This works in grid view, list view, and on dashboard reading cards, including books without ebook files. Exit bulk selection mode to use the book actions menu.

The menu closes after a successful save. The book's status updates in place, preserving your scroll position and loaded pages. A book leaves a filtered view if its new status no longer matches. Other loaded books stay in place. If saving fails, the menu shows an error and lets you retry.

To show status icons on covers, enable **Reading status badges** under **Settings → Appearance → Cover Style**. Badges start disabled. A bookmark means To be read, an open book means Reading, a check means Finished, and a circle-slash means DNF. Books with no status have no badge. Badges use your theme's accent color.

Changes affect your account's status, not anyone else's. See [status and date rules](../developing/reference/reading-status-progress.md) for the complete transitions.

## Share a book

Open any book detail page and select the **Share** button in the action bar to copy a link, create a temporary link, export a reading status card, or build a printable mini book cover.

### Copy a link

Select **Share → Copy link** to copy the URL for that book in your library. Only accounts that already have access to the book can open the link.

### Share a temporary link

A temporary link lets anyone open one book for a limited time, even without a Delb account. The person who opens it sees a read-only book page. They can read the book in the browser and download its files, but they cannot change anything, and they never see your reading data.

1. Open a book and select **Share → Temporary link**.
2. Under **Expires after**, choose 15 minutes, 1 hour, 6 hours, 12 hours, or 24 hours.
3. Select **Create link**, and then select **Copy**.

Delb shows the full link only once, right after you create it. Keep a copy if you need it again, or create a new link.

The same dialog lists your live links with their expiry times. Select **Revoke** to stop a link before it expires. Owners and Admins see and can revoke every live link on the book.

A link stops working when it expires, when it is revoked, or when the book is deleted. It also stops working if you can no longer see the book, for example after an Admin changes your tag visibility rules. A link never shows more than you can see. Anyone who opens a link that no longer works sees a message that the link has expired or is no longer available.

Reading through a temporary link does not save a reading position or progress, even when the person who opens it is signed in.

### Export a reading status card

A reading status card is an image of a book with its cover and your reading details for posting outside Delb. It works for any reading status—Finished, Currently reading, To be read, DNF, or unset—and adjusts its headline and available toggles to match what you have recorded.

1. Open a book and select **Share → Reading status card**. When you choose **Finished** for a book, a notice also offers **Share card**.
2. Choose a **Style**: **Cover palette**, **Editorial split**, **Swiss grid**, **Duotone**, or **Pace overlay**. Most styles take their colors from the cover.
3. Choose a **Format**: **Square** for posts, **Story** for full-screen stories, or **Landscape** for link-style posts.
4. For **Pace overlay**, choose a **Background**. **Theme** uses your Delb theme, **Soft cover** uses a blurred copy of the cover, and **Transparent** leaves the background empty so that you can place the image over your own photo.
5. Under **Show**, clear anything that you want to leave off. Unavailable items for your current status—such as finish pace on a To be read book—are disabled with an explanation.
6. Select **Download PNG**, **Copy image**, or **Share**. **Copy image** and **Share** appear only when your browser supports them.

The card shows only details that you recorded. For **Currently reading** and **DNF**, it can include your latest progress percentage, reading days, and a pace chart once you have logged progress on at least three different days. These two charts use your latest 50 progress entries. Finished cards use all entries between your start and finish dates. The card never includes a link to your library, your review, or your notes.

To stop the notice after you finish a book, select **Don't ask again** in it. To turn it back on, use **Offer a share card when I finish a book** under **Settings → General → Share cards**. See the [share cards reference](../developing/reference/share-cards.md) for how stats and colors are calculated.

### Create a mini book cover

A mini book cover is a printable flat wrap sized for a 20 × 10 × 30 mm miniature book (20 × 30 mm left cover, 10 × 30 mm spine in a 1:3 aspect ratio, and 20 × 30 mm right cover—50 × 30 mm flat). A book's saved mini cover spine and print settings are stored separately from the book's bookshelf spine so that changes in the mini cover studio never alter the spine shown on your library pages.

1. Open a book and select **Share → Mini book cover**.
2. Preview the flat wrap or switch to **3D Folded** to inspect how the panels fold around a book block. Toggle **Guides** or **Actual size** in the preview toolbar as needed.
3. Adjust the **Spine**:
   - Choose a source: **Mini spine** (the book's saved 1:3 mini spine, when one exists), **Book spine** (the book's bookshelf spine, used as a starting point), **Uploaded**, **Generated**, or **Plain** for a clean type-only spine.
   - Delb checks whether the current spine matches 1:3 and warns if it is off-ratio.
   - When the ratio differs, choose **Crop** (and drag the spine in the preview to reposition it), **Fit**, or **Stretch**.
   - Select **Upload spine image** to use a custom spine image, or use **Make a 1:3 spine** (when ChatGPT image generation is connected) to regenerate a 1:3 spine from the current spine and trim it with the 1:3 crop box.
   - Editors and Admins can select **Save mini spine & settings** to store the dedicated mini spine and print settings on the book (without changing the bookshelf spine), **Save settings** to save only the layout and export options, or **Remove saved mini spine** to clear the saved mini spine while keeping the saved settings.
4. Under **Covers**, choose whether the back panel uses the **Same cover**, a solid **Cover color**, or a **Blurred** cover, and optionally flip the orientation for right-to-left books.
5. Under **Export PNG**, choose **Standard (300 dpi)** or **High (600 dpi)**, optional **Bleed** (0, 1, or 2 mm), **Fold ticks**, and **Corner trim marks**, then select **Download PNG** or **Copy image**.

Print the downloaded PNG at **100% / Actual size** (turn off "Fit to page"). The PNG embeds physical DPI metadata so print software sizes it to 50 × 30 mm automatically. The image never includes a link to your library.

## Write a review, keep notes, and save quotes

Open **My reading** to find **Review** beside your rating and **Notes** below your progress. Only you can see them. Enter an optional page number when adding a note to include the page reference in its text.

1. Select **Write a review**, or select your existing review to edit it.
2. Select **Contains spoilers** if the review reveals the plot. Delb then hides the review until you select **Show review with spoilers**.
3. Select **Save**. To remove the review, clear the text and save.

A book has one review per reader and can have several notes. Select **Add note** to add one. Each note has **Edit** and **Delete** links. A note is a good place for details such as who borrowed the book. If saving fails, the editor keeps your draft for retry.

Save passages that you want to remember under **Quotes**, below your notes. Only you can see your quotes.

1. Select **Add quote**.
2. Paste or type the passage under **Quote**. Line breaks are kept.
3. Optionally enter where the passage appears under **Location**, such as `p. 41` or `Chapter 3`. If you have logged a page, **Location** starts at that page.
4. Select **Save quote**, or press Ctrl+Enter (Cmd+Enter on a Mac). Press Esc to cancel.

Each quote shows its location and the date that you saved it, with **Edit** and **Delete** links. **Edit** changes the passage, its location, and its note. The words of a [highlight](#highlight-text-and-bookmark-pages) stay as they are in the book. **Copy all** copies the quotes and their notes as Markdown. To see the passages from every book, open [**Highlights**](#see-all-your-highlights). A quote can be up to 10,000 characters, and a location up to 100 characters. If saving fails, the form keeps your draft for retry.

### See all your highlights

Select **Highlights** in the navigation to see every highlight and quote that you saved, grouped by book. The book with your newest passage comes first. Only you can see this page.

- Search for words in the passages, their notes, and their locations. A search for a title or an author shows every passage from that book.
- Select one or more colors to show only those highlights. Quotes that you typed in have no color.
- Select a highlighted passage to open it in the reader. To edit or delete a passage, select the book's title, and then open **My reading**.
- **Copy as Markdown** copies the passages that are shown, with their notes, under the title of each book.

To bring reviews and notes from Goodreads, see [import from Goodreads](import-goodreads.md).

## Order your To be read queue

1. Select **To be read** in the view menu, or select the dashboard's **To be read** tile.
2. Drag a book's handle with a mouse or touch, or use its up and down arrows. For a longer move, select the book's rank and enter a position.
3. Click **Add rationale** or an existing rationale to edit it on the page.
4. Select **Save** to keep the note or **Cancel** to discard the edit.

Use the view switch at the top of the page to change how the queue looks. Every view keeps the books in rank order.

- **Details** shows each cover, description, and full rationale. It is the first view that you see.
- **Grid** shows covers with the rank and rationale underneath. Select a rank to move the book.
- **List** shows one row for each book, with columns for the rank and rationale.
- **Pile** stacks the books' spines with the next book on top. Select a spine to see the book and its rationale. A long pile shows 100 books at a time.

Grid and List shorten a long rationale to three lines, and use the same fields as your other [grids and lists](find-books.md#change-the-grid-or-list). To hide the rationale in both, open the view settings and clear **Show rationale**. Your browser remembers the queue's view separately from the view in **Books**.

Your private queue includes every queued book that you can see. Rank 1 is the book you most want to read. A book that an administrator later hides from you leaves the queue. If it becomes visible again, it returns at the end of the queue.

Book details show the same rationale and offer numeric rank entry for longer moves. A rationale remains after you start, finish, or remove a book from TBR. Clear the text and save to remove the rationale. If saving fails, the editor keeps your draft for retry.

New and re-added books join the end. A book leaves the queue when you lose all access to it. If access returns while its status is still To be read, it rejoins at the end with its rationale preserved.

## Log progress

1. Find the progress log controls on the book detail page.
2. Enter a percentage, or a page number when the book has a page count.
3. Submit the progress entry and check the history.

Delb records the time you save. Choose an earlier date to log past reading. The latest reading event sets the displayed progress, even if its page or percentage is lower. A backdated entry stays in its place in history. A manual entry wins when it and a reader save have the same timestamp.

A manual entry records reading history. With Progress sync disabled, it does not change the saved reading position. With Progress sync enabled, reopening the reader can restore from the latest logged percentage, for example after you read on KOReader. The EPUB reader opens at that percentage of the book, and the PDF reader opens at the matching page.

To connect the reader with your progress, turn on **Update progress from Delb’s reader** under **My reading**. It starts off. With the switch off, Delb saves your place in the EPUB or PDF and shows only logged progress on the book page and dashboard. With the switch on, Delb also updates progress from the reader.

Delb also notes the days on which you read in its reader, even with the switch off. Only you can see them, in the dashboard's **Year** view. Progress that you log counts as reading on its date.

In **My reading**, select the pencil beside a progress entry to change its date, page, or percentage. Delb keeps the original timestamp when you leave the date as it is. Select the trash icon to remove an entry. In either case, select the checkmark in that row to apply the change or the X to cancel. These actions keep your saved location and reading status. If sync is on, progress can still reflect your saved reader position.

The bar under the author shows your latest progress. Delb hides it when the book is marked **Finished** and keeps your progress history under **My reading**.

To remove the bar for a book with another status, open **My reading** and select **Clear progress** beside **Progress history**. Confirm to delete your progress history for the book, along with the days that you read it. Your reading status and saved location stay available. If sync is on, the reader can record new progress the next time it saves your place.

If another reader opens the shared book, their saved position and history are independent of yours. If saving fails, keep the page open long enough to inspect the error before assuming another device has the new position.

See [reader request flows](../developing/core-workflows.md#reading-and-personal-data) and the [EPUB reference](../developing/reference/epub-reader.md) for persistence and request ordering.
