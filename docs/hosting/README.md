# Host Delb

Delb needs a persistent SQLite database and a writable managed library directory. Container restarts must preserve both.

## Quick start

### Docker

For an install on your own machine, run this command with Docker and OpenSSL
installed. Keep the generated secret for future container replacements.

```sh
DELB_AUTH_SECRET="$(openssl rand -hex 32)"
docker run -d \
  --name delb \
  --restart unless-stopped \
  -p 127.0.0.1:3000:3000 \
  -e BETTER_AUTH_SECRET="$DELB_AUTH_SECRET" \
  -e BETTER_AUTH_URL=http://localhost:3000 \
  -v delb-data:/app/data \
  -v delb-library:/app/library \
  ghcr.io/lancewilhelm/delb:stable
```

Open `http://localhost:3000` and register the first account, which becomes the
Owner. The two named volumes keep your database and books between container
replacements.

### Unraid

In the Unraid web UI, open **Docker → Add Container**. This example uses a pool
named `cache` and an Unraid server at `192.168.1.20`. Use your own pool name and
server IP.

| Field                         | Example value                                                      |
| ----------------------------- | ------------------------------------------------------------------ |
| Name                          | `delb`                                                             |
| Repository                    | `ghcr.io/lancewilhelm/delb:stable`                                 |
| Network Type                  | Bridge                                                             |
| Port (TCP)                    | Host `3080` to container `3000`                                    |
| Path (Read/Write)             | Host `/mnt/cache/appdata/delb/data` to container `/app/data`       |
| Path (Read/Write)             | Host `/mnt/cache/appdata/delb/library` to container `/app/library` |
| Variable `BETTER_AUTH_SECRET` | Output of `openssl rand -hex 32`. Keep the same value on updates.  |
| Variable `BETTER_AUTH_URL`    | `http://192.168.1.20:3080`                                         |

Create both host folders and make them writable by UID/GID `1001:1001`.
If they are already writable by `99:100`, you can set `--user 99:100`
in **Advanced View → Extra Parameters**. Create the container, open the URL
you set above, and register the Owner account.

See the [Docker hosting guide](docker.md) for Compose, permissions,
and optional mounts.

## Deployment configuration

| Setting or path               | Purpose                                                                                                                                                                                                                                 |
| ----------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `BETTER_AUTH_SECRET`          | Stable authentication secret of at least 32 characters, required when `NODE_ENV=production` (the Docker default). Production refuses the Compose example's placeholder and warns about a shorter secret. `AUTH_SECRET` is also accepted |
| `BETTER_AUTH_URL`             | Public origin used in the browser, including scheme and non-standard port; controls secure cookies and CSRF checks                                                                                                                      |
| `BETTER_AUTH_TRUSTED_ORIGINS` | Comma-separated additional trusted origins for auth requests (supports simple `*` wildcards)                                                                                                                                            |
| `DELB_TRUSTED_PROXIES`        | Comma-separated IP addresses or CIDR ranges of your reverse proxies. Delb reads `X-Forwarded-For` only from these addresses                                                                                                             |
| `DATABASE_URL`                | Local SQLite file path or `file:` URL; defaults to `file:./data/delb.db` (`/app/data/delb.db` in Docker)                                                                                                                                |
| `DELB_LIBRARY_DIR`            | Managed library directory; defaults to `library` (`/app/library` in Docker)                                                                                                                                                             |
| `HOST` and `PORT`             | Server bind address and port; the container sets `HOST=0.0.0.0` and `PORT=3000`                                                                                                                                                         |
| `LOG_LEVEL` and `LOG_FORMAT`  | Log verbosity (`debug`, `info`, `warn`, `error`) and format (`text` or `json`)                                                                                                                                                          |
| `DELB_LOG_DIR`                | Rotating log directory; defaults to `logs/` next to the database file (`/app/data/logs` in Docker)                                                                                                                                      |
| `DELB_AUTO_MIGRATE`           | Set to `false` or `0` to skip automatic startup migrations (defaults to `true`)                                                                                                                                                         |
| `/app/data`                   | Persistent SQLite database (`delb.db`) and default rotating log directory                                                                                                                                                               |
| `/app/library`                | Writable managed ebooks, covers, storage locks, and operation journals                                                                                                                                                                  |
| `/app/dropbox`                | Optional writable local ingestion directory                                                                                                                                                                                             |
| `/backups` (any path)         | Optional writable folder for [database backups](backups.md) on storage separate from `/app/data`                                                                                                                                        |
| `/app/calibre`                | Optional read-only Calibre import source                                                                                                                                                                                                |

