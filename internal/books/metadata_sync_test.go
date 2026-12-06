package books_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/mobi"
	"github.com/lancewilhelm/delb/internal/pdf"
	"github.com/lancewilhelm/delb/internal/storage"
	"github.com/lancewilhelm/delb/internal/testfixture"
)

func buildMinimalTestEPUB(t *testing.T, title, author string, signed bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	mw, _ := zw.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	_, _ = mw.Write([]byte("application/epub+zip"))

	cw, _ := zw.Create("META-INF/container.xml")
	_, _ = cw.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`))

	if signed {
		sw, _ := zw.Create("META-INF/signatures.xml")
		_, _ = sw.Write([]byte(`<signatures/>`))
	}

	opf, _ := zw.Create("OEBPS/content.opf")
	_, _ = opf.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="uid">urn:uuid:11111111-2222-4333-8444-555555555555</dc:identifier>
    <dc:title>` + title + `</dc:title>
    <dc:creator>` + author + `</dc:creator>
    <dc:language>en</dc:language>
    <meta property="dcterms:modified">2025-01-01T00:00:00Z</meta>
  </metadata>
  <manifest>
    <item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="ch1"/>
  </spine>
</package>`))

	ch, _ := zw.Create("OEBPS/ch1.xhtml")
	_, _ = ch.Write([]byte(`<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Ch1</title></head><body><p>Body</p></body></html>`))

	if err := zw.Close(); err != nil {
		t.Fatalf("close epub zip: %v", err)
	}
	return buf.Bytes()
}

