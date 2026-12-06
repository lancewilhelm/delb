package books_test

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/storage"
	"github.com/lancewilhelm/delb/internal/testfixture"
)

func TestBulkEPUBConversion(t *testing.T) {
	owner := newReadingEnv(t)
	reader := owner.newReader("Reader", "bulk-reader@example.invalid")
	editor := owner.newReader("Editor", "bulk-editor@example.invalid")
	const endpoint = "/api/books/convert-epub"
	post := func(actor *readingEnv, ids []string) books.BulkConversionResult {
		t.Helper()
		var response struct {
			Data books.BulkConversionResult `json:"data"`
		}
		actor.do(http.MethodPost, endpoint, map[string]any{"bookIds": ids}, &response)
		return response.Data
	}
	if resp, err := http.Post(owner.srv.URL+endpoint, "application/json", nil); err != nil {
		t.Fatal(err)
	} else {
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("guest status = %d, want 401", resp.StatusCode)
		}
	}
	if resp, _ := reader.requestJSON(http.MethodPost, endpoint, map[string]any{"bookIds": []string{"unknown"}}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("reader status = %d, want 403", resp.StatusCode)
	}
	for _, ids := range []any{nil, []string{}, []string{" "}, []any{"unknown", nil}, []int{5}} {
		if resp, _ := owner.requestJSON(http.MethodPost, endpoint, map[string]any{"bookIds": ids}); resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("selection %v status = %d, want 400", ids, resp.StatusCode)
		}
	}

	mobiOnly := owner.book("MOBI Book")
	bothFormats := owner.book("Book with both sources")
	hasEPUB := owner.book("Book with EPUB")
	noSource := owner.book("PDF only")
	queued := owner.book("Already queued")
	running := owner.book("Already running")
	hidden := owner.book("Hidden book")
	mobiBytes := testfixture.BuildMOBI6("Synthetic Source", "Synthetic Author", "<html><body><p>Example text.</p></body></html>", 0, nil)
	for _, id := range []string{mobiOnly, bothFormats, hasEPUB, queued, running, hidden} {
		owner.attachFile(id, "book.mobi", mobiBytes)
	}
	owner.attachFile(hasEPUB, "book.epub", buildMinimalTestEPUB(t, "Book with EPUB", "Author", false))
	owner.attachFile(noSource, "book.pdf", []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n"))

	// Stored formats are case-insensitive, including when choosing between sources.
	owner.attachFile(bothFormats, "book.azw3", testfixture.BuildAZW3("Synthetic AZW3", "Author", "Example text", nil))
	var azw3ID string
	if err := owner.db.QueryRow(`UPDATE book_files SET format = 'AZW3' WHERE book_id = ? AND format = 'azw3' RETURNING id`, bothFormats).Scan(&azw3ID); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`UPDATE users SET role = 'editor' WHERE email = 'bulk-editor@example.invalid'`,
		`INSERT INTO tags (id, name, created_at, updated_at) VALUES ('t-hidden', 'hidden', 0, 0)`,
		`INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		SELECT id, 't-hidden', 'block', 0 FROM users WHERE email = 'bulk-editor@example.invalid'`,
	} {
		if _, err := owner.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := owner.db.Exec(`INSERT INTO book_tags (book_id, tag_id) VALUES (?, 't-hidden')`, hidden); err != nil {
		t.Fatal(err)
	}
	for id, status := range map[string]string{queued: books.FileTaskStatusQueued, running: books.FileTaskStatusRunning} {
		if _, err := owner.db.Exec(`
			INSERT INTO book_file_tasks (id, book_id, kind, status, created_at, updated_at)
			VALUES (?, ?, 'convert_epub', ?, 0, 0)
		`, id, id, status); err != nil {
			t.Fatal(err)
		}
	}

	ids := []string{" " + mobiOnly, mobiOnly, bothFormats, hasEPUB, noSource, queued, running, hidden, "missing"}
	want := books.BulkConversionResult{
		Queued: 2, SkippedAlreadyHasEPUB: 1, SkippedNoSource: 1,
		SkippedAlreadyPending: 2, SkippedNotVisible: 2, Total: 8,
	}
	if got := post(editor, ids); got != want {
		t.Fatalf("first request = %+v, want %+v", got, want)
	}
	want.Queued = 0
	want.SkippedAlreadyPending = 4
	if got := post(editor, ids); got != want {
		t.Fatalf("repeat request = %+v, want %+v", got, want)
	}
	if got := owner.getFileTasks(hidden).Data.Tasks; len(got) != 0 {
		t.Fatalf("hidden book got tasks: %+v", got)
	}
	preferred := owner.getFileTasks(bothFormats).Data.LatestConversion
	if preferred == nil || preferred.SourceFileID == nil || *preferred.SourceFileID != azw3ID || preferred.ReplaceExisting {
		t.Fatalf("expected AZW3 conversion without replacement, got %+v", preferred)
	}

	// Attach an EPUB after queueing to prove the worker still protects it.
	lateEPUB := buildMinimalTestEPUB(t, "Added while queued", "Author", false)
	owner.attachFile(bothFormats, "late.epub", lateEPUB)
	if err := owner.booksSvc.ProcessPendingFileTasks(context.Background()); err != nil {
		t.Fatal(err)
	}
	latest := owner.getFileTasks(mobiOnly).Data.LatestConversion
	if latest == nil || latest.Status != books.FileTaskStatusSucceeded || latest.ReplaceExisting {
		t.Fatalf("MOBI conversion did not succeed: %+v", latest)
	}
	readFile := func(f testBookFile) []byte {
		t.Helper()
		absolute, err := storage.ResolveUnderLibrary(owner.lib, f.RelativePath)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(absolute)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	files := owner.listBookFiles(mobiOnly)
	if len(files) != 2 {
		t.Fatalf("expected a MOBI and an EPUB, got %+v", files)
	}
	for _, f := range files {
		switch f.Format {
		case "mobi":
			if !bytes.Equal(readFile(f), mobiBytes) {
				t.Fatal("bulk conversion changed the MOBI source")
			}
		case "epub":
			parsed, err := epub.ReadUpload(readFile(f), "", true)
			if err != nil || parsed.Metadata.Title != "MOBI Book" {
				t.Fatalf("conversion produced invalid EPUB or wrong metadata: %+v, %v", parsed, err)
			}
		default:
			t.Fatalf("unexpected file format %q", f.Format)
		}
	}
	if task := owner.getFileTasks(bothFormats).Data.LatestConversion; task.Status != books.FileTaskStatusFailed ||
		task.Error == nil || !strings.Contains(*task.Error, "already exists") {
		t.Fatalf("late EPUB should prevent replacement: %+v", task)
	}

	for _, f := range owner.listBookFiles(bothFormats) {
		if f.Format == "epub" && !bytes.Equal(readFile(f), lateEPUB) {
			t.Fatal("bulk conversion replaced the late EPUB")
		}
	}
	if got := post(owner, []string{mobiOnly, bothFormats}); got != (books.BulkConversionResult{SkippedAlreadyHasEPUB: 2, Total: 2}) {
		t.Fatalf("request after conversion = %+v", got)
	}
}
