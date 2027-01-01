package books

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/testfixture"
)

// newTextService returns a service with one book, "b", that has this PDF.
func newTextService(t *testing.T, pdf []byte) *Service {
	t.Helper()
	opened := testfixture.OpenMigratedDB(t, t.TempDir())
	s := &Service{db: opened.DB, libraryDir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(s.libraryDir, "book.pdf"), pdf, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, name, email, email_verified, created_at, updated_at, role) VALUES ('u', 'Reader', 'reader@example.invalid', 0, 0, 0, 'owner')`,
		`INSERT INTO books (id, title, created_at, updated_at) VALUES ('b', 'Synthetic Tide', 0, 0)`,
		`INSERT INTO book_files (id, book_id, format, relative_path, created_at) VALUES ('f', 'b', 'pdf', 'book.pdf', 0)`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return s
}

// searchAll follows a search to its end and returns every match.
func searchAll(t *testing.T, s *Service, q BookTextQuery) []BookTextMatch {
	t.Helper()
	var all []BookTextMatch
	for range 1000 {
		page, err := s.SearchBookText(context.Background(), "u", "b", q)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, page.Matches...)
		if !page.More {
			if page.NextSection != nil || page.NextOffset != nil {
				t.Fatalf("the last page continues at %v, %v", *page.NextSection, *page.NextOffset)
			}
			return all
		}
		if len(page.Matches) != q.Limit || page.NextSection == nil || page.NextOffset == nil {
			t.Fatalf("page = %+v, want %d matches and a place to continue", page, q.Limit)
		}
		q.StartSection, q.StartOffset = *page.NextSection, *page.NextOffset
	}
	t.Fatal("the search never ends")
	return nil
}

func TestSearchBookTextContinuesToTheLastMatch(t *testing.T) {
	// 50 pages make three sections, with five matches on each page.
	pages := make([]string, 50)
	for i := range pages {
		pages[i] = strings.Repeat("A lamp, a Lamp.\n", 2) + "lamp"
	}
	s := newTextService(t, testfixture.TextPDF(nil, pages...))
	whole := searchAll(t, s, BookTextQuery{Query: "lamp", Limit: 1000})
	if len(whole) != 250 {
		t.Fatalf("%d matches, want 250", len(whole))
	}
	for _, limit := range []int{1, 7, 50, 100, 250} {
		if got := searchAll(t, s, BookTextQuery{Query: "lamp", Limit: limit}); !slices.Equal(got, whole) {
			t.Errorf("limit %d: %d matches differ from the %d of one search", limit, len(got), len(whole))
		}
	}

	// The reader's place still ends a search that continues.
	if _, err := s.db.Exec(`INSERT INTO user_book_progress_log (id, user_id, book_id, progress_percent, source, occurred_at, created_at) VALUES ('p', 'u', 'b', 50, 'manual', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	got := searchAll(t, s, BookTextQuery{Query: "lamp", Limit: 50, UntilReaderPosition: true})
	samePlace := func(a, b BookTextMatch) bool { return a.Section == b.Section && a.Offset == b.Offset }
	if !slices.EqualFunc(got, whole[:125], samePlace) {
		t.Errorf("%d matches before the reader's place, want 125", len(got))
	}

	if _, err := s.SearchBookText(context.Background(), "u", "b", BookTextQuery{Query: "lamp", Limit: 1, StartSection: 4}); err == nil {
		t.Error("a section past the end did not fail")
	}
	past, err := s.SearchBookText(context.Background(), "u", "b", BookTextQuery{Query: "lamp", Limit: 1000, StartSection: 2, StartOffset: 1 << 30})
	if err != nil || len(past.Matches) != 50 || past.Matches[0].Section != 3 {
		t.Errorf("an offset past the end of section 2 found %+v, %v", past, err)
	}
}

// Folding makes several characters out of one, so matches can start or end
// inside a character. Each start must still lead back to the same matches.
func TestPhraseMatchesContinueFromAnyMatch(t *testing.T) {
	for _, tc := range []struct {
		text, needle string
		want         string
	}{
		{"Café CAFE cafe\u0301", "cafe", "[0 5 10]"},
		{"aaaaa", "aa", "[0 2]"},
		{"…", ".", "[0]"},
		{".………", "..", "[0 2 3]"},
		{"ﬃ off ﬀ", "f", "[0 3 4 6]"},
		{"日本 日本", "本", "[1 4]"},
		{"none", "x", "[]"},
	} {
		starts := func(offset int) []int {
			out := []int{}
			for start := range phraseMatches([]rune(tc.text), []rune(tc.needle), offset) {
				out = append(out, start)
			}
			return out
		}
		whole := starts(0)
		if fmt.Sprint(whole) != tc.want {
			t.Errorf("%q in %q = %v, want %s", tc.needle, tc.text, whole, tc.want)
		}
		for i, start := range whole {
			if rest := starts(start); !slices.Equal(rest, whole[i:]) {
				t.Errorf("%q in %q from %d = %v, want %v", tc.needle, tc.text, start, rest, whole[i:])
			}
		}
	}
}

func TestBookTextOfAPDFThatIsTooLong(t *testing.T) {
	pages := make([]string, 12_500)
	pages[0], pages[9_999], pages[10_000] = "The first lamp.", "The last lamp.", "A lamp too far."
	s := newTextService(t, testfixture.TextPDF(nil, pages...))
	if _, err := s.db.Exec(`INSERT INTO user_book_progress_log (id, user_id, book_id, progress_percent, source, occurred_at, created_at) VALUES ('p', 'u', 'b', 40, 'manual', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	outline, err := s.ListBookSections(context.Background(), "u", "b")
	if err != nil {
		t.Fatal(err)
	}
	// Percentages count from the whole PDF: 40% is page 5,000, in section 250.
	last := outline.Sections[len(outline.Sections)-1]
	if !outline.Incomplete || len(outline.Sections) != 500 || last.StartPercent < 79 || last.StartPercent > 80 {
		t.Errorf("incomplete = %v, %d sections, last = %+v", outline.Incomplete, len(outline.Sections), last)
	}
	if outline.ReaderPosition == nil || outline.ReaderPosition.Section != 250 {
		t.Errorf("position = %+v, want section 250", outline.ReaderPosition)
	}
	found, err := s.SearchBookText(context.Background(), "u", "b", BookTextQuery{Query: "lamp", Limit: 10})
	if err != nil || !found.Incomplete || len(found.Matches) != 2 || found.Matches[1].Page != 10_000 {
		t.Errorf("search = %+v, %v", found, err)
	}
}
