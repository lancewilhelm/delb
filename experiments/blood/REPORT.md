# Trial port of parts of Delb to Blood

Measured on 26 December 2026 with Blood 0.0.24 (store vintage `#e480e909`, tag commit `41b020de`) and Go 1.27.5. This is an experiment. Nothing in it is part of Delb's build, Docker image or releases.

## Result

**Nothing is worth moving to Blood yet.** Blood is clearly faster at the processor-heavy work, but Delb does that work once per book. The largest improvement to something that people wait for came from the control runs: removing one redundant `GROUP BY` from Go's SQL makes the book list 5 to 24 times faster in a library of 10,000 books.

| Slice                                       | Go today      | Blood, separate program | Blood inside Go (WebAssembly) | Best simple Go change                                 | Verdict                        |
| ------------------------------------------- | ------------- | ----------------------- | ----------------------------- | ----------------------------------------------------- | ------------------------------ |
| Cover thumbnail, 1600x2400 JPEG             | 107 ms, 61 MB | 11.5 ms, 21 MB          | 28 ms                         | JPEG output: about 72 ms, and 28 KB instead of 230 KB | **Watch**                      |
| EPUB details, a novel                       | 6.8 ms, 24 MB | 1.7 ms, 8 MB            | 4.8 ms                        | Read only the needed entries: 4.3 ms                  | **Watch**, after the Go change |
| EPUB details, 29 MB illustrated book        | 160 ms, 96 MB | 55 ms, 92 MB            | 116 ms                        | Read only the needed entries: 4.1 ms                  | same                           |
| Book list, 500 books, owner                 | 1.9 ms        | 2.4 ms                  | not applicable                | Drop a redundant `GROUP BY`: 1.5 ms                   | **Drop**                       |
| Book list, 10,000 books, owner              | 10.4 ms       | 40.3 ms                 | not applicable                | Drop a redundant `GROUP BY`: 1.8 ms                   | **Drop**                       |
| Book list, 10,000 books, restricted account | 50 ms         | 45 ms                   | not applicable                | Drop a redundant `GROUP BY`: 2.1 ms                   | **Drop**                       |

The times are macOS medians. The two program columns measure the work inside a running program, without the cost of starting it. The WebAssembly column includes passing the data across the boundary.

## What a household would notice

These are **estimates** from the measurements above, for an Apple M4 Pro. A small home server is slower, and I did not measure one.

- **Adding a book:** about 0.1 s less processor time for a typical cover and EPUB. Network transfer and the metadata lookup are likely to hide it.
- **Importing 1,000 books:** about 115 s of work in Go would become about 13 s in a native Blood program, or about 33 s through WebAssembly. This happens once.
- **Browsing:** no gain. In the port, the list of a large library takes four times as long to load for an owner.
- **Memory:** Delb needs 32 MB idle with 500 books. The Blood list server needs 15 MB, but it contains one endpoint.

## Improvements to the Go code

The experiment found four, and I made none of them here.

1. **Remove `GROUP BY b.id` from `queryBookPage`.** Every join on the book list matches at most one row per book, so the grouping has no effect on the result. It does stop SQLite from reading the index in order and ending after one page. With 10,000 books, the query falls from 8.0 to 0.15 ms for an owner and from 46 to 0.7 ms for a restricted account. The `visible_books` view stays as it is. Output was byte-identical on all 57 and 155 test requests. These covered only the default sort without filters, so other sorts need their own check. The function also serves the pages for one author, publisher, tag or genre. Unique indexes suggest that the grouping is redundant there too, but I did not test them.
2. **Use lossy thumbnails.** Delb encodes them as lossless WebP. A JPEG at quality 85 is 28 KB instead of 230 KB and takes about 72 ms instead of 107 ms. This helps every page of covers, on every load.
3. **Read only the needed EPUB entries.** `ReadUpload` unpacks the whole book in order to find the title and cover. The cost is that Delb would no longer refuse a book with a corrupt chapter at upload.
4. **Colors of lossy WebP covers.** `x/image/webp` treats limited-range video colors as full range, so these covers look slightly washed out. `dwebp` and Blood agree with each other and differ from Go.

