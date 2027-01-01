package books_test

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const exportPath = "/api/books/export"

type exportInput struct {
	BookIDs    []string `json:"bookIds,omitempty"`
	AllVisible bool     `json:"allVisible,omitempty"`
	Format     string   `json:"format"`
	FileFormat string   `json:"fileFormat,omitempty"`
}

func (e *readingEnv) downloadExport(input exportInput, contentType, prefix string) []byte {
	e.t.Helper()
	response, raw := e.requestJSON(http.MethodPost, exportPath, input)
	if response.StatusCode != http.StatusOK {
		e.t.Fatalf("export returned %d: %s", response.StatusCode, raw)
	}
	if got := response.Header.Get("Content-Type"); got != contentType {
		e.t.Errorf("Content-Type = %q, want %q", got, contentType)
	}
	kind, params, err := mime.ParseMediaType(response.Header.Get("Content-Disposition"))
	filename := params["filename"]
	date := strings.TrimSuffix(strings.TrimPrefix(filename, prefix), "."+input.Format)
	_, dateErr := time.Parse(time.DateOnly, date)
	if err != nil || kind != "attachment" || filename != prefix+date+"."+input.Format || dateErr != nil {
		e.t.Errorf("invalid download Content-Disposition: %v", response.Header.Get("Content-Disposition"))
	}
	if response.Header.Get("Cache-Control") != "private, no-store" || (!response.Uncompressed && response.ContentLength != int64(len(raw))) {
		e.t.Errorf("unexpected download headers: %v", response.Header)
	}
	return raw
}

func (e *readingEnv) addExportFile(bookID, format, path string, data []byte) {
	e.t.Helper()
	if data != nil {
		absolute := filepath.Join(e.lib, strings.TrimPrefix(path, "library/"))
		if err := os.MkdirAll(filepath.Dir(absolute), 0o755); err != nil {
			e.t.Fatal(err)
		}
		if err := os.WriteFile(absolute, data, 0o600); err != nil {
			e.t.Fatal(err)
		}
	}
	_, err := e.db.Exec(`INSERT INTO book_files (id, book_id, format, relative_path, created_at)
		VALUES (?, ?, ?, ?, 0)`, path, bookID, format, path)
	if err != nil {
		e.t.Fatal(err)
	}
}

func TestBookExportAuthorizationAndValidation(t *testing.T) {
	e := newReadingEnv(t)
	visible := e.book("Visible title")
	hidden := e.book("Hidden title")
	const readerEmail = "export-reader@example.invalid"
	reader := e.newReader("Export Reader", readerEmail)
	blockBookFor(t, e, hidden, readerEmail)

	guest, _ := anonymous(t, e.srv.URL, http.MethodPost, exportPath)
	if guest.StatusCode != http.StatusUnauthorized {
		t.Fatalf("guest export = %d, want 401", guest.StatusCode)
	}

	crossSite, err := http.NewRequest(http.MethodPost, reader.srv.URL+exportPath,
		strings.NewReader(`{"allVisible":true,"format":"json"}`))
	if err != nil {
		t.Fatal(err)
	}
	crossSite.Header.Set("Origin", "https://outside.example.invalid")
	response, err := reader.client.Do(crossSite)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin export = %d, want 403", response.StatusCode)
	}

	for _, tc := range []struct {
		name   string
		input  exportInput
		status int
	}{
		{"no selection", exportInput{Format: "csv"}, 400},
		{"blank book ID", exportInput{BookIDs: []string{" "}, Format: "json"}, 400},
		{"conflicting scopes", exportInput{BookIDs: []string{visible}, AllVisible: true, Format: "json"}, 400},
		{"invalid export format", exportInput{AllVisible: true, Format: "xml"}, 400},
		{"invalid ebook format", exportInput{AllVisible: true, Format: "zip", FileFormat: "txt"}, 400},
		{"only hidden ZIP selection", exportInput{BookIDs: []string{hidden}, Format: "zip"}, 404},
		{"only hidden CSV selection", exportInput{BookIDs: []string{hidden}, Format: "csv"}, 404},
		{"only hidden JSON selection", exportInput{BookIDs: []string{hidden}, Format: "json"}, 404},
		{"no ebook files", exportInput{AllVisible: true, Format: "zip"}, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response, result := reader.doJSON(http.MethodPost, exportPath, tc.input)
			if response.StatusCode != tc.status || result["message"] == nil || response.Header.Get("Content-Disposition") != "" {
				t.Fatalf("response = %d %v %v, want JSON error %d", response.StatusCode, response.Header, result, tc.status)
			}
		})
	}
}

