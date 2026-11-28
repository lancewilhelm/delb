# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Delb is built first for the maintainer's own household: a few people who share one server and one library. It is also published as open source for other self-hosters, so every decision must still hold up for a stranger's library of any size, from an empty install to thousands of books.

Two kinds of people open the dashboard, and they value different things:

- **The library keeper** takes pride in the library itself: its size, its covers and spines, how complete and well organized it is. This is often the Owner or an Editor who adds books and fixes metadata.
- **The reader** cares most about their own reading life: what they are reading now, what is next in their To be read queue, and what they finished.

One person can be both. Neither view should be removed in favor of the other; the reader should be able to choose which one leads their dashboard.

## Product Purpose

Delb is a self-hosted ebook library. It catalogs books and their metadata, lets readers read EPUBs and PDFs in the browser, and keeps each reader's reading life (statuses, progress, ratings, reviews, notes, the TBR queue, and shelves) private to that reader.

Delb is first a repository and library for books: a place to keep, organize, and track them. It happens to include a built-in reader, but it does not promote that reader as the main reason to use it. Readers may read in Delb, on another device, or in print. The built-in reader is expected to get much better later, but design work should not assume that reading happens inside Delb.

Success means a household can move its library and its reading history into Delb and stop needing Calibre or Goodreads for everyday use.

## Positioning

Delb is a standalone application. It is not a front end on top of a Calibre library or database, unlike Calibre-Web and similar tools. It owns its own catalog, file storage, and reading data, and imports from Calibre and Goodreads rather than depending on them.

Its main differences, as stated by the maintainer:

- A clean, modern interface. This is the main reason the project exists.
- Books shown as physical objects: covers, spines with their own artwork and dimensions, a bookshelf view, and printable mini book covers. Spines are the most novel part.
- Agent access through an MCP endpoint, so an agent such as Hermes can read the library and, with permission, update reading data or metadata.

## Operating Context

- Delb runs on a home server, usually from the Docker image on Docker or Unraid. It serves the API and the web app from one Go binary with SQLite.
- Readers use it in desktop browsers and on phones. Settings can differ per device profile, including separate mobile settings.
- Readers arrive from Goodreads (CSV import) and Calibre (library import). Physical and audiobook copies can be cataloged as reference-only entries.
- The terms in `GLOSSARY.md` are the product vocabulary: library, server role, shelf, TBR queue, book view, spine dimensions, and so on.

## Capabilities and Constraints

- One shared library per server. Server roles (Owner, Admin, Editor, Reader) decide who can change it. Tag visibility rules decide which books each account can see, and hidden books never appear in counts, lists, or art.
- Reading data belongs only to the reader. Nothing about one reader's reading life is shown to another.
- Theming: readers choose from 171 color themes and can build a custom theme. Each theme sets a small set of tokens (`--bg-color`, `--bg-alt-color`, `--main-color`, `--sub-color`, `--sub-alt-color`, `--text-color`, and error colors). There is also a Contrast slider (below and above 100%) and a system dark theme option. Any design must work across all of these, not only in one palette.
- Fonts: readers choose the interface font in Settings → Appearance (for example Allo or Katagami Text). Paper Mono is used for HTML source. Interface type must follow the reader's font choice.
- Dashboard art: the All books card's Wall and Pile art are kept and liked. The other art styles and the current dashboard layout are open to redesign.
- Motion respects the system's reduced-motion setting.
- Open decision: the maintainer plans to bring Calibre's command-line features (such as format conversion and metadata tools) into Delb over time. The scope and timing are undecided.

## Evidence on Hand

- A synthetic demo library for screenshots and manual checks (see `docs/developing/README.md#run-the-synthetic-demo`), with generated title covers.
- Documentation screenshots in `docs/images/`, including `readme-hero.png` of the current dashboard.
- There are no testimonials, user counts, or public adoption figures. Do not invent any.
- Screenshots and fixtures must never contain a real library, real names, or real email addresses.

## Product Principles

1. The reader's own books come first. The interface should step back and let covers and spines carry the visual identity.
2. Work for every library size. An empty install, a handful of books, and thousands of books should each look intentional.
3. Respect the reader's settings. Theme, contrast, font, and motion choices always win over a single designed look.
4. Private by default. Reading data and hidden books never leak into shared views, counts, or art.
5. Standalone and complete. Delb should not need another tool to be useful day to day.

## Accessibility & Inclusion

The contrast slider and reduced-motion support are existing commitments and must keep working. No formal standard has been set.
