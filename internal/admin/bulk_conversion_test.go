package admin_test

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"testing"

	"github.com/lancewilhelm/delb/internal/testfixture"
)

func TestAdminHealthEPUBConversionBackfill(t *testing.T) {
	env := newAdminTestEnv(t)
	owner := env.signUp("Owner", "owner-conversion@example.invalid")
	admin := env.signUp("Admin", "admin-conversion@example.invalid")
	editor := env.signUp("Editor", "editor-conversion@example.invalid")
	reader := env.signUp("Reader", "reader-conversion@example.invalid")
	for id, role := range map[string]string{admin.ID: "admin", editor.ID: "editor"} {
		if _, err := env.db.Exec(`UPDATE users SET role = ? WHERE id = ?`, role, id); err != nil {
			t.Fatal(err)
		}
	}

	const endpoint = "/api/settings/admin/convert-epub"
	for _, tc := range []struct {
		user *testUser
		want int
	}{{nil, 401}, {&reader, 403}, {&editor, 403}} {
		if status, body := env.doJSON(tc.user, http.MethodPost, endpoint, nil); status != tc.want {
			t.Fatalf("backfill auth status = %d, want %d (%v)", status, tc.want, body)
		}
	}

	createBook := func(title string) string {
		t.Helper()
		status, result := env.doJSON(&owner, http.MethodPost, "/api/books", map[string]any{
			"title": title, "authors": []string{"Author"},
		})
		if status != http.StatusOK {
			t.Fatalf("create book = %d (%v)", status, result)
		}
		return result["data"].(map[string]any)["book"].(map[string]any)["id"].(string)
	}
	attachMOBI := func(id string) {
		t.Helper()
		var upload bytes.Buffer
		w := multipart.NewWriter(&upload)
		out, err := w.CreateFormFile("file", "book.mobi")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write(testfixture.BuildMOBI6("Synthetic Source", "Author", "<html><body><p>Example text.</p></body></html>", 0, nil)); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest(http.MethodPost, env.srv.URL+"/api/books/"+id+"/files", &upload)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", env.srv.URL)
		req.Header.Set("Cookie", owner.Cookie)
		req.Header.Set("Content-Type", w.FormDataContentType())
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			raw, _ := io.ReadAll(resp.Body)
			t.Fatalf("attach MOBI = %d (%s)", resp.StatusCode, raw)
		}
	}
	target := createBook("Ready to convert")
	attachMOBI(target)
	hasEPUB := createBook("Already has EPUB")
	attachMOBI(hasEPUB)
	attachMetadataFileOnDisk(t, env, "existing-epub", hasEPUB, "existing/book.epub", makeAdminTestEPUB(t, "Already has EPUB", "Author"))
	createBook("Reference-only book")

	checkFinding := func(mode string, sampleLimit int) map[string]any {
		t.Helper()
		status, result := env.doJSON(&admin, http.MethodPost, "/api/settings/admin/health", map[string]any{
			"mode": mode, "sampleLimit": sampleLimit,
		})
		if status != http.StatusOK {
			t.Fatalf("health = %d (%v)", status, result)
		}
		for _, raw := range result["data"].(map[string]any)["results"].([]any) {
			check := raw.(map[string]any)
			if check["id"] == "books.convertible-without-epub" {
				return check
			}
		}
		t.Fatal("missing conversion health check")
		return nil
	}
	count := func(check map[string]any) any { return check["meta"].(map[string]any)["count"] }
	check := checkFinding("quick", 10)
	if check["status"] != "warn" || count(check) != float64(1) {
		t.Fatalf("before conversion = %+v", check)
	}
	sample := check["sample"].([]any)
	if len(sample) != 1 || sample[0].(map[string]any)["id"] != target || sample[0].(map[string]any)["title"] != "Ready to convert" {
		t.Fatalf("unexpected health sample: %+v", sample)
	}
	if check := checkFinding("deep", 0); count(check) != float64(1) || check["sample"] != nil {
		t.Fatalf("deep check with no sample = %+v", check)
	}

	for _, tc := range []struct {
		user                   *testUser
		queued, pending, total float64
	}{{&admin, 1, 0, 1}, {&owner, 0, 1, 1}} {
		status, result := env.doJSON(tc.user, http.MethodPost, endpoint, nil)
		if status != http.StatusOK {
			t.Fatalf("backfill = %d (%v)", status, result)
		}
		data := result["data"].(map[string]any)
		if data["queued"] != tc.queued || data["skippedAlreadyPending"] != tc.pending || data["total"] != tc.total ||
			data["skippedAlreadyHasEpub"] != float64(0) || data["skippedNoSource"] != float64(0) {
			t.Fatalf("unexpected backfill summary: %+v", data)
		}
	}

	if err := env.booksSvc.ProcessPendingFileTasks(context.Background()); err != nil {
		t.Fatal(err)
	}
	if check := checkFinding("quick", 10); check["status"] != "ok" || count(check) != float64(0) {
		t.Fatalf("after conversion = %+v", check)
	}
	if status, result := env.doJSON(&owner, http.MethodPost, endpoint, nil); status != http.StatusOK ||
		result["data"].(map[string]any)["total"] != float64(0) {
		t.Fatalf("completed backfill request = %d (%v)", status, result)
	}
}
