# Wishlist reference

A wish is reader-owned data in `wishlist_items`. All routes need a session and work for every role. They read and change only the caller's own wishes, and another reader's wish returns `404`. See the [user guide](../../using/wishlist.md) for procedures.

| Route                           | Effect                                                                                                                                     |
| ------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| `GET /api/wishlist`             | Lists the wishes in order. `owned` says what the library has of each book now.                                                             |
| `POST /api/wishlist`            | Adds a wish. `created` is `false` when a wish on the list [overlaps](#separate-wishes-for-one-book); that wish is returned unchanged.      |
| `PUT /api/wishlist/{id}`        | Changes `form`, `thisEdition`, `note`, or `rank`. Omitted fields keep their values. Returns `409` if the wish would newly overlap another. |
| `DELETE /api/wishlist/{id}`     | Removes a wish.                                                                                                                            |
| `GET /api/wishlist/check?isbn=` | Reports what the library and the wishlist have for an ISBN. It changes nothing.                                                            |

## Wishes

A wish keeps its own title, authors, ISBN, and provider record, because the library usually lacks the book. `POST` takes one of a provider record (`provider` and `item`), a visible library book (`bookId`), or a `title` with `authors`. A list holds up to 10,000 wishes, and a note up to 500 characters.

- `form` is `any`, `print`, or `ebook`.
- `thisEdition` limits a wish of any form to its ISBN. It needs a wish with an ISBN, or the request returns `400`.
- `bookId` is the library book that the reader already had in another form. Deleting that book clears the field and keeps the wish. A catalog merge moves it to the kept book.

### Separate wishes for one book

Two wishes for the same book overlap, and the second is not added, when both of these are true:

- Their forms are equal, or one of them is `any`. A `print` and an `ebook` wish never overlap.
- Neither is limited to an edition that differs from the other's ISBN. With `thisEdition` on either wish and two different ISBNs, they do not overlap. A wish without an ISBN overlaps every edition.

## Matching

A library book matches a wish or a scanned ISBN when it records that ISBN, or when its title and first author are the same apart from case and spaces. Several entries can match one book, so `owned` combines them:

| Field                  | Meaning                                                                                                                           |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| `hasPrint`, `hasEbook` | An entry is marked as a physical copy, or has a file.                                                                             |
| `sameEdition`          | An entry records the wanted ISBN.                                                                                                 |
| `hasThisPrint`         | That entry is a physical copy.                                                                                                    |
| `hasThisEbook`         | An entry with the wanted ISBN has a file.                                                                                         |
| `otherEdition`         | Every physical copy has another ISBN and no file. With a file, the recorded ISBN can belong to the ebook, so this is not claimed. |

## Checks

A check looks in the library first, then in the provider record of a saved wish, and then asks the default metadata provider (falling back to the other configured provider if the default has no record). `outcome` is one of these:

- `owned`: a library book matches.
- `maybe`: only [similar books](metadata.md#duplicate-decisions) exist. They are in `candidates`.
- `new`: the library has nothing like it.
- `not_found`: the provider has no record of the ISBN.

`wish` is the reader's wish that the scanned book answers best: print or either before ebook, then the same ISBN. `otherWishForms` lists the forms of their other matching wishes. Wishes limited to another ISBN are left out.

`series` lists the numbers that the library has when the provider record names a series.

## Taking wishes off

Scans, metadata imports, manual entries, uploads, and `POST /api/books/bulk/copies` return `takenWishes`: the caller's wishes that the change fulfilled and removed. Only wishes for the added form or `any` are taken, so a print copy leaves an `ebook` wish and an upload leaves a `print` wish. A wish for one edition also needs that ISBN. Undo posts a taken wish back with its `rank`. Other readers' wishes stay, and their `owned` field changes instead.
