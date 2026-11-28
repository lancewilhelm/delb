---
version: 1
slug: 'app-pages-index-vue'
primary_target: 'app/pages/index.vue'
related_targets: ['app/components/Dashboard']
---

# Dashboard surface brief

Mode: Operate. Target: app/pages/index.vue and app/components/Dashboard/.

Audience and job: library keepers (pride in the collection) and readers (what they are reading and what is next). A Library | Reading toggle at the top of the page chooses which view leads; the choice is remembered per device profile. Delb's built-in reader is not promoted: reading books open their detail page, with a Read action only when the book has a file.

Content: Library view shows the total, one line of collection facts (authors, series, genres, physical copies, formats), Browse all books, then Recently added. Reading view shows books in progress (title, author, last activity, progress), the count in progress, the year's finished books and pages, the To be read queue size, then the top 5 of Up next. Both views continue with Your reading cards (Reading in the Library view only, To be read, Finished) and one row of shelves with "Show all shelves". DNF and No status tiles, tags, the status bar and chips, the eyebrow, and the greeting are gone.

Approved composition: on 2026-11-28 the user approved the full-page mockups .impeccable/mocks/dashboard-full/library.html and reading.html (desktop and phone) before the build. They are the critique reference for this code-led build; there is no generated comp.

## Direction contract

THESIS: The library's own books are the hero, loose on the page with no frame; refuses the bordered stat card with a hero number boxed beside art.
OWN-WORLD: The reader's theme tokens and chosen font only; covers and spines are the only imagery; no card borders, no hard edges around the hero; restrained colour with --contrast-* tokens and secondary text held to AA.
STORY: A keeper sees the size and spread of the collection and what just arrived; a reader sees what they are in the middle of and what comes next, and opens it in one step.
FIRST VIEWPORT: Left column on plain page ground: Library | Reading segmented toggle, large total (or count in progress), facts line, Browse all books. Right two thirds: the draggable Pile (or Wall/Shelf from the ⋯ menu) spilling with feathered edges; in Reading, current books stand large in front of the dimmed pile. The next section's heading shows above the fold at 1280x800.
FORM: Two-face hero, Pile spill variant, chosen from a code-led surface round (grounded list position 1, user-pinned after re-roll); seed: be4fbf926133a48a
FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