`GET /api/authors` also takes 42 ms with 10,000 books. I did not investigate it.

## Images

The slice covers decoding, EXIF orientation, resizing to 320 pixels wide, and lossless WebP output, which is what Delb emits. Values are medians of 30 runs with the interquartile range.

| Input (macOS)              | Go ms      | Blood ms   | Faster | CPU ms, Go / Blood | Peak MB, Go / Blood |
| -------------------------- | ---------- | ---------- | ------ | ------------------ | ------------------- |
| JPEG 600x900               | 49.4 ±0.7  | 2.47 ±0.08 | 20x    | 60 / 4.5           | 39 / 7              |
| JPEG 1600x2400             | 107.2 ±1.7 | 11.5 ±0.3  | 9.3x   | 121 / 14           | 62 / 21             |
| Progressive JPEG 1600x2400 | 121.9 ±1.6 | 22.6 ±0.3  | 5.4x   | 137 / 25           | 75 / 36             |
| PNG 1000x1500              | 76.7 ±1.1  | 7.70 ±0.10 | 10x    | 88 / 10            | 52 / 13             |
| Lossy WebP 1000x1500       | 81.8 ±0.6  | 12.4 ±0.1  | 6.6x   | 92 / 15            | 48 / 11             |
| Flat JPEG 1600x2400        | 82.7 ±1.0  | 7.62 ±0.06 | 11x    | 93 / 10            | 56 / 20             |

One worker therefore makes about 9 thumbnails per second in Go and 87 in Blood from a large JPEG.

| Step, 1600x2400 JPEG | Go ms | Blood ms |
| -------------------- | ----- | -------- |
| Decode               | 25.5  | 5.9      |
| Resize               | 44.6  | 4.9      |
| Encode               | 37.0  | 0.5      |

**Much of the encoding gain is the library, not the language.** `libwebp`, written in C, encodes the same picture in 4 ms at its fastest setting. Delb's `nativewebp` package is slow. Blood's output is also slightly smaller here (219 KB against 230 KB). I did not separate the causes of the decode and resize gains.

**Parity on 43 files:** 33 are accepted by both with the same dimensions, and 8 are refused by both. The remaining two differ:

- Only Blood refuses TIFF, because its library has no decoder.
- Only Go refuses a PNG with a bad checksum in a text chunk.

Pixels are close but not identical: PSNR is about 49 to 57 dB, except about 31.5 dB for lossy WebP because of the color difference above. On five files that I checked, Blood's decoding matched `djpeg` and `dwebp` exactly.

## EPUB details

| Input (macOS)      | Go ms | Blood ms | Go, needed entries only | Blood, needed entries only | Peak MB, Go / Blood |
| ------------------ | ----- | -------- | ----------------------- | -------------------------- | ------------------- |
| Small              | 1.00  | 0.24     | 0.67                    | 0.21                       | 19 / 3              |
| Novel              | 6.76  | 1.71     | 4.30                    | 1.41                       | 24 / 8              |
| Long book          | 33.6  | 4.91     | 4.54                    | 1.59                       | 43 / 25             |
| Illustrated, 29 MB | 160   | 55.1     | 4.14                    | 1.85                       | 96 / 92             |

The port keeps Delb's behavior and unpacks everything. The "needed entries only" columns show that **the better algorithm in Go beats the port on large books.**

**Parity on 55 files:** 26 results are identical and 25 files are refused by both. Blood alone refuses four, because its libraries are stricter:

- XML attributes with no space between them;
- a file name in the archive that is not UTF-8;
- extra bytes after the end of the archive;
- a zero checksum in the archive's directory.

Real books can contain the second and third, so this port would refuse some books that Delb accepts today.

