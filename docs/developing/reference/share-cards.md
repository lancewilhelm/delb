# Share cards and mini book covers

The book detail page provides a unified **Share** menu ([BookShareMenu.vue](../../../app/components/Books/BookShareMenu.vue)) with three actions:

1. **Copy link** — copies the book's library URL (tag visibility rules still apply on the server).
2. **Reading status card** — draws a Canvas 2D PNG summarizing the book for any reading status (`finished`, `reading`, `to_be_read`, `dnf`, or unset), without including a library link, review, or notes.
3. **Mini book cover** — builds a printable 50 × 30 mm flat wrap (`20 × 30 mm` covers around a `10 × 30 mm` spine) with embedded PNG `pHYs` physical dimensions.

## Finish summary endpoint

`GET /api/books/{id}/finish-summary` returns the core data that a reading status card draws. The [handler](../../../internal/books/finish_summary.go) requires a session and uses the same visibility check as `GET /api/books/{id}`. A book that the reader cannot see returns 404. Every personal field comes from the authenticated reader's own rows, so another account that can see the book never sees this reader's dates, rating, or progress.

The card requests the summary once. It passes the browser’s IANA time zone in `timeZone` for the DNF date. If the zone is missing or unknown, the server uses its local time zone.

| Field                             | Meaning                                                                                                                            |
| --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| `book`                            | Title, author names in position order, series, page count, cover path, and `updatedAt` for the cover URL                           |
| `status`                          | The reader's status, or `null`                                                                                                     |
| `dnfDate`                         | The DNF date in the requested time zone, or `null`                                                                                 |
| `tbrRank`                         | The reader’s position for this book in To be read, or `null`                                                                       |
| `currentProgressPercent`          | The latest eligible progress for Currently reading or DNF, or `null`                                                               |
| `startedAt`, `finishedAt`         | Stored timestamps as ISO strings, or `null`                                                                                        |
| `startedDate`, `finishedDate`     | The same dates as local `YYYY-MM-DD` calendar days, which match the dates the book page shows                                      |
| `durationDays`                    | Calendar days from start to finish, counting both days, so a book started and finished on one day has 1. `null` without both dates |
| `pages`                           | The book's page count, or `null` when it is missing or zero                                                                        |
| `pagesPerDay`                     | `pages ÷ durationDays`, rounded to one decimal, or `null` when either is missing                                                   |
| `rating`                          | The reader's half-star rating from 1 to 10, or `null`                                                                              |
| `finishYear`, `yearFinishOrdinal` | The local year of the finish date, and the book's position among the reader's visible finished books in that year                  |
| `progress.days`                   | One entry per calendar day from start to finish, described below                                                                   |
| `progress.checkpointCount`        | The number of days in that range on which the reader logged progress                                                               |

