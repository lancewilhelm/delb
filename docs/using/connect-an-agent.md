# Connect an agent to Delb

Delb provides an MCP endpoint for agents such as Hermes. A connection acts as your Delb account and can see the books that your account can see. You can allow it to change your personal reading data, to edit shared book metadata, and to read the text of your books. Each of these is a separate permission and starts turned off. It cannot delete catalog books.

## Create a connection

1. Sign in to Delb and open **Settings > Connections**.
2. Enter a name such as `Hermes`. Select personal changes if the agent should update your reading data. Select shared metadata edits if it should edit book metadata. Metadata edits also require the Editor or Admin server role. Select reading the text of your books if the agent should answer questions about what a book says.
3. Select **Create connection** and copy the token. Delb shows the token once.
4. Store the token as a secret on the machine running the agent. Treat it like a password.
5. Copy the **MCP server URL** from the same section and add it to your agent as a Streamable HTTP server. The agent must send the token in an `Authorization: Bearer` header. [Connect Hermes](#connect-hermes) shows a complete example.

Delb builds the MCP server URL from the address in your browser. If you opened Delb at an address that the agent's machine cannot reach, such as `localhost`, replace that part of the URL with an address that it can reach.

To change what an existing connection can do, use **Allow shared metadata edits** and **Allow reading book text** next to it in **Settings > Connections**. Your existing token stays the same. You can turn these permissions off at any time. Reload the agent's MCP connection after you allow reading book text, because the agent gets new tools.

Connections expire after one year. Create a replacement before a connection expires, then revoke the old one in **Settings > Connections**. Revocation affects future requests. A request already in progress may finish. Signing out or changing your Delb password does not revoke a connection. Revoke any connection you no longer trust.

## Connect Hermes

The Hermes machine must reach Delb over HTTPS or an encrypted private network. Use the address that reaches your Delb instance from the Hermes machine. An unencrypted LAN connection can expose the token to other network users.

Add the token to Hermes's protected `~/.hermes/.env` file:

```text
DELB_MCP_TOKEN=your-token
```

Add this entry under `mcp_servers` in `~/.hermes/config.yaml`. Replace the URL with the **MCP server URL** from **Settings > Connections** and preserve any existing entries.

```yaml
mcp_servers:
  delb:
    url: 'https://delb.example.com/api/mcp'
    headers:
      Authorization: 'Bearer ${DELB_MCP_TOKEN}'
```

Restart Hermes or reload its MCP connections. Ask it to find a book in your library. If you enabled personal changes, ask it to change a book's reading status or add a book to a personal shelf, then check the result in Delb. If you enabled metadata edits, ask it to propose a correction and apply it to a book you can edit. A read-only connection cannot make those changes. If Hermes uses a tool allowlist, enable any new tools in its configuration.

The endpoint uses Streamable HTTP and a configured bearer token. It does not provide OAuth sign-in. If you use a reverse proxy, forward the `Authorization` header and all MCP requests to Delb. Do not record authorization headers in proxy logs. See the [Hermes MCP guide](https://hermes-agent.nousresearch.com/docs/user-guide/features/mcp) for Hermes configuration and troubleshooting.

## Available actions

The agent can check your server role and whether tag visibility rules restrict your account, list your personal shelves, browse and search visible books by title, author, identifier, or reading status, and read book details. It can filter book results by personal shelf. Book details and search results include your reading dates, TBR rank, and private note when present. The TBR queue tool lists your visible To be read books in their saved global order with their notes.

The agent can read your recent progress history, your saved reader percentage, and the book's progress-sync setting. With personal changes enabled, it can log a page number or percentage, optionally with a date. A page number requires a page count in the book's metadata. Each call adds a history entry, so check the history before retrying a call whose outcome is uncertain. On the book details page, the Progress section shows the latest percentage and an expandable history. Continue reading on the dashboard also shows the latest percentage. Refresh the book page's progress if it was open when the agent logged an entry.

A manual progress entry does not change your saved reader location or reading status. If progress sync is enabled, reopening the reader can restore from the latest logged percentage. The tool does not change the progress-sync setting.

The tool records the time of the save when you omit the date or supply today's date. An earlier date places the entry in that day's history.

With personal changes enabled, the agent can set or clear your reading status, edit your start, finish, and DNF dates, move a book to a TBR position, edit your private book note, and add or remove books on your shelves. The TBR note is the same private note shown in Delb and persists if the book leaves the queue. Dates follow Delb's status rules; changing or clearing a date can also change the status. Marking a book finished can update reading progress. Delb does not store a date when a book entered To be read.

With shared metadata edits enabled, the agent can update title, authors, description, publication date, language, pages, publisher, series, identifiers, genres, and tags on books you can edit. The agent reads the book first and sends its metadata version with the update. If the metadata changed in the meantime, Delb rejects the edit and the agent must read it again. Omitted fields remain unchanged. An explicit empty list or null clears fields where supported; authors, tags, genres, and identifiers replace their existing lists. By default, book details show the first 12,000 characters of a description and the first 100 tags, genres, and identifiers, and mark anything that was cut. The agent can ask for the full details, which show up to 200,000 characters and 1,000 items in each list. It can change fields up to the same limits. Delb rejects changes to a stored description or list that is larger than that. Edit those fields in Delb instead. Changing a title or authors can move managed book storage. The update result reports a storage warning if the metadata saved but that move failed.

## Let an agent read your books

With **Allow reading book text** enabled, the agent can list the sections of a book, search one book for a word or phrase, and read a section. You can ask who a character is, what happened in the last chapter you read, or where a passage appears. A search returns up to 50 matches at a time, and the agent can continue from there to get every match in the book.

- The text goes to the agent, and from there to the AI service that the agent uses. Leave the permission off if you do not want that.
- EPUB and PDF files work. Delb uses the EPUB when a book has both. A scanned PDF has no text, and Delb cannot read a file with copy protection or a password. Comics have no text either.
- A PDF uses its table of contents as sections, or 20 pages at a time without one. The agent also gets page numbers for a PDF. The first question about a PDF can take several seconds, or longer for a large book on a small server. If a PDF has more than 10,000 pages, a very large amount of text, or takes more than three minutes to read, the agent gets the pages up to that point and is told that the text is incomplete.
- Delb tells the agent about how far you have read, based on your percentage. The agent can ask Delb to leave out everything after that point. This helps the agent avoid spoilers, but the agent decides whether to use it, and the point can be off by a few pages. Say "no spoilers" if it matters to you.
- A connection without this permission does not see these tools.

## Limits on every connection

Your server role, tag visibility rules, and shelf ownership still apply. A book that is hidden from your account is unavailable to the connection. Book file paths and raw file records are not included in the MCP results. The connection does not grant file downloads, catalog deletion, or administration.