**MOBI and AZW3 were left out.** The converter is roughly 4,000 lines of Go, runs only in a background task, and converts a synthetic novel (368 KB of text) in 9 ms. A gain there would not be noticed. That file has no images, so a real one takes longer. The benchmark is `harness/mobi_bench_test.go.txt`; run it as a test file in `internal/mobi` through `go test -overlay`.

## Book list API

Both servers use the same database copy, session lookup and JSON. The Go side is the shipped handler. Its request rate matched the complete Delb server. The Blood version supports only the default sort, `limit` and `cursor`. It **leaves out** the cookie signature check, the ban check and the renewal of sessions, which gives it a small advantage.

Requests per second on macOS:

| Library, account   | Server            | 1 client | 4    | 16   | 64   | p50 / p95 / p99 ms, 1 client | p50 / p95 / p99 ms, 16 clients |
| ------------------ | ----------------- | -------- | ---- | ---- | ---- | ---------------------------- | ------------------------------ |
| 500, owner         | Go                | 527      | 1213 | 1287 | 1431 | 1.9 / 2.1 / 2.4              | 12 / 17 / 20                   |
|                    | Go, no `GROUP BY` | 665      | 1469 | 1660 | 1874 | 1.5 / 1.8 / 2.1              | 9 / 13 / 15                    |
|                    | Blood             | 410      | 1215 | 1610 | 1542 | 2.4 / 2.5 / 3.2              | 7 / 19 / 35                    |
| 500, restricted    | Go                | 270      | 723  | 744  | 788  | 3.7 / 4.1 / 4.2              | 21 / 30 / 35                   |
|                    | Go, no `GROUP BY` | 520      | 1221 | 1323 | 1513 | 1.9 / 2.1 / 2.2              | 12 / 17 / 18                   |
|                    | Blood             | 371      | 1104 | 1458 | 1359 | 2.6 / 2.9 / 3.0              | 5 / 23 / 42                    |
| 10,000, owner      | Go                | 96       | 254  | 243  | 264  | 10 / 11 / 12                 | 64 / 94 / 112                  |
|                    | Go, no `GROUP BY` | 538      | 1332 | 1495 | 1711 | 1.8 / 2.1 / 2.4              | 10 / 15 / 16                   |
|                    | Blood             | 25       | 71   | 88   | 61   | 40 / 42 / 42                 | 164 / 263 / 423                |
| 10,000, restricted | Go                | 20       | 53   | 52   | 52   | 50 / 52 / 52                 | 293 / 455 / 493                |
|                    | Go, no `GROUP BY` | 468      | 932  | 1059 | 1164 | 2.1 / 2.3 / 2.4              | 15 / 21 / 24                   |
|                    | Blood             | 22       | 65   | 74   | 49   | 45 / 45 / 46                 | 90 / 408 / 583                 |

The rows without `GROUP BY` come from a later run. Go's unchanged rows were measured again in it and differed by at most about 20%. An additional control, `ungrouped`, also replaces the view with the condition that Blood uses. It is slower for restricted accounts (45 requests per second at one client) because that condition is worse for SQLite.

| Server                    | Start ms, 500 / 10,000 | Idle MB | MB after load |
| ------------------------- | ---------------------- | ------- | ------------- |
| Go, this endpoint only    | 11 / 20                | 23 / 26 | 62 / 81       |
| Blood, this endpoint only | 8 / 29                 | 15 / 52 | 28 / 244      |
| Complete Delb server      | 14 / 57                | 32 / 47 | 70 / 90       |

Two problems decide this slice:

- **Blood's SQLite cannot run Delb's visibility rule.** `bsqlite` refuses the `visible_books` view because of its correlated subqueries. The port states the same rule in another form. A copy of an access rule is not acceptable in production.
- **It scans whole tables for `IN (...)` lists.** Those queries take 6 to 10 ms, against 0.04 to 0.07 ms in SQLite.

**Parity:** 57 requests on the small library and 155 on the large one are byte-identical, with two exceptions. Blood's HTTP library answers 400 to malformed percent-encoding, and the port accepts a wrong cookie signature because that check was left out.