func TestBookExportCatalogIsVisibleAndPersonal(t *testing.T) {
	owner := newReadingEnv(t)
	var created struct {
		Data struct {
			Book struct{ ID string }
		}
	}
	owner.do(http.MethodPost, "/api/books", map[string]any{
		"title": `=SUM(1,2) "Example"`, "authors": []string{"Zofia Example", "Ada Sample"},
		"seriesName": "Atlas", "seriesIndex": 1.5, "publisherName": "Imaginary Press",
		"published": "2025-04-03", "language": "en", "pages": 250,
		"genres": []string{"Speculative"}, "tags": []string{"Example"}, "identifiers": "isbn13: 9781234567890",
	}, &created)
	visible := created.Data.Book.ID
	hidden := owner.book("Hidden catalog entry")
	owner.addExportFile(visible, "epub", "first.epub", nil)
	owner.addExportFile(visible, "epub", "second.epub", nil)
	owner.addExportFile(visible, "pdf", "edition.pdf", nil)

	const firstEmail = "first-reader@example.invalid"
	first := owner.newReader("First Reader", firstEmail)
	second := owner.newReader("Second Reader", "second-reader@example.invalid")
	blockBookFor(t, owner, hidden, firstEmail)
	bookPath := "/api/books/" + visible
	first.setStatus(visible, map[string]any{"status": "reading"})
	first.do(http.MethodPost, bookPath+"/rating", map[string]any{"rating": 9}, nil)
	first.logProgress(visible, "2025-05-01", 12.5)
	first.logProgress(visible, "2025-05-03", 27.5)

	second.setStatus(visible, map[string]any{"status": "dnf"})
	second.do(http.MethodPost, bookPath+"/rating", map[string]any{"rating": 4}, nil)
	second.do(http.MethodPut, bookPath+"/progress-sync", map[string]any{"enabled": true}, nil)
	second.do(http.MethodPut, bookPath+"/reading-position", map[string]any{"location": "chapter-2", "progress": 42}, nil)

	header := []string{"id", "title", "authors", "series", "series_index", "publisher", "published", "language", "pages", "genres", "tags", "isbn", "formats", "status", "rating", "progress_percent"}
	for _, tc := range []struct {
		name     string
		account  *readingEnv
		input    exportInput
		status   string
		rating   float64
		progress float64
		csv      []string
	}{
		{"first reader select all", first, exportInput{AllVisible: true}, "reading", 4.5, 27.5, []string{"reading", "4.5", "27.5"}},
		{"first reader explicit IDs", first, exportInput{BookIDs: []string{hidden, visible, visible}}, "reading", 4.5, 27.5, []string{"reading", "4.5", "27.5"}},
		{"second reader", second, exportInput{BookIDs: []string{visible}}, "dnf", 2, 42, []string{"dnf", "2", "42"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := tc.input
			input.Format = "csv"
			raw := tc.account.downloadExport(input, "text/csv; charset=utf-8", "delb-catalog-")
			if !bytes.HasSuffix(raw, []byte("\r\n")) {
				t.Error("CSV rows must end with CRLF")
			}
			rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
			want := append([]string{visible, `'=SUM(1,2) "Example"`, "Zofia Example; Ada Sample", "Atlas", "1.5", "Imaginary Press", "2025-04-03", "en", "250", "Speculative", "Example", "9781234567890", "epub; pdf"}, tc.csv...)
			if err != nil || len(rows) != 2 || !slices.Equal(rows[0], header) || !slices.Equal(rows[1], want) {
				t.Fatalf("catalog CSV = %q (%v), want one row %q", rows, err, want)
			}

			input.Format = "json"
			raw = tc.account.downloadExport(input, "application/json; charset=utf-8", "delb-catalog-")
			var catalog struct {
				ExportedAt time.Time
				Count      int
				Books      []json.RawMessage
			}
			if err := json.Unmarshal(raw, &catalog); err != nil || catalog.ExportedAt.IsZero() || catalog.Count != 1 || len(catalog.Books) != 1 {
				t.Fatalf("invalid JSON catalog: %s (%v)", raw, err)
			}
			wantJSON := map[string]any{
				"id": visible, "title": `=SUM(1,2) "Example"`, "authors": []string{"Zofia Example", "Ada Sample"},
				"series": "Atlas", "seriesIndex": 1.5, "publisher": "Imaginary Press", "published": "2025-04-03", "language": "en",
				"pages": 250, "genres": []string{"Speculative"}, "tags": []string{"Example"}, "isbn": "9781234567890",
				"formats": []string{"epub", "pdf"}, "status": tc.status, "rating": tc.rating, "progressPercent": tc.progress,
			}
			var got map[string]json.RawMessage
			if err := json.Unmarshal(catalog.Books[0], &got); err != nil || len(got) != len(wantJSON) {
				t.Fatalf("invalid JSON book: %s (%v)", catalog.Books[0], err)
			}
			for key, value := range wantJSON {
				encoded, err := json.Marshal(value)
				if err != nil || !bytes.Equal(got[key], encoded) {
					t.Errorf("JSON field %s = %s, want %s", key, got[key], encoded)
				}
			}
		})
	}

	input := exportInput{BookIDs: []string{visible}, Format: "csv"}
	raw := owner.downloadExport(input, "text/csv; charset=utf-8", "delb-catalog-")
	rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil || len(rows) != 2 || !slices.Equal(rows[1][13:], []string{"", "", ""}) {
		t.Fatalf("CSV for account without reading data = %q (%v)", rows, err)
	}
	input.Format = "json"
	raw = owner.downloadExport(input, "application/json; charset=utf-8", "delb-catalog-")
	var catalog struct {
		Books []map[string]json.RawMessage
	}
	if err := json.Unmarshal(raw, &catalog); err != nil || len(catalog.Books) != 1 {
		t.Fatalf("invalid JSON catalog: %s (%v)", raw, err)
	}
	for _, key := range []string{"status", "rating", "progressPercent"} {
		if string(catalog.Books[0][key]) != "null" {
			t.Errorf("JSON field %s for account without reading data = %s", key, catalog.Books[0][key])
		}
	}
}