func getMetadataSyncStatus(t *testing.T, env *readingEnv, bookID string) books.BookMetadataSyncStatus {
	t.Helper()
	resp, raw := env.requestJSON(http.MethodGet, "/api/books/"+bookID+"/metadata-sync", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET metadata-sync status = %d (%s)", resp.StatusCode, raw)
	}
	var payload struct {
		Success bool                         `json:"success"`
		Data    books.BookMetadataSyncStatus `json:"data"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("decode metadata-sync: %v (%s)", err, raw)
	}
	return payload.Data
}

func TestMetadataSyncAutoOnCatalogSaveAndPreservesReadingPosition(t *testing.T) {
	owner := newReadingEnv(t)
	reader := owner.newReader("Reader", "reader-sync@example.invalid")

	bookID := owner.book("Original Title")
	epubBytes := buildMinimalTestEPUB(t, "Original Title", "Test Author", false)
	owner.attachFile(bookID, "book.epub", epubBytes)

	// Seed reading positions for both users (ADR 0003: metadata-only sync must preserve them).
	owner.setReadingPosition(bookID, "epubcfi(/6/2!/4/2/1:4)", 15)
	reader.setReadingPosition(bookID, "epubcfi(/6/2!/4/2/1:12)", 45)

	// Edit catalog metadata via PUT /api/books/{id}.
	resp, raw := owner.requestJSON(http.MethodPut, "/api/books/"+bookID, map[string]any{
		"title":         "Updated Catalog Title",
		"authors":       []string{"Ada Lovelace", "Grace Hopper"},
		"description":   "<p>Updated <em>HTML</em> description &amp; details.</p>",
		"publisherName": "Delb Press",
		"published":     "2026-04-10",
		"language":      "en-US",
		"genres":        []string{"History"},
		"tags":          []string{"Computing", "history"},
		"seriesName":    "Pioneers",
		"seriesIndex":   2,
		"identifiers":   "isbn13: 978-0-14-312774-1",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api/books/%s status = %d (%s)", bookID, resp.StatusCode, raw)
	}

	// Before background task runs, status should report pending with a queued sync_metadata task.
	before := getMetadataSyncStatus(t, owner, bookID)
	if before.OverallStatus != books.MetadataSyncStatusPending {
		t.Fatalf("overallStatus before run = %q, want %q", before.OverallStatus, books.MetadataSyncStatusPending)
	}
	if before.LatestTask == nil || before.LatestTask.Kind != books.FileTaskKindSyncMetadata || before.LatestTask.Status != books.FileTaskStatusQueued {
		t.Fatalf("unexpected latestTask before run: %+v", before.LatestTask)
	}

	// Run pending tasks.
	if err := owner.booksSvc.ProcessPendingFileTasks(context.Background()); err != nil {
		t.Fatalf("ProcessPendingFileTasks: %v", err)
	}

	// After processing, status must be in_sync with 0 diffs.
	after := getMetadataSyncStatus(t, owner, bookID)
	if after.OverallStatus != books.MetadataSyncStatusInSync {
		t.Fatalf("overallStatus after run = %q, want %q (files=%+v, task=%+v)", after.OverallStatus, books.MetadataSyncStatusInSync, after.Files, after.LatestTask)
	}
	if after.LatestTask == nil || after.LatestTask.Status != books.FileTaskStatusSucceeded {
		t.Fatalf("unexpected latestTask after run: %+v", after.LatestTask)
	}

	// Verify EPUB bytes on disk contain the updated metadata.
	files := owner.listBookFiles(bookID)
	absEPUB, err := storage.ResolveUnderLibrary(owner.lib, files[0].RelativePath)
	if err != nil {
		t.Fatalf("resolve epub: %v", err)
	}
	diskBytes, err := os.ReadFile(absEPUB)
	if err != nil {
		t.Fatalf("read synced epub: %v", err)
	}
	inspected, err := epub.InspectMetadata(diskBytes, nil)
	if err != nil {
		t.Fatalf("InspectMetadata on disk: %v", err)
	}
	if inspected.Title != "Updated Catalog Title" ||
		len(inspected.Authors) != 2 || inspected.Authors[0] != "Ada Lovelace" || inspected.Authors[1] != "Grace Hopper" ||
		inspected.Publisher != "Delb Press" ||
		inspected.Published != "2026-04-10" ||
		inspected.Language != "en-US" ||
		inspected.SeriesName != "Pioneers" || inspected.SeriesIndex == nil || *inspected.SeriesIndex != 2 ||
		inspected.ISBN != "9780143127741" {
		t.Fatalf("unexpected inspected EPUB metadata: %+v", inspected)
	}

	// ADR 0003: Exact reading positions MUST remain intact for all readers.
	if pos := owner.getReadingPosition(bookID); pos == nil || *pos != "epubcfi(/6/2!/4/2/1:4)" {
		t.Fatalf("owner reading position was altered: %v", pos)
	}
	if pos := reader.getReadingPosition(bookID); pos == nil || *pos != "epubcfi(/6/2!/4/2/1:12)" {
		t.Fatalf("reader reading position was altered: %v", pos)
	}
}

func TestMetadataSyncFailureOnSignedEPUBDoesNotBlockCatalogSave(t *testing.T) {
	owner := newReadingEnv(t)
	bookID := owner.book("Signed Original")
	signedEPUB := buildMinimalTestEPUB(t, "Signed Original", "Test Author", true)
	owner.attachFile(bookID, "signed.epub", signedEPUB)

	// ADR 0002: Catalog save must succeed independently of EPUB file updates.
	resp, raw := owner.requestJSON(http.MethodPut, "/api/books/"+bookID, map[string]any{
		"title": "Signed Updated Title",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api/books/%s status = %d (%s)", bookID, resp.StatusCode, raw)
	}

	if err := owner.booksSvc.ProcessPendingFileTasks(context.Background()); err != nil {
		t.Fatalf("ProcessPendingFileTasks: %v", err)
	}

	// Catalog title stayed updated.
	var dbTitle string
	if err := owner.db.QueryRow(`SELECT title FROM books WHERE id = ?`, bookID).Scan(&dbTitle); err != nil || dbTitle != "Signed Updated Title" {
		t.Fatalf("catalog title = %q (%v), want Signed Updated Title", dbTitle, err)
	}

	// Metadata sync status reports failed with the signed EPUB error and preserves diffs.
	status := getMetadataSyncStatus(t, owner, bookID)
	if status.OverallStatus != books.MetadataSyncStatusFailed {
		t.Fatalf("overallStatus = %q, want failed", status.OverallStatus)
	}
	if status.LatestTask == nil || status.LatestTask.Status != books.FileTaskStatusFailed || status.LatestTask.Error == nil {
		t.Fatalf("expected failed task with error, got %+v", status.LatestTask)
	}
	wantErr := "Signed EPUBs cannot be modified without invalidating their signatures."
	if *status.LatestTask.Error != wantErr {
		t.Fatalf("task error = %q, want %q", *status.LatestTask.Error, wantErr)
	}
	if len(status.Files) != 1 || status.Files[0].Status != books.FileMetadataStatusOutOfSync || len(status.Files[0].Diffs) == 0 {
		t.Fatalf("expected out_of_sync diff on signed epub, got %+v", status.Files)
	}
}

func TestMetadataSyncUpdatesAllFormatsAndReportsNoFiles(t *testing.T) {
	owner := newReadingEnv(t)

	// 1. No files
	noFilesID := owner.book("Reference Only")
	noFilesStatus := getMetadataSyncStatus(t, owner, noFilesID)
	if noFilesStatus.OverallStatus != books.MetadataSyncStatusNoFiles {
		t.Fatalf("no files overallStatus = %q, want no_files", noFilesStatus.OverallStatus)
	}

	staleTitles := map[string]string{
		"epub": "Stale EPUB Title",
		"pdf":  "Stale PDF Title",
		"mobi": "Stale MOBI Title",
		"azw3": "Stale AZW3 Title",
	}
	mixedID := owner.book("Catalog Title")
	owner.attachFile(mixedID, "book.epub", buildMinimalTestEPUB(t, staleTitles["epub"], "Test Author", false))
	owner.attachFile(mixedID, "book.pdf", testfixture.ClassicPDF("/Title (Stale PDF Title)", "", ""))
	owner.attachFile(mixedID, "book.mobi", testfixture.BuildMOBI6(staleTitles["mobi"], "Test Author", "<html><body><p>Hi</p></body></html>", 0, nil))
	owner.attachFile(mixedID, "book.azw3", testfixture.BuildAZW3(staleTitles["azw3"], "Test Author", "Hi", nil))

	mixedStatus := getMetadataSyncStatus(t, owner, mixedID)
	if mixedStatus.OverallStatus != books.MetadataSyncStatusOutOfSync {
		t.Fatalf("mixed overallStatus = %q, want out_of_sync", mixedStatus.OverallStatus)
	}
	if len(mixedStatus.Files) != len(staleTitles) {
		t.Fatalf("inspection returned %d files, want %d", len(mixedStatus.Files), len(staleTitles))
	}
	for _, file := range mixedStatus.Files {
		if file.Status != books.FileMetadataStatusOutOfSync || len(file.Diffs) == 0 ||
			file.Diffs[0].Field != "title" || file.Diffs[0].Embedded != staleTitles[file.Format] {
			t.Fatalf("unexpected stale file status: %+v", file)
		}
	}

	res, _ := owner.doJSON(http.MethodPost, "/api/books/"+mixedID+"/metadata-sync", nil)
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("manual sync = %d, want 202", res.StatusCode)
	}
	if err := owner.booksSvc.ProcessPendingFileTasks(context.Background()); err != nil {
		t.Fatal(err)
	}
	synced := getMetadataSyncStatus(t, owner, mixedID)
	if synced.OverallStatus != books.MetadataSyncStatusInSync || synced.LatestTask == nil ||
		synced.LatestTask.Status != books.FileTaskStatusSucceeded || len(synced.Files) != len(staleTitles) {
		t.Fatalf("unexpected sync status: %+v", synced)
	}
	for _, file := range synced.Files {
		if file.Status != books.FileMetadataStatusInSync || len(file.Diffs) != 0 {
			t.Errorf("unexpected synced file status: %+v", file)
		}
	}
}

func TestProtectedMOBIMetadataSyncKeepsFileBytes(t *testing.T) {
	owner := newReadingEnv(t)
	bookID := owner.book("Protected book")
	original := testfixture.BuildMOBI6("Old title", "Test Author", "<html><body><p>Hi</p></body></html>", 2, nil)
	owner.attachFile(bookID, "book.mobi", original)
	before := getMetadataSyncStatus(t, owner, bookID)
	if len(before.Files) != 1 || before.Files[0].Status != books.FileMetadataStatusUnreadable ||
		before.Files[0].Message != mobi.MetadataDRMError {
		t.Fatalf("unexpected protected file status: %+v", before.Files)
	}

	res, _ := owner.doJSON(http.MethodPost, "/api/books/"+bookID+"/metadata-sync", nil)
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("manual sync = %d, want 202", res.StatusCode)
	}
	if err := owner.booksSvc.ProcessPendingFileTasks(context.Background()); err != nil {
		t.Fatal(err)
	}
	after := getMetadataSyncStatus(t, owner, bookID)
	if after.OverallStatus != books.MetadataSyncStatusFailed || after.LatestTask == nil ||
		after.LatestTask.Error == nil || *after.LatestTask.Error != mobi.MetadataDRMError {
		t.Fatalf("unexpected task result: %+v", after.LatestTask)
	}
	path, err := storage.ResolveUnderLibrary(owner.lib, before.Files[0].RelativePath)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatalf("protected bytes changed or could not be read: %v", err)
	}
}

func TestPDFMetadataSyncPreservesFileAndReaderIdentity(t *testing.T) {
	owner := newReadingEnv(t)
	reader := owner.newReader("PDF Reader", "pdf-position@example.invalid")
	bookID := owner.book("Current PDF Title")
	original := testfixture.ClassicPDF("/Title (Original title)", "", "")
	owner.attachFile(bookID, "original.pdf", original)
	owner.attachFile(bookID, "companion.epub", buildMinimalTestEPUB(t, "Old EPUB Title", "Test Author", false))

	var pdfFile testBookFile
	for _, file := range owner.listBookFiles(bookID) {
		if file.Format == "pdf" {
			pdfFile = file
		}
	}
	ownerPosition := fmt.Sprintf("pdf:%s:1", pdfFile.ID)
	readerPosition := fmt.Sprintf("pdf:%s:2", pdfFile.ID)
	owner.setReadingPosition(bookID, ownerPosition, 25)
	reader.setReadingPosition(bookID, readerPosition, 50)

	resp, raw := owner.requestJSON(http.MethodPut, "/api/books/"+bookID, map[string]any{"title": "Updated PDF Title"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("catalog save = %d (%s)", resp.StatusCode, raw)
	}
	// Catalog renames may move the file. The background task must leave the
	// resulting path and the reading position's file ID alone.
	pending := getMetadataSyncStatus(t, owner, bookID)
	for _, file := range pending.Files {
		if file.Format == "pdf" {
			if file.FileID != pdfFile.ID {
				t.Fatalf("catalog rename changed file ID: %+v", file)
			}
			pdfFile.RelativePath = file.RelativePath
		}
	}
	if err := owner.booksSvc.ProcessPendingFileTasks(context.Background()); err != nil {
		t.Fatal(err)
	}
	status := getMetadataSyncStatus(t, owner, bookID)
	if status.OverallStatus != books.MetadataSyncStatusInSync || len(status.Files) != 2 {
		t.Fatalf("metadata status = %+v", status)
	}
	for _, file := range status.Files {
		if file.Format == "pdf" && (file.FileID != pdfFile.ID || file.RelativePath != pdfFile.RelativePath) {
			t.Fatalf("metadata sync changed file identity: %+v", file)
		}
	}
	path, err := storage.ResolveUnderLibrary(owner.lib, pdfFile.RelativePath)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(updated, original) || len(updated) <= len(original) {
		t.Fatalf("metadata sync did not append to the original PDF: %v", err)
	}
	for _, check := range []struct {
		user *readingEnv
		want string
	}{{owner, ownerPosition}, {reader, readerPosition}} {
		if pos := check.user.getReadingPosition(bookID); pos == nil || *pos != check.want {
			t.Fatalf("reading position changed: %v, want %q", pos, check.want)
		}
	}
}

func TestFailedPDFMetadataSyncPreservesCatalogAndOtherFiles(t *testing.T) {
	owner := newReadingEnv(t)
	bookID := owner.book("Protected PDF")
	pdfBytes := testfixture.ClassicPDF("/Title (Protected PDF)", "", "/Encrypt 6 0 R", "<< /Filter /Standard >>")
	owner.attachFile(bookID, "protected.pdf", pdfBytes)
	owner.attachFile(bookID, "companion.epub", buildMinimalTestEPUB(t, "Stale EPUB Title", "Test Author", false))

	resp, raw := owner.requestJSON(http.MethodPut, "/api/books/"+bookID, map[string]any{"title": "Catalog title saved"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("catalog save = %d (%s)", resp.StatusCode, raw)
	}
	if err := owner.booksSvc.ProcessPendingFileTasks(context.Background()); err != nil {
		t.Fatal(err)
	}
	status := getMetadataSyncStatus(t, owner, bookID)
	if status.OverallStatus != books.MetadataSyncStatusFailed || status.LatestTask.Error == nil ||
		*status.LatestTask.Error != pdf.ErrEncrypted.Error() {
		t.Fatalf("expected retryable protected PDF error, got %+v", status)
	}
	for _, file := range status.Files {
		switch file.Format {
		case "epub":
			if file.Status != books.FileMetadataStatusInSync {
				t.Fatalf("PDF failure prevented EPUB sync: %+v", file)
			}
		case "pdf":
			path, err := storage.ResolveUnderLibrary(owner.lib, file.RelativePath)
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, pdfBytes) {
				t.Fatalf("protected PDF bytes changed: %v", err)
			}
		}
	}
	catalog, err := owner.booksSvc.LoadBookCatalogMetadata(context.Background(), bookID)
	if err != nil || catalog.Title != "Catalog title saved" {
		t.Fatalf("catalog title = %q, err = %v", catalog.Title, err)
	}
}

func TestMetadataSyncTaskCoalescing(t *testing.T) {
	owner := newReadingEnv(t)
	bookID := owner.book("Coalesce Book")
	owner.attachFile(bookID, "book.epub", buildMinimalTestEPUB(t, "Coalesce Book", "Test Author", false))

	var ownerID string
	if err := owner.db.QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&ownerID); err != nil {
		t.Fatalf("query owner id: %v", err)
	}

	ctx := context.Background()
	t1, q1, err := owner.booksSvc.EnqueueMetadataSync(ctx, bookID, ownerID)
	if err != nil || !q1 || t1 == nil {
		t.Fatalf("first EnqueueMetadataSync = (%+v, %v, %v)", t1, q1, err)
	}
	t2, q2, err := owner.booksSvc.EnqueueMetadataSync(ctx, bookID, ownerID)
	if err != nil || !q2 || t2 == nil {
		t.Fatalf("second EnqueueMetadataSync = (%+v, %v, %v)", t2, q2, err)
	}
	if t1.ID != t2.ID {
		t.Fatalf("expected queued tasks to coalesce onto same ID: %q vs %q", t1.ID, t2.ID)
	}

	// Mark t1 as running; a new enqueue must insert one new queued task so edits mid-run are not dropped.
	now := time.Now().UTC().Unix()
	if _, err := owner.db.Exec(`UPDATE book_file_tasks SET status = 'running', started_at = ? WHERE id = ?`, now, t1.ID); err != nil {
		t.Fatalf("mark running: %v", err)
	}
	t3, q3, err := owner.booksSvc.EnqueueMetadataSync(ctx, bookID, ownerID)
	if err != nil || !q3 || t3 == nil {
		t.Fatalf("third EnqueueMetadataSync = (%+v, %v, %v)", t3, q3, err)
	}
	if t3.ID == t1.ID {
		t.Fatalf("expected new queued task while another is running, got same ID %q", t3.ID)
	}

	// Fourth enqueue coalesces onto t3.
	t4, q4, err := owner.booksSvc.EnqueueMetadataSync(ctx, bookID, ownerID)
	if err != nil || !q4 || t4 == nil || t4.ID != t3.ID {
		t.Fatalf("fourth EnqueueMetadataSync should coalesce onto %q, got (%+v, %v, %v)", t3.ID, t4, q4, err)
	}
}

func TestMetadataSyncPermissionsAndValidation(t *testing.T) {
	owner := newReadingEnv(t)
	reader := owner.newReader("Reader", "reader-perms@example.invalid")
	blockedEditor := owner.newReader("Blocked Editor", "blocked-sync-editor@example.invalid")
	if _, err := owner.db.Exec(`UPDATE users SET role = 'editor' WHERE email = 'blocked-sync-editor@example.invalid'`); err != nil {
		t.Fatalf("promote editor: %v", err)
	}

	noEPUBBook := owner.book("No EPUB Book")
	if resp, _ := owner.requestJSON(http.MethodPost, "/api/books/"+noEPUBBook+"/metadata-sync", nil); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST metadata-sync without EPUB = %d, want 400", resp.StatusCode)
	}

	bookID := owner.book("Visible Sync Book")
	owner.attachFile(bookID, "book.epub", buildMinimalTestEPUB(t, "Old", "Test Author", false))

	// Reader can GET metadata-sync but gets 403 on POST.
	if resp, _ := reader.requestJSON(http.MethodGet, "/api/books/"+bookID+"/metadata-sync", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("reader GET metadata-sync = %d, want 200", resp.StatusCode)
	}
	if resp, _ := reader.requestJSON(http.MethodPost, "/api/books/"+bookID+"/metadata-sync", nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("reader POST metadata-sync = %d, want 403", resp.StatusCode)
	}

	// Editor can POST metadata-sync -> 202 Accepted.
	if resp, _ := blockedEditor.requestJSON(http.MethodPost, "/api/books/"+bookID+"/metadata-sync", nil); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("editor POST metadata-sync = %d, want 202", resp.StatusCode)
	}

	// Hide book via tag block rule -> 404 for both GET and POST.
	for _, stmt := range []string{
		`INSERT INTO tags (id, name, created_at, updated_at) VALUES ('t-sync-hidden', 'sync-hidden', 0, 0)`,
		`INSERT INTO book_tags (book_id, tag_id) VALUES ('` + bookID + `', 't-sync-hidden')`,
		`INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		 SELECT id, 't-sync-hidden', 'block', 0 FROM users WHERE email IN ('reader-perms@example.invalid', 'blocked-sync-editor@example.invalid')`,
	} {
		if _, err := owner.db.Exec(stmt); err != nil {
			t.Fatalf("seed visibility rule: %v", err)
		}
	}
	for _, actor := range []*readingEnv{reader, blockedEditor} {
		if resp, _ := actor.requestJSON(http.MethodGet, "/api/books/"+bookID+"/metadata-sync", nil); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("hidden GET metadata-sync = %d, want 404", resp.StatusCode)
		}
		if resp, _ := actor.requestJSON(http.MethodPost, "/api/books/"+bookID+"/metadata-sync", nil); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("hidden POST metadata-sync = %d, want 404", resp.StatusCode)
		}
	}
}
