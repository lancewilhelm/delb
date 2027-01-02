package books_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/lancewilhelm/delb/internal/books"
)

type tabletState struct {
	SelfUserID string               `json:"selfUserId"`
	Readers    []books.TabletReader `json:"readers"`
}

type tabletPage[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
}

var hexColorRe = regexp.MustCompile(`^#[0-9a-f]{6}$`)

func (e *readingEnv) tabletState() tabletState {
	e.t.Helper()
	return fetch[tabletState](e, http.MethodGet, "/api/tablet/state", nil)
}

func (e *readingEnv) tabletBooks(query url.Values) tabletPage[books.TabletBook] {
	e.t.Helper()
	return fetch[tabletPage[books.TabletBook]](e, http.MethodGet, "/api/tablet/books?"+query.Encode(), nil)
}

func (e *readingEnv) tabletCovers(query string) tabletPage[books.TabletCoverItem] {
	e.t.Helper()
	return fetch[tabletPage[books.TabletCoverItem]](e, http.MethodGet, "/api/tablet/covers"+query, nil)
}

func (e *readingEnv) userID(email string) string {
	e.t.Helper()
	var id string
	if err := e.db.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *readingEnv) tabletSettings(userID, settings string) {
	e.t.Helper()
	bulkExec(e.t, e, `INSERT INTO user_settings (user_id, settings, updated_at) VALUES (?, ?, 1)
		ON CONFLICT(user_id) DO UPDATE SET settings = excluded.settings`, userID, settings)
}

func tabletOptIn(share, update bool) string {
	return fmt.Sprintf(`{"tabletDisplay":{"shareReading":%t,"allowRemoteUpdates":%t}}`, share, update)
}

// hideBook tags bookID and blocks that tag for userID.
func (e *readingEnv) hideBook(userID, bookID string) {
	e.t.Helper()
	tag := "tag-" + userID
	bulkExec(e.t, e, `INSERT OR IGNORE INTO tags (id, name, created_at, updated_at) VALUES (?, ?, 0, 0)`, tag, tag)
	bulkExec(e.t, e, `INSERT INTO book_tags (book_id, tag_id) VALUES (?, ?)`, bookID, tag)
	bulkExec(e.t, e, `INSERT OR IGNORE INTO user_tag_rules (user_id, tag_id, mode, created_at) VALUES (?, ?, 'block', 0)`, userID, tag)
}

func tabletPath(userID, bookID string) string {
	return "/api/tablet/readers/" + userID + "/books/" + bookID
}

func tabletIDs(list []books.TabletBook) []string {
	ids := make([]string, len(list))
	for i, b := range list {
		ids[i] = b.ID
	}
	return ids
}

func TestTabletEndpointsNeedASessionAndATrustedOrigin(t *testing.T) {
	owner := newReadingEnv(t)
	id := owner.book("Guarded")
	self := owner.userID("dates@example.test")

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/tablet/state"},
		{http.MethodGet, "/api/tablet/covers"},
		{http.MethodGet, "/api/tablet/books"},
		{http.MethodPut, tabletPath(self, id)},
	} {
		anonymous := *owner
		anonymous.client = &http.Client{}
		if code := anonymous.statusCode(tc.method, tc.path); code != http.StatusUnauthorized {
			t.Errorf("%s %s without a session = %d, want 401", tc.method, tc.path, code)
		}
	}

	req, _ := http.NewRequest(http.MethodPut, owner.srv.URL+tabletPath(self, id), bytes.NewReader([]byte(`{"rating":4}`)))
	req.Header.Set("Origin", "https://attacker.example.invalid")
	resp, err := owner.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("PUT from another origin = %d, want 403", resp.StatusCode)
	}
	if got := owner.tabletBooks(nil).Items[0].Rating; got != nil {
		t.Fatalf("rating = %d after a refused request", *got)
	}
}

