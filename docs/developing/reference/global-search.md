# Search window

One window searches the library, opens pages, runs actions, and changes settings. It replaced the separate global search and command palette.

| Shortcut                                | Result                                                                        |
| --------------------------------------- | ----------------------------------------------------------------------------- |
| **Command+K** or **Ctrl+K**             | Opens or closes the window                                                    |
| **Command+Shift+P** or **Ctrl+Shift+P** | Opens it with commands and settings only                                      |
| **>** in the empty field                | Narrows to commands and settings                                              |
| **Command+I** or **Ctrl+I**             | Shows or hides the preview of the highlighted book                            |
| **Escape**                              | Closes the open editor, the preview, or the current list, and then the window |

The shortcuts do nothing on the sign-in and registration pages. The window's visibility is not persisted, so a reload never reopens it.

## Sources

- [`GET /api/search`](../../../internal/books/catalog.go) returns visible books, authors, series, publishers, genres, and tags, plus the reader's own Shelves. Book results include stored ISBN identifiers. `limit` sets the size of each bucket, from 1 to 50, and defaults to 8.
- [searchCommands.ts](../../../app/utils/searchCommands.ts) lists pages, actions, and settings. Admin pages appear only for Admins, and **Add book** only for accounts that can edit the catalog. A guest on a temporary link gets settings only. These rules only shape the list; the server still authorizes every request.
- [`GET /api/dashboard/overview`](dashboard.md) supplies **Continue reading**, so it leaves out the books that the reader hides from the dashboard.

Every setting reads and writes the [user settings store](settings.md), and so uses the active device profile.

## Matching and order

[searchRanking.ts](../../../app/utils/searchRanking.ts) decides what matches. For commands and settings, every typed word must begin a word in the name, group, or keywords, in any order. Case and accents don't matter.

The server decides which library records match, by looking for the typed text as one phrase inside a name. Accents, word order, and a title mixed with an author therefore matter there: **bronte** doesn't find Brontë. The window then orders those records with the same rules as commands. A record that matches only inside a word stays at the end.

The best match comes first, in this order:

1. An author's exact full name.
2. The exact name of anything else, or an exact ISBN.
3. One whole word of an author's name, of three letters or more.
4. The start of a name, then the start of its words, then a keyword.
5. An exact theme or font name.
6. A setting that matches by less than its full name.

The other results follow in sections with a fixed order: Books, Authors, Series, Shelves, Publishers, Genres, Tags, Go to, Actions, and Settings. Books show five rows and the others three, with a row that opens the rest. The switches for book fields sit behind **Book grid fields** and **Book list fields**, because their names match the library sections. Theme and font names appear only when the query starts their name.

## Keyboard and timing

Requests wait 150 milliseconds after the last key. Until the answer arrives, the earlier results that still match stay in place. **Enter** pressed in that time sends the request at once and acts when it returns, unless the reader has moved the highlight. If the request fails, the window says so, the held **Enter** is dropped, and commands still work.

A held **Enter** acts once. **Delete** removes the highlighted theme from **Favorite themes**.

A highlight that the reader moved stays on its result when new results arrive.

## Book preview

[SearchBookPreview.vue](../../../app/components/SearchWindow/SearchBookPreview.vue) loads `GET /api/books/{id}` and the book's Shelves when it opens, and the latest progress for a book that is being read. The authors, status, series, and Shelves are links to their pages. The preview takes the focus when it opens, so the arrow keys step through its links and its description, and between the books in the results. It closes when the query changes or the highlight moves to anything but a book, and the focus returns to the field. The window widens for it on large screens; below 640 CSS pixels, the window fills the screen and the preview replaces the results.

## Scroll bars

The window inherits the app's scroll bars, which use the theme's main color through `scrollbar-color` in [main.css](../../../app/assets/css/main.css). Browsers without that property get the same color from `::-webkit-scrollbar` rules.
