package books_test

import (
	"net/http"
	"slices"
	"testing"
)

type seriesBookDTO struct {
	Title           string   `json:"title"`
	SeriesIndex     *float64 `json:"seriesIndex"`
	Status          *string  `json:"status"`
	ProgressPercent *float64 `json:"progressPercent"`
	Formats         []string `json:"formats"`
}

func (e *readingEnv) seriesBooks(seriesID string) []seriesBookDTO {
	e.t.Helper()
	var out struct {
		Data struct {
			Books []seriesBookDTO `json:"books"`
		} `json:"data"`
	}
	e.do(http.MethodGet, "/api/series/"+seriesID+"/books", nil, &out)
	return out.Data.Books
}

func TestSeriesBooksOrderVisibilityAndOwnReadingState(t *testing.T) {
	owner := newReadingEnv(t)
	reader := owner.newReader("Reader", "series-reader@example.invalid")
	add := func(title string, fields map[string]any) string {
		t.Helper()
		id := owner.book(title)
		fields["seriesName"] = "Example Cycle"
		if status := owner.jsonStatus(http.MethodPut, "/api/books/"+id, fields); status != http.StatusOK {
			t.Fatalf("PUT %s returned %d", title, status)
		}
		return id
	}
	add("Unnumbered", map[string]any{})
	add("Ten", map[string]any{"seriesIndex": 10})
	second := add("Two", map[string]any{"seriesIndex": 2})
	add("Between", map[string]any{"seriesIndex": 1.5})
	add("Hidden", map[string]any{"seriesIndex": 3, "tags": []string{"Hidden Tag"}})
	first := add("One", map[string]any{"seriesIndex": 1})
	bulkExec(t, owner, `INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		SELECT u.id, t.id, 'block', 0 FROM users u CROSS JOIN tags t
		WHERE u.email = 'series-reader@example.invalid' AND t.name = 'Hidden Tag'`)
	reader.setStatus(first, map[string]any{"status": "finished"})
	reader.setStatus(second, map[string]any{"status": "reading"})
	reader.addProgressLog(second, 38)

	id := owner.entityID("series", "Example Cycle")
	titles := func(books []seriesBookDTO) []string {
		var out []string
		for _, b := range books {
			out = append(out, b.Title)
		}
		return out
	}
	got := reader.seriesBooks(id)
	if want := []string{"One", "Between", "Two", "Ten", "Unnumbered"}; !slices.Equal(titles(got), want) {
		t.Fatalf("reader titles = %v, want %v", titles(got), want)
	}
	if got[0].Status == nil || *got[0].Status != "finished" || got[0].ProgressPercent != nil {
		t.Fatalf("finished book = %+v", got[0])
	}
	if got[2].ProgressPercent == nil || *got[2].ProgressPercent != 38 {
		t.Fatalf("book in progress = %+v", got[2])
	}
	all := owner.seriesBooks(id)
	if want := []string{"One", "Between", "Two", "Hidden", "Ten", "Unnumbered"}; !slices.Equal(titles(all), want) {
		t.Fatalf("owner titles = %v, want %v", titles(all), want)
	}
	for _, b := range all {
		if b.Status != nil || b.ProgressPercent != nil {
			t.Fatalf("owner sees another reader's state: %+v", b)
		}
	}
}

func TestSeriesBooksAreNotPaged(t *testing.T) {
	env := newReadingEnv(t)
	env.book("Seed")
	bulkExec(t, env, `INSERT INTO series (id, name, created_at, updated_at) VALUES ('long', 'Long Example', 1, 1)`)
	bulkExec(t, env, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 230)
		INSERT INTO books (id, title, sort_title, series_id, series_index, created_at, updated_at)
		SELECT 'long-' || i, 'Volume ' || i, 'volume ' || i, 'long', i, 1, 1 FROM n`)
	got := env.seriesBooks("long")
	if len(got) != 230 || *got[0].SeriesIndex != 1 || *got[229].SeriesIndex != 230 {
		t.Fatalf("got %d books", len(got))
	}
}