func unzipBookExport(t *testing.T, raw []byte) map[string][]byte {
	t.Helper()
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string][]byte)
	for _, entry := range archive.File {
		if filepath.Base(entry.Name) != entry.Name || strings.Contains(entry.Name, "\\") {
			t.Fatalf("unsafe ZIP entry %q", entry.Name)
		}
		if _, duplicate := files[entry.Name]; duplicate {
			t.Fatalf("duplicate ZIP name %q", entry.Name)
		}
		file, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(file)
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name] = data
	}
	return files
}

func TestBookExportZIPBytesNamesAndVisibility(t *testing.T) {
	owner := newReadingEnv(t)
	first := owner.book("Atlas / Coast")
	second := owner.book("Atlas : Coast")
	hidden := owner.book("Hidden ebook")
	const readerEmail = "archive-reader@example.invalid"
	reader := owner.newReader("Archive Reader", readerEmail)
	blockBookFor(t, owner, hidden, readerEmail)

	firstEPUB := []byte("PK\x00first EPUB\xff")
	secondEPUB := []byte("PK\x00second EPUB\x99")
	pdf := []byte("%PDF\x00\x01")
	mobi := []byte("BOOKMOBI\x00\xff")
	owner.addExportFile(first, "epub", "library/editions/a.epub", firstEPUB)
	owner.addExportFile(second, "epub", "editions/b.epub", secondEPUB)
	owner.addExportFile(first, "pdf", "editions/a.pdf", pdf)
	owner.addExportFile(second, "mobi", "editions/b.mobi", mobi)
	owner.addExportFile(second, "azw3", "editions/missing.azw3", nil)
	owner.addExportFile(hidden, "epub", "hidden.epub", []byte("hidden file"))

	outside := filepath.Join(t.TempDir(), "outside.epub")
	if err := os.WriteFile(outside, []byte("outside ebook"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(owner.lib, "escape.epub")); err != nil {
		t.Fatal(err)
	}
	owner.addExportFile(first, "epub", "escape.epub", nil)
	owner.addExportFile(first, "epub", "../unsafe.epub", nil)

	for _, tc := range []struct {
		format       string
		allVisible   bool
		skippedCount int
	}{
		{"", true, 3},
		{"all", false, 3},
		{"epub", false, 2},
	} {
		input := exportInput{AllVisible: tc.allVisible, Format: "zip", FileFormat: tc.format}
		if !tc.allVisible {
			input.BookIDs = []string{second, hidden, first, first}
		}
		raw := reader.downloadExport(input, "application/zip", "delb-export-")
		files := unzipBookExport(t, raw)
		want := map[string][]byte{"Author - Atlas Coast.epub": firstEPUB, "Author - Atlas Coast (2).epub": secondEPUB}
		wantFirst := []string{"Author - Atlas Coast.epub"}
		wantSecond := []string{"Author - Atlas Coast (2).epub"}
		if tc.format != "epub" {
			want["Author - Atlas Coast.pdf"] = pdf
			want["Author - Atlas Coast.mobi"] = mobi
			wantFirst = append(wantFirst, "Author - Atlas Coast.pdf")
			wantSecond = append(wantSecond, "Author - Atlas Coast.mobi")
		}
		if len(files) != len(want)+1 {
			t.Fatalf("unexpected ZIP entries for %q: %v", tc.format, files)
		}
		for name, data := range want {
			if !bytes.Equal(files[name], data) {
				t.Errorf("ZIP entry %q = %q, want %q", name, files[name], data)
			}
		}
		var manifest struct {
			ExportedAt time.Time
			Count      int
			Books      []struct {
				ID        string
				Filenames []string
			}
			SkippedFiles []struct {
				BookID string
				Format string
				Reason string
			}
		}
		err := json.Unmarshal(files["catalog.json"], &manifest)
		if err != nil || manifest.ExportedAt.IsZero() || manifest.Count != 2 || len(manifest.Books) != 2 ||
			manifest.Books[0].ID != first || manifest.Books[1].ID != second ||
			!slices.Equal(manifest.Books[0].Filenames, wantFirst) || !slices.Equal(manifest.Books[1].Filenames, wantSecond) ||
			len(manifest.SkippedFiles) != tc.skippedCount {
			t.Fatalf("invalid ZIP manifest for %q: %s (%v)", tc.format, files["catalog.json"], err)
		}
		for _, file := range manifest.SkippedFiles {
			if file.Reason == "" || (file.BookID != first && file.BookID != second) {
				t.Errorf("invalid skipped ZIP file: %+v", file)
			}
		}
		if bytes.Contains(files["catalog.json"], []byte("escape.epub")) || bytes.Contains(files["catalog.json"], []byte("unsafe.epub")) {
			t.Error("ZIP manifest exposed a managed path")
		}
	}

	response, _ := reader.doJSON(http.MethodPost, exportPath, exportInput{AllVisible: true, Format: "zip", FileFormat: "azw3"})
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("ZIP with only a missing matching file = %d, want 404", response.StatusCode)
	}
}

