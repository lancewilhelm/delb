# Connect an e-reader to Delb

Use an e-reader connection to browse Delb's OPDS catalog or sync reading progress in KOReader. The e-reader must be able to reach your Delb server. Use your server's HTTPS address when available.

## Create a connection

1. Sign in to the full Delb web app and open **Settings → Connections**.
2. Under **E-reader connections**, enter a name for your device. Enter a username or leave it blank for Delb to generate one.
3. Select **Create e-reader connection**. Copy the **Username** and **Password** before leaving the page. Delb displays the password once.

You can use the same username and password for both the OPDS catalog and KOReader Progress Sync.

## Browse and download with OPDS

1. Add an OPDS catalog in your e-reader app. Enter the **OPDS catalog URL** from Delb and the username and password for your e-reader connection.
2. Open the catalog and choose a book to download. Available formats depend on the book's files and the formats that your e-reader supports.

The catalog includes the downloadable ebooks that you can see in Delb. Browse by author, series, tag, or genre, or open your personal **Shelves** or **To Be Read** queue.

## Sync progress with KOReader

1. Copy the **KOReader sync server URL** from **Settings → Connections**. The URL ends in `/api/kosync`.
2. In KOReader, open **Progress sync → Custom sync server**. Paste the URL and save it.
3. Open **Register / Login** under **Progress sync**. Enter your e-reader connection username and password, then select **Login**.
4. Under **Document matching method**, choose **Binary** if every device uses the same file. Choose **Filename** if your copies have different bytes but keep the exact Delb download filename. Use the same method on all devices.
5. Open a book in KOReader and select **Push progress from this device now**. Open **My reading** for the matching book in Delb to see the percentage in your progress history.

Use **Pull progress from other devices now** in KOReader to fetch the latest update. A newer Delb progress log supplies a percentage. Moving to an exact location in KOReader requires a page number or XPointer from a KOReader update.

## Disconnect a device

Select **Revoke** next to its connection and confirm. If you lose the password, revoke the connection and create a new one.

[OPDS reference](../developing/reference/opds.md) · [KOSync reference](../developing/reference/kosync.md)
