package books_test

import (
	"net/http"
	"slices"
	"testing"
)

// catalogKinds lists each catalog entity with the noun that ends its fixture
// names, such as "Open Press" for a publisher.
var catalogKinds = []struct {
	table, noun, key, label string
}{
	{"authors", "Author", "author", "Author"},
	{"publishers", "Press", "publisher", "Publisher"},
	{"series", "Series", "series", "Series"},
	{"tags", "Tag", "tag", "Tag"},
	{"genres", "Genre", "genre", "Genre"},
}

func (e *readingEnv) catalogBook(title, prefix string, extraTags ...string) string {
	e.t.Helper()
	var out struct {
		Data struct {
			Book struct {
				ID string `json:"id"`
			} `json:"book"`
		} `json:"data"`
	}
	e.do(http.MethodPost, "/api/books", map[string]any{
		"title": title, "authors": []string{prefix + " Author"},
		"publisherName": prefix + " Press", "seriesName": prefix + " Series",
		"tags": append([]string{prefix + " Tag"}, extraTags...), "genres": []string{prefix + " Genre"},
	}, &out)
	return out.Data.Book.ID
}

func (e *readingEnv) entityID(table, name string) string {
	e.t.Helper()
	var id string
	if err := e.db.QueryRow(`SELECT id FROM `+table+` WHERE name = ?`, name).Scan(&id); err != nil {
		e.t.Fatalf("find %s %q: %v", table, name, err)
	}
	return id
}

func (e *readingEnv) entityCount(table, name string) int {
	e.t.Helper()
	var n int
	if err := e.db.QueryRow(`SELECT count(*) FROM `+table+` WHERE name = ?`, name).Scan(&n); err != nil {
		e.t.Fatalf("count %s %q: %v", table, name, err)
	}
	return n
}

func names(records any) []string {
	var out []string
	for _, record := range records.([]any) {
		out = append(out, record.(map[string]any)["name"].(string))
	}
	return out
}

func TestCatalogEntitiesFollowTagVisibility(t *testing.T) {
	owner := newBooksTestEnv(t, "catalog-entities.db", "catalog-entities-secret-0123456789abcdef")
	owner.do(http.MethodPost, "/api/auth/sign-up/email", map[string]any{
		"name": "Entity Owner", "email": "entity-owner@example.invalid", "password": "SyntheticPassword123!",
	}, nil)
	owner.catalogBook("Open Book", "Open")
	owner.catalogBook("Hidden Book", "Hidden")
	reader := owner.newReader("Entity Reader", "entity-reader@example.invalid")
	if _, err := owner.db.Exec(`INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		SELECT u.id, t.id, 'block', 0 FROM users u, tags t
		WHERE u.email = 'entity-reader@example.invalid' AND t.name = 'Hidden Tag'`); err != nil {
		t.Fatalf("seed rule: %v", err)
	}

	for _, kind := range catalogKinds {
		open, hidden := "Open "+kind.noun, "Hidden "+kind.noun

		resp, body := reader.doJSON(http.MethodGet, "/api/"+kind.table+"/"+owner.entityID(kind.table, open)+"/books", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s visible books = %d %v", kind.table, resp.StatusCode, body)
		}
		data := body["data"].(map[string]any)
		if got := data[kind.key].(map[string]any)["name"]; got != open {
			t.Fatalf("%s entity = %v, want %s", kind.table, got, open)
		}
		var titles []string
		for _, book := range data["books"].([]any) {
			titles = append(titles, book.(map[string]any)["title"].(string))
		}
		if !slices.Equal(titles, []string{"Open Book"}) {
			t.Fatalf("%s books = %v", kind.table, titles)
		}

		resp, body = reader.doJSON(http.MethodGet, "/api/"+kind.table+"/"+owner.entityID(kind.table, hidden)+"/books", nil)
		if resp.StatusCode != http.StatusNotFound || body["message"] != kind.label+" not found" {
			t.Fatalf("%s hidden books = %d %v", kind.table, resp.StatusCode, body)
		}

		resp, body = reader.doJSON(http.MethodGet, "/api/"+kind.table, nil)
		if got := names(body["data"].(map[string]any)[kind.table]); resp.StatusCode != http.StatusOK || !slices.Equal(got, []string{open}) {
			t.Fatalf("%s list = %d %v", kind.table, resp.StatusCode, got)
		}

		resp, body = reader.doJSON(http.MethodGet, "/api/search?q="+kind.noun, nil)
		buckets := body["data"].(map[string]any)["buckets"].(map[string]any)
		if got := names(buckets[kind.table]); resp.StatusCode != http.StatusOK || !slices.Equal(got, []string{open}) {
			t.Fatalf("%s global search = %d %v", kind.table, resp.StatusCode, got)
		}

		if resp, _ := reader.doJSON(http.MethodGet, "/api/"+kind.table+"/search?q="+kind.noun, nil); resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("reader %s admin search = %d, want 401", kind.table, resp.StatusCode)
		}
		resp, body = owner.doJSON(http.MethodGet, "/api/"+kind.table+"/search?q="+kind.noun, nil)
		if got := names(body["data"].(map[string]any)["results"]); resp.StatusCode != http.StatusOK || !slices.Equal(got, []string{open, hidden}) {
			t.Fatalf("owner %s admin search = %d %v", kind.table, resp.StatusCode, got)
		}
	}
}

