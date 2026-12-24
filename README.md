# Delb

Delb is a self-hosted ebook library for a household. Everyone shares one
library, and each person keeps their own reading progress, ratings,
notes, and shelves.

![The Delb dashboard in dark mode, showing the Reading view with three books in progress and the Up next queue](docs/images/readme-hero.png)

<p>
  <img src="docs/images/readme-bookshelf.png" height="420" alt="The bookshelf view: invented books shown as colored spines across three shelves">
  <img src="docs/images/readme-phone-reader.png" height="420" alt="The EPUB reader on a phone, showing the first page of a chapter in dark mode">
  <img src="docs/images/readme-phone-dashboard.png" height="420" alt="The dashboard on a phone, showing the library count and a pile of book covers">
</p>

## Why Delb

I built Delb after using Calibre and its web companion, Calibre-Web, which set
the standard for a long time. I wanted most of what they do in one self-hosted
web app. Delb is made for a single household with several readers. It has most
of the features that you'd find in other ebook managers, plus some that you
won't:

- Reading tracking for each person, with statuses, dates, ratings, reviews,
  notes, and quotes, and import from Goodreads
- One shared library for the household, with each person's reading kept
  separate and tag rules that control which books each account can see
- Import of an existing Calibre library
- Metadata search with Google Books and Hardcover
- Readers in the browser for EPUB, PDF, and comics (CBZ, CBR, CB7, CBT)
- Conversion of DRM-free MOBI and AZW3 files to EPUB
- Catalog entries for books without a file, such as print copies
- A modern interface with several ways to browse, including a shelf of book
  spines that you arrange
- An OPDS catalog for e-reader apps
- Send to Kindle by email, plus a simplified view for the Kindle's browser
- An MCP server, so that AI agents can search the library and update reading
  data
- Share links that expire
- And much more...

## Get started

[Install with Docker or Unraid](docs/hosting/docker.md) using
`ghcr.io/lancewilhelm/delb:stable`. The image includes the web app and SQLite.

- [Use Delb](docs/README.md#use-delb) to add books, manage access, or connect an agent.
- [Host Delb](docs/hosting/README.md) for configuration, backups, and upgrades.
- [Release notes](https://github.com/lancewilhelm/delb/releases) list the changes in each version.

## Project status

I build Delb for my own household, and we use it every day.
Bug reports are welcome. Feature requests are read, but they may not be built.
Report security problems privately, as described in [SECURITY.md](SECURITY.md).
To work on Delb yourself, see [CONTRIBUTING.md](CONTRIBUTING.md).

[MIT License](LICENSE)