func TestTabletStateListsOnlyReadersWhoShare(t *testing.T) {
	owner := newReadingEnv(t)
	reading, queued, finished := owner.bookWithPages("Reading Now", 300), owner.book("Queued"), owner.book("Finished")
	self := owner.userID("dates@example.test")

	empty := owner.tabletState()
	if empty.SelfUserID != self || len(empty.Readers) != 1 {
		t.Fatalf("state = %+v", empty)
	}
	if r := empty.Readers[0]; !r.IsSelf || !r.CanUpdate || r.Reading == nil || r.Queue == nil {
		t.Fatalf("own entry = %+v, want empty lists that are not null", r)
	}

	settings := map[string]string{
		"zoe":     tabletOptIn(true, true),
		"adam":    tabletOptIn(true, false),
		"hidden":  tabletOptIn(false, true),
		"broken":  `{not json`,
		"partial": `{"tabletDisplay":null}`,
		"strings": `{"tabletDisplay":{"shareReading":"true"}}`,
		"missing": "",
	}
	ids := map[string]string{}
	for name, value := range settings {
		email := name + "@example.invalid"
		reader := owner.newReader(name, email)
		ids[name] = owner.userID(email)
		if value != "" {
			owner.tabletSettings(ids[name], value)
		}
		reader.setStatus(reading, map[string]any{"status": "reading"})
		reader.setStatus(queued, map[string]any{"status": "to_be_read"})
		reader.setStatus(finished, map[string]any{"status": "finished"})
		reader.logProgress(reading, "2026-03-01", 50)
	}

	got := owner.tabletState().Readers
	if len(got) != 3 || got[0].UserID != self || got[1].UserID != ids["adam"] || got[2].UserID != ids["zoe"] {
		t.Fatalf("readers = %+v, want self, adam, zoe", got)
	}
	if got[1].IsSelf || got[1].CanUpdate || !got[2].CanUpdate {
		t.Fatalf("flags = %+v", got[1:])
	}
	for _, r := range got[1:] {
		if !slices.Equal(tabletIDs(r.Reading), []string{reading}) || !slices.Equal(tabletIDs(r.Queue), []string{queued}) || r.FinishedCount != 1 {
			t.Fatalf("shared reader = %+v", r)
		}
		b := r.Reading[0]
		if b.Status != "reading" || b.ProgressPercent == nil || *b.ProgressPercent != 50 || b.ProgressPage == nil || *b.ProgressPage != 150 ||
			b.PageCount == nil || *b.PageCount != 300 || !slices.Equal(b.Authors, []string{"Ada Example", "Ben Sample"}) {
			t.Fatalf("reading book = %+v", b)
		}
		if q := r.Queue[0]; q.Status != "to-be-read" || q.TbrRank == nil || *q.TbrRank != 1 {
			t.Fatalf("queued book = %+v", q)
		}
	}

	for name, want := range map[string]int{"hidden": 403, "broken": 403, "strings": 403, "missing": 403, "adam": 200} {
		if code := owner.statusCode(http.MethodGet, "/api/tablet/books?readerId="+ids[name]); code != want {
			t.Errorf("books of %s = %d, want %d", name, code, want)
		}
	}
	if code := owner.statusCode(http.MethodGet, "/api/tablet/books?readerId=unknown"); code != http.StatusForbidden {
		t.Errorf("books of an unknown reader = %d, want 403", code)
	}
}

func TestTabletStateOrdersAndLimitsBooks(t *testing.T) {
	owner := newReadingEnv(t)
	first, second := owner.book("Older"), owner.book("Newer")
	for i, id := range []string{first, second} {
		owner.setStatus(id, map[string]any{"status": "reading"})
		bulkExec(t, owner, `UPDATE user_book_status SET updated_at = ? WHERE book_id = ?`, 100+i, id)
	}
	var queue []string
	for i := range 26 {
		id := owner.book(fmt.Sprintf("Queue %02d", i))
		owner.setStatus(id, map[string]any{"status": "to_be_read"})
		queue = append(queue, id)
	}
	bulkExec(t, owner, `UPDATE user_book_status SET tbr_rank = NULL WHERE book_id = ?`, queue[0])

	me := owner.tabletState().Readers[0]
	if !slices.Equal(tabletIDs(me.Reading), []string{second, first}) {
		t.Fatalf("reading order = %v", tabletIDs(me.Reading))
	}
	if !slices.Equal(tabletIDs(me.Queue), queue[1:25]) {
		t.Fatalf("queue = %v, want the 24 lowest ranks", tabletIDs(me.Queue))
	}
}

