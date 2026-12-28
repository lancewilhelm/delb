package books_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

type facetsDTO struct {
	Total   int               `json:"total"`
	Labels  map[string]string `json:"labels"`
	Options []struct {
		Value string `json:"value"`
		Label string `json:"label"`
		Count int    `json:"count"`
	} `json:"options"`
}

func (e *readingEnv) facets(query url.Values) facetsDTO {
	e.t.Helper()
	var out struct {
		Data facetsDTO `json:"data"`
	}
	e.do(http.MethodGet, "/api/books/facets?"+query.Encode(), nil, &out)
	return out.Data
}

// optionCounts maps each option's label, or its value when it has none.
func (f facetsDTO) optionCounts() map[string]int {
	counts := map[string]int{}
	for _, o := range f.Options {
		key := o.Label
		if key == "" {
			key = o.Value
		}
		counts[key] = o.Count
	}
	return counts
}

func filterFixture(t *testing.T) *readingEnv {
	env := newReadingEnv(t)
	for _, b := range []struct {
		title, author, series, status string
		pages                         int
		genres, tags                  []string
	}{
		{"Salt", "Maren Oldacre", "Example Cycle", "to_be_read", 100, []string{"Fantasy"}, []string{"Club"}},
		{"Tide", "Maren Oldacre", "Example Cycle", "finished", 300, []string{"Fantasy", "Adventure"}, nil},
		{"Orbit", "Teodor Vance", "", "", 500, []string{"Science Fiction"}, []string{"Club"}},
		{"Quiet", "Ines Calloway", "", "", 0, nil, nil},
	} {
		id := env.book(b.title)
		fields := map[string]any{"authors": []string{b.author}, "genres": b.genres, "tags": b.tags, "pages": b.pages}
		if b.series != "" {
			fields["seriesName"] = b.series
		}
		if code := env.jsonStatus(http.MethodPut, "/api/books/"+id, fields); code != http.StatusOK {
			t.Fatalf("PUT %s returned %d", b.title, code)
		}
		if b.status != "" {
			env.setStatus(id, map[string]any{"status": b.status})
		}
	}
	return env
}

func TestBookFiltersCombine(t *testing.T) {
	env := filterFixture(t)
	fantasy, scifi := env.entityID("genres", "Fantasy"), env.entityID("genres", "Science Fiction")
	club := env.entityID("tags", "Club")
	maren := env.entityID("authors", "Maren Oldacre")
	series := env.entityID("series", "Example Cycle")
	for _, tc := range []struct {
		query url.Values
		want  []string
	}{
		{url.Values{"genres": {fantasy}}, []string{"Salt", "Tide"}},
		{url.Values{"genres": {fantasy + "," + scifi}}, []string{"Orbit", "Salt", "Tide"}},
		{url.Values{"genres": {fantasy + "," + scifi}, "status": {"to_be_read,none"}}, []string{"Orbit", "Salt"}},
		{url.Values{"genres": {"none"}}, []string{"Quiet"}},
		{url.Values{"tags": {club}, "authors": {maren}}, []string{"Salt"}},
		{url.Values{"series": {series + ",none"}, "lengths": {"medium,long"}}, []string{"Orbit", "Tide"}},
		{url.Values{"lengths": {"none"}}, []string{"Quiet"}},
		{url.Values{"files": {"none"}, "title": {"i"}}, []string{"Orbit", "Quiet", "Tide"}},
		{url.Values{"files": {"epub,pdf"}}, nil},
		{url.Values{"genres": {"gone"}}, nil},
	} {
		got := env.listTitles(tc.query)
		slices.Sort(got)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%v = %v, want %v", tc.query, got, tc.want)
		}
		if total := env.facets(tc.query).Total; total != len(tc.want) {
			t.Errorf("%v total = %d, want %d", tc.query, total, len(tc.want))
		}
	}
	for _, query := range []string{"lengths=huge", "files=exe", "status=bad", "genres=" + manyValues(201)} {
		if code := env.jsonStatus(http.MethodGet, "/api/books?"+query, nil); code != http.StatusBadRequest {
			t.Errorf("%.40s returned %d, want 400", query, code)
		}
	}
}

func manyValues(n int) string {
	values := make([]string, n)
	for i := range values {
		values[i] = strings.Repeat("x", i+1)
	}
	return strings.Join(values, ",")
}

