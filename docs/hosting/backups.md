# Database backups

Delb can back up its SQLite database on a schedule and on demand. An Admin or the Owner configures backups under **Settings → Admin → Backups**.

A database backup holds the catalog metadata, accounts and server roles, tag visibility rules, settings, and every reader's reading data. It does not hold ebook files, covers, or spine images, which live in the managed library. Back up the library folder separately, and keep each database backup with a library backup from about the same time.

## What a backup contains

A backup contains account data, including password hashes and session records. It may also contain integration credentials that Delb encrypts with a key derived from `BETTER_AUTH_SECRET`, such as the Kindle SMTP password, the Gmail connection, and the ChatGPT spine-generation connection. Store backups as carefully as the server itself, and keep `BETTER_AUTH_SECRET` somewhere other than the backup folder. Anyone who has both can decrypt those credentials.

Delb writes each backup file with mode `0600` and creates the backup folder with mode `0700` when the folder doesn't exist yet.

## Choose a backup folder

By default, Delb writes backups to a `backups` folder next to the database, which is `/app/data/backups` in Docker. Those backups help you recover from a bad upgrade or an accidental change. They don't protect you from losing the disk or deleting the data volume, because they are on the same volume as the database. The Backups page shows a warning while the folder is inside the database folder.

To keep backups on separate storage, mount another volume and enter its path as the backup folder:

```sh
docker run -d \
  --name delb \
  ...
  -v delb-data:/app/data \
  -v delb-library:/app/library \
  -v /srv/delb-backups:/backups \
  ghcr.io/lancewilhelm/delb:stable
```

Make the host folder writable by UID/GID `1001:1001`, or by the user that you set with `--user`. Then open **Settings → Admin → Backups**, enter `/backups` as the backup folder, and save. Leave the folder blank to use the default. When the schedule is turned on, Delb checks that it can create and write files in the folder before it saves the settings.

Delb refuses a backup folder inside the managed library or the Dropbox folder, because it would treat the backup files as library content there.

## Set a schedule

Choose one of these schedules:

- **Daily** at a time of day.
- **Weekly** on a day of the week at a time of day.
- **Every few hours**, from 1 to 8,760 hours (365 days) after the previous scheduled backup. Use 336 hours for a backup every two weeks.

Daily and weekly schedules use the time zone that you choose. When a daylight saving change skips the scheduled time, the backup runs right after the skipped hour. Turn off **Scheduled backups** to pause the schedule without losing its settings.

If Delb was stopped at a scheduled time, it takes one backup soon after it starts again. It doesn't run every backup that it missed.

Select **Back up now** to take a backup immediately. A backup taken on demand doesn't change when the next scheduled backup runs. Delb runs one backup at a time. A scheduled backup that comes due during another backup starts when the other one finishes.

## How Delb takes a backup

1. Delb copies the database with SQLite's `VACUUM INTO` to a temporary file in the backup folder. The copy is consistent while Delb keeps running and includes every write committed before the copy started, including writes still in the write-ahead log.
2. Delb opens the copy as a standalone database, runs `PRAGMA integrity_check`, and confirms that the copy has the same tables, indexes, and applied migrations as the live database.
3. Delb flushes the copy to disk and renames it to `delb-backup-<UTC time>.db`, such as `delb-backup-20261205T030000.000Z.db`.
4. Delb removes the oldest backups beyond the number to keep, which can be from 1 to 10,000.

If a step fails, Delb deletes the temporary file and keeps every existing backup. Retention runs only after a new backup passes verification, so a run that fails never removes an older good backup. The Backups page shows the error from the most recent failed attempt.

Retention only removes files named `delb-backup-<UTC time>.db`. It doesn't touch other files in the folder or the `*.pre-migration-*.bak` snapshots that Delb takes before it applies migrations. Those snapshots sit next to the database, and you remove them yourself when you no longer need them.

## Restore a backup

Rehearse a restore on a disposable installation before you rely on it.

1. Stop Delb.
2. Move the current `delb.db`, `delb.db-wal`, and `delb.db-shm` files out of the data folder. Keep them until the restore is confirmed. Don't leave the `-wal` or `-shm` file in place, because they belong to the database that you are replacing.
3. Copy the backup into the data folder as `delb.db`, and make it writable by the container user.
4. If you also need book files, restore the library backup from the same time.
5. Start Delb with the same version or a newer one. A newer version applies its pending migrations. An older version can't open a database with a newer schema.
6. Sign in and check the books, a file download, and some reading data.

With a named Docker volume, a short-lived container can do steps 2 and 3. This example assumes that the backups are in `/srv/delb-backups` on the host:

```sh
docker stop delb
docker run --rm \
  -v delb-data:/data \
  -v /srv/delb-backups:/backups:ro \
  alpine sh -c '
    mkdir -p /data/before-restore &&
    mv /data/delb.db* /data/before-restore/ &&
    cp /backups/delb-backup-20261205T030000.000Z.db /data/delb.db &&
    chown 1001:1001 /data/delb.db'
docker start delb
```

A restored database keeps the backup settings and history from when the backup was taken.

## Check a backup by hand

On a machine with the `sqlite3` command, open a copy of the backup read-only:

```sh
sqlite3 -readonly delb-backup-20261205T030000.000Z.db 'PRAGMA integrity_check;'
sqlite3 -readonly delb-backup-20261205T030000.000Z.db 'SELECT count(*) FROM books;'
```

The first command prints `ok` for a healthy database.