## Linux and Docker

Delb's image is built `FROM scratch` with a static Go binary and no C compiler. I tested in an arm64 Alpine virtual machine with 4 processors. I did not start Docker, because that could have started unrelated containers. The image size is therefore not measured. It should be close to the 51 MB of the Linux binary, which is almost all that the image contains.

- Blood builds **static Linux binaries that run there**. Thumbnails for all 43 files are byte-identical to the macOS ones, and EPUB parity is the same.
- Building them needed a workaround for the linker (`harness/build-cross.sh`). x86-64 was not tried, and Delb ships for it too.
- A C library would need cgo, which Delb does not use. The options are WebAssembly through the existing `wazero` dependency, or a second program in the image.

| Linux, median ms          | Go   | Blood, separate program running | Blood through WebAssembly | Blood, program started per file |
| ------------------------- | ---- | ------------------------------- | ------------------------- | ------------------------------- |
| Thumbnail, JPEG 600x900   | 51.3 | 3.04                            | 8.35                      | 4.17                            |
| Thumbnail, JPEG 1600x2400 | 107  | 12.1                            | 35.6                      | 15.1                            |
| Thumbnail, PNG 1000x1500  | 78.5 | 8.63                            | 19.4                      | 10.4                            |
| EPUB, novel               | 8.20 | 2.64                            | 4.83                      | 3.64                            |
| EPUB, illustrated         | 167  | 69.3                            | 121                       | 73.3                            |

WebAssembly keeps one binary, adds a 1.1 MB module, and isolates memory errors from the server. It costs about 0.2 s once to compile the module, plus a slowdown of 2 to 3 times against native Blood on most files. On macOS, starting a program per file costs about 10 ms.

| Linux API, requests/s                 | Owner, 1 / 16 clients | Restricted, 1 / 16 clients |
| ------------------------------------- | --------------------- | -------------------------- |
| 500 books: Go                         | 415 / 867             | 229 / 500                  |
| 500 books: Blood                      | 379 / 879             | 366 / 1116                 |
| 10,000 books: Go                      | 73 / 142              | 19 / 29                    |
| 10,000 books: Go, control `ungrouped` | 482 / 1225            | 44 / 109                   |
| 10,000 books: Blood                   | 24 / 77               | 22 / 70                    |

Removing only the `GROUP BY` was not measured on Linux.

## Complete Delb server today

Release binary: 52 MB on macOS and 51 MB on Linux. One owner client on macOS:

| Endpoint                | 500 books, median ms | 10,000 books, median ms |
| ----------------------- | -------------------- | ----------------------- |
| `/` (web app page)      | 0.21                 | 0.20                    |
| `/api/auth/get-session` | 0.20                 | 0.20                    |
| `/api/books`            | 1.97                 | 9.89                    |
| `/api/books/{id}`       | 0.44                 | 0.45                    |
| `/api/books/{id}/files` | 0.29                 | 0.29                    |
| `/api/books/{id}/notes` | 0.24                 | 0.24                    |
| `/api/authors`          | 2.66                 | 42.0                    |

## Building and maintaining

|                                               | Go         | Blood        |
| --------------------------------------------- | ---------- | ------------ |
| Clean build, API program                      | 6.2 s      | 5.4 s        |
| Build after editing one function, API program | 0.42 s     | 1.27 s       |
| Clean build, processing program               | 6.0 s      | 1.1 s        |
| Binary, API / processing                      | 18 / 11 MB | 5.5 / 1.3 MB |
| Code lines, thumbnails                        | 181        | 85           |
| Code lines, EPUB details                      | 560        | 344          |

- Complete Delb: 6.6 s clean, 1.05 s after an edit in `internal/epub`. The Go test suite takes 16 s. It ran beside other checks, so this is an upper figure.
- The Blood port has 11 small tests, which pass, also with `--asan`. They are not comparable with Delb's suite.
- The line counts exclude blank lines and comments. The Go EPUB code also uses the `etree` library, while the Blood count includes its own XML tree. The API is not compared, because the Go handler supports many more filters.

