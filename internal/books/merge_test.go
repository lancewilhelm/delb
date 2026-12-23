package books_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lancewilhelm/delb/internal/storage"
)

type mergeResponse struct {
	Data struct {
		PrimaryBookID       string   `json:"primaryBookId"`
		MergedBookIDs       []string `json:"mergedBookIds"`
		FilesAdded          int      `json:"filesAdded"`
		ReadingRecordsMoved int      `json:"readingRecordsMoved"`
	} `json:"data"`
}

func newMergeEnv(t *testing.T) *readingEnv {
	t.Helper()
	env := newBooksTestEnv(t, "merge.db", "book-merge-secret-0123456789abcdef012345")
	env.do(http.MethodPost, "/api/auth/sign-up/email", map[string]any{
		"name": "Catalog Owner", "email": "merge-owner@example.invalid", "password": "StrongPassword123!",
	}, nil)
	return env
}

func mergeBody(primary string, secondaries ...string) map[string]any {
	return map[string]any{"primaryBookId": primary, "secondaryBookIds": secondaries}
}

func mergeExec(t *testing.T, env *readingEnv, query string, args ...any) {
	t.Helper()
	if _, err := env.db.Exec(query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func mergeValue[T comparable](t *testing.T, env *readingEnv, want T, query string, args ...any) {
	t.Helper()
	var got T
	if err := env.db.QueryRow(query, args...).Scan(&got); err != nil {
		t.Fatalf("%s (%v): %v", query, args, err)
	}
	if got != want {
		t.Fatalf("%s (%v) = %v, want %v", query, args, got, want)
	}
}

func writeMergeAsset(t *testing.T, env *readingEnv, storedPath string, data []byte) string {
	t.Helper()
	target, err := storage.ResolveUnderLibrary(env.lib, storedPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return target
}

func seedMergeFile(t *testing.T, env *readingEnv, bookID, fileID, format, storedPath string, data []byte) string {
	t.Helper()
	target := writeMergeAsset(t, env, storedPath, data)
	mergeExec(t, env, `INSERT INTO book_files (id, book_id, format, relative_path, created_at) VALUES (?, ?, ?, ?, 1)`,
		fileID, bookID, format, storedPath)
	return target
}

func assertMergeDownload(t *testing.T, env *readingEnv, endpoint string, want []byte) {
	t.Helper()
	response, err := env.client.Get(env.srv.URL + endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	got, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusOK || !bytes.Equal(got, want) {
		t.Fatalf("GET %s: status %d, %d bytes (want %d), read error %v", endpoint, response.StatusCode, len(got), len(want), err)
	}
}

func TestMergeThreeBooksKeepsPrimaryAndAddsCatalogAndAssets(t *testing.T) {
	env := newMergeEnv(t)
	primary := env.book("Original title")
	secondary := env.book("Duplicate A")
	third := env.book("Duplicate B")

	epub := buildMinimalTestEPUB(t, "Original title", "Author", false)
	pdf := []byte("%PDF-1.5\nFirst duplicate PDF")
	mobi := []byte("Duplicate B MOBI")
	seedMergeFile(t, env, primary, "original-epub", "epub", "library/kept/book.epub", epub)
	seedMergeFile(t, env, secondary, "duplicate-epub", "EPUB", "library/copy-a/book.epub", []byte("duplicate EPUB"))
	seedMergeFile(t, env, secondary, "duplicate-pdf", "PDF", "library/copy-a/book.pdf", pdf)
	seedMergeFile(t, env, third, "other-pdf", "pdf", "library/copy-b/other.pdf", []byte("later PDF"))
	seedMergeFile(t, env, third, "new-mobi", "mobi", "library/copy-b/book.mobi", mobi)
	cover := mustTinyPNG(t)
	thumb := []byte("cover thumbnail")
	writeMergeAsset(t, env, "library/copy-a/cover.png", cover)
	writeMergeAsset(t, env, "library/copy-a/thumb.webp", thumb)
	mergeExec(t, env, `UPDATE books SET cover_image_path = 'library/copy-a/thumb.webp' WHERE id = ?`, secondary)

	for _, filename := range []string{"spine.webp", "spine.source.png", "mini-spine.webp", "mini-spine.source.png"} {
		writeMergeAsset(t, env, "library/copy-a/"+filename, []byte(filename))
	}
	mergeExec(t, env, `
		INSERT INTO book_spines (book_id, original_base64, original_type, image_base64, edits, revision, image_path, original_path)
		VALUES (?, '', 'image/png', '', '{}', 'spine-revision', 'library/copy-a/spine.webp', 'library/copy-a/spine.source.png')
	`, secondary)
	mergeExec(t, env, `
		INSERT INTO book_mini_covers (book_id, spine_image_path, spine_source_path, spine_original_type, spine_revision, updated_at)
		VALUES (?, 'library/copy-a/mini-spine.webp', 'library/copy-a/mini-spine.source.png', 'image/png', 'mini-revision', 1)
	`, secondary)
	mergeExec(t, env, `DELETE FROM book_shelf_dimensions WHERE book_id = ?`, primary)
	mergeExec(t, env, `UPDATE book_shelf_dimensions SET width = 41, manual_width = 1 WHERE book_id = ?`, secondary)

	mergeExec(t, env, `INSERT INTO publishers (id, name, created_at, updated_at) VALUES ('press', 'Example Press', 1, 1)`)
	mergeExec(t, env, `INSERT INTO series (id, name, created_at, updated_at) VALUES ('series', 'Example Series', 1, 1), ('other-series', 'Another Series', 1, 1)`)
	mergeExec(t, env, `UPDATE books SET description = 'Original description', language = '' WHERE id = ?`, primary)
	mergeExec(t, env, `
		UPDATE books SET description = 'Duplicate description', language = 'fr',
			publisher_id = 'press', published = '2024-02-01', published_at = 1706745600,
			pages = 320, series_id = 'series', series_index = 2, calibre_book_id = 42, has_physical_copy = 1
		WHERE id = ?
	`, secondary)
	mergeExec(t, env, `UPDATE books SET language = 'de', series_id = 'other-series', series_index = 3, calibre_book_id = 43, has_audiobook_copy = 1 WHERE id = ?`, third)
	mergeExec(t, env, `INSERT INTO authors (id, name, created_at, updated_at) VALUES ('coauthor', 'Coauthor', 1, 1), ('last-author', 'Last Author', 1, 1)`)
	mergeExec(t, env, `UPDATE book_authors SET position = 5 WHERE book_id = ?`, primary)
	mergeExec(t, env, `INSERT INTO book_authors (book_id, author_id, position) VALUES (?, 'coauthor', 2), (?, 'last-author', 0)`, secondary, third)
	mergeExec(t, env, `INSERT INTO tags (id, name, created_at, updated_at) VALUES ('tag-a', 'Tag A', 1, 1), ('tag-b', 'Tag B', 1, 1)`)
	mergeExec(t, env, `INSERT INTO genres (id, name, created_at, updated_at) VALUES ('genre-a', 'Genre A', 1, 1), ('genre-b', 'Genre B', 1, 1)`)
	mergeExec(t, env, `INSERT INTO book_tags (book_id, tag_id) VALUES (?, 'tag-a'), (?, 'tag-a'), (?, 'tag-b')`, primary, secondary, third)
	mergeExec(t, env, `INSERT INTO book_genres (book_id, genre_id) VALUES (?, 'genre-a'), (?, 'genre-b')`, primary, secondary)
	mergeExec(t, env, `
		INSERT INTO book_identifiers (book_id, type, value)
		VALUES (?, 'isbn', 'kept-isbn'), (?, 'isbn', 'duplicate-isbn'), (?, 'goodreads', '123')
	`, primary, secondary, third)

	var response mergeResponse
	env.do(http.MethodPost, "/api/books/merge", mergeBody(primary, secondary, third, secondary), &response)
	if result := response.Data; result.PrimaryBookID != primary || !slices.Equal(result.MergedBookIDs, []string{secondary, third}) ||
		result.FilesAdded != 2 || result.ReadingRecordsMoved != 0 {
		t.Fatalf("merge result = %+v", result)
	}

	mergeValue(t, env, "Original title", `SELECT title FROM books WHERE id = ?`, primary)
	mergeValue(t, env, "Original description", `SELECT description FROM books WHERE id = ?`, primary)
	mergeValue(t, env, "fr", `SELECT language FROM books WHERE id = ?`, primary)
	mergeValue(t, env, "press", `SELECT publisher_id FROM books WHERE id = ?`, primary)
	mergeValue(t, env, "2024-02-01", `SELECT published FROM books WHERE id = ?`, primary)
	mergeValue(t, env, 1706745600, `SELECT published_at FROM books WHERE id = ?`, primary)
	mergeValue(t, env, 320, `SELECT pages FROM books WHERE id = ?`, primary)
	mergeValue(t, env, "series", `SELECT series_id FROM books WHERE id = ?`, primary)
	mergeValue(t, env, 2.0, `SELECT series_index FROM books WHERE id = ?`, primary)
	mergeValue(t, env, 42, `SELECT calibre_book_id FROM books WHERE id = ?`, primary)
	mergeValue(t, env, 1, `SELECT has_physical_copy AND has_audiobook_copy FROM books WHERE id = ?`, primary)
	mergeValue(t, env, "Author:5,Coauthor:6,Last Author:7", `
		SELECT group_concat(a.name || ':' || ba.position ORDER BY ba.position)
		FROM book_authors ba JOIN authors a ON a.id = ba.author_id WHERE ba.book_id = ?
	`, primary)
	mergeValue(t, env, "tag-a,tag-b", `SELECT group_concat(tag_id ORDER BY tag_id) FROM book_tags WHERE book_id = ?`, primary)
	mergeValue(t, env, "genre-a,genre-b", `SELECT group_concat(genre_id ORDER BY genre_id) FROM book_genres WHERE book_id = ?`, primary)
	mergeValue(t, env, "goodreads:123,isbn:kept-isbn", `SELECT group_concat(type || ':' || value ORDER BY type) FROM book_identifiers WHERE book_id = ?`, primary)
	mergeValue(t, env, 41, `SELECT width FROM book_shelf_dimensions WHERE book_id = ? AND manual_width = 1`, primary)
	mergeValue(t, env, 0, `SELECT COUNT(*) FROM books WHERE id IN (?, ?)`, secondary, third)
	mergeValue(t, env, "original-epub", `SELECT id FROM book_files WHERE book_id = ? AND format = 'epub'`, primary)
	mergeValue(t, env, 2, `SELECT COUNT(*) FROM book_files WHERE book_id = ? AND relative_path LIKE 'library/kept/%' AND format IN ('pdf', 'mobi')`, primary)
	mergeValue(t, env, 1, `SELECT COUNT(*) FROM book_file_tasks WHERE book_id = ? AND kind = 'sync_metadata' AND status = 'queued'`, primary)
	mergeValue(t, env, 0, `SELECT COUNT(*) FROM storage_operations`)

	bookURL := "/api/books/" + primary
	assertMergeDownload(t, env, bookURL+"/download?format=epub", epub)
	assertMergeDownload(t, env, bookURL+"/download?format=pdf", pdf)
	assertMergeDownload(t, env, bookURL+"/download?format=mobi", mobi)
	assertMergeDownload(t, env, bookURL+"/cover?variant=thumb", thumb)
	assertMergeDownload(t, env, bookURL+"/cover?variant=source", cover)
	for _, artwork := range []struct {
		query string
		want  string
	}{
		{`SELECT image_path FROM book_spines WHERE book_id = ? AND revision = 'spine-revision'`, "spine.webp"},
		{`SELECT original_path FROM book_spines WHERE book_id = ?`, "spine.source.png"},
		{`SELECT spine_image_path FROM book_mini_covers WHERE book_id = ? AND spine_revision = 'mini-revision'`, "mini-spine.webp"},
		{`SELECT spine_source_path FROM book_mini_covers WHERE book_id = ?`, "mini-spine.source.png"},
	} {
		var stored string
		if err := env.db.QueryRow(artwork.query, primary).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(stored, "library/kept/") {
			t.Fatalf("artwork path = %q", stored)
		}
		got, err := os.ReadFile(filepath.Join(env.lib, strings.TrimPrefix(stored, "library/")))
		if err != nil || string(got) != artwork.want {
			t.Fatalf("artwork %s = %q, error %v", stored, got, err)
		}
	}
	for _, dir := range []string{"copy-a", "copy-b"} {
		if _, err := os.Stat(filepath.Join(env.lib, dir)); !os.IsNotExist(err) {
			t.Fatalf("secondary directory %s still exists or could not be checked: %v", dir, err)
		}
	}
}

func TestMergeTwoBooksKeepsEveryReadersHistory(t *testing.T) {
	env := newMergeEnv(t)
	env.newReader("Reader A", "reader-a@example.invalid")
	env.newReader("Reader B", "reader-b@example.invalid")
	primary, secondary := env.book("Primary"), env.book("Duplicate")
	var readerA, readerB string
	for email, pointer := range map[string]*string{
		"reader-a@example.invalid": &readerA, "reader-b@example.invalid": &readerB,
	} {
		if err := env.db.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(pointer); err != nil {
			t.Fatal(err)
		}
	}

	var records = []struct {
		table, columns, valueColumns string
		primaryValue, duplicateValue any
	}{
		{"user_book_status", "status, updated_at", "?, 1", "reading", "finished"},
		{"book_ratings", "rating, updated_at", "?, 1", 8, 5},
		{"user_book_reviews", "text, created_at, updated_at", "?, 1, 1", "Primary review", "Secondary review"},
		{"user_book_reading_position", "location, progress, updated_at", "?, 0.25, 1", "primary-location", "secondary-location"},
		{"user_book_preferences", "progress_sync_enabled, updated_at", "?, 1", 1, 0},
		{"user_book_rationale", "text", "?", "Primary rationale", "Secondary rationale"},
	}
	for _, row := range records {
		query := `INSERT INTO ` + row.table + ` (user_id, book_id, ` + row.columns + `) VALUES (?, ?, ` + row.valueColumns + `)`
		mergeExec(t, env, query, readerA, primary, row.primaryValue)
		mergeExec(t, env, query, readerA, secondary, row.duplicateValue)
		mergeExec(t, env, query, readerB, secondary, row.duplicateValue)
	}

	for _, fixture := range []struct{ label, reader, book string }{
		{"a-primary", readerA, primary}, {"a-secondary", readerA, secondary}, {"b-secondary", readerB, secondary},
	} {
		mergeExec(t, env, `INSERT INTO book_notes (id, user_id, book_id, text, created_at, updated_at) VALUES (?, ?, ?, ?, 1, 1)`,
			fixture.label, fixture.reader, fixture.book, fixture.label)
		mergeExec(t, env, `INSERT INTO book_quotes (id, user_id, book_id, text, location, created_at, updated_at) VALUES (?, ?, ?, ?, 'quote-location', 2, 2)`,
			fixture.label, fixture.reader, fixture.book, fixture.label)
		mergeExec(t, env, `INSERT INTO book_bookmarks (id, user_id, book_id, location, progress, created_at) VALUES (?, ?, ?, 'pdf:2', 20, 2)`,
			fixture.label, fixture.reader, fixture.book)
		mergeExec(t, env, `INSERT INTO user_book_progress_log (id, user_id, book_id, progress_percent, source, occurred_at, created_at) VALUES (?, ?, ?, 25, 'manual', 3, 3)`,
			fixture.label, fixture.reader, fixture.book)
	}
	mergeExec(t, env, `INSERT INTO personal_shelves (id, owner_id, name, created_at) VALUES ('shelf-a', ?, 'Shelf A', 1), ('shelf-b', ?, 'Shelf B', 1)`, readerA, readerB)
	mergeExec(t, env, `
		INSERT INTO personal_shelf_books (shelf_id, book_id, placement, added_at)
		VALUES ('shelf-a', ?, 'a-primary', 1), ('shelf-a', ?, 'a-secondary', 2), ('shelf-b', ?, 'b-secondary', 3)
	`, primary, secondary, secondary)
	mergeExec(t, env, `
		INSERT INTO book_share_links (id, token_hash, book_id, created_by_user_id, created_at, expires_at)
		VALUES ('share', 'token-hash', ?, ?, 1, 2000000000)
	`, secondary, readerB)
	for _, id := range []string{readerA, readerB} {
		mergeExec(t, env, `
			INSERT INTO kosync_progress (user_id, document, book_id, progress, percentage, updated_at)
			VALUES (?, '00000000000000000000000000000000', ?, '15', 0.25, 3)
		`, id, secondary)
	}

	var response mergeResponse
	env.do(http.MethodPost, "/api/books/merge", mergeBody(primary, secondary), &response)
	if response.Data.ReadingRecordsMoved != 17 || response.Data.FilesAdded != 0 {
		t.Fatalf("merge result = %+v", response.Data)
	}
	for _, row := range records {
		column, _, _ := strings.Cut(row.columns, ",")
		query := `SELECT ` + column + ` FROM ` + row.table + ` WHERE user_id = ? AND book_id = ?`
		if primaryValue, ok := row.primaryValue.(int); ok {
			mergeValue(t, env, primaryValue, query, readerA, primary)
			mergeValue(t, env, row.duplicateValue.(int), query, readerB, primary)
		} else {
			mergeValue(t, env, row.primaryValue.(string), query, readerA, primary)
			mergeValue(t, env, row.duplicateValue.(string), query, readerB, primary)
		}
	}
	for _, table := range []string{"book_notes", "book_quotes", "book_bookmarks", "user_book_progress_log"} {
		query := `SELECT group_concat(id ORDER BY id) FROM ` + table + ` WHERE user_id = ? AND book_id = ?`
		mergeValue(t, env, "a-primary,a-secondary", query, readerA, primary)
		mergeValue(t, env, "b-secondary", query, readerB, primary)
	}
	mergeValue(t, env, "shelf-a:a-primary,shelf-b:b-secondary", `
		SELECT group_concat(shelf_id || ':' || placement ORDER BY shelf_id) FROM personal_shelf_books WHERE book_id = ?
	`, primary)
	mergeValue(t, env, primary, `SELECT book_id FROM book_share_links WHERE id = 'share' AND created_by_user_id = ?`, readerB)
	mergeValue(t, env, 2, `SELECT COUNT(*) FROM kosync_progress WHERE book_id = ? AND progress = '15'`, primary)
	mergeValue(t, env, 0, `SELECT COUNT(*) FROM books WHERE id = ?`, secondary)
	mergeValue(t, env, 0, `SELECT COUNT(*) FROM book_file_tasks`)
}

func TestMergeBooksChecksRolesVisibilityAndCSRF(t *testing.T) {
	env := newMergeEnv(t)
	primary, secondary, hidden := env.book("Primary"), env.book("Duplicate"), env.book("Hidden")
	reader := env.newReader("Reader", "merge-reader@example.invalid")
	body := mergeBody(primary, secondary)
	if code := reader.jsonStatus(http.MethodPost, "/api/books/merge", body); code != http.StatusForbidden {
		t.Fatalf("reader got %d, want 403", code)
	}
	mergeExec(t, env, `UPDATE users SET role = 'editor' WHERE email = 'merge-reader@example.invalid'`)
	mergeExec(t, env, `INSERT INTO tags (id, name, created_at, updated_at) VALUES ('hidden', 'Hidden', 1, 1)`)
	mergeExec(t, env, `INSERT INTO book_tags (book_id, tag_id) VALUES (?, 'hidden')`, hidden)
	mergeExec(t, env, `INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at) SELECT id, 'hidden', 'block', 1 FROM users WHERE email = 'merge-reader@example.invalid'`)

	for _, tc := range []struct {
		name string
		body map[string]any
		want int
	}{
		{"hidden primary", mergeBody(hidden, primary), http.StatusNotFound},
		{"hidden after visible secondary", mergeBody(primary, secondary, hidden), http.StatusNotFound},
		{"missing secondary", mergeBody(primary, "unknown"), http.StatusNotFound},
		{"self merge", mergeBody(primary, primary), http.StatusBadRequest},
		{"empty primary", mergeBody("", primary), http.StatusBadRequest},
		{"empty secondary", mergeBody(primary, ""), http.StatusBadRequest},
		{"empty list", mergeBody(primary), http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if code := reader.jsonStatus(http.MethodPost, "/api/books/merge", tc.body); code != tc.want {
				t.Fatalf("merge got %d, want %d", code, tc.want)
			}
		})
	}

	req, err := http.NewRequest(http.MethodPost, env.srv.URL+"/api/books/merge",
		strings.NewReader(`{"primaryBookId":"`+primary+`","secondaryBookIds":["`+secondary+`"]}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := env.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("merge without Origin or Referer = %d, want 403", response.StatusCode)
	}
	mergeValue(t, env, 3, `SELECT COUNT(*) FROM books`)

	reader.do(http.MethodPost, "/api/books/merge", body, nil)
	mergeValue(t, env, 0, `SELECT COUNT(*) FROM books WHERE id = ?`, secondary)
}

func TestMergeBooksPreservesSharedStorageAndRollsBackOnFailure(t *testing.T) {
	env := newMergeEnv(t)
	primary, secondary, third := env.book("Primary"), env.book("Duplicate A"), env.book("Duplicate B")
	unrelated := env.book("Independent book")
	pdf := []byte("%PDF-1.5\nShared bytes")
	source := seedMergeFile(t, env, secondary, "secondary-pdf", "pdf", "library/shared/book.pdf", pdf)
	mergeExec(t, env, `
		INSERT INTO book_files (id, book_id, format, relative_path, created_at)
		VALUES ('independent-pdf', ?, 'pdf', 'shared/book.pdf', 1)
	`, unrelated)
	mobi := []byte("MOBI bytes")
	seedMergeFile(t, env, third, "secondary-mobi", "mobi", "library/unique/book.mobi", mobi)
	mergeExec(t, env, `CREATE TRIGGER test_refuse_book_delete BEFORE DELETE ON books WHEN OLD.title = 'Duplicate B' BEGIN SELECT RAISE(ABORT, 'fixture failure'); END`)

	body := mergeBody(primary, secondary, third)
	if code := env.jsonStatus(http.MethodPost, "/api/books/merge", body); code != http.StatusInternalServerError {
		t.Fatalf("merge with a failed write got %d, want 500", code)
	}
	mergeValue(t, env, 4, `SELECT COUNT(*) FROM books`)
	mergeValue(t, env, 0, `SELECT COUNT(*) FROM book_files WHERE book_id = ?`, primary)
	mergeValue(t, env, 0, `SELECT COUNT(*) FROM storage_operations`)
	assertMergeDownload(t, env, "/api/books/"+third+"/download?format=mobi", mobi)
	if journals, err := filepath.Glob(filepath.Join(env.lib, ".delb-delete-*")); err != nil || len(journals) != 0 {
		t.Fatalf("unexpected delete journals after rollback: %v (error %v)", journals, err)
	}
	if journals, err := filepath.Glob(filepath.Join(env.lib, "*", "*", ".cover-update-*")); err != nil || len(journals) != 0 {
		t.Fatalf("unexpected asset journals after rollback: %v (error %v)", journals, err)
	}

	mergeExec(t, env, `DROP TRIGGER test_refuse_book_delete`)
	env.do(http.MethodPost, "/api/books/merge", body, nil)
	if contents, err := os.ReadFile(source); err != nil || !bytes.Equal(contents, pdf) {
		t.Fatalf("shared source changed or disappeared: %s, error %v", contents, err)
	}
	assertMergeDownload(t, env, "/api/books/"+unrelated+"/download?format=pdf", pdf)
	assertMergeDownload(t, env, "/api/books/"+primary+"/download?format=pdf", pdf)
}

func TestOverlappingBookMergesFinishInLockOrder(t *testing.T) {
	env := newMergeEnv(t)
	first, second := env.book("First"), env.book("Second")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	type outcome struct {
		code int
		err  error
	}
	start := make(chan struct{})
	results := make(chan outcome, 2)
	for _, body := range []map[string]any{mergeBody(first, second), mergeBody(second, first)} {
		go func() {
			<-start
			raw, _ := json.Marshal(body)
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, env.srv.URL+"/api/books/merge", bytes.NewReader(raw))
			if err != nil {
				results <- outcome{err: err}
				return
			}
			req.Header.Set("Origin", env.srv.URL)
			req.Header.Set("Content-Type", "application/json")
			resp, err := env.client.Do(req)
			if err != nil {
				results <- outcome{err: err}
				return
			}
			_ = resp.Body.Close()
			results <- outcome{code: resp.StatusCode}
		}()
	}
	close(start)
	var codes []int
	for range 2 {
		got := <-results
		if got.err != nil {
			t.Fatal(got.err)
		}
		codes = append(codes, got.code)
	}
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusNotFound}) {
		t.Fatalf("competing merges returned %v, want 200 and 404", codes)
	}
	mergeValue(t, env, 1, `SELECT COUNT(*) FROM books`)
}

func TestMergeReusesCoverAlreadyInPrimaryDirectory(t *testing.T) {
	env := newMergeEnv(t)
	primary, secondary := env.book("Primary"), env.book("Duplicate")
	seedMergeFile(t, env, primary, "primary-pdf", "pdf", "library/shared/book.pdf", []byte("PDF"))
	cover, thumb := mustTinyPNG(t), []byte("cover thumbnail")
	writeMergeAsset(t, env, "library/shared/cover.png", cover)
	writeMergeAsset(t, env, "library/shared/thumb.webp", thumb)
	mergeExec(t, env, `UPDATE books SET cover_image_path = 'shared/./thumb.webp' WHERE id = ?`, secondary)

	env.do(http.MethodPost, "/api/books/merge", mergeBody(primary, secondary), nil)
	assertMergeDownload(t, env, "/api/books/"+primary+"/cover?variant=source", cover)
	assertMergeDownload(t, env, "/api/books/"+primary+"/cover?variant=thumb", thumb)
}
