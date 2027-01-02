---
name: verify-delb
description: Launch a disposable Delb server (Go API plus the embedded Vue web app) with synthetic data, drive the web UI in headless Chrome the way a user does, and capture proof (screenshots, accessibility snapshots, API and on-disk side effects). Use it to prove that a change to Delb works in the real app, to reproduce a UI bug, or to check a user journey before opening a pull request.
---

# Verify Delb

Delb's primary surface is the web app at `/`, which `bin/delb` serves together with the JSON API under `/api`. Secondary surfaces are the HTTP API itself and the MCP server for agents (`/api/mcp`). This skill drives the web app. For API-only proof, the suites in `review/*-api.mjs` and `pnpm test:integration` already exist.

Run the commands in `.claude/skills/verify-delb/scripts/` from inside the Delb checkout that holds your change. Every run has a short name such as `status-fix`. The name decides two paths, both next to your checkout:

- Worktree: `../delb-verify-<name>`. It is disposable, and cleanup removes it.
- Evidence: `../delb-verify-evidence/<name>/`. It stays after cleanup.

## Data safety

- Never point these helpers at a real library or at the user's own running Delb. The launcher works only in a fresh worktree, and `review/setup-demo.mjs` refuses `.env` files, non-empty `data/`, `library/`, or `dropbox/` folders, and an existing database.
- Use invented names and `@example.invalid` emails. Never put real books, accounts, or keys in evidence.
- Chrome runs with a temporary profile and a dead proxy, so the page cannot reach the internet. The Go server still can: a metadata search or a scan of an unknown ISBN sends a real request to Google Books. Do not trigger one in a journey.

## Launch

```sh
.claude/skills/verify-delb/scripts/launch.sh <name> [port]
```

The script does the following:

1. It creates a detached worktree from `HEAD`. It applies your uncommitted diff and copies untracked, non-ignored files, so the run tests the code that you are editing.
2. It runs `pnpm install --frozen-lockfile`, then `pnpm build` (Vite build, then `go build` into `bin/delb`).
3. It runs `node review/setup-demo.mjs`, which applies every migration to `review/demo/synthetic.db`, enables registration, turns off Dropbox ingestion, and writes `review/demo/ordinary.epub` and `review/demo/long.epub`.
4. It starts `node review/start-demo.mjs` in the background on a free loopback port (or `[port]`). It records the pids and the port in `<worktree>/.verify/`.

The run is ready when the script prints `READY http://127.0.0.1:<port>`. Ready means usable: `GET /api/books` returns 401 to a guest and `GET /` serves the app shell. With warm pnpm and Go caches, a launch takes under 10 seconds. Logs are in `<worktree>/.verify/{install,build,setup,server}.log`.

A fresh run has **no accounts**. The first account registered becomes the system owner, and later self-registrations become Readers. Most journeys need an owner or an Editor, so register the owner first. The `register-and-upload.mjs` journey does this through the UI.

## Doctor

```sh
.claude/skills/verify-delb/scripts/doctor.sh <name>
```

Run it first whenever anything looks wrong. It is read-only. It checks the worktree and the synthetic marker, that the recorded launcher and server pids are alive, that the port's listener is this run's server, the guest 401 and app shell, and whether your source `HEAD` or uncommitted diff changed since launch. It exits non-zero on any failure. `STALE` means that the server runs old code: clean up and launch again. Do not drive a run that fails the doctor.

## Drive

```sh
.claude/skills/verify-delb/scripts/drive.sh <name> <journey.mjs> [args]
```

`drive.sh` runs a journey script, either a name from `scripts/journeys/` or a path. It sets `DELB_VERIFY_URL`, `DELB_VERIFY_DIR` (the worktree), and `DELB_VERIFY_EVIDENCE`. Journeys use `scripts/cdp.mjs`, which starts headless Chrome and returns a `ui` object:

| Call                                            | What it does                                                                                            |
| ----------------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| `navigate(route)`                               | Loads `base + route` and waits for `readyState` to be complete.                                         |
| `click(el, button?)`                            | Scrolls `el` into view and sends real mouse events at its center. `'right'` opens context menus.        |
| `fill(el, text)`                                | Clicks `el`, selects its text, and types `text` with `Input.insertText`, so that Vue `v-model` updates. |
| `press(key)`                                    | Sends a key down and up, such as `Escape`, `ArrowRight`, or `Enter`.                                    |
| `setFiles(el, paths)`                           | Sets the files of an `<input type="file">`, the same as choosing them in a file picker.                 |
| `until(expr, label, ms?)`                       | Polls a page expression until it is truthy. On timeout, it saves a screenshot and throws.               |
| `evaluate(expr)`                                | Runs an expression in the page and returns its value. A `fetch` here uses the user's session.           |
| `api(route, {method, body})`                    | Calls the API from Node with the browser's cookies, for side-effect checks.                             |
| `proof(name)`                                   | Saves `<name>.png` and `<name>.aria.txt` (role and accessible name of each node).                       |
| `pass(label, detail?)`                          | Records a passed check in `results.json`.                                                               |
| `q(sel)`, `byText(sel, text)`, `byLabel(label)` | Build element expressions. `byText` matches visible elements by exact trimmed text.                     |

Wrap the body in `journey(name, options, async (ui) => { ... })`. It always closes Chrome, and it records a failure with a screenshot. Pass `{ width: 390, height: 844, mobile: true }` for phone width. Add `app: true` to run as an installed app (`display-mode: standalone`), or `camera: '/path/to/video.y4m'` to play a video as the camera. Copy `scripts/journeys/register-and-upload.mjs` as a template.

Prefer stable handles, in this order: `aria-label` (`Add book`, `Read book`, `Your status`, `Next page`, `Table of contents`, `Search and commands`, `List View`), roles (`[role=menuitemradio]`, `[role=alert]`, `[role=status]`), visible button text through `byText`, and form `placeholder`s (the login and register forms have only placeholders). Avoid coordinates, `nth-child`, and Tailwind classes.

To get a signed-in user without driving the form again, register through the API in the journey. Use `POST /api/auth/sign-up/email` with an `Origin` header, then copy the `Set-Cookie` values into Chrome with `Network.setCookies` (see `review/book-status-browser.mjs`). Do this only for setup. When the feature under test is sign-in or registration, drive the form.

For a one-off check, write a journey in the evidence directory or a scratch directory and pass its path to `drive.sh`. Add it to `scripts/journeys/` when the feature map should keep it.

The feature map in `features/README.md` lists each feature's entry points, handles, and proof. Read the feature's file before you drive it.

## Evidence

Each journey writes to `../delb-verify-evidence/<name>/<journey>/`:

- Numbered `NN-step.png` and `NN-step.aria.txt` files for each user action and the state that results.
- `results.json`, with each passed check, its details (ids, stored paths), and `failed` set to the error when the journey fails.
- `console.log`, with uncaught page exceptions, console errors and warnings, and HTTP responses of 400 or higher.
- `failure.png` or `timeout-N.png` when something fails.

Cleanup also copies the run's `server.log` to `../delb-verify-evidence/<name>/server.log`.

Proof standards:

- Exercise the real user path: click the control that a user clicks. Do not call internal setters, Pinia stores, or test-only endpoints to make the UI change.
- Capture the action and the result, not only the final screen. Take a `proof()` before the decisive click and another after it.
- Check side effects next to what is visible. Read the stored state back through the API with the user's session (`ui.api` or an in-page `fetch`). For files, read the managed library under `<worktree>/library/` and compare bytes.
- Confirm persistence from a second view: reload the page or reach the same data from another route.
- Mock only at boundaries that production already isolates. Simulate a failed save with `Fetch.enable` request interception, as in `review/book-status-browser.mjs`. Never replace Delb's own API.
- Report a journey that cannot run, and say why. Do not change it to pass.

## Cleanup

```sh
.claude/skills/verify-delb/scripts/cleanup.sh <name>
```

Cleanup sends SIGTERM to the recorded launcher and server pids, never to processes found by name. It waits for them to exit and copies `server.log` into the evidence folder. Then it runs `git worktree remove --force` on the run's worktree. It refuses any folder that `launch.sh` did not create. Finally, it lists the evidence that remains. Run cleanup after every run, including failed ones, before you launch again with the same name. If you edit the code and want to verify again, clean up and launch again. The doctor reports `STALE` otherwise.