func TestGlobalSearchFindsOnlyTheReadersOwnShelves(t *testing.T) {
	owner := newBooksTestEnv(t, "search-shelves.db", "search-shelves-secret-0123456789abcdef")
	owner.do(http.MethodPost, "/api/auth/sign-up/email", map[string]any{
		"name": "Shelf Owner", "email": "shelf-owner@example.invalid", "password": "SyntheticPassword123!",
	}, nil)
	reader := owner.newReader("Shelf Reader", "shelf-reader@example.invalid")
	if _, err := owner.db.Exec(`INSERT INTO personal_shelves (id, owner_id, name, created_at)
		SELECT u.email || ':a', u.id, 'Winter of ' || u.name, 0 FROM users u
		UNION ALL SELECT u.email || ':b', u.id, 'Winter', 0 FROM users u
		UNION ALL SELECT u.email || ':c', u.id, '100% finished', 0 FROM users u`); err != nil {
		t.Fatalf("seed shelves: %v", err)
	}

	search := func(env *readingEnv, q string) []string {
		t.Helper()
		resp, body := env.doJSON(http.MethodGet, "/api/search?q="+q, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("search %q = %d %v", q, resp.StatusCode, body)
		}
		return names(body["data"].(map[string]any)["buckets"].(map[string]any)["shelves"])
	}
	// The owner is an Admin, and still sees only their own shelves.
	if got, want := search(owner, "winter"), []string{"Winter", "Winter of Shelf Owner"}; !slices.Equal(got, want) {
		t.Fatalf("owner shelves = %v, want %v", got, want)
	}
	if got, want := search(reader, "winter"), []string{"Winter", "Winter of Shelf Reader"}; !slices.Equal(got, want) {
		t.Fatalf("reader shelves = %v, want %v", got, want)
	}
	// LIKE wildcards in the query are literal.
	if got, want := search(reader, "%25"), []string{"100% finished"}; !slices.Equal(got, want) {
		t.Fatalf("wildcard shelves = %v, want %v", got, want)
	}
}

func TestRemovingLastBookLinkDeletesOrphanedEntities(t *testing.T) {
	owner := newBooksTestEnv(t, "catalog-orphans.db", "catalog-orphans-secret-0123456789abcdef")
	owner.do(http.MethodPost, "/api/auth/sign-up/email", map[string]any{
		"name": "Orphan Owner", "email": "orphan-owner@example.invalid", "password": "SyntheticPassword123!",
	}, nil)
	first := owner.catalogBook("First", "Shared")
	second := owner.catalogBook("Second", "Shared")
	only := owner.catalogBook("Third", "Only", "Ruled Tag")
	owner.newReader("Ruled Reader", "ruled-reader@example.invalid")
	if _, err := owner.db.Exec(`INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		SELECT u.id, t.id, 'allow', 0 FROM users u, tags t
		WHERE u.email = 'ruled-reader@example.invalid' AND t.name = 'Ruled Tag'`); err != nil {
		t.Fatalf("seed rule: %v", err)
	}
	expect := func(step, prefix string, want int) {
		t.Helper()
		for _, kind := range catalogKinds {
			if got := owner.entityCount(kind.table, prefix+" "+kind.noun); got != want {
				t.Fatalf("%s: %s %q count = %d, want %d", step, kind.table, prefix+" "+kind.noun, got, want)
			}
		}
	}
	replace := map[string]any{
		"authors": []string{"Fresh Author"}, "publisherName": "Fresh Press", "seriesName": "Fresh Series",
		"tags": []string{"Fresh Tag"}, "genres": []string{"Fresh Genre"},
	}

	owner.do(http.MethodPut, "/api/books/"+first, replace, nil)
	expect("update a book that shares its entities", "Shared", 1)
	expect("update a book that shares its entities", "Fresh", 1)

	owner.do(http.MethodPut, "/api/books/"+only, replace, nil)
	expect("update the last book of each entity", "Only", 0)
	if got := owner.entityCount("tags", "Ruled Tag"); got != 1 {
		t.Fatalf("a tag in a visibility rule was deleted: count = %d", got)
	}

	owner.do(http.MethodDelete, "/api/books/"+second, nil, nil)
	expect("delete the last book of each entity", "Shared", 0)
	owner.do(http.MethodDelete, "/api/books/"+first, nil, nil)
	expect("delete a book that shares its entities", "Fresh", 1)
	owner.do(http.MethodDelete, "/api/books/"+only, nil, nil)
	expect("delete the last book of each entity", "Fresh", 0)
}