func TestBookFacetCounts(t *testing.T) {
	env := filterFixture(t)
	fantasy := env.entityID("genres", "Fantasy")
	expect := func(query url.Values, want map[string]int) {
		t.Helper()
		got := env.facets(query).optionCounts()
		for key, n := range want {
			if got[key] != n {
				t.Errorf("%v: %s = %d, want %d (all: %v)", query, key, got[key], n, got)
			}
		}
	}
	// A filter does not narrow its own options, but every other filter does.
	expect(url.Values{"facet": {"genres"}, "genres": {fantasy}},
		map[string]int{"Fantasy": 2, "Adventure": 1, "Science Fiction": 1, "none": 1})
	expect(url.Values{"facet": {"genres"}, "status": {"finished"}},
		map[string]int{"Fantasy": 1, "Adventure": 1, "Science Fiction": 0, "none": 0})
	expect(url.Values{"facet": {"status"}, "genres": {fantasy}, "status": {"finished"}},
		map[string]int{"to_be_read": 1, "finished": 1, "none": 0})
	expect(url.Values{"facet": {"lengths"}}, map[string]int{"short": 1, "medium": 1, "long": 1, "none": 1})
	expect(url.Values{"facet": {"files"}}, map[string]int{"has": 0, "none": 4})
	expect(url.Values{"facet": {"series"}}, map[string]int{"Example Cycle": 2, "none": 2})
	if got := env.facets(url.Values{"facet": {"authors"}, "q": {"mar"}}); len(got.Options) != 1 || got.Options[0].Label != "Maren Oldacre" {
		t.Errorf("author search = %+v", got.Options)
	}
	if got := env.facets(url.Values{"genres": {fantasy + ",gone"}}); len(got.Labels) != 1 || got.Labels[fantasy] != "Fantasy" {
		t.Errorf("labels = %v", got.Labels)
	}
	if code := env.jsonStatus(http.MethodGet, "/api/books/facets?facet=owners", nil); code != http.StatusBadRequest {
		t.Errorf("unknown facet returned %d", code)
	}
}

func TestBookFacetsHideOtherReadersAndHiddenBooks(t *testing.T) {
	owner := filterFixture(t)
	reader := owner.newReader("Reader", "facet-reader@example.invalid")
	bulkExec(t, owner, `INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		SELECT u.id, t.id, 'block', 0 FROM users u CROSS JOIN tags t
		WHERE u.email = 'facet-reader@example.invalid' AND t.name = 'Club'`)
	scifi := owner.entityID("genres", "Science Fiction")

	if got := reader.facets(url.Values{"facet": {"genres"}}); got.Total != 2 || got.optionCounts()["Science Fiction"] != 0 {
		t.Fatalf("hidden books are counted: %+v", got)
	}
	if got := reader.facets(url.Values{"genres": {scifi}}); got.Total != 0 || len(got.Labels) != 0 {
		t.Fatalf("a hidden genre is named: %+v", got)
	}
	if got := reader.facets(url.Values{"facet": {"status"}}).optionCounts(); got["none"] != 2 || got["finished"] != 0 {
		t.Fatalf("another reader's status is counted: %v", got)
	}
}

type savedFilterDTO struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Query string `json:"query"`
}

func (e *readingEnv) savedFilters() []savedFilterDTO {
	e.t.Helper()
	var out struct {
		Data struct {
			Filters []savedFilterDTO `json:"filters"`
		} `json:"data"`
	}
	e.do(http.MethodGet, "/api/saved-filters", nil, &out)
	return out.Data.Filters
}

func TestSavedFiltersArePrivateAndReplaceByName(t *testing.T) {
	owner := filterFixture(t)
	reader := owner.newReader("Reader", "saved-reader@example.invalid")
	save := func(e *readingEnv, name, query string) int {
		return e.jsonStatus(http.MethodPost, "/api/saved-filters", map[string]any{"name": name, "query": query})
	}
	if code := save(owner, " Short  reads ", "lengths=short"); code != http.StatusOK {
		t.Fatalf("save returned %d", code)
	}
	save(owner, "Short reads", "lengths=short%2Cmedium")
	got := owner.savedFilters()
	if len(got) != 1 || got[0].Name != "Short reads" || got[0].Query != "lengths=short%2Cmedium" {
		t.Fatalf("saved filters = %+v", got)
	}
	if others := reader.savedFilters(); others == nil || len(others) != 0 {
		t.Fatalf("reader sees %+v", others)
	}
	if code := reader.jsonStatus(http.MethodDelete, "/api/saved-filters/"+got[0].ID, nil); code != http.StatusNotFound {
		t.Fatalf("deleting another reader's filter returned %d", code)
	}
	for _, bad := range [][2]string{{"", "lengths=short"}, {strings.Repeat("n", 81), "lengths=short"}, {"Empty", ""}, {"Bad", "lengths=huge"}, {"Shelf", "shelfId=x"}} {
		if code := save(owner, bad[0], bad[1]); code != http.StatusBadRequest {
			t.Errorf("save %q %q returned %d, want 400", bad[0], bad[1], code)
		}
	}
	if code := owner.jsonStatus(http.MethodDelete, "/api/saved-filters/"+got[0].ID, nil); code != http.StatusOK {
		t.Fatalf("delete returned %d", code)
	}
	for i := range 50 {
		save(owner, strings.Repeat("f", i+1), "status=none")
	}
	if code := save(owner, "One more", "status=none"); code != http.StatusConflict {
		t.Fatalf("save past the limit returned %d", code)
	}
	if code := save(owner, "f", "status=finished"); code != http.StatusOK {
		t.Fatalf("replacing at the limit returned %d", code)
	}
}

func TestMergingATermMovesSavedFilters(t *testing.T) {
	env := filterFixture(t)
	source, target := env.entityID("genres", "Adventure"), env.entityID("genres", "Fantasy")
	env.do(http.MethodPost, "/api/saved-filters", map[string]any{"name": "Quests", "query": "genres=" + source}, nil)
	env.do(http.MethodPost, "/api/genres/"+source+"/merge", map[string]any{"targetId": target}, nil)
	if got := env.savedFilters(); got[0].Query != "genres="+target {
		t.Fatalf("query = %s", got[0].Query)
	}
}
