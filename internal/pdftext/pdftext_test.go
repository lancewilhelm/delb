package pdftext

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	if doc.TotalPages != 3 || doc.Truncated || doc.FailedPages != 0 {
		t.Errorf("total = %d, truncated = %v, failed = %d", doc.TotalPages, doc.Truncated, doc.FailedPages)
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

func TestReadPagesKeepsWhatItReadBeforeALimit(t *testing.T) {
	errBroken := errors.New("broken page")
	half := strings.Repeat("a", maxTextBytes/2)
	for name, tc := range map[string]struct {
		total  int
		read   func(index int, cancel func()) (string, error)
		pages  int // 0 means ErrUnreadable.
		failed int
		whole  bool
	}{
		"complete":         {total: 3, pages: 3, whole: true, read: func(int, func()) (string, error) { return "text", nil }},
		"no pages":         {total: 0},
		"too many pages":   {total: maxPages + 5, pages: maxPages, read: func(int, func()) (string, error) { return "text", nil }},
		"as much as fits":  {total: 2, pages: 2, whole: true, read: func(int, func()) (string, error) { return half, nil }},
		"too much text":    {total: 5, pages: 2, read: func(int, func()) (string, error) { return half, nil }},
		"a huge page":      {total: 2, read: func(int, func()) (string, error) { return half + half + "a", nil }},
		"one broken page":  {total: 3, pages: 3, failed: 1, whole: true, read: func(i int, _ func()) (string, error) { return "text", map[int]error{1: errBroken}[i] }},
		"all pages broken": {total: 3, read: func(int, func()) (string, error) { return "", errBroken }},
		"slow after text": {total: 9, pages: 2, read: func(i int, cancel func()) (string, error) {
			if i == 2 {
				cancel()
				return "", errBroken
			}
			return "text", nil
		}},
		"slow before text": {total: 9, read: func(i int, cancel func()) (string, error) {
			if i == 2 {
				cancel()
				return "", errBroken
			}
			return "", nil
		}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			doc, err := readPages(ctx, tc.total, func(i int) (string, error) { return tc.read(i, cancel) })
			if tc.pages == 0 {
				if !errors.Is(err, ErrUnreadable) || doc != nil {
					t.Fatalf("doc = %v, err = %v, want ErrUnreadable", doc != nil, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(doc.Pages) != tc.pages || doc.TotalPages != tc.total || doc.Truncated == tc.whole || doc.FailedPages != tc.failed {
				t.Errorf("%d of %d pages, truncated = %v, failed = %d", len(doc.Pages), doc.TotalPages, doc.Truncated, doc.FailedPages)
			}
		})
	}
}
