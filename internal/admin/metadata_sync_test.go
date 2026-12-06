package admin_test

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/testfixture"
)

func makeAdminTestEPUB(t *testing.T, title, author string) []byte {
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
  <manifest><item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/></manifest>
  <spine><itemref idref="ch1"/></spine>
</package>`))

	ch, _ := zw.Create("OEBPS/ch1.xhtml")
	_, _ = ch.Write([]byte(`<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Ch1</title></head><body><p>Body</p></body></html>`))
	if err := zw.Close(); err != nil {
		t.Fatalf("close epub: %v", err)
	}
	return buf.Bytes()
}

func attachMetadataFileOnDisk(t *testing.T, env *testEnv, fileID, bookID, relPath string, data []byte) {
	t.Helper()
	abs := filepath.Join(env.libraryDir, filepath.FromSlash(relPath))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", abs, err)
	}
	if err := os.WriteFile(abs, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", abs, err)
	}
	if _, err := env.db.Exec(`
		INSERT INTO book_files (id, book_id, format, relative_path, created_at)
		VALUES (?, ?, ?, ?, 100)
	`, fileID, bookID, strings.TrimPrefix(filepath.Ext(relPath), "."), "library/"+relPath); err != nil {
		t.Fatalf("insert book_files: %v", err)
	}
}

func TestAdminHealthDeepFileMetadataSyncAndBulkBackfill(t *testing.T) {
	env := newAdminTestEnv(t)
	owner := env.signUp("Owner", "owner-sync@example.invalid")
	member := env.signUp("Member", "member-sync@example.invalid")

	// Auth checks on bulk metadata-sync endpoint
	if status, _ := env.doJSON(nil, http.MethodPost, "/api/settings/admin/metadata-sync", map[string]any{}); status != http.StatusUnauthorized {
		t.Fatalf("unauth POST metadata-sync = %d, want 401", status)
	}
	if status, _ := env.doJSON(&member, http.MethodPost, "/api/settings/admin/metadata-sync", map[string]any{}); status != http.StatusForbidden {
		t.Fatalf("member POST metadata-sync = %d, want 403", status)
	}

	// Book 1: in sync
	_, b1Resp := env.doJSON(&owner, http.MethodPost, "/api/books", map[string]any{
		"title":   "In Sync Book",
		"authors": []string{"Author One"},
	})
	b1ID := b1Resp["data"].(map[string]any)["book"].(map[string]any)["id"].(string)
	attachMetadataFileOnDisk(t, env, "f-sync-1", b1ID, "book1/in-sync.epub", makeAdminTestEPUB(t, "In Sync Book", "Author One"))

	// Book 2: out of sync (stale title + author inside EPUB)
	_, b2Resp := env.doJSON(&owner, http.MethodPost, "/api/books", map[string]any{
		"title":   "Catalog Title Two",
		"authors": []string{"Author Two"},
	})
	b2ID := b2Resp["data"].(map[string]any)["book"].(map[string]any)["id"].(string)
	attachMetadataFileOnDisk(t, env, "f-sync-2", b2ID, "book2/stale.epub", makeAdminTestEPUB(t, "Stale Title", "Old Author"))

	// Book 3: out of sync as well (used to test optional bookIds filtering first)
	_, b3Resp := env.doJSON(&owner, http.MethodPost, "/api/books", map[string]any{
		"title":   "Catalog Title Three",
		"authors": []string{"Author Three"},
	})
	b3ID := b3Resp["data"].(map[string]any)["book"].(map[string]any)["id"].(string)
	attachMetadataFileOnDisk(t, env, "f-sync-3", b3ID, "book3/stale.pdf", testfixture.ClassicPDF("/Title (Old Three) /Author (Author Three)", "", ""))

	for format, content := range map[string][]byte{
		"mobi": testfixture.BuildMOBI6("Old MOBI", "Test Author", "<html><body><p>Body</p></body></html>", 0, nil),
		"azw3": testfixture.BuildAZW3("Old AZW3", "Test Author", "Body", nil),
	} {
		status, resp := env.doJSON(&owner, http.MethodPost, "/api/books", map[string]any{
			"title": "Catalog " + format, "authors": []string{"Test Author"},
		})
		if status != http.StatusOK {
			t.Fatalf("create %s book = %d (%v)", format, status, resp)
		}
		bookID := resp["data"].(map[string]any)["book"].(map[string]any)["id"].(string)
		attachMetadataFileOnDisk(t, env, "f-sync-"+format, bookID, format+"/stale."+format, content)
	}

	// Deep health check should report 4 out-of-sync books with sample fields.
	status, deepResp := env.doJSON(&owner, http.MethodPost, "/api/settings/admin/health", map[string]any{"mode": "deep"})
	if status != http.StatusOK {
		t.Fatalf("deep health = %d (%v)", status, deepResp)
	}
	deepChecks := make(map[string]map[string]any)
	for _, raw := range deepResp["data"].(map[string]any)["results"].([]any) {
		m := raw.(map[string]any)
		deepChecks[m["id"].(string)] = m
	}
	syncCheck, ok := deepChecks["epub.metadata-out-of-sync"]
	if !ok {
		t.Fatalf("missing epub.metadata-out-of-sync check in deep report: %v", deepChecks)
	}
	if syncCheck["status"] != "warn" {
		t.Fatalf("epub.metadata-out-of-sync status = %v, want warn", syncCheck["status"])
	}
	meta := syncCheck["meta"].(map[string]any)
	if meta["scanned"].(float64) != 5 || meta["outOfSync"].(float64) != 4 || meta["unreadable"].(float64) != 0 {
		t.Fatalf("unexpected epub.metadata-out-of-sync meta: %+v", meta)
	}
	sample := syncCheck["sample"].([]any)
	if len(sample) != 4 {
		t.Fatalf("expected 4 sample rows, got %+v", sample)
	}

	// Bulk sync targeted to only b2ID first
	status, targetedResp := env.doJSON(&owner, http.MethodPost, "/api/settings/admin/metadata-sync", map[string]any{
		"bookIds": []string{b2ID},
	})
	if status != http.StatusOK {
		t.Fatalf("targeted POST metadata-sync = %d (%v)", status, targetedResp)
	}
	targetedData := targetedResp["data"].(map[string]any)
	if targetedData["scanned"].(float64) != 1 || targetedData["outOfSync"].(float64) != 1 || targetedData["queued"].(float64) != 1 {
		t.Fatalf("unexpected targeted metadata-sync summary: %+v", targetedData)
	}
	if err := env.booksSvc.ProcessPendingFileTasks(context.Background()); err != nil {
		t.Fatalf("ProcessPendingFileTasks targeted: %v", err)
	}

	// Bulk sync across entire library (empty body) should now find and queue the three remaining mismatches.
	status, allResp := env.doJSON(&owner, http.MethodPost, "/api/settings/admin/metadata-sync", map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("full POST metadata-sync = %d (%v)", status, allResp)
	}
	allData := allResp["data"].(map[string]any)
	if allData["scanned"].(float64) != 5 ||
		allData["outOfSync"].(float64) != 3 ||
		allData["queued"].(float64) != 3 ||
		allData["inSync"].(float64) != 2 ||
		allData["unreadable"].(float64) != 0 {
		t.Fatalf("unexpected full metadata-sync summary: %+v", allData)
	}

	if err := env.booksSvc.ProcessPendingFileTasks(context.Background()); err != nil {
		t.Fatalf("ProcessPendingFileTasks full: %v", err)
	}

	// Deep health check should now report epub.metadata-out-of-sync as ok!
	status, cleanResp := env.doJSON(&owner, http.MethodPost, "/api/settings/admin/health", map[string]any{"mode": "deep"})
	if status != http.StatusOK {
		t.Fatalf("clean deep health = %d (%v)", status, cleanResp)
	}
	cleanChecks := make(map[string]map[string]any)
	for _, raw := range cleanResp["data"].(map[string]any)["results"].([]any) {
		m := raw.(map[string]any)
		cleanChecks[m["id"].(string)] = m
	}
	cleanSync := cleanChecks["epub.metadata-out-of-sync"]
	if cleanSync["status"] != "ok" {
		t.Fatalf("expected epub.metadata-out-of-sync ok after backfill, got %+v", cleanSync)
	}
}
