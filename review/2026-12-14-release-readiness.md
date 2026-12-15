# Release readiness review

Recorded on December 14, 2026, against `main` at `aa0e976`. This is a dated record of what to finish before Delb is shared more widely. Check items off in a later change, or replace this file with a newer review.

## Recommendation

Share Delb, but share it quietly. The repository is already public under the MIT License, the Docker image is published, and the user and hosting guides are thorough. The remaining work protects the maintainer's time and the first impression. It does not require a launch campaign.

## How to share it

- Post once on r/selfhosted. Read the subreddit's current rules first, because they have been strict about disclosing AI-assisted projects. `AGENTS.md` makes AI assistance visible, so say so in the post.
- Submit Delb to awesome-selfhosted. Weekly roundups such as selfh.st often pick up new entries from there.
- Do not run a public demo instance. It would add hosting, abuse, and support work for little gain.

## Before posting

### Set expectations

- [ ] Add a short "Project status" paragraph to the README. Say that Delb is built for one household, that bug reports are welcome, and that feature requests may not be accepted.
- [ ] Replace the default GitHub issue templates in `.github/ISSUE_TEMPLATE/`. Ask for the Delb version, the install method, the browser, and the server log lines. Point security reports to the private advisory flow that `CONTRIBUTING.md` already describes.
- [ ] Keep GitHub Discussions turned off.

### Explain the product

- [ ] Add a "Why Delb" paragraph to the README that compares it with Calibre-Web, Kavita, and Grimmory. Lead with what is different: private reading records per account, tag-based visibility for a household, the visual bookshelf, KOReader and OPDS support, and the MCP server.
- [ ] Add two or three screenshots beside the dashboard hero: the reader, the bookshelf, and a phone view. Take them from the synthetic demo only.

### Check security

Newcomers will put Delb on the open internet. Review these surfaces before posting:

- [ ] Sign-in, registration, and session refresh, including the default for `allowRegistration` on a fresh install.
- [ ] Temporary share links (`/api/shared/{token}/*`): expiry, revocation, and which files they expose.
- [ ] OPDS and KOReader sync credentials.
- [ ] MCP connection tokens and the permissions that each tool checks.
- [ ] Every route that serves book content into the browser. Book files are untrusted input.

### Walk the first run

- [ ] Follow `docs/hosting/docker.md` on a clean machine, as a stranger would, from `docker run` to reading the first book. Note every step that needs knowledge that the guide does not give.

## The reader

The EPUB reader was the weakest part of the app at this baseline. It used epub.js 0.3.93, which has not had a release in years. A code review found these problems:

- The arrow keys and Escape stopped working after a click inside the page, because the key handler listened only on the parent window and the book renders in an iframe.
- The reader recalculated book locations each time a book opened. On a long book, the progress readout stayed stale, marked with an unexplained `*`, until the calculation finished.
- Phones had no tap zones for turning pages. A tap only revealed the fullscreen button.
- The fullscreen toggle appeared only when the pointer hovered over a small area in the top-right corner, and it had no keyboard shortcut.
- The table of contents highlighted every heading in the current file, and it did not scroll to show the current chapter.
- In scroll mode, lines could span the full width of a wide window.
- Readers could not choose a font, change the margins, see progress within a chapter, search the book, or keep the screen awake on a phone.

These are being addressed by replacing epub.js with a reader engine that Delb owns. Track that work in its own pull request. Highlights that are saved as quotes remain open as issue #328.
