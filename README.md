# Delb

Delb is a self-hosted ebook library for a household or a small group. Everyone
shares one library, and each person keeps their own reading progress, ratings,
notes, and shelves.

![The Delb dashboard in dark mode, showing the Reading view with three books in progress and the Up next queue](docs/images/readme-hero.png)

<p>
  <img src="docs/images/readme-bookshelf.png" height="420" alt="The bookshelf view: invented books shown as colored spines across three shelves">
  <img src="docs/images/readme-phone-reader.png" height="420" alt="The EPUB reader on a phone, showing the first page of a chapter in dark mode">
  <img src="docs/images/readme-phone-dashboard.png" height="420" alt="The dashboard on a phone, showing the library count and a pile of book covers">
</p>

## Why Delb

- **Built for a household.** Reading records belong to each reader, not to the
  library. Tag rules can hide books from an account, such as a child's.
- **A reader you'll want to use.** Read EPUBs and PDFs in the browser on a
  desktop or a phone, with bundled typefaces, themes, search, and saved
  positions.
- **A bookshelf you arrange.** Books appear as spines on shelves that you lay
  out, next to the usual grid and list views.
- **Works with your devices.** Delb includes an OPDS catalog for e-reader apps,
  KOReader progress sync, Send to Kindle, and an MCP server for AI agents.
- **Small to run.** One container with SQLite. You can import from Calibre and
  Goodreads.

Other projects cover different needs. Calibre-Web puts a web interface on an
existing Calibre library. Kavita focuses on manga and comics as well as books.
Grimmory handles ebooks, comics, and audiobooks on a Java server with MariaDB.
Delb stays narrower: ebooks for a few people, with each person's reading kept
separate.

## Get started

[Install with Docker or Unraid](docs/hosting/docker.md) using
`ghcr.io/lancewilhelm/delb:stable`. The image includes the web app and SQLite.

- [Use Delb](docs/README.md#use-delb) to add books, manage access, or connect an agent.
- [Host Delb](docs/hosting/README.md) for configuration, backups, and upgrades.
- [Release notes](https://github.com/lancewilhelm/delb/releases) list the changes in each version.

## Project status

One person builds Delb for their own household, and it is in daily use there.
Bug reports are welcome. Feature requests are read, but they may not be built.
Report security problems privately, as described in [SECURITY.md](SECURITY.md).
To work on Delb yourself, see [CONTRIBUTING.md](CONTRIBUTING.md).

[MIT License](LICENSE)
