package books_test

import (
	"archive/zip"
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

const scriptedSVG = `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`

func epubWithCover(t *testing.T, mediaType string, cover []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range []struct{ name, body string }{
		{"mimetype", "application/epub+zip"},
		{"META-INF/container.xml", `<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`},
		{"content.opf", `<package xmlns="http://www.idpf.org/2007/opf" version="3.0"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Synthetic Cover</dc:title></metadata><manifest><item id="cover" href="cover.img" media-type="` + mediaType + `" properties="cover-image"/><item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="c1"/></spine></package>`},
		{"cover.img", string(cover)},
		{"c1.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>Synthetic text.</p></body></html>`},
	} {
		w, _ := zw.Create(f.name)
		_, _ = w.Write([]byte(f.body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestEmbeddedSVGCoverIsNotStored(t *testing.T) {
	env := newReadingEnv(t)
	id, message := env.uploadFile("svg.epub", epubWithCover(t, "image/svg+xml", []byte(scriptedSVG)))
	if message != "" {
		t.Fatalf("upload: %s", message)
	}
	if status := env.statusCode(http.MethodGet, "/api/books/"+id+"/cover?variant=source"); status != http.StatusNotFound {
		t.Fatalf("cover status = %d, want 404", status)
	}
	_ = filepath.WalkDir(env.lib, func(path string, _ os.DirEntry, _ error) error {
		if filepath.Ext(path) == ".svg" {
			t.Errorf("stored an SVG cover: %s", path)
		}
		return nil
	})
}

func TestEmbeddedCoverUsesTypeOfItsBytes(t *testing.T) {
	env := newReadingEnv(t)
	id, message := env.uploadFile("png.epub", epubWithCover(t, "image/jpeg", makeTestPNGBytes(t)))
	if message != "" {
		t.Fatalf("upload: %s", message)
	}
	resp, err := env.client.Get(env.srv.URL + "/api/books/" + id + "/cover?variant=source")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("cover = %d %q, want image/png", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
}

func TestStoredSVGCoverIsSandboxed(t *testing.T) {
	f := newSharedFixture(t)
	token, _ := f.owner.mustCreateLink(f.bookID)
	dir := filepath.Join(f.owner.lib, "old-svg")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cover.svg"), []byte(scriptedSVG), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := f.owner.db.Exec(`UPDATE books SET cover_image_path = 'library/old-svg/cover.svg' WHERE id = ?`, f.bookID); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/books/" + f.bookID + "/cover?variant=source", "/api/shared/" + token + "/cover?variant=source"} {
		resp, err := f.owner.client.Get(f.owner.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if got := resp.Header.Get("Content-Security-Policy"); resp.StatusCode != http.StatusOK || got != "sandbox; default-src 'none'" {
			t.Errorf("%s = %d, policy %q", path, resp.StatusCode, got)
		}
	}
}
