# Delb verification map

This directory is the maintained source for verifying Delb's user-facing behavior in the web app. Read this index before you drive the app, then use the matching feature file as the recipe. User documentation for each feature is in `docs/using/`.

## Baseline preconditions

- A run launched with `scripts/launch.sh <name>` that passes `scripts/doctor.sh <name>`.
- A fresh run has no accounts and no books. Its worktree has `review/demo/ordinary.epub` (title `Synthetic ordinary book`, author `Synthetic Author`, two chapters) and `review/demo/long.epub` (title `Synthetic long book`, six chapters with numbered paragraphs, for reader checks).
- The first registered account is the system owner. Register it before any journey that adds or edits books.
- Never drive a server that this run did not start.

## Driving conventions

- Run journeys with `scripts/drive.sh <name> <journey.mjs>`. They use the `ui` driver from `scripts/cdp.mjs`.
- Prefer `aria-label`, roles, and visible button text over CSS classes or positions.
- Set up preconditions (accounts, books, statuses) through the API when they are not the feature under test. Drive the feature itself through the UI.
- Use invented names and `@example.invalid` emails.

## Proof and skip reporting

- Save a `proof()` before the decisive action and after the resulting state.
- Read every mutation back through the API with the user's session, and from a second UI view after a reload or route change.
- For file operations, compare bytes in `<worktree>/library/` with the source file.
- Name the feature ID and the entry point in each `pass()` label.
- Report an unreachable entry point with the attempted step and the unmet precondition. Do not report it as verified through a different entry point.

## Feature entry contract

Each feature file starts with an H1 title and a paragraph about the user-visible behavior. Then it has exactly four H2 sections, in this order: `Sub-features`, `How to get to it (user POV)`, `Driving it with cdp.mjs`, and `Gotchas`.

## Features

- [Accounts](./accounts.md): registration, owner bootstrap, sign-in, and sign-out. The journey `register-and-upload.mjs` covers `acct-register`.
- [Add books](./add-books.md): uploads with Undo, metadata search, ISBN scans, manual entry, and duplicate review. The journey `add-books.mjs` covers all but the metadata search.
- [Reading status](./reading-status.md): status from the details page and from cover context menus, with dates and filtered views.
- [Read an EPUB](./read-epub.md): the EPUB reader, page turns, the table of contents, search, links, settings, focus mode, and saved position.
- [Read a PDF](./read-pdf.md): the PDF reader, the outline, search with a text layer, layouts, themes, saved page, and conversion of MOBI and AZW3 from the reader.
- [Find books](./find-books.md): the search window, the Books view's filters, sorting, and the grid and list views.
