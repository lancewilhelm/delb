# Tablet display

The tablet display is a touch-first view at `/tablet` for a shared device. The [user guide](../../using/tablet-display.md) describes how to use it.

## Opt-in settings

Two account settings in [`userSettings.ts`](../../../app/stores/userSettings.ts) control what a reader shares:

| Setting                            | Default | Effect                                                            |
| ---------------------------------- | ------- | ----------------------------------------------------------------- |
| `tabletDisplay.shareReading`       | `false` | Other accounts may see this reader's reading on the display       |
| `tabletDisplay.allowRemoteUpdates` | `false` | The display may change this reader's status, progress, and rating |

Only the value `true` turns a setting on. `allowRemoteUpdates` is always `false` while `shareReading` is `false`. The choice belongs to the account and not to a device profile: an edit from either profile changes the top-level value, and the store copies it to `mobile.settings`. Server code must read the top-level `tabletDisplay`.

These settings are an exception that the reader chooses to the rule that [reading data belongs only to the reader](library-access.md). The client hides and disables controls for convenience only. The server must check both settings, the session, and tag visibility on every request.

## Reading desk

[`TabletReadingDesk.vue`](../../../app/components/Tablet/TabletReadingDesk.vue) receives the readers as props and emits changes. The page that renders it owns loading, saving, and the idle timer.

- `updateBook` carries `userId`, `bookId`, and only the fields that changed. Progress is `progressPage` when the page count is known and `progressPercent` (0 to 100) otherwise.
- [`TabletPageSlider.vue`](../../../app/components/Tablet/TabletPageSlider.vue) combines a slider and a tape with 16 px for each page. The distance of the finger below the slider sets its speed, in [`pageScrub.ts`](../../../app/utils/pageScrub.ts). The native range input stays for keys and screen readers.
- Progress changes wait for 600 ms without another change. Opening another book, changing the reader, or closing the desk sends a waiting change immediately. A status change includes it, except that **Finished** replaces it.
- The response to a progress change has `progressLogId`, the history entry that it saved. The page sends it with the next progress change to the same book, and the server corrects that entry instead of adding one. The server adds a new entry when the named entry is not the newest for the book, is not manual, is older than 30 minutes, or comes with a status change. The page forgets the ID each time the desk opens.
- Ratings use the half-star scale from 1 to 10. Star N sends `N * 2`, and selecting the current star sends `0`, which clears the rating.
- The desk shows a change immediately. When `readers` or `savingBookId` changes, it takes the values from `readers` for a book in the reading list or the queue.
- `activity` reports touches, keys, input, and scrolling, so that the page can restart its idle timer.

**Books** and **Find** request `GET /api/tablet/books` with `readerId`, `limit=60`, and, for a search, `q`. The desk reads the list from `data.items` in the response.

[`TabletScanner.vue`](../../../app/components/Tablet/TabletScanner.vue) in **Find** reads a barcode with `useBarcodeCamera` and asks `GET /api/wishlist/check`, which saves nothing. It opens a book that the library has through `GET /api/tablet/books` with `bookId`, which also applies the chosen reader's tag visibility. **Add to library** calls `POST /api/books/scan`, where the server requires a catalog editor. Front camera video is mirrored on the screen only; the barcode reader gets the original frames.

## Device settings

[`TabletSettingsModal.vue`](../../../app/components/Tablet/TabletSettingsModal.vue) edits the idle screen (including **Rotate**, which screens participate, rotation interval, and **Fade** or **Hard cut** transitions), idle timeout, night clock and its hours, scan camera, and theme through `update:prefs`. They belong to the device and are not account settings. A timeout of `0` turns the idle screen off. `theme` is the name of a preset theme, or `null` for the account's theme. The page applies it through the theme preview, so it is never saved to the account.

## Night screens

`nightScreen` is `clock`, `tide`, `bedside`, or `lamplight`. **Night tide** is `TabletIdleScrolling.vue` with one dark layer above the covers, because a filter would redraw every moving cover. [`TabletNightCovers.vue`](../../../app/components/Tablet/TabletNightCovers.vue) draws the other two screens with covers. **Bedside cover** takes its books from `/api/tablet/state`, which lists only readers who share.

The page loads 120 covers from `GET /api/tablet/covers?order=random` every 15 minutes, and the scrolling wall fades to the new set. Without `order`, the endpoint sorts by title, which keeps paging stable. The page releases its wake lock only for the `clock` screen.

## Older WebViews

Tablets such as Fire OS 7 devices can run an old Android WebView. These components therefore use plain scoped CSS instead of Tailwind utilities, which are in cascade layers that old engines ignore. They use `var(--viewport-height)` (which defaults to `100vh` and upgrades to `100dvh` via `@supports`) and avoid CSS nesting, `:has()`, `inset`, `aspect-ratio`, and `gap` in flex rows.