func TestTabletNeverShowsBooksHiddenFromEitherReader(t *testing.T) {
	owner := newReadingEnv(t)
	hidden, shared, theirs := owner.book("Secret Hidden"), owner.book("Secret Shared"), owner.book("Secret Theirs")
	hiddenQueue, sharedQueue := owner.book("Queue Hidden"), owner.book("Queue Shared")
	hiddenDone, sharedDone := owner.book("Done Hidden"), owner.book("Done Shared")

	sharer := owner.newReader("Sharer", "sharer@example.invalid")
	sharerID := owner.userID("sharer@example.invalid")
	owner.tabletSettings(sharerID, tabletOptIn(true, true))
	for id, status := range map[string]string{
		hidden: "reading", shared: "reading", theirs: "reading", hiddenDone: "finished", sharedDone: "finished",
	} {
		sharer.setStatus(id, map[string]any{"status": status})
	}
	sharer.setStatus(hiddenQueue, map[string]any{"status": "to_be_read"})
	sharer.setStatus(sharedQueue, map[string]any{"status": "to_be_read"})

	tablet := owner.newReader("Tablet", "tablet@example.invalid")
	tabletID := owner.userID("tablet@example.invalid")
	for _, id := range []string{hidden, hiddenQueue, hiddenDone} {
		tablet.setStatus(id, map[string]any{"status": "finished"})
		owner.hideBook(tabletID, id)
	}
	owner.hideBook(sharerID, theirs)

	state := tablet.tabletState()
	if me := state.Readers[0]; me.FinishedCount != 0 || len(me.Reading)+len(me.Queue) != 0 {
		t.Fatalf("own entry counts hidden books: %+v", me)
	}
	got := state.Readers[1]
	if !slices.Equal(tabletIDs(got.Reading), []string{shared}) || !slices.Equal(tabletIDs(got.Queue), []string{sharedQueue}) || got.FinishedCount != 1 {
		t.Fatalf("shared reader = %+v", got)
	}
	// The stored rank is 2, which would reveal a hidden book in front.
	if rank := got.Queue[0].TbrRank; rank == nil || *rank != 1 {
		t.Fatalf("rank = %v, want 1", rank)
	}

	covers := tablet.tabletCovers("")
	if covers.Total != 4 || len(covers.Items) != 4 {
		t.Fatalf("covers = %+v", covers)
	}
	for _, item := range covers.Items {
		if item.ID == hidden || item.ID == hiddenQueue || item.ID == hiddenDone {
			t.Fatalf("covers include the hidden book %q", item.Title)
		}
	}
	if own := tablet.tabletBooks(url.Values{"q": {"secret"}}); own.Total != 2 || slices.Contains(tabletIDs(own.Items), hidden) {
		t.Fatalf("own search = %+v", own)
	}
	if other := tablet.tabletBooks(url.Values{"q": {"secret"}, "readerId": {sharerID}}); other.Total != 1 || !slices.Equal(tabletIDs(other.Items), []string{shared}) {
		t.Fatalf("search for another reader = %+v", other)
	}

	rating := map[string]any{"rating": 8}
	for name, path := range map[string]string{
		"hidden from self":          tabletPath(tabletID, hidden),
		"hidden from the tablet":    tabletPath(sharerID, hidden),
		"hidden from the reader":    tabletPath(sharerID, theirs),
		"missing":                   tabletPath(sharerID, "missing"),
		"missing from your library": tabletPath(tabletID, "missing"),
	} {
		if code := tablet.jsonStatus(http.MethodPut, path, rating); code != http.StatusNotFound {
			t.Errorf("book %s: PUT = %d, want 404", name, code)
		}
	}
	var ratings int
	if err := owner.db.QueryRow(`SELECT count(*) FROM book_ratings`).Scan(&ratings); err != nil || ratings != 0 {
		t.Fatalf("ratings = %d (%v), want none", ratings, err)
	}
}

