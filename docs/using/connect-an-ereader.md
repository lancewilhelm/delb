# Connect an e-reader to Delb

Use Delb's OPDS catalog to browse and download ebooks from an app that supports OPDS 1.2, such as KOReader. The e-reader must be able to reach your Delb server. Use your server's HTTPS address when available.

1. Sign in to the full Delb web app and open **Settings → Connections**.
2. Under **E-reader connections**, enter a name for your device. Enter a username or leave it blank for Delb to generate one.
3. Select **Create e-reader connection**. Copy the **Username** and **Password** before leaving the page. Delb displays the password once.
4. Add an OPDS catalog in your e-reader app. Enter the **OPDS catalog URL** from Delb and the username and password that you just copied.
5. Open the catalog and choose a book to download. Available formats depend on the files attached to that book and the formats that your e-reader supports.

The catalog includes the downloadable ebooks that you can see in Delb. Browse by author, series, tag, or genre, or open your personal **Shelves** or **To Be Read** queue.

To disconnect a device, select **Revoke** next to its connection and confirm. If you lose the password, revoke the connection and create a new one.

[OPDS endpoints and connection details](../developing/reference/opds.md)
