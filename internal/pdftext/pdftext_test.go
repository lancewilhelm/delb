package pdftext

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lancewilhelm/delb/internal/testfixture"
)

func TestRead(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	var reader Reader
	defer func() {
		reader.mu.Lock()
		defer reader.mu.Unlock()
		reader.idle.Stop()
		reader.stop()
	}()

	path := write("book.pdf", testfixture.TextPDF(
		[]testfixture.OutlineItem{{Title: "Opening", Page: 1}, {Title: "The  Harbor", Page: 3}},
		"The light-\nhouse keeper\nwrote at night.", "", "The end.",
	))
	doc, err := reader.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"The lighthouse keeper\nwrote at night.", "", "The end."}; !slices.Equal(doc.Pages, want) {
		t.Errorf("pages = %q, want %q", doc.Pages, want)
	}
	if want := []OutlineEntry{{"Opening", 1}, {"The Harbor", 3}}; !slices.Equal(doc.Outline, want) {
		t.Errorf("outline = %v, want %v", doc.Outline, want)
	}
	if again, err := reader.Read(path); err != nil || again != doc {
		t.Errorf("a second read did not use the cache: %v", err)
	}

	// A broken file fails, and the next one still works.
	if _, err := reader.Read(write("broken.pdf", []byte("%PDF-1.4\nnot a PDF"))); !errors.Is(err, ErrUnreadable) {
		t.Errorf("broken file: err = %v", err)
	}
	scan, err := reader.Read(write("scan.pdf", testfixture.TextPDF(nil, "", "")))
	if err != nil || scan.HasText() || len(scan.Pages) != 2 {
		t.Errorf("scan = %+v, %v", scan, err)
	}
	if len(reader.recent) != 2 {
		t.Errorf("%d files are cached, want 2", len(reader.recent))
	}
}
