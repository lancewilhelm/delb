package books_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func comicBytes(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, _ := zw.Create(name)
		_, _ = w.Write(body)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func (e *readingEnv) uploadFile(name string, data []byte) (bookID, message string) {
	e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/books/upload", &body)
	req.Header.Set("Origin", e.srv.URL)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out struct {
		Data struct {
			Results []struct {
				Error string
				Book  struct{ ID string }
			}
		}
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Data.Results) != 1 {
		e.t.Fatalf("upload %s: %d %s", name, resp.StatusCode, raw)
	}
	return out.Data.Results[0].Book.ID, out.Data.Results[0].Error
}

func TestComicImportAndPages(t *testing.T) {
	env := newReadingEnv(t)
	page := makeTestPNGBytes(t)
	id, _ := env.uploadFile("fleet.cbz", comicBytes(t, map[string][]byte{
		"2.png": page, "1.png": page,
		"ComicInfo.xml": []byte(`<ComicInfo><Title>The Paper Fleet</Title><Series>Harbor Lights</Series><Number>2</Number><Writer>Mira Example</Writer></ComicInfo>`),
	}))
	var title, author, series, cover, fileID string
	var index float64
	if err := env.db.QueryRow(`
		SELECT b.title, a.name, s.name, b.series_index, b.cover_image_path, f.id FROM books b
		JOIN book_authors ba ON ba.book_id = b.id JOIN authors a ON a.id = ba.author_id
		JOIN series s ON s.id = b.series_id JOIN book_files f ON f.book_id = b.id AND f.format = 'cbz'
		WHERE b.id = ?`, id).Scan(&title, &author, &series, &index, &cover, &fileID); err != nil {
		t.Fatal(err)
	}
	if title != "The Paper Fleet" || author != "Mira Example" || series != "Harbor Lights" || index != 2 || cover == "" {
		t.Fatalf("imported %q by %q in %q #%v, cover %q", title, author, series, index, cover)
	}
	// A CBR is stored as a CBZ, whether it is new or added to a book.
	renamed := comicBytes(t, map[string][]byte{"1.png": page})
	second, _ := env.uploadFile("moon.cbr", renamed)
	attached := env.book("Paper Kite")
	env.attachFile(attached, "kite.cbr", renamed)
	var stored int
	if err := env.db.QueryRow(`SELECT count(*) FROM book_files WHERE book_id IN (?, ?) AND format = 'cbz' AND relative_path LIKE '%.cbz'`, second, attached).Scan(&stored); err != nil || stored != 2 {
		t.Fatalf("stored CBZ files = %d, %v; want 2", stored, err)
	}
	if _, message := env.uploadFile("bad.cbr", []byte("Rar!")); !strings.HasPrefix(message, "Invalid CBR file.") {
		t.Fatalf("invalid CBR message = %q", message)
	}
	for _, format := range []string{"cb7", "cbt"} {
		if _, message := env.uploadFile("bad."+format, []byte("7z")); !strings.HasPrefix(message, "Invalid "+strings.ToUpper(format)+" file.") {
			t.Fatalf("invalid %s message = %q", format, message)
		}
	}
	// A comic in a 7z archive is stored as a CBZ, also with the wrong extension.
	packed, err := os.ReadFile("../comic/testdata/lzma2.cb7")
	if err != nil {
		t.Fatal(err)
	}
	comet, _ := env.uploadFile("comet.cb7", packed)
	renamedBook := env.book("Paper Comet")
	env.attachFile(renamedBook, "comet.cbz", packed)
	rows, err := env.db.Query(`SELECT relative_path FROM book_files WHERE book_id IN (?, ?) AND format = 'cbz'`, comet, renamedBook)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	converted := 0
	for rows.Next() {
		var relative string
		if err := rows.Scan(&relative); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(env.lib, strings.TrimPrefix(relative, "library/")))
		if err != nil || !bytes.HasPrefix(raw, []byte("PK")) {
			t.Fatalf("%s is not a ZIP archive: %v", relative, err)
		}
		converted++
	}
	if converted != 2 {
		t.Fatalf("converted 7z comics = %d, want 2", converted)
	}
	if _, message := env.uploadFile("empty.cbz", comicBytes(t, map[string][]byte{"a.txt": nil})); !strings.HasPrefix(message, "Invalid CBZ file.") {
		t.Fatalf("invalid comic message = %q", message)
	}

	open := func(path string) string {
		t.Helper()
		var out struct {
			Data struct {
				BaseURL string
				Comic   struct{ Pages []struct{ Width, Height int } }
			}
		}
		env.do(http.MethodGet, path, nil, &out)
		if len(out.Data.Comic.Pages) != 2 || out.Data.Comic.Pages[0].Width != 8 || out.Data.Comic.Pages[0].Height != 12 {
			t.Fatalf("comic = %+v", out.Data)
		}
		return out.Data.BaseURL
	}
	base := open("/api/books/" + id + "/files/" + fileID + "/comic")
	resp, raw := env.requestJSON(http.MethodGet, base+"2", nil)
	if resp.StatusCode != http.StatusOK || !bytes.Equal(raw, page) || resp.Header.Get("Content-Type") != "image/png" ||
		!strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("page = %d %v", resp.StatusCode, resp.Header)
	}
	for _, number := range []string{"0", "3", "x"} {
		if resp, _ := env.requestJSON(http.MethodGet, base+number, nil); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("page %s = %d, want 404", number, resp.StatusCode)
		}
	}

	// A temporary link serves its own book only, and nothing without the link.
	token, _ := env.mustCreateLink(id)
	shared := open("/api/shared/" + token + "/files/" + fileID + "/comic")
	if resp, raw := anonymous(t, env.srv.URL, http.MethodGet, shared+"1"); resp.StatusCode != http.StatusOK || !bytes.Equal(raw, page) {
		t.Fatalf("shared page = %d", resp.StatusCode)
	}
	if resp, _ := anonymous(t, env.srv.URL, http.MethodGet, base+"1"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("page without a session = %d, want 401", resp.StatusCode)
	}

	reader := env.newReader("Reader Two", "two@example.invalid")
	if resp, _ := reader.requestJSON(http.MethodGet, base+"1", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("page for another reader = %d", resp.StatusCode)
	}
	blockBookFor(t, env, id, "two@example.invalid")
	for _, path := range []string{"/api/books/" + id + "/files/" + fileID + "/comic", base + "1"} {
		if resp, _ := reader.requestJSON(http.MethodGet, path, nil); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("hidden comic %s = %d, want 404", path, resp.StatusCode)
		}
	}
}