func TestTabletBooksSearchAndPaging(t *testing.T) {
	owner := newReadingEnv(t)
	owner.book("The Émigré 100%")
	owner.bookWithPages("Bronze", 10)
	owner.book("Copper")

	for query, want := range map[string]int{"": 3, "ÉMIGRÉ": 1, "émigré": 1, "ada exam": 1, "author": 2, "0%": 1, "%": 1, "*": 0, "nothing": 0} {
		if got := owner.tabletBooks(url.Values{"q": {query}}); got.Total != want || len(got.Items) != want || got.Items == nil {
			t.Errorf("q=%q found %d of %d, want %d", query, len(got.Items), got.Total, want)
		}
	}
	page := owner.tabletBooks(url.Values{"limit": {"1"}, "offset": {"1"}})
	if page.Total != 3 || len(page.Items) != 1 || page.Items[0].Title != "Copper" || page.Items[0].Status != "" {
		t.Fatalf("second page = %+v", page)
	}
	if got := owner.tabletCovers("?limit=0&offset=-5"); len(got.Items) != 1 || got.Total != 3 {
		t.Fatalf("clamped covers = %+v", got)
	}
}

func TestTabletBooksFindsOneBookForAReader(t *testing.T) {
	owner := newReadingEnv(t)
	id, other := owner.book("Scanned"), owner.book("Other")
	owner.newReader("Reader", "scan@example.invalid")
	readerID := owner.userID("scan@example.invalid")
	owner.tabletSettings(readerID, tabletOptIn(true, false))
	if got := owner.tabletBooks(url.Values{"bookId": {id}}); got.Total != 1 || got.Items[0].ID != id {
		t.Fatalf("one book = %+v", got)
	}
	owner.hideBook(readerID, other)
	if got := owner.tabletBooks(url.Values{"bookId": {other}, "readerId": {readerID}}); got.Total != 0 || len(got.Items) != 0 {
		t.Fatalf("a book hidden from the reader = %+v", got)
	}
}

func TestTabletUpdatesNeedBothSettings(t *testing.T) {
	owner := newReadingEnv(t)
	id := owner.bookWithPages("Shared Book", 200)
	self := owner.userID("dates@example.test")
	reader := owner.newReader("Reader", "remote@example.invalid")
	readerID := owner.userID("remote@example.invalid")
	path := tabletPath(readerID, id)
	body := map[string]any{"status": "reading", "progressPage": 50, "rating": 9}

	for _, settings := range []string{`{}`, tabletOptIn(true, false), tabletOptIn(false, true)} {
		owner.tabletSettings(readerID, settings)
		if code := owner.jsonStatus(http.MethodPut, path, body); code != http.StatusForbidden {
			t.Errorf("PUT with %s = %d, want 403", settings, code)
		}
	}
	if code := owner.jsonStatus(http.MethodPut, tabletPath("unknown", id), body); code != http.StatusForbidden {
		t.Errorf("PUT for an unknown reader = %d, want 403", code)
	}
	if got := reader.tabletBooks(nil).Items[0]; got.Status != "" || got.Rating != nil || got.ProgressPercent != nil {
		t.Fatalf("refused updates changed the book: %+v", got)
	}

	owner.tabletSettings(readerID, tabletOptIn(true, true))
	got := fetch[books.TabletBook](owner, http.MethodPut, path, body)
	if got.Status != "reading" || *got.ProgressPage != 50 || *got.ProgressPercent != 25 || *got.Rating != 9 {
		t.Fatalf("updated book = %+v", got)
	}
	if mine := reader.tabletBooks(nil).Items[0]; mine.Status != "reading" || *mine.Rating != 9 {
		t.Fatalf("the reader's own view = %+v", mine)
	}
	// The change belongs to the reader, not to the signed-in account.
	if mine := owner.tabletBooks(url.Values{"readerId": {self}}).Items[0]; mine.Status != "" || mine.Rating != nil {
		t.Fatalf("the update changed the signed-in account: %+v", mine)
	}
}