func TestBookExportZIPHasNoBookCountLimit(t *testing.T) {
	const count = 250
	owner := newReadingEnv(t)
	input := exportInput{Format: "zip"}
	for i := range count {
		name := fmt.Sprintf("small-%d.epub", i)
		book := owner.book(fmt.Sprintf("Fixture %d", i))
		owner.addExportFile(book, "epub", name, []byte(name))
		input.BookIDs = append(input.BookIDs, book)
	}
	for _, input := range []exportInput{input, {AllVisible: true, Format: "zip"}} {
		files := unzipBookExport(t, owner.downloadExport(input, "application/zip", "delb-export-"))
		var manifest struct{ Count int }
		if err := json.Unmarshal(files["catalog.json"], &manifest); err != nil {
			t.Fatal(err)
		}
		if len(files) != count+1 || manifest.Count != count {
			t.Fatalf("ZIP holds %d entries and lists %d books, want %d books", len(files), manifest.Count, count)
		}
	}
}

func TestBookExportZIPLimits(t *testing.T) {
	owner := newReadingEnv(t)
	// Sparse files have the size of large ebooks without using disk space.
	// Each one fits in a ZIP, but the two together do not.
	var ids []string
	for _, name := range []string{"first", "second"} {
		book := owner.book("Large " + name)
		owner.addExportFile(book, "epub", name+".epub", []byte("epub"))
		owner.addExportFile(book, "pdf", name+".pdf", []byte{})
		if err := os.Truncate(filepath.Join(owner.lib, name+".pdf"), 1<<30); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, book)
	}
	for _, input := range []exportInput{
		{BookIDs: ids, Format: "zip"},
		{AllVisible: true, Format: "zip"},
	} {
		response, body := owner.doJSON(http.MethodPost, exportPath, input)
		got, _ := body["message"].(string)
		if response.StatusCode != http.StatusRequestEntityTooLarge ||
			!strings.Contains(got, "2 GiB") || response.Header.Get("Content-Disposition") != "" {
			t.Fatalf("oversized ZIP response = %d %v %v", response.StatusCode, response.Header, body)
		}
	}

	// Formats that the export leaves out do not count toward the limit.
	files := unzipBookExport(t, owner.downloadExport(
		exportInput{BookIDs: ids, Format: "zip", FileFormat: "epub"}, "application/zip", "delb-export-"))
	if len(files) != 3 {
		t.Fatalf("EPUB export entries = %d, want 3", len(files))
	}
}