The ordinal counts finishes in the same year, up to and including this one. It includes [past reads](reading-status-progress.md#past-reads), so a book that was finished twice in a year counts twice. Books finished at the same instant are ordered by ID. Books that the reader can no longer see are not counted.

### Daily progress series

Finished cards use all checkpoints within the reading window. Currently reading and DNF cards use the latest 50 history entries. Their chart spans the earliest through the latest checkpoint and extends to include an earlier start date or a later DNF date. Without checkpoints these cards have no chart.

Each day includes the following fields.

- `percent`: cumulative progress at the end of the day. It starts at 0 on the start date and never decreases. A day without a log, or with a lower log than an earlier day, keeps the previous value.
- `deltaPercent`: the progress gained that day.
- `pages` and `pagesRead`: the same values in pages when the book has a page count, otherwise `null`.
- `hasCheckpoint`: whether the reader logged progress that day.

Logs are bucketed by the local calendar day of `occurred_at`, and the highest percentage on a day wins. Logs outside the window are ignored, so an earlier read does not leak into the chart. The `status-finished` entry that a finish date creates counts as a checkpoint on the finish day. A window longer than 3,660 days returns an empty series; the other fields are unaffected.

## Card model and toggles

[`buildShareCardModel`](../../../app/utils/shareCardModel.ts) combines the summary with the reader's toggles and adapts headlines, banners, and available controls to `status`. A stat appears only when its toggle is on and the underlying data makes sense for that status:

| Toggle                               | Shows                                                            | Needs                                                                         |
| ------------------------------------ | ---------------------------------------------------------------- | ----------------------------------------------------------------------------- |
| Rating                               | Stars or a rating stat                                           | A rating                                                                      |
| Reading progress (`reading` / `dnf`) | Current or reached progress percentage                           | A positive logged progress percentage                                         |
| Duration & dates / Started & days    | Days, date range (or start date), and "Book N of YYYY" on finish | A finish date (`finished`), start date (`reading`), or start/DNF date (`dnf`) |
| Page count & pace / Page count       | Pages, plus pages per day on finished books                      | A page count; pace also needs a finished book with a start date               |
| Pace chart                           | The pace curve or daily bar chart                                | `finished`, `reading`, or `dnf` with 3 or more distinct checkpoint days       |
| Delb logo                            | The Delb mark                                                    | Nothing                                                                       |

The chart threshold prevents a made-up straight line between two points. The Cover palette and Duotone styles draw no chart, so the dialog disables that toggle for them.

## Styles and formats

The [renderer](../../../app/utils/shareCardRender.ts) uses only the Canvas 2D API and the bundled Noto Serif, Inter, and IBM Plex Mono fonts. It waits for those faces before drawing. Layout math, such as text wrapping, safe areas, and chart geometry, lives in [shareCardLayout.ts](../../../app/utils/shareCardLayout.ts) and takes a text-measuring function, so it is unit tested without a browser.

| Style           | Look                                                                                    |
| --------------- | --------------------------------------------------------------------------------------- |
| Cover palette   | Dark cover-tinted glow, centered cover, serif title, and stats (the default)            |
| Editorial split | Cover on a tinted panel, a large hero stat, and a daily bar chart on a light panel      |
| Swiss grid      | Warm light poster with hairline rules, the cover on a muted mat, and tabular stats      |
| Duotone         | Bold accent field with the cover and a hard shadow, and a footer of stats with the mark |
| Pace overlay    | Large duration and page numbers over a cumulative pace curve, with a cover pill below   |

Pace overlay has three backgrounds: **Theme** uses the active theme's `--bg-color`, `--text-color`, `--main-color`, and `--sub-color`. **Soft cover** fills the card with a blurred, darkened cover; the blur comes from scaling a tiny copy of the cover, which works in every browser. **Transparent** leaves the background empty and adds text shadows, for placing the PNG over a photo.

Formats are Square (1080 × 1080, the default), Story (1080 × 1920), and Landscape (1200 × 630). Story cards keep the top 260 and bottom 300 pixels clear of text, where story apps draw their own controls.

## Cover palette

[shareCardPalette.ts](../../../app/utils/shareCardPalette.ts) samples the cover at 36 × 54 pixels and clusters the colors in OKLab with a deterministic k-means. The largest colorful cluster sets the background hue, and the most vivid cluster that covers at least 3% of the cover sets the accent. Each role, such as dark background, paper, ink, or duotone field, has a fixed OKLab lightness, so text contrast holds for very light and very dark covers. The unit tests check WCAG contrast for the main text and background pairings. Covers load from the same origin, so the canvas stays exportable. Without a cover, the palette derives from the theme's main color.

## Export

[shareCardExport.ts](../../../app/utils/shareCardExport.ts) offers three actions:

- **Download PNG** saves the canvas as `delb-<title>-<format>.png`.
- **Copy image** writes a `ClipboardItem` whose value is a promise of the PNG. Safari only allows clipboard writes that start during the click, so the item is created before the PNG exists. The button is hidden where the Clipboard API cannot write images.
- **Share** passes the PNG as a `File` to `navigator.share` with the book title and no URL. The button appears only when `navigator.canShare` accepts a PNG file.

## Entry points

- The book detail action bar provides **Share** ([BookShareMenu.vue](../../../app/components/Books/BookShareMenu.vue)) with **Copy link**, **Reading status card**, and **Mini book cover**.
- Choosing **Finished** for one book, on the book detail page or from a cover's **Reading status** menu, shows a toast: "Finished _Title_ · Share card". It closes after about nine seconds and stays while the pointer or focus is on it. **Don't ask again** sets `shareCard.promptOnFinish` to `false` (see [settings](settings.md#share-cards)). Bulk status changes, Goodreads imports, and editing only the finish date show no toast.

The [share card store](../../../app/stores/shareCard.ts) and [mini cover store](../../../app/stores/miniCover.ts) hold the active book for each modal. [ShareCardModal.vue](../../../app/components/ShareCard/ShareCardModal.vue), [MiniCoverModal.vue](../../../app/components/MiniCover/MiniCoverModal.vue), and [ShareCardToast.vue](../../../app/components/ShareCard/ShareCardToast.vue) are mounted once in `app.vue`.

## Mini book covers

The Mini Book Cover studio builds a printable flat wrap for a 20 × 10 × 30 mm miniature book (`50 × 30 mm` flat: left 20 × 30 mm cover, center 10 × 30 mm spine, right 20 × 30 mm cover).

- **Pure layout and rendering:** [miniCoverLayout.ts](../../../app/utils/miniCoverLayout.ts) computes whole-pixel panel rectangles, bleed bounds, trim-mark margins, 1:3 trim suggestions, and save-ready `SpineEdits` without DOM dependencies. [miniCoverRender.ts](../../../app/utils/miniCoverRender.ts) draws into any Canvas 2D context at `(0, 0)` so a future multi-cover print sheet page can tile multiple books with `ctx.translate`.
- **Dedicated mini spine and settings persistence:** `book_mini_covers` stores each book's mini-cover settings and optional dedicated mini spine separately from `book_spines`. [mini_cover.go](../../../internal/spines/mini_cover.go) exposes:
  - `GET /api/books/{id}/mini-cover` (visible books) — returns whether a dedicated mini spine exists, its revision and crop/edit metadata, and saved mini-cover settings.
  - `PUT /api/books/{id}/mini-cover` (Editor or Admin) — validates and saves mini-cover settings (`spineSource`, `spineFit`, `cropOffset`, `backStyle`, `rtl`, `dpi`, `bleedMm`, `foldTicks`, `cropMarks`).
  - `GET /api/books/{id}/mini-cover/spine` — serves the rendered mini spine (`variant=image`, default) or metadata (`variant=metadata`) for visible books, and the source image (`variant=source`) for Editors and Admins, with ETag caching.
  - `POST /api/books/{id}/mini-cover/spine` (Editor or Admin) — renders a 1:3 WebP mini spine (`mini-spine.webp`, 360 × 1080) and stores it alongside the source file (`mini-spine.source.<ext>`) in the book's library folder through `internal/storage`, optionally saving mini-cover settings in the same request. Never modifies `book_spines`.
  - `DELETE /api/books/{id}/mini-cover/spine` (Editor or Admin) — removes the mini-spine files from disk through `internal/storage` and clears the mini-spine columns while keeping saved mini-cover settings.
- **Spine ratio checking and editing:** `spineRatioStatus` in [spine-artwork.ts](../../../shared/spine-artwork.ts) classifies the active spine against 1:3 (`<= 4%` fit, `4–12%` slight, `> 12%` mismatch). Readers can choose **Mini spine**, **Book spine**, **Uploaded**, **Generated**, or **Plain**, adjust **Crop** (with drag-to-reposition), **Fit**, or **Stretch**, or upload a local spine image for export. Editors and Admins can regenerate a 1:3 spine via `POST /api/books/{id}/spine-generate` followed by an inline 1:3 trim box, and save the dedicated mini spine and settings without touching the bookshelf spine.
- **Physical PNG metadata:** [pngPhys.ts](../../../app/utils/pngPhys.ts) injects a PNG `pHYs` chunk (`12,000 px/m` at 12 px/mm for Standard 300 dpi, `24,000 px/m` at 24 px/mm for High 600 dpi) so print software preserves exact millimeter dimensions.
