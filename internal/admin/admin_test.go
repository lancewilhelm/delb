package admin_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/admin"
	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/testfixture"
	_ "modernc.org/sqlite"
)

type testEnv struct {
	t          *testing.T
	db         *sql.DB
	srv        *httptest.Server
	tmpDir     string
	libraryDir string
	calibreDir string
	booksSvc   *books.Service
}

func newAdminTestEnv(t *testing.T) *testEnv {
	t.Helper()
	tmp := t.TempDir()
	libDir := filepath.Join(tmp, "library")
	calDir := filepath.Join(tmp, "calibre")
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(calDir, 0o755); err != nil {
		t.Fatal(err)
	}
	opened := testfixture.OpenMigratedDB(t, tmp)
	discard := slog.New(slog.NewTextHandler(io.Discard, nil))
	authSvc := auth.NewService(auth.ServiceOptions{
		DB:     opened.DB,
		Secret: "admin-test-secret-0123456789abcdef0123456789",
		Logger: discard,
	})
	booksSvc := books.NewService(books.ServiceOptions{
		DB:          opened.DB,
		AuthService: authSvc,
		LibraryDir:  libDir,
		Logger:      discard,
	})
	adminSvc := admin.NewService(admin.ServiceOptions{
		DB:           opened.DB,
		AuthService:  authSvc,
		BooksService: booksSvc,
		LibraryDir:   libDir,
		CalibreDir:   calDir,
		Logger:       discard,
	})
	handler := httpapi.NewHandler(httpapi.RouterOptions{
		DB:          opened.DB,
		Logger:      discard,
		AuthService: authSvc,
		Services:    []httpapi.RouteRegistrar{booksSvc, adminSvc},
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	return &testEnv{
		t:          t,
		db:         opened.DB,
		srv:        srv,
		tmpDir:     tmp,
		libraryDir: libDir,
		calibreDir: calDir,
		booksSvc:   booksSvc,
	}
}

type testUser struct {
	ID     string
	Email  string
	Cookie string
}

func (e *testEnv) signUp(name, email string) testUser {
	e.t.Helper()
	id, cookie := testfixture.SignUp(e.t, e.srv.URL, name, email, "super-secret-password-1234")
	return testUser{ID: id, Email: email, Cookie: cookie}
}

func (e *testEnv) doJSON(user *testUser, method, path string, body any) (int, map[string]any) {
	e.t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rdr)
	req.Header.Set("Origin", e.srv.URL)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if user != nil {
		req.Header.Set("Cookie", user.Cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func makeSamplePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: 50, G: 120, B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestNukeEndpoint(t *testing.T) {
	env := newAdminTestEnv(t)
	owner := env.signUp("Owner", "owner@example.invalid")

	status, _ := env.doJSON(nil, http.MethodGet, "/api/nuke", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /api/nuke = %d, want 401", status)
	}

	status, body := env.doJSON(&owner, http.MethodGet, "/api/nuke", nil)
	if status != http.StatusOK || body["success"] != true {
		t.Fatalf("authenticated GET /api/nuke = %d body=%v", status, body)
	}
}

func TestAdminHealthQuickAndDeep(t *testing.T) {
	env := newAdminTestEnv(t)
	owner := env.signUp("Owner", "owner@example.invalid")
	member := env.signUp("Member", "member@example.invalid")

	// Auth checks
	if status, _ := env.doJSON(nil, http.MethodPost, "/api/settings/admin/health", map[string]any{"mode": "quick"}); status != http.StatusUnauthorized {
		t.Fatalf("unauth health = %d, want 401", status)
	}
	if status, _ := env.doJSON(&member, http.MethodPost, "/api/settings/admin/health", map[string]any{"mode": "quick"}); status != http.StatusForbidden {
		t.Fatalf("non-admin health = %d, want 403", status)
	}

	// Create two entries with matching titles & duplicate identifiers + missing disk file/cover

	_, b1Resp := env.doJSON(&owner, http.MethodPost, "/api/books", map[string]any{
		"title":   "Dune",
		"authors": []string{"Frank Herbert"},
	})
	b1ID := b1Resp["data"].(map[string]any)["book"].(map[string]any)["id"].(string)

	_, b2Resp := env.doJSON(&owner, http.MethodPost, "/api/books", map[string]any{
		"title":   "Dune",
		"authors": []string{"Frank Herbert"},
	})
	b2ID := b2Resp["data"].(map[string]any)["book"].(map[string]any)["id"].(string)

	// Duplicate identifier + missing book file + missing cover + cover without thumb
	if _, err := env.db.Exec(`INSERT INTO book_identifiers (book_id, type, value) VALUES (?, 'isbn', '9780441172719'), (?, 'isbn', '9780441172719')`, b1ID, b2ID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`INSERT INTO book_files (id, book_id, format, relative_path, created_at) VALUES ('f1', ?, 'epub', 'library/missing/book.epub', 100)`, b1ID); err != nil {
		t.Fatal(err)
	}
	coverFolder := filepath.Join(env.libraryDir, "hascover")
	if err := os.MkdirAll(coverFolder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coverFolder, "cover.png"), makeSamplePNG(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`UPDATE books SET cover_image_path = 'library/hascover/missing-thumb.webp' WHERE id = ?`, b2ID); err != nil {
		t.Fatal(err)
	}

	// Quick mode
	status, resp := env.doJSON(&owner, http.MethodPost, "/api/settings/admin/health", map[string]any{"mode": "quick"})
	if status != http.StatusOK || resp["success"] != true {
		t.Fatalf("quick health failed: %d %v", status, resp)
	}
	data := resp["data"].(map[string]any)
	if data["mode"] != "quick" || data["overall"] != "warn" {
		t.Fatalf("unexpected quick health summary: %v", data)
	}
	checks := make(map[string]map[string]any)
	for _, raw := range data["results"].([]any) {
		m := raw.(map[string]any)
		checks[m["id"].(string)] = m
	}
	if checks["identifiers.duplicates"]["status"] != "warn" {
		t.Fatalf("expected identifiers.duplicates warn, got %v", checks["identifiers.duplicates"])
	}
	identifierSample := checks["identifiers.duplicates"]["sample"].([]any)[0].(map[string]any)
	identifierIDs := identifierSample["bookIds"].([]any)
	if len(identifierIDs) != 2 || !slices.Contains(identifierIDs, any(b1ID)) || !slices.Contains(identifierIDs, any(b2ID)) {
		t.Fatalf("identifier duplicate sample IDs = %v, want %s and %s", identifierIDs, b1ID, b2ID)
	}
	if _, hasCollections := checks["collections.default"]; hasCollections {
		t.Fatalf("collection health checks should be gone: %v", checks["collections.default"])
	}
	if _, hasDeep := checks["duplicates.fuzzy-title-author"]; hasDeep {
		t.Fatalf("quick mode should not include deep checks")
	}

	// Deep mode
	status, deepResp := env.doJSON(&owner, http.MethodPost, "/api/settings/admin/health", map[string]any{"mode": "deep"})
	if status != http.StatusOK {
		t.Fatalf("deep health failed: %d %v", status, deepResp)
	}
	deepData := deepResp["data"].(map[string]any)
	if deepData["mode"] != "deep" || deepData["overall"] != "error" {
		t.Fatalf("unexpected deep health overall: %v", deepData)
	}
	deepChecks := make(map[string]map[string]any)
	for _, raw := range deepData["results"].([]any) {
		m := raw.(map[string]any)
		deepChecks[m["id"].(string)] = m
	}
	if deepChecks["duplicates.fuzzy-title-author"]["status"] != "warn" {
		t.Fatalf("expected fuzzy warn, got %v", deepChecks["duplicates.fuzzy-title-author"])
	}
	fuzzySample := deepChecks["duplicates.fuzzy-title-author"]["sample"].([]any)[0].(map[string]any)
	fuzzyIDs := fuzzySample["bookIds"].([]any)
	if len(fuzzyIDs) != 2 || !slices.Contains(fuzzyIDs, any(b1ID)) || !slices.Contains(fuzzyIDs, any(b2ID)) {
		t.Fatalf("fuzzy duplicate sample IDs = %v, want %s and %s", fuzzyIDs, b1ID, b2ID)
	}
	if deepChecks["book-files.missing-on-disk"]["status"] != "error" {
		t.Fatalf("expected missing file error, got %v", deepChecks["book-files.missing-on-disk"])
	}
	if deepChecks["covers.cover-image-path-missing-on-disk"]["status"] != "warn" {
		t.Fatalf("expected missing cover warn, got %v", deepChecks["covers.cover-image-path-missing-on-disk"])
	}
	if deepChecks["covers.missing-thumb-when-cover-exists"]["status"] != "warn" {
		t.Fatalf("expected missing thumb warn, got %v", deepChecks["covers.missing-thumb-when-cover-exists"])
	}
}

func TestAdminCalibreImportRescanAndRevocation(t *testing.T) {
	env := newAdminTestEnv(t)
	owner := env.signUp("Owner", "owner@example.invalid")

	// Missing metadata.db returns 400
	if status, _ := env.doJSON(&owner, http.MethodPost, "/api/settings/admin/calibre", map[string]any{
		"action": "import",
	}); status != http.StatusBadRequest {
		t.Fatalf("missing calibre metadata.db = %d, want 400", status)
	}

	// Build a realistic Calibre metadata.db + fixture folder + cover + PDF
	bookFolder := filepath.Join(env.calibreDir, "Author One", "Calibre Book (1)")
	if err := os.MkdirAll(bookFolder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bookFolder, "book.pdf"), []byte("%PDF-1.4\nfixture\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bookFolder, "cover.png"), makeSamplePNG(t), 0o644); err != nil {
		t.Fatal(err)
	}

	calDB, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(env.calibreDir, "metadata.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer calDB.Close()
	for _, stmt := range []string{
		`CREATE TABLE books (id INTEGER PRIMARY KEY, title TEXT, sort TEXT, pubdate TEXT, path TEXT, series_index REAL)`,
		`CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT, sort TEXT)`,
		`CREATE TABLE tags (id INTEGER PRIMARY KEY, name TEXT)`,
		`CREATE TABLE publishers (id INTEGER PRIMARY KEY, name TEXT)`,
		`CREATE TABLE series (id INTEGER PRIMARY KEY, name TEXT)`,
		`CREATE TABLE books_authors_link (book INTEGER, author INTEGER)`,
		`CREATE TABLE books_tags_link (book_id INTEGER, tag_id INTEGER)`,
		`CREATE TABLE books_publishers_link (book INTEGER, publisher INTEGER)`,
		`CREATE TABLE books_series_link (book INTEGER, series INTEGER)`,
		`CREATE TABLE comments (book INTEGER, text TEXT)`,
		`CREATE TABLE identifiers (book INTEGER, type TEXT, val TEXT)`,
		`INSERT INTO books VALUES (101, 'The Calibre Novel', 'Calibre Novel, The', '2020-05-01', 'Author One/Calibre Book (1)', 2.0)`,
		`INSERT INTO books VALUES (102, 'Another Calibre Novel', 'Another Calibre Novel', '2021-05-01', 'Second fixture', 3.0)`,
		`INSERT INTO authors VALUES (3, 'Jane Doe', 'Doe, Jane')`,
		`INSERT INTO tags VALUES (5, 'Sci-Fi')`,
		`INSERT INTO publishers VALUES (7, 'Orbit')`,
		`INSERT INTO series VALUES (12, 'Star Saga')`,
		`INSERT INTO books_authors_link VALUES (101, 3), (0, 3), (101, NULL)`,
		`INSERT INTO books_tags_link VALUES (101, 5), (NULL, 5), (101, -1)`,
		`INSERT INTO books_tags_link VALUES (102, 5)`,
		`INSERT INTO books_publishers_link VALUES (101, 7)`,
		`INSERT INTO books_publishers_link VALUES (102, 7)`,
		`INSERT INTO books_series_link VALUES (101, 12)`,
		`INSERT INTO books_series_link VALUES (102, 12)`,
		`INSERT INTO comments VALUES (101, '<p>Great book</p>')`,
		`INSERT INTO identifiers VALUES (101, 'isbn', '9780000000101')`,
	} {
		if _, err := calDB.Exec(stmt); err != nil {
			t.Fatalf("calibre seed %q: %v", stmt, err)
		}
	}

	if _, err := env.db.Exec("INSERT INTO tags (id, name, created_at, updated_at) VALUES ('fixture-tag', 'Sci-Fi', 1, 1)"); err != nil {
		t.Fatal(err)
	}
	assertCreationCounts := func(resp map[string]any) {
		t.Helper()
		results := resp["data"].(map[string]any)["results"].(map[string]any)
		for field, want := range map[string]float64{"tagsCreated": 0, "publishersCreated": 1, "seriesCreated": 1, "bookTagLinksUpserted": 2} {
			if results[field] != want {
				t.Fatalf("%s = %v, want %v", field, results[field], want)
			}
		}
	}
	status, dryResp := env.doJSON(&owner, http.MethodPost, "/api/settings/admin/calibre", map[string]any{
		"action": "import",
		"dryRun": true,
	})
	if status != http.StatusOK {
		t.Fatalf("calibre dryRun = %d %v", status, dryResp)
	}
	assertCreationCounts(dryResp)
	drySummary, _ := dryResp["data"].(map[string]any)
	scanned, _ := drySummary["scanned"].(map[string]any)
	if scanned["calibreBookAuthorLinks"] != float64(1) || scanned["calibreBookTagLinks"] != float64(2) {
		t.Fatalf("expected one valid author link and two valid tag links, got %v", scanned)
	}
	var count int
	_ = env.db.QueryRow(`SELECT COUNT(*) FROM books WHERE calibre_book_id = 101`).Scan(&count)
	if count != 0 {
		t.Fatalf("dryRun should not write books, found %d", count)
	}

	// Real import
	status, impResp := env.doJSON(&owner, http.MethodPost, "/api/settings/admin/calibre", map[string]any{
		"action": "import",
	})
	if status != http.StatusOK {
		t.Fatalf("calibre import = %d %v", status, impResp)
	}
	assertCreationCounts(impResp)
	var linked int
	if err := env.db.QueryRow(`
		SELECT COUNT(*)
		FROM books b
		JOIN publishers p ON p.id = b.publisher_id
		JOIN series s ON s.id = b.series_id
		JOIN book_tags bt ON bt.book_id = b.id
		WHERE b.calibre_book_id IN (101, 102) AND p.name = 'Orbit' AND s.name = 'Star Saga'
		  AND bt.tag_id = 'fixture-tag'
	`).Scan(&linked); err != nil || linked != 2 {
		t.Fatalf("books linked to the same three catalog records = %d (%v)", linked, err)
	}
	var bookID, title, coverPath string
	if err := env.db.QueryRow(`SELECT id, title, cover_image_path FROM books WHERE calibre_book_id = 101`).Scan(&bookID, &title, &coverPath); err != nil {
		t.Fatalf("imported book missing: %v", err)
	}
	if title != "The Calibre Novel" || !strings.HasSuffix(coverPath, "/thumb.webp") {
		t.Fatalf("unexpected imported book title=%q cover=%q", title, coverPath)
	}
	var author, tag string
	if err := env.db.QueryRow(`
		SELECT a.name, t.name
		FROM book_authors ba
		JOIN authors a ON a.id = ba.author_id
		JOIN book_tags bt ON bt.book_id = ba.book_id
		JOIN tags t ON t.id = bt.tag_id
		WHERE ba.book_id = ?
	`, bookID).Scan(&author, &tag); err != nil {
		t.Fatalf("imported book author and tag missing: %v", err)
	}
	if author != "Jane Doe" || tag != "Sci-Fi" {
		t.Fatalf("unexpected imported author=%q tag=%q", author, tag)
	}

	assertCatalog := func(wantPublisher, wantSeries string) {
		t.Helper()
		var publisher, series string
		var seriesIndex float64
		err := env.db.QueryRow(`
			SELECT p.name, s.name, b.series_index
			FROM books b
			JOIN publishers p ON p.id = b.publisher_id
			JOIN series s ON s.id = b.series_id
			WHERE b.id = ?
		`, bookID).Scan(&publisher, &series, &seriesIndex)
		if err != nil {
			t.Fatal(err)
		}
		if publisher != wantPublisher || series != wantSeries || seriesIndex != 2 {
			t.Fatalf("imported catalog = (%q, %q, %v), want (%q, %q, 2)", publisher, series, seriesIndex, wantPublisher, wantSeries)
		}
	}
	assertCatalog("Orbit", "Star Saga")

	for _, stmt := range []string{
		`ALTER TABLE publishers ADD COLUMN sort TEXT`,
		`ALTER TABLE series ADD COLUMN link TEXT`,
		`UPDATE publishers SET name = 'Orbit Updated', sort = 'Updated, Orbit' WHERE id = 7`,
		`UPDATE series SET name = 'Star Saga Updated', link = 'https://example.invalid/series' WHERE id = 12`,
		`UPDATE books SET title = 'The Calibre Novel Updated' WHERE id = 101`,
	} {
		if _, err := calDB.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	status, _ = env.doJSON(&owner, http.MethodPost, "/api/settings/admin/calibre", map[string]any{
		"action": "rescan",
	})
	if status != http.StatusOK {
		t.Fatalf("calibre rescan = %d", status)
	}
	_ = env.db.QueryRow(`SELECT title FROM books WHERE id = ?`, bookID).Scan(&title)
	if title != "The Calibre Novel Updated" {
		t.Fatalf("rescan did not update title: %q", title)
	}
	assertCatalog("Orbit Updated", "Star Saga Updated")
}

func TestAdminRoutesRejectNonAdmins(t *testing.T) {
	env := newAdminTestEnv(t)
	env.signUp("Owner", "owner-gate@example.invalid")
	reader := env.signUp("Reader", "reader-gate@example.invalid")

	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/settings/admin/health"},
		{http.MethodPost, "/api/settings/admin/metadata-sync"},
		{http.MethodPost, "/api/settings/admin/convert-epub"},
		{http.MethodPost, "/api/settings/admin/calibre"},
		{http.MethodGet, "/api/settings/admin/logs"},
		{http.MethodPut, "/api/settings/admin/logs/level"},
		{http.MethodGet, "/api/settings/admin/logs/download"},
	} {
		if status, body := env.doJSON(nil, route.method, route.path, nil); status != http.StatusUnauthorized || body["message"] != "Unauthorized" {
			t.Fatalf("unauth %s %s = (%d, %v), want 401 Unauthorized", route.method, route.path, status, body)
		}
		if status, body := env.doJSON(&reader, route.method, route.path, nil); status != http.StatusForbidden || body["message"] != "Administrator access required" {
			t.Fatalf("reader %s %s = (%d, %v), want 403 Administrator access required", route.method, route.path, status, body)
		}
	}

	// The cross-site check on the log level route runs before the session check.
	req, _ := http.NewRequest(http.MethodPut, env.srv.URL+"/api/settings/admin/logs/level", strings.NewReader(`{"level":"debug"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if resp.StatusCode != http.StatusForbidden || body["message"] != "Cross-site requests are not allowed." {
		t.Fatalf("unauth cross-site PUT logs/level = (%d, %v), want 403 cross-site", resp.StatusCode, body)
	}
}