## Working with Blood

- **Compiler bugs:** I found no wrong results from the compiler. A documented `--export-memory` flag does not exist in `blood build`.
- **Threads:** a worker pool cannot share a database handle, so the server runs four separate loops on one listener. Connections spread unevenly, which causes the high p95 and p99 latency.
- **Small gaps:** `std.text.trim` removes only ASCII spaces, maps have no mutable lookup, `catch` cannot bind a typed error, and tasks cannot be drained from a list.
- **Permissions:** packages must declare what they may access, including indirect dependencies. This is useful, but `blood pkg lock` needs those grants written out by hand.
- **Good parts:** error messages often name the exact fix, and unchanged builds take about 0.1 s.
- **Known risks:** the ownership checker still accepts some unsafe programs, and the cryptography is unaudited. I left sessions and passwords out for this reason.
- **Stability:** a related trial recorded six releases in five days and 135 migration rules in this release.

## What would change the verdict

- **Images:** a stable Blood release, a TIFF decision, a working x86-64 build, and a reason to care about import speed. WebAssembly is then the natural way in.
- **EPUB:** make the Go change first. The remaining gap is about 3 ms per book.
- **API:** `bsqlite` would need correlated subqueries and index use for `IN` lists.

## Limits

- One machine, synthetic books, covers and accounts only. The load generator ran on the same machine as the server.
- API runs were 3 rounds of 1.2 s for each point. Request rates varied by up to 68% between rounds for Blood at 4 clients on macOS, and by up to 98% on Linux. Small differences there mean nothing.
- In the first runs of the EPUB and API slices the machine was 80 to 93% idle. An idle test server of mine also remained open on another port.
- WebAssembly memory use was not measured.

## Reproduce

Install Blood 0.0.24 and put it on `PATH`, build Delb (`pnpm install --frozen-lockfile && pnpm build`), then run from `experiments/blood` with an empty absolute directory in `W`. On macOS with an older Xcode linker, also set `SDKROOT` to a Command Line Tools SDK. The image generator needs ImageMagick 7, `cjpeg` and `cwebp`, and the image comparison needs `dwebp`.

```sh
mkdir -p $W/bin
harness/build.sh $W/bin $W/db
python3 harness/make_images.py $W/images
python3 harness/make_epubs.py $W/images $W/epubs
DATABASE_URL=file:$W/base.db ../../bin/delb --migrate-only
python3 harness/make_library.py $W/base.db 500   # 10000 for the large library
python3 harness/image_parity.py $W/bin/go-bench $W/bin/blood-bench $W/images $W/parity
python3 harness/epub_parity.py $W/bin/go-bench $W/bin/blood-bench $W/tmp $W/epubs/*
python3 harness/bench.py $W/thumb.json thumb 10x3 go=$W/bin/go-bench blood=$W/bin/blood-bench -- $W/images/b*
python3 harness/bench.py $W/epub.json epub 10x3 go=$W/bin/go-bench blood=$W/bin/blood-bench -- $W/epubs/b*
python3 harness/api_parity.py $W/base.db $W/bin/go-api "blood=$W/bin/blood-api {db} {port}"
python3 harness/api_bench.py $W/api.json $W/base.db $W/bin/go-api \
  "go=$W/bin/go-api serve {db} {port}" "group-only=$W/bin/go-api serve {db} {port} group-only" \
  "blood=$W/bin/blood-api {db} {port}"
harness/build-cross.sh $W/bin $W/db ZIG MUSL_SYSROOT
$W/bin/go-boundary $W/bin/delbport.wasm $W/bin/blood-bench 15 thumb $W/images/b*
(cd blood && blood --db $W/db test) && (cd blood-api && blood --db $W/db-api test)
```

Raw results are in [`results/`](results/).