func TestTabletUpdatesKeepReadingRules(t *testing.T) {
	owner := newReadingEnv(t)
	id, next, noPages := owner.bookWithPages("Main", 400), owner.book("Next"), owner.book("No Pages")
	self := owner.userID("dates@example.test")
	put := func(bookID string, body map[string]any) books.TabletBook {
		t.Helper()
		return fetch[books.TabletBook](owner, http.MethodPut, tabletPath(self, bookID), body)
	}

	if got := put(id, map[string]any{"status": "to-be-read"}); got.Status != "to-be-read" || *got.TbrRank != 1 {
		t.Fatalf("first queued = %+v", got)
	}
	if got := put(next, map[string]any{"status": "to-be-read"}); *got.TbrRank != 2 {
		t.Fatalf("second queued = %+v", got)
	}
	if got := put(id, map[string]any{"status": "reading", "progressPercent": 12.5}); got.TbrRank != nil || *got.ProgressPercent != 12.5 || *got.ProgressPage != 50 {
		t.Fatalf("started = %+v", got)
	}
	if got := owner.tabletState().Readers[0].Queue; len(got) != 1 || *got[0].TbrRank != 1 {
		t.Fatalf("queue after starting = %+v, want the next book at rank 1", got)
	}
	// A manual entry wins over a finish in the same second, so move it back.
	bulkExec(t, owner, `UPDATE user_book_progress_log SET occurred_at = occurred_at - 90000, created_at = created_at - 90000`)
	if got := put(id, map[string]any{"status": "finished", "rating": 10}); got.Status != "finished" || *got.ProgressPercent != 100 || *got.ProgressPage != 400 || *got.Rating != 10 {
		t.Fatalf("finished = %+v", got)
	}
	// Reading the book again on a later day keeps the finished read and starts
	// at 0%.
	bulkExec(t, owner, `UPDATE user_book_status SET started_at = started_at - 300000, finished_at = finished_at - 300000 WHERE book_id = ?`, id)
	bulkExec(t, owner, `UPDATE user_book_progress_log SET occurred_at = occurred_at - 300000, created_at = created_at - 300000`)
	if got := put(id, map[string]any{"status": "reading"}); *got.ProgressPercent != 0 || *got.Rating != 10 {
		t.Fatalf("read again = %+v", got)
	}
	var reads int
	if err := owner.db.QueryRow(`SELECT count(*) FROM user_book_reads WHERE user_id = ? AND book_id = ?`, self, id).Scan(&reads); err != nil || reads != 1 {
		t.Fatalf("past reads = %d (%v), want 1", reads, err)
	}

	// Null leaves the status and progress alone, and clears the rating.
	if got := put(id, map[string]any{"status": nil, "progressPage": nil, "progressPercent": nil, "rating": nil}); got.Status != "reading" || got.Rating != nil {
		t.Fatalf("after nulls = %+v", got)
	}
	for name, body := range map[string]map[string]any{
		"status":        {"status": "paused"},
		"status type":   {"status": 4},
		"rating":        {"rating": 11},
		"half rating":   {"rating": 2.5},
		"percent":       {"progressPercent": 101},
		"page":          {"progressPage": 401},
		"negative page": {"progressPage": -1},
	} {
		if code := owner.jsonStatus(http.MethodPut, tabletPath(self, id), body); code != http.StatusBadRequest {
			t.Errorf("invalid %s = %d, want 400", name, code)
		}
	}
	// One refused field leaves the others unsaved.
	if code := owner.jsonStatus(http.MethodPut, tabletPath(self, noPages), map[string]any{"status": "reading", "progressPage": 5, "rating": 3}); code != http.StatusBadRequest {
		t.Fatalf("page without a page count = %d, want 400", code)
	}
	if got := owner.tabletBooks(url.Values{"q": {"No Pages"}}).Items[0]; got.Status != "" || got.Rating != nil {
		t.Fatalf("a refused update was partly saved: %+v", got)
	}
	if got := put(id, map[string]any{"status": ""}); got.Status != "" {
		t.Fatalf("cleared = %+v", got)
	}
}

func TestTabletProgressFollowsSyncedReaderPosition(t *testing.T) {
	owner := newReadingEnv(t)
	id := owner.bookWithPages("Synced", 200)
	self := owner.userID("dates@example.test")
	owner.logProgress(id, "2026-03-01", 10)
	bulkExec(t, owner, `INSERT INTO user_book_reading_position (user_id, book_id, location, progress, updated_at) VALUES (?, ?, 'x', 40, 4000000000)`, self, id)
	if got := owner.tabletBooks(nil).Items[0]; *got.ProgressPercent != 10 {
		t.Fatalf("progress without sync = %v, want 10", *got.ProgressPercent)
	}
	bulkExec(t, owner, `INSERT INTO user_book_preferences (user_id, book_id, progress_sync_enabled, updated_at) VALUES (?, ?, 1, 1)`, self, id)
	if got := owner.tabletBooks(nil).Items[0]; *got.ProgressPercent != 40 || *got.ProgressPage != 80 {
		t.Fatalf("synced progress = %v page %v, want 40 and 80", *got.ProgressPercent, *got.ProgressPage)
	}
}