## Helpers

| Script                                     | Use                                                                           |
| ------------------------------------------ | ----------------------------------------------------------------------------- |
| `scripts/launch.sh <name> [port]`          | Build and start a disposable run.                                             |
| `scripts/doctor.sh <name>`                 | Check that the run is healthy and current (read-only).                        |
| `scripts/drive.sh <name> <journey> [args]` | Run a journey against the run.                                                |
| `scripts/cleanup.sh <name>`                | Stop the run's processes and remove its worktree. Keep the evidence.          |
| `scripts/cdp.mjs`                          | The driver library that journeys import.                                      |
| `scripts/journeys/register-and-upload.mjs` | A proven journey: owner registration, EPUB upload, and side effects.          |
| `scripts/journeys/add-books.mjs`           | The Add books window: Undo, duplicates, scans, manual entry. Fresh run.       |
| `scripts/journeys/wishlist.mjs`            | Do we have it?, scans without signal, the wishlist, and a Reader. Fresh run.  |
| `scripts/journeys/camera-scan.mjs`         | The phone camera reads ISBN barcodes from a generated video. Fresh run.       |
| `scripts/journeys/tablet-display.mjs`      | The tablet's theme, night hours, and progress corrections. Needs a fresh run. |
| `scripts/journeys/tablet-scan.mjs`         | The tablet's front camera finds a book by its barcode. Needs a fresh run.     |
| `scripts/journeys/search-window.mjs`       | The search window on a desktop and a phone, by role. Needs a fresh run.       |
| `scripts/journeys/highlights.mjs`          | Highlights, notes, and bookmarks in both readers. Needs a fresh run.          |
| `scripts/journeys/catalog-names.mjs`       | Rename and merge authors, series, and publishers. Needs a fresh run.          |
| `scripts/journeys/similar-names.mjs`       | Review similar names in Settings. Needs a fresh run.                          |
| `scripts/journeys/past-reads.mjs`          | Start a finished book again, and add and edit past reads. Fresh run.          |
| `scripts/journeys/year-shelf.mjs`          | The dashboard's Year view, its optional goal, and earlier years. Fresh run.   |
| `scripts/journeys/all-highlights.mjs`      | The page with every highlight: search, colors, and copying. Fresh run.        |
| `scripts/journeys/agent-text.mjs`          | An MCP client reads book text once Settings allows it. Fresh run.             |
| `scripts/journeys/read-comic.mjs`          | Comic import, spreads, scrolling, manga direction, and phone taps. Fresh run. |
| `scripts/journeys/cover-spines.mjs`        | Bookshelf spines drawn from dark, pale, and busy covers. Needs a fresh run.   |
| `scripts/journeys/spine-punctuation.mjs`   | Curly quotes and Japanese on upright and stacked spines. Needs a fresh run.   |
| `scripts/journeys/finish-book.mjs`         | The offer to finish and rate a book at its end. Needs a fresh run.            |
| `scripts/journeys/series.mjs`              | Series gaps, adding into a gap, and the next book in a series. Fresh run.     |
| `scripts/journeys/book-filters.mjs`        | Combined filters, counts, chips, and private saved filters. Fresh run.        |
| `scripts/journeys/reader-sidebar.mjs`      | The sidebar moves the page without a bounce in both readers. Fresh run.       |
| `scripts/journeys/top-padding.mjs`         | Extra top padding in the installed app and in a tab. Needs a fresh run.       |
| `scripts/journeys/tbr-views.mjs`           | The TBR queue as details, grid, list, and pile, and Details in Books.         |
| `scripts/journeys/read-epub.mjs`           | The EPUB reader on a desktop window and a phone. Needs a fresh run.           |

Overrides: `DELB_VERIFY_ROOT` (worktree parent), `DELB_VERIFY_EVIDENCE` (evidence parent), `DELB_VERIFY_PORT`, and `CHROME_BIN` (default `/Applications/Google Chrome.app/Contents/MacOS/Google Chrome`).

## Known noise

- `console.log` always lists `HTTP 404 .../icons/pwa-192x192.png`. The web manifest names an icon that the build does not ship. Ignore it unless your change touches the PWA.
