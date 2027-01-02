# Feature reference

These pages describe feature contracts and implementation behavior. Start with the [architecture](../architecture.md) and [core request flows](../core-workflows.md) for the connections between them.

| Topic                                               | Reference                                                 |
| --------------------------------------------------- | --------------------------------------------------------- |
| Authentication errors and account administration    | [Authentication](auth.md)                                 |
| Server roles, tag visibility rules, and endpoints   | [Library access](library-access.md)                       |
| Library navigation and book presentation            | [Library layout](library-layout.md)                       |
| Dashboard layout, card art, and API                 | [Dashboard](dashboard.md)                                 |
| Search window, commands, and result order           | [Search window](global-search.md)                         |
| Account settings, themes, and synchronization       | [Settings](settings.md)                                   |
| Reader persistence and endpoints                    | [EPUB reader](epub-reader.md)                             |
| PDF rendering, file selection, and page persistence | [PDF reader](pdf-reader.md)                               |
| Comic import, pages, spreads, and direction         | [Comic reader](comic-reader.md)                           |
| Reading status, dates, and progress rules           | [Reading status and progress](reading-status-progress.md) |
| Finished-book share cards and the finish summary    | [Share cards](share-cards.md)                             |
| Shared tablet display and its opt-in settings       | [Tablet display](tablet-display.md)                       |
| E-reader catalog and device credentials             | [OPDS](opds.md)                                           |
| KOReader Progress Sync and Delb reading history     | [KOSync](kosync.md)                                       |
| External providers and metadata imports             | [Metadata](metadata.md)                                   |
| Calibre's import-source database                    | [Calibre schema](calibre-schema.md)                       |

The Calibre schema describes an external import source. [Delb's data model](../data-model.md) describes this application's database.

See [UI components](../ui/README.md) for reusable presentation details and the [archive](../../archive/README.md) for historical design and investigation records. Evidence and remaining verification work are recorded in [documentation status](../documentation-status.md).