Store `BETTER_AUTH_SECRET` through your deployment's secret configuration and keep it stable across restarts. Configure `BETTER_AUTH_URL` to match the address that users open in the browser. Delb refuses sign-in and registration from any other address that isn't listed in `BETTER_AUTH_TRUSTED_ORIGINS`. See [Troubleshooting](docker.md#troubleshooting).

If you use a reverse proxy, set `DELB_TRUSTED_PROXIES` to the address that Delb sees the proxy connect from, such as `172.18.0.5` or `172.18.0.0/16`. Without it, everyone behind the proxy shares one sign-in limit, and logs show the proxy's address. The server logs a warning with that address when it first ignores the header. List only addresses that clients cannot connect from directly, because a listed address can claim to be any client.

Experimental ChatGPT spine generation uses one shared connection configured under **Settings → Admin → Spine generation**. Every book editor can use that connection for books that they can edit. Delb encrypts the provider tokens in the database with a key derived from `BETTER_AUTH_SECRET`. Use a persistent secret of at least 32 characters and keep it separate from database backups, because anyone with both the database and the secret can decrypt those tokens. Changing or losing the secret requires an administrator to reconnect ChatGPT. An interrupted token refresh also requires reconnecting, and restoring an older database backup can invalidate an active connection. Disconnecting removes the shared credentials locally without revoking them remotely. Active sign-in attempts live in server memory and must restart if the server restarts. In a multi-instance deployment, route the sign-in attempt and its polling requests to the same server process.

ChatGPT can take several minutes to generate a spine, and Delb waits up to 5 minutes. If you use a reverse proxy, set its read timeout to at least 5 minutes, such as `proxy_read_timeout 300s` in nginx. With a shorter timeout, the proxy ends the request first and the editor reports that the spine took longer than the proxy allows. The server log then shows `spine generation failed` with the time that passed.

The Docker image runs as non-root user `delb` (UID `1001`, GID `1001`) by default and includes a writable `/tmp` directory (`1777`). Make sure that the mounted writable directories allow UID/GID `1001` to write, or run the container with a matching `--user` value. Library storage also requires working SQLite locking semantics. See [filesystem requirements](storage-recovery.md#ownership-and-filesystem-requirements) and [Unraid setup](docker.md#unraid-setup).

## Send to Kindle

Delb sends every reader's Kindle deliveries through one server-wide sender. There are two kinds:

- **An admin's Gmail.** An admin connects one Gmail account in **Settings → Admin → Kindle**. The host doesn't configure anything for it. Delb stores the Google client secret and refresh token encrypted with a key derived from `BETTER_AUTH_SECRET`. Keep that secret stable, because a new secret makes an admin connect Gmail again. See [Set up Gmail sending](../using/reading.md#set-up-gmail-sending-admins).
- **SMTP.** An admin can save a relay under **Settings → Admin → Kindle → SMTP**. The host can also supply a relay through the variables below. Delb encrypts the password that an admin saves in the GUI with a key derived from `BETTER_AUTH_SECRET`.

Delb uses the active sender shown on the Kindle admin page. Saving SMTP in Delb makes it active immediately and takes precedence over the SMTP relay from the environment. If you have configured both delivery methods, an admin can select which one to use. Installations with a connected Gmail account keep using Gmail until an admin switches or saves SMTP. With neither sender available, readers see **Ask a Delb admin to set up Send to Kindle**.

Google sends the admin back to `<origin>/api/settings/admin/kindle-gmail/callback` after they connect, where `<origin>` is `BETTER_AUTH_URL`. Set `BETTER_AUTH_URL` to the address that people use in their browser. Without it, Delb uses the address of each request. The admin page shows the exact address to register in Google Cloud.

Earlier versions stored one Gmail connection for each reader. Migration `0004_kindle_gmail_sender` deletes those connections, but a database migration can't revoke a grant at Google. Readers who had connected Gmail can remove Delb on [Google's third-party apps and services page](https://myaccount.google.com/connections).

To supply a relay through the environment, set these variables on the Delb server or container, then restart it. Choose an SMTP relay that can send on behalf of the address you set in `DELB_KINDLE_FROM`.

| Variable                         | Value                                                                                                                                                                              |
| -------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `DELB_KINDLE_SMTP_HOST`          | Hostname of the SMTP relay. Leave it empty to disable SMTP delivery.                                                                                                               |
| `DELB_KINDLE_SMTP_PORT`          | Defaults to `587` with required STARTTLS. Use `465` for implicit TLS. Other ports require STARTTLS.                                                                                |
| `DELB_KINDLE_FROM`               | Single authorized sender email address.                                                                                                                                            |
| `DELB_KINDLE_SMTP_USER`          | Username for SMTP PLAIN authentication over TLS. Omit it for a relay that authorizes the server without a login.                                                                   |
| `DELB_KINDLE_SMTP_PASSWORD`      | Password or app password. Set it together with the username and keep it in the host's server-side environment or secrets configuration.                                            |
| `DELB_KINDLE_MAX_ATTACHMENT_MIB` | Maximum size of the original file. Defaults to 17 MiB and accepts 1–34 MiB. Choose a value that fits your relay's message limit after base64 adds about 37% and MIME adds headers. |

Each reader adds the active sender's address to their Amazon approved list. Delb shows readers the current address under **Settings → Connections → Kindle**. See the [reader setup](../using/reading.md#send-a-book-to-kindle) and [Amazon's email requirements](https://digprjsurvey.amazon.com/csad/help/node/G7NECT4B4ZWHQ8WV).

`DELB_TEST_GOOGLE_URL` is for testing only. It sends every Gmail request to a fake Google at that URL. Never set it on a real server.

The Kindle view is available at `/kindle` with or without a sender. Serve it over the same reachable HTTPS address that you use for Delb.

## Initialize an installation

1. Prepare persistent storage for `/app/data` and `/app/library`.
2. Set `BETTER_AUTH_SECRET` and `BETTER_AUTH_URL`.
3. Start the container. The `/app/delb` binary applies pending embedded SQLite migrations and reconciles storage recovery before serving HTTP requests.
4. Open Delb and register the first account, which becomes the system owner. Do this before the server is reachable from other networks, because the first account to register on a new installation becomes the owner.
5. Sign in as the owner and review metadata provider and ingestion settings. Registration is closed after the owner exists. To add people, create their accounts or turn on **Allow Registration** (see [Add accounts](../using/library-access.md#add-accounts)).

Expected result: the owner can sign in, open **Books**, and add a book. Keep the service stopped if startup reports an unresolved storage recovery error.

For development or a disposable local demonstration, use the [contributor guide](../developing/README.md). Demo fixture commands are not for production installations.

## Upgrade and preserve recoverability

Turn on [scheduled database backups](backups.md) under **Settings → Admin → Backups** for routine recovery points between upgrades. Database backups don't include book files, so back up the library as well.

1. Stop Delb and any background writers before taking a backup.
2. Back up the SQLite database directory and the managed library together. Keep operation journals and lock files intact inside the backup.
3. Record the current configuration and application version alongside the backup.
4. Start the new version and let embedded migrations and storage recovery complete.
5. Check sign-in, book visibility, a file download, and personal reading data before resuming normal use.

To restore, stop Delb and restore the matching database and library backups together with the matching application version and configuration. Do not combine an older database with newer library contents, and do not assume that an older binary understands a newer schema.

See [storage recovery](storage-recovery.md) for interrupted operations and filesystem limits. Rehearse your restore procedure on your own deployment before relying on it.

## Ingestion and administration

- Use [Calibre import](calibre-import.md) for a one-way migration from an existing Calibre library. Keep the Calibre directory mounted read-only and keep a backup of the source.
- Configure **Settings → Admin → Dropbox** for a local ingestion directory, allowed file extensions, and the importing user. This watches a local filesystem folder, not the Dropbox cloud service. Imported books go into the shared library, and the importing user must be an Editor or Admin. Delb records that user as the uploader. Delb checks the folder at the **Check every** interval and imports a file once its size and modified time stay the same for the number of **Unchanged checks before import**.
- Configure Google Books and Hardcover under **Settings → Admin → Metadata**. Secrets stay on the server; clients receive only an availability flag. See [metadata providers](../developing/reference/metadata.md).
- Run [health checks](health-checks.md) from **Settings → Admin → Library**. Quick checks inspect database conditions; deep checks also run bounded file, cover, thumbnail, and fuzzy duplicate checks.
- Schedule [database backups](backups.md) under **Settings → Admin → Backups**, or take one on demand.
- Inspect recent server logs under **Settings → Admin → Logs** or in the rotating log files under `/app/data/logs`.

Do not delete `.delb-*` journals or `.delb-locks` databases to clear an error. Follow the [storage recovery instructions](storage-recovery.md) instead.

## Upgrading from pre-1.0 preview versions

`v1.0.0` is the first public release and starts from a squashed baseline migration (`0000_initial.sql`). New installations do not need any upgrade steps.

If you are upgrading an existing pre-1.0 preview server that still uses the earlier collections model, read [Upgrade to a single library](single-library-upgrade.md) before starting `v1.0.0`. Those databases must first run `v0.2.1` to apply migration `0022_single_library`, which merges collections into the single shared library and makes every book visible until an administrator adds tag visibility rules.

## Deployment evidence

The documentation verification suite exercises an isolated loopback demo with synthetic data. It does not certify Docker execution on every host, a real Unraid user share, arbitrary network filesystems, reverse-proxy setups, or live metadata-provider availability. See the [verification record](../developing/documentation-status.md).