// coverImage is a cover with a white background and a large block of c.
func coverImage(c color.Color) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 90, 120))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 0, 90, 80), image.NewUniform(c), image.Point{}, draw.Src)
	return img
}

func TestTabletCoverColors(t *testing.T) {
	owner := newReadingEnv(t)
	encode := map[string]func(image.Image) []byte{
		"png": func(img image.Image) []byte {
			var b bytes.Buffer
			if err := png.Encode(&b, img); err != nil {
				t.Fatal(err)
			}
			return b.Bytes()
		},
		"jpeg": func(img image.Image) []byte {
			var b bytes.Buffer
			if err := jpeg.Encode(&b, img, nil); err != nil {
				t.Fatal(err)
			}
			return b.Bytes()
		},
		"webp": func(img image.Image) []byte {
			b, err := books.EncodeWebP(img)
			if err != nil {
				t.Fatal(err)
			}
			return b
		},
	}
	blue, yellow := color.RGBA{R: 20, G: 40, B: 200, A: 255}, color.RGBA{R: 250, G: 220, B: 40, A: 255}

	owner.book("A plain book")
	// The thumbnail is found by name and decoded by its content.
	write := func(id string, data []byte) {
		t.Helper()
		dir := filepath.Join(owner.lib, id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "thumb.webp"), data, 0o644); err != nil {
			t.Fatal(err)
		}
		bulkExec(t, owner, `UPDATE books SET cover_image_path = ? WHERE id = ?`, "library/"+id+"/cover.png", id)
	}
	find := func(id string) books.TabletCoverItem {
		t.Helper()
		for _, item := range owner.tabletCovers("").Items {
			if item.ID == id {
				return item
			}
		}
		t.Fatalf("book %s has no cover item", id)
		return books.TabletCoverItem{}
	}

	ids := map[string]string{}
	for format, enc := range encode {
		id := owner.book("Cover " + format)
		ids[format] = id
		write(id, enc(coverImage(blue)))
		got := find(id)
		if !got.HasCover || got.CoverUpdatedAt == nil || math.Abs(got.Hue-233) > 6 || got.Saturation < 0.7 || got.IsNeutral || !hexColorRe.MatchString(got.CoverColor) {
			t.Errorf("%s cover = %+v, want a strong blue", format, got)
		}
	}
	items := owner.tabletCovers("").Items
	if last := items[len(items)-1]; last.Title != "A plain book" || last.HasCover || last.CoverUpdatedAt != nil || !hexColorRe.MatchString(last.CoverColor) {
		t.Fatalf("last item = %+v, want the book without a cover", last)
	}

	// The color is cached until the book's cover version changes.
	id := ids["png"]
	before := find(id).CoverColor
	write(id, encode["png"](coverImage(yellow)))
	if got := find(id).CoverColor; got != before {
		t.Fatalf("color = %s, want the cached %s", got, before)
	}
	bulkExec(t, owner, `UPDATE books SET updated_at = updated_at + 5 WHERE id = ?`, id)
	if got := find(id); got.CoverColor == before || math.Abs(got.Hue-51) > 6 {
		t.Fatalf("new cover = %+v, want yellow", got)
	}
	text := map[string]string{}
	for _, b := range owner.tabletBooks(nil).Items {
		text[b.ID] = b.CoverTextColor
	}
	if text[id] != "#1a1a1a" || text[ids["jpeg"]] != "#ffffff" {
		t.Fatalf("text colors = %v", text)
	}

	gray := owner.book("Gray")
	write(gray, encode["png"](coverImage(color.Gray{Y: 120})))
	if got := find(gray); !got.IsNeutral {
		t.Fatalf("gray cover = %+v, want neutral", got)
	}

	// A cover that cannot be read gets the same muted color every time.
	broken, missing := owner.book("Broken"), owner.book("Missing File")
	write(broken, []byte("not an image"))
	bulkExec(t, owner, `UPDATE books SET cover_image_path = 'library/gone/cover.png' WHERE id = ?`, missing)
	for _, id := range []string{broken, missing} {
		first, again := find(id), find(id)
		if !hexColorRe.MatchString(first.CoverColor) || first.CoverColor != again.CoverColor || first.IsNeutral {
			t.Errorf("fallback = %+v then %+v", first, again)
		}
	}
}

