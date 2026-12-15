package books_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readerTestEpub(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := []struct{ name, body string }{
		{"mimetype", "application/epub+zip"},
		{"META-INF/container.xml", `<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`},
		{"OEBPS/content.opf", `<package xmlns="http://www.idpf.org/2007/opf" version="3.0"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Synthetic Tide</dc:title></metadata><manifest><item id="c1" href="c1.html" media-type="application/xhtml+xml"/><item id="s" href="s.css" media-type="text/css"/></manifest><spine><itemref idref="c1"/></spine></package>`},
		{"OEBPS/c1.html", `<html xmlns="http://www.w3.org/1999/xhtml"><head><script>alert(1)</script></head><body><p>Synthetic text.</p></body></html>`},
		{"OEBPS/s.css", `p{}`},
	}
	for _, f := range files {
		w, _ := zw.Create(f.name)
		_, _ = w.Write([]byte(f.body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestReaderPublicationRoutes(t *testing.T) {
	env := newReadingEnv(t)
	bookID := env.book("Synthetic Tide")
	dir := filepath.Join(env.lib, "reader-fixture")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "book.epub"), readerTestEpub(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "book.pdf"), []byte("%PDF-1.4"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`INSERT INTO book_files (id, book_id, format, relative_path, created_at) VALUES ('reader-epub', '` + bookID + `', 'epub', 'reader-fixture/book.epub', 0)`,
		`INSERT INTO book_files (id, book_id, format, relative_path, created_at) VALUES ('reader-pdf', '` + bookID + `', 'pdf', 'reader-fixture/book.pdf', 0)`,
	} {
		if _, err := env.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}

	base := "/api/books/" + bookID + "/files/reader-epub/publication"
	resp, raw := env.requestJSON(http.MethodGet, base, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("publication status = %d: %s", resp.StatusCode, raw)
	}
	var out struct {
		Data struct {
			BaseURL     string `json:"baseUrl"`
			Publication struct {
				Title    string `json:"title"`
				Sections []struct {
					Path string `json:"path"`
				} `json:"sections"`
			} `json:"publication"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out.Data.Publication.Title != "Synthetic Tide" || len(out.Data.Publication.Sections) != 1 {
		t.Fatalf("publication = %s", raw)
	}
	if !strings.HasPrefix(out.Data.BaseURL, base+"/") {
		t.Fatalf("baseUrl = %q", out.Data.BaseURL)
	}

	get := func(path string, headers map[string]string, client *http.Client) (*http.Response, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, env.srv.URL+path, nil)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp, string(body)
	}

	section := out.Data.BaseURL + "OEBPS/c1.html"
	resp, body := get(section, map[string]string{"Sec-Fetch-Dest": "iframe", "Sec-Fetch-Site": "same-origin"}, env.client)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "Synthetic text.") {
		t.Fatalf("section status = %d body = %q", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/xhtml+xml" {
		t.Fatalf("section content type = %q, want the manifest type", ct)
	}
	csp := resp.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'none'") || strings.Contains(csp, "sandbox") {
		t.Fatalf("iframe CSP = %q", csp)
	}
	if cc := resp.Header.Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("current version Cache-Control = %q", cc)
	}

	resp, _ = get(section+"?as=html", nil, env.client)
	if ct := resp.Header.Get("Content-Type"); ct != "text/html" {
		t.Fatalf("as=html content type = %q", ct)
	}
	resp, _ = get(section, map[string]string{"Sec-Fetch-Dest": "document"}, env.client)
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.HasSuffix(csp, "; sandbox") {
		t.Fatalf("top-level CSP = %q, want sandbox", csp)
	}
	resp, _ = get(section, map[string]string{"Sec-Fetch-Site": "cross-site"}, env.client)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site status = %d", resp.StatusCode)
	}
	resp, _ = get(base+"/stale/OEBPS/s.css", nil, env.client)
	if resp.StatusCode != http.StatusOK || strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("stale version: status %d, Cache-Control %q", resp.StatusCode, resp.Header.Get("Cache-Control"))
	}
	resp, _ = get(out.Data.BaseURL+"OEBPS/missing.css", nil, env.client)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing entry status = %d", resp.StatusCode)
	}
	resp, _ = get("/api/books/"+bookID+"/files/reader-pdf/publication", nil, env.client)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("pdf file status = %d", resp.StatusCode)
	}
	resp, _ = get(section, nil, http.DefaultClient)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("guest status = %d", resp.StatusCode)
	}
	other := env.newReader("Other", "other-reader@example.test")
	if code := other.statusCode(http.MethodGet, base); code != http.StatusOK {
		t.Fatalf("visible book: other reader status = %d", code)
	}
	for _, stmt := range []string{
		`INSERT INTO tags (id, name, created_at, updated_at) VALUES ('hidden-tag', 'Hidden', 0, 0)`,
		`INSERT INTO book_tags (book_id, tag_id) VALUES ('` + bookID + `', 'hidden-tag')`,
		`INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at) SELECT id, 'hidden-tag', 'block', 0 FROM users WHERE email = 'other-reader@example.test'`,
	} {
		if _, err := env.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{base, section} {
		if code := other.statusCode(http.MethodGet, path); code != http.StatusNotFound {
			t.Fatalf("blocked book: other reader GET %s status = %d", path, code)
		}
	}

	token, _ := env.mustCreateLink(bookID)
	sharedBase := "/api/shared/" + token + "/files/reader-epub/publication"
	resp, body = get(sharedBase, nil, http.DefaultClient)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("shared publication status = %d cache = %q body = %s", resp.StatusCode, resp.Header.Get("Cache-Control"), body)
	}
	var shared struct {
		Data struct {
			BaseURL string `json:"baseUrl"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(body), &shared)
	resp, body = get(shared.Data.BaseURL+"OEBPS/c1.html", nil, http.DefaultClient)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "Synthetic text.") || resp.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("shared section status = %d", resp.StatusCode)
	}
	resp, _ = get("/api/shared/not-a-token/files/reader-epub/publication", nil, http.DefaultClient)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("bad token status = %d", resp.StatusCode)
	}
}
