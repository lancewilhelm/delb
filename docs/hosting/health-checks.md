# Library health checks

Delb provides on-demand administrative checks at `POST /api/settings/admin/health`. The [admin library UI](../../app/components/Settings/SettingsAdminLibrary.vue) exposes them under **Settings → Admin → Library**. Running health checks requires the Admin or Owner server role.

Health checks report findings only. They do not automatically repair or delete records or files.

## Modes and results

| Mode    | Checks                                                                                                                                                                           |
| ------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `quick` | Empty titles, duplicate identifiers, and books with a MOBI or AZW3 file and no EPUB                                                                                              |
| `deep`  | Quick checks plus bounded fuzzy title and author comparisons, file existence, cover-path existence, missing thumbnail checks, and EPUB, PDF, MOBI, and AZW3 metadata sync checks |

Each result includes an ID, name, status (`ok`, `warn`, or `error`), message, and optional remediation guidance, metadata, and sample rows (`sample`).

Independent copies and separate editions of the same title are valid in Delb.

## Continue an incomplete scan

Each deep check inspects a limited number of files, folders, books, or comparisons in one pass. A check that stops at its limit never reports `ok`. It reports `warn`, or `error` if it already found missing book files, and its message says how much it has checked.

When a deep run is incomplete, the page lists the progress of each unfinished check. Select **Continue scan** to check the next part, and repeat until the button disappears. New findings are added to the report. **Run deep checks** starts again from the beginning.

API clients can read these fields:

| Field                                                     | Meaning                                                                |
| --------------------------------------------------------- | ---------------------------------------------------------------------- |
| `incomplete`                                              | Whether any deep check has more to inspect                             |
| `nextCursor`                                              | The position to continue from, or `null` when every check has finished |
| `results[].meta.checked`, `meta.total`, `meta.incomplete` | Progress of one deep check, counted across all passes                  |

To continue, send the returned value unchanged as `cursor` with `"mode": "deep"`. Statuses, messages, and counts cover every pass so far, while `sample` holds only the findings from the latest pass. Checks that have finished are not repeated. Omit `cursor` to start a new scan. Quick checks always run in full and ignore `cursor`.

A continued scan does not return to the part it has already checked. If books or files changed during the scan, run a new one to include them.

## Reference-only books

A book entry without an attached file is a valid catalog entry for a physical or reference-only book. Missing-file checks inspect only recorded `book_files` rows, so an intentional reference-only book does not trigger a missing-file error.

## Interpret findings

| Finding                             | Next step                                                                                                                                                   |
| ----------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Empty title                         | Inspect the book entry and correct its metadata                                                                                                             |
| Duplicate identifier or fuzzy match | Use **Review & Merge** to compare the entries and confirm that they represent the same edition                                                              |
| Missing file or cover               | Compare the database path with the managed library and any retained operation journals                                                                      |
| Missing thumbnail                   | Inspect the source cover and prior cover operation before regenerating thumbnails                                                                           |
| Out-of-sync file metadata           | Select **Sync out-of-sync book files** (`POST /api/settings/admin/metadata-sync`) to queue background updates, or open an affected book and select **Edit** |

When you edit an affected book, **Files and copies** shows the metadata status of each EPUB, PDF, MOBI, and AZW3. Expand **Catalog vs. File** to see which fields differ, then select **Sync metadata to file** or **Sync metadata to files** to write the catalog values. Select **Check metadata** to compare matching files again, or **Retry** if an update failed.

Back up the database and managed library together before performing manual repairs. Follow [storage recovery](storage-recovery.md) whenever retained operation journals are involved.

## Convert MOBI and AZW3 files

1. Open **Settings → Admin → Library** and run quick or deep checks.
2. Under **MOBI or AZW3 books without an EPUB**, select **Convert MOBI/AZW3 to EPUB**. Delb reports how many books it queued and how many already had a conversion queued or running.
3. After conversion finishes, run the checks again to see which books still lack an EPUB. On a book's page, open **Files and copies** to check its conversion status or retry a failed conversion.

Delb keeps the original MOBI and AZW3 files and skips books that already have an EPUB. The check uses catalog file formats. Encrypted, damaged, or missing source files can still fail during conversion.

## Review and merge duplicates

1. Open **Settings → Admin → Library** and run quick or deep checks.
2. Under **Duplicate identifiers** or **Possible duplicates**, select **Review & Merge** on a set of entries.
3. Compare the entries and choose the primary book. Select **Merge books** to confirm.

Delb removes the duplicate entries and runs the same health check mode again. Duplicate samples include a `bookIds` array with the IDs of the entries in each group or pair. Keep entries separate when you want to track different editions or copies independently. See [Merge duplicate books](../using/find-books.md#merge-duplicate-books) for what Delb keeps.

## Ingestion checks and scope

Upload, Calibre, Goodreads, and dropbox ingestion handlers run their own input and duplicate checks rather than executing the full admin health suite. Health checks report candidates. Confirmed merges use the separate book merge endpoint.

See the [health handler](../../internal/admin/health.go) for current limits, check IDs, and response fields.
