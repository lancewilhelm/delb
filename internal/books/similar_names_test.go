package books_test

import (
	"net/http"
	"slices"
	"testing"
)

const similarNamesPath = "/api/settings/admin/similar-names"

func (e *readingEnv) similarNames() [][]string {
	e.t.Helper()
	var out struct {
		Data struct {
			Groups []struct {
				Kind  string `json:"kind"`
				Names []struct {
					Name      string `json:"name"`
					BookCount int    `json:"bookCount"`
				} `json:"names"`
			} `json:"groups"`
		} `json:"data"`
	}
	e.do(http.MethodGet, similarNamesPath, nil, &out)
	groups := [][]string{}
	for _, group := range out.Data.Groups {
		names := []string{group.Kind}
		for _, name := range group.Names {
			names = append(names, name.Name)
		}
		groups = append(groups, names)
	}
	return groups
}

func (e *readingEnv) wantSimilar(when string, want ...[]string) {
	e.t.Helper()
	if got := e.similarNames(); !slices.EqualFunc(got, want, slices.Equal) {
		e.t.Fatalf("%s: similar names = %q, want %q", when, got, want)
	}
}

func TestSimilarNames(t *testing.T) {
	e := newReadingEnv(t)
	for title, fields := range map[string]map[string]any{
		"One":   {"authors": []string{"Maren Oldacre"}, "seriesName": "Hollis & Wren", "publisherName": "Tallow & Finch"},
		"Two":   {"authors": []string{"Maren Oldacre"}, "seriesName": "Hollis & Wren", "publisherName": "Tallow & Finch"},
		"Three": {"authors": []string{"M. Oldacre"}, "seriesName": "Hollis and Wren", "publisherName": "Tallow and Finch Ltd"},
		"Four":  {"authors": []string{"Mark Oldacre"}},
	} {
		e.do(http.MethodPut, "/api/books/"+e.book(title), fields, nil)
	}
	series := []string{"series", "Hollis & Wren", "Hollis and Wren"}
	publishers := []string{"publishers", "Tallow & Finch", "Tallow and Finch Ltd"}
	e.wantSimilar("at first", []string{"authors", "Maren Oldacre", "M. Oldacre"}, series, publishers)

	reader := e.newReader("Plain Reader", "plain@example.invalid")
	if code := reader.jsonStatus(http.MethodGet, similarNamesPath, nil); code != http.StatusForbidden {
		t.Errorf("reader list = %d, want 403", code)
	}
	maren, initial, mark := e.entityID("authors", "Maren Oldacre"), e.entityID("authors", "M. Oldacre"), e.entityID("authors", "Mark Oldacre")
	dismiss := func(kind string, ids ...string) map[string]any { return map[string]any{"kind": kind, "ids": ids} }
	if code := reader.jsonStatus(http.MethodPost, similarNamesPath+"/dismiss", dismiss("authors", maren, initial)); code != http.StatusForbidden {
		t.Errorf("reader dismiss = %d, want 403", code)
	}
	for _, body := range []map[string]any{
		dismiss("authors", maren, maren), dismiss("tags", maren, initial), dismiss("nonsense", maren, initial),
		{"kind": "authors", "ids": []string{maren, initial}, "id": mark},
	} {
		if code := e.jsonStatus(http.MethodPost, similarNamesPath+"/dismiss", body); code != http.StatusBadRequest {
			t.Errorf("dismiss %v = %d, want 400", body, code)
		}
	}

	// The initial also fits the other author, which is offered next.
	e.do(http.MethodPost, similarNamesPath+"/dismiss", dismiss("authors", maren, initial), nil)
	e.wantSimilar("after the first dismissal", []string{"authors", "Mark Oldacre", "M. Oldacre"}, series, publishers)

	// Merging keeps the answer: Mark is now not the same as Maren's initial.
	e.do(http.MethodPost, "/api/authors/"+initial+"/merge", map[string]any{"targetId": mark}, nil)
	e.do(http.MethodPatch, "/api/authors/"+mark, map[string]any{"name": "M. Oldacre"}, nil)
	e.wantSimilar("after the merge", series, publishers)

	e.do(http.MethodPost, similarNamesPath+"/dismiss", dismiss("series", e.entityID("series", "Hollis & Wren"), e.entityID("series", "Hollis and Wren")), nil)
	e.wantSimilar("after the series dismissal", publishers)
}

func TestDismissOneSimilarName(t *testing.T) {
	e := newReadingEnv(t)
	ids := []string{}
	for _, name := range []string{"Maren Oldacre", "Oldacre, Maren", "M. Oldacre"} {
		e.do(http.MethodPut, "/api/books/"+e.book("Book by "+name), map[string]any{"authors": []string{name}}, nil)
		ids = append(ids, e.entityID("authors", name))
	}
	e.wantSimilar("at first", []string{"authors", "Maren Oldacre", "M. Oldacre", "Oldacre, Maren"})
	e.do(http.MethodPost, similarNamesPath+"/dismiss", map[string]any{"kind": "authors", "ids": ids, "id": ids[2]}, nil)
	e.wantSimilar("without the initial", []string{"authors", "Maren Oldacre", "Oldacre, Maren"})
}
