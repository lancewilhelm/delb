"""Fill a migrated, empty Delb database with an invented library: make_library.py DB BOOKS."""
import random
import sqlite3
import sys

path, count = sys.argv[1], int(sys.argv[2])
rng = random.Random(7)
WORDS = "Harbor Lantern Meadow Quiet River Stone Window Orchard Compass Evening Ferry Garden Hollow Island Journey Kettle".split()
FIRST = "Ada Ben Cleo Dov Esme Finn Gwen Hugo Iris Jonas".split()
LAST = "Example Sample Placeholder Mockford Testa Invento Fixture Dummy Specimen Proxy".split()
START = 1_700_000_000

db = sqlite3.connect(path)
db.execute("PRAGMA foreign_keys = ON")


def many(table, rows):
    rows = list(rows)
    db.executemany(f"INSERT INTO {table} VALUES ({','.join('?' * len(rows[0]))})", rows)


def named(kind, n, name):
    return [(f"{kind}-{i:05d}", name(i), START, START) for i in range(n)]


authors = max(20, count // 3)
series, publishers = max(5, count // 12), 40
db.executemany("INSERT INTO users (id, name, email, email_verified, created_at, updated_at, role) VALUES (?,?,?,1,?,?,?)", [
    ("user-owner", "Demo Owner", "owner@example.invalid", START, START, "owner"),
    ("user-member", "Demo Member", "member@example.invalid", START, START, "user"),
])
many("authors", [(f"author-{i:05d}", f"{FIRST[i % 10]} {LAST[i // 10 % 10]} {i}", f"{LAST[i // 10 % 10]} {i}, {FIRST[i % 10]}", START, START) for i in range(authors)])
many("series", named("series", series, lambda i: f"The {WORDS[i % 16]} Cycle {i}"))
many("publishers", named("publisher", publishers, lambda i: f"{LAST[i % 10]} Press {i}"))
many("tags", named("tag", 30, lambda i: f"Shelf mark {i}"))
many("genres", named("genre", 25, lambda i: f"{WORDS[i % 16]} fiction {i}"))

books, links = [], {t: [] for t in ("book_authors", "book_tags", "book_genres", "book_identifiers", "book_files", "status", "book_ratings")}
for i in range(count):
    book = f"book-{i:06d}"
    title = " ".join(rng.sample(WORDS, 3)) + (" & <Other> Tales – été" if i % 9 == 0 else "")
    if i % 5 == 0:
        title = "The " + title
    added = START + rng.randrange(count * 50) // 3 * 3  # some books share a second
    has_series = rng.random() < 0.4
    books.append((
        book, title, title.removeprefix("The "), i if i % 3 == 0 else None,
        " ".join(rng.choice(WORDS).lower() for _ in range(rng.randrange(20, 160))) + "." if i % 10 else None,
        "2019-04-02" if i % 4 else None, START - i * 86_400 if i % 4 else None, "en" if i % 7 else None,
        rng.randrange(80, 900) if i % 6 else None, f"{book}/cover.jpg" if i % 8 else None,
        f"publisher-{rng.randrange(publishers):05d}" if i % 5 else None,
        f"series-{rng.randrange(series):05d}" if has_series else None,
        rng.choice([1.0, 2.0, 2.5, 3.0, 10.0]) if has_series else None,
        "user-owner", added, added + 60, "user-owner", added, int(i % 3 == 0), int(i % 11 == 0)))
    for position, a in enumerate(rng.sample(range(authors), 1 + (i % 6 == 0))):
        links["book_authors"].append((book, f"author-{a:05d}", position))
    for t in rng.sample(range(30), rng.randrange(4)):
        links["book_tags"].append((book, f"tag-{t:05d}"))
    for g in rng.sample(range(25), rng.randrange(1, 4)):
        links["book_genres"].append((book, f"genre-{g:05d}"))
    links["book_identifiers"] += [(book, "isbn", f"97800{i:08d}"), (book, "uuid", f"00000000-0000-4000-8000-{i:012d}")]
    for form in ("epub", "pdf", "mobi")[: 1 + i % 3]:
        links["book_files"].append((f"file-{i}-{form}", book, form, f"{book}/{book}.{form}", added))
    for user in ("user-owner", "user-member"):
        if rng.random() < 0.3:
            links["status"].append((user, book, rng.choice(["finished", "reading", "to_be_read"]), added))
        if rng.random() < 0.2:
            links["book_ratings"].append((f"rating-{user}-{i}", user, book, rng.randrange(1, 6), added, added))
columns = "id,title,sort_title,calibre_book_id,description,published,published_at,language,pages,cover_image_path,publisher_id,series_id,series_index,created_by_user_id,created_at,updated_at,added_by_user_id,added_at,has_physical_copy,has_audiobook_copy"
db.executemany(f"INSERT INTO books ({columns}) VALUES ({','.join('?' * 20)})", books)
for table in ("book_authors", "book_tags", "book_genres", "book_identifiers", "book_files"):
    many(table, links[table])
db.executemany("INSERT INTO user_book_status (user_id, book_id, status, updated_at) VALUES (?,?,?,?)", links["status"])
rating_columns = [r[1] for r in db.execute("PRAGMA table_info(book_ratings)")]
print("book_ratings columns:", rating_columns)
wanted = ["id", "user_id", "book_id", "rating", "created_at", "updated_at"]
use = [c for c in wanted if c in rating_columns]
db.executemany(f"INSERT INTO book_ratings ({','.join(use)}) VALUES ({','.join('?' * len(use))})",
               [tuple(r[wanted.index(c)] for c in use) for r in links["book_ratings"]])
# The member may see books with tags 0-24, but none with tags 0-2.
db.executemany("INSERT INTO user_tag_rules VALUES ('user-member', ?, ?, ?)",
               [(f"tag-{t:05d}", "block" if t < 3 else "allow", START) for t in range(25)])
# Sessions that last until 2100, so that no request refreshes them.
db.executemany("INSERT INTO sessions (id, expires_at, token, created_at, updated_at, user_id) VALUES (?, 4102444800, ?, ?, ?, ?)",
               [("session-owner", "token-owner", START, START, "user-owner"), ("session-member", "token-member", START, START, "user-member")])
db.commit()
visible = dict(db.execute("SELECT user_id, count(*) FROM visible_books GROUP BY user_id"))
db.execute("PRAGMA wal_checkpoint(TRUNCATE)")
print(count, "books; visible:", visible)