func TestTabletCorrectsItsLastProgressEntry(t *testing.T) {
	owner := newReadingEnv(t)
	id := owner.bookWithPages("Corrected", 400)
	self := owner.userID("dates@example.test")
	put := func(body map[string]any) books.TabletBook {
		t.Helper()
		return fetch[books.TabletBook](owner, http.MethodPut, tabletPath(self, id), body)
	}
	pages := func() []int {
		t.Helper()
		rows, err := owner.db.Query(`SELECT page_number FROM user_book_progress_log WHERE book_id = ? AND page_number IS NOT NULL ORDER BY rowid`, id)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []int
		for rows.Next() {
			var n int
			if err := rows.Scan(&n); err != nil {
				t.Fatal(err)
			}
			out = append(out, n)
		}
		return out
	}
	expect := func(label string, want ...int) {
		t.Helper()
		if got := pages(); !slices.Equal(got, want) {
			t.Fatalf("%s: pages = %v, want %v", label, got, want)
		}
	}

	first := put(map[string]any{"progressPage": 100})
	if first.ProgressLogID == "" {
		t.Fatal("the update did not return its history entry")
	}
	if got := put(map[string]any{"progressPage": 112, "progressLogId": first.ProgressLogID}); got.ProgressLogID != first.ProgressLogID || *got.ProgressPage != 112 {
		t.Fatalf("correction = %+v", got)
	}
	expect("a correction replaces the entry", 112)

	second := put(map[string]any{"progressPage": 120})
	expect("progress without an entry is new", 112, 120)

	bulkExec(t, owner, `UPDATE user_book_progress_log SET occurred_at = occurred_at - 60 WHERE id = ?`, first.ProgressLogID)
	put(map[string]any{"progressPage": 130, "progressLogId": first.ProgressLogID})
	expect("an entry that is not the newest stays", 112, 120, 130)

	bulkExec(t, owner, `DELETE FROM user_book_progress_log WHERE page_number = 130`)
	bulkExec(t, owner, `UPDATE user_book_progress_log SET created_at = created_at - 3600 WHERE id = ?`, second.ProgressLogID)
	put(map[string]any{"progressPage": 140, "progressLogId": second.ProgressLogID})
	expect("an old entry stays", 112, 120, 140)

	if code := owner.jsonStatus(http.MethodPut, tabletPath(self, id), map[string]any{"progressPage": 1, "progressLogId": 7}); code != http.StatusBadRequest {
		t.Fatalf("invalid progressLogId = %d, want 400", code)
	}
}

func TestTabletCoversInRandomOrder(t *testing.T) {
	owner := newReadingEnv(t)
	for i := range 12 {
		owner.book(fmt.Sprintf("Book %02d", i))
	}
	hidden := owner.book("Hidden")
	reader := owner.newReader("Reader", "covers@example.invalid")
	owner.hideBook(owner.userID("covers@example.invalid"), hidden)
	first := reader.tabletCovers("?order=random&limit=6")
	if first.Total != 12 || len(first.Items) != 6 {
		t.Fatalf("random covers = %d of %d, want 6 of 12", len(first.Items), first.Total)
	}
	ids := func(page tabletPage[books.TabletCoverItem]) []string {
		var out []string
		for _, item := range page.Items {
			if item.ID == hidden {
				t.Fatal("a hidden book is in the random covers")
			}
			out = append(out, item.ID)
		}
		return out
	}
	// The chance that 20 draws all match the first one is negligible.
	for range 20 {
		if !slices.Equal(ids(first), ids(reader.tabletCovers("?order=random&limit=6"))) {
			return
		}
	}
	t.Fatal("the random order never changed")
}
