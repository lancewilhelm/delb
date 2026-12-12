package books_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"testing"
)

type bookPage struct {
	Books      []json.RawMessage `json:"books"`
	NextCursor *string           `json:"nextCursor"`
}

// pages follows nextCursor from path one book at a time and returns every
// page in order.
func (e *readingEnv) pages(path string, query url.Values) []bookPage {
	e.t.Helper()
	var out []bookPage
	query = maps.Clone(query)
	query.Set("limit", "1")
	for range 10 {
		var resp struct {
			Data bookPage `json:"data"`
		}
		e.do(http.MethodGet, path+"?"+query.Encode(), nil, &resp)
		out = append(out, resp.Data)
		if resp.Data.NextCursor == nil {
			return out
		}
		query.Set("cursor", *resp.Data.NextCursor)
	}
	e.t.Fatalf("%s never ran out of pages", path)
	return nil
}

func pageIDs(t *testing.T, pages []bookPage) []string {
	t.Helper()
	var ids []string
	for _, page := range pages {
		for _, raw := range page.Books {
			var book struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(raw, &book); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, book.ID)
		}
	}
	return ids
}

// Entity book lists page and enrich exactly like the library list.
func TestEntityBookPagesMatchLibraryPages(t *testing.T) {
	owner := newBooksTestEnv(t, "book-pages.db", "book-pages-secret-0123456789abcdef0123")
	owner.do(http.MethodPost, "/api/auth/sign-up/email", map[string]any{
		"name": "Page Owner", "email": "page-owner@example.invalid", "password": "SyntheticPassword123!",
	}, nil)
	var ids []string
	for _, book := range []map[string]any{
		{"title": "Bravo", "pages": 300, "published": "2001-04-01"},
		{"title": "alpha", "pages": 120, "published": "1999-01-01"},
		{"title": "Charlie", "pages": 300, "published": "2010-09-09"},
		{"title": "Delta", "published": "1980-01-01"},
	} {
		book["authors"] = []string{"Paging Author"}
		book["publisherName"] = "Paging Press"
		book["tags"] = []string{"paging"}
		book["genres"] = []string{"Paging Genre"}
		var out struct {
			Data struct {
				Book struct {
					ID string `json:"id"`
				} `json:"book"`
			} `json:"data"`
		}
		owner.do(http.MethodPost, "/api/books", book, &out)
		ids = append(ids, out.Data.Book.ID)
	}
	owner.setStatus(ids[0], map[string]any{"status": "finished", "startedAt": "2024-01-01", "finishedAt": "2024-03-01"})
	owner.setStatus(ids[2], map[string]any{"status": "finished", "startedAt": "2024-01-01", "finishedAt": "2024-02-01"})
	owner.setStatus(ids[3], map[string]any{"status": "reading", "startedAt": "2024-01-01"})

	reader := owner.newReader("Page Reader", "page-reader@example.invalid")
	if _, err := owner.db.Exec(`
		INSERT INTO tags (id, name, created_at, updated_at) VALUES ('t-hidden', 'hidden', 0, 0);
		INSERT INTO book_tags (book_id, tag_id) VALUES (?, 't-hidden');
		INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		SELECT id, 't-hidden', 'block', 0 FROM users WHERE email = 'page-reader@example.invalid'`, ids[1]); err != nil {
		t.Fatalf("seed rule: %v", err)
	}
	reader.setStatus(ids[2], map[string]any{"status": "finished", "startedAt": "2024-01-01", "finishedAt": "2024-05-01"})

	entityPaths := []string{
		"/api/authors/" + owner.entityID("authors", "Paging Author") + "/books",
		"/api/publishers/" + owner.entityID("publishers", "Paging Press") + "/books",
		"/api/tags/" + owner.entityID("tags", "paging") + "/books",
		"/api/genres/" + owner.entityID("genres", "Paging Genre") + "/books",
	}
	for _, tc := range []struct {
		name    string
		env     *readingEnv
		visible []string
	}{
		{"owner", owner, ids},
		{"reader", reader, []string{ids[0], ids[2], ids[3]}},
	} {
		for _, sort := range []string{"dateAdded", "alphabetical", "publishedDate", "pages", "dateFinished"} {
			for _, dir := range []string{"asc", "desc"} {
				query := url.Values{"sort": {sort}, "sortDir": {dir}}
				library := tc.env.pages("/api/books", query)
				got := pageIDs(t, library)
				sorted := slices.Clone(got)
				slices.Sort(sorted)
				want := slices.Clone(tc.visible)
				slices.Sort(want)
				if !slices.Equal(sorted, want) {
					t.Fatalf("%s %s %s library ids = %v, want each of %v once", tc.name, sort, dir, got, tc.visible)
				}
				query.Set("idsOnly", "1")
				if idsOnly := pageIDs(t, tc.env.pages("/api/books", query)); !slices.Equal(idsOnly, got) {
					t.Fatalf("%s %s %s idsOnly = %v, want %v", tc.name, sort, dir, idsOnly, got)
				}
				query.Del("idsOnly")
				wantJSON, _ := json.Marshal(library)
				for _, path := range entityPaths {
					gotJSON, _ := json.Marshal(tc.env.pages(path, url.Values{"sort": {sort}, "sortDir": {dir}}))
					if string(gotJSON) != string(wantJSON) {
						t.Fatalf("%s %s %s %s pages\n got %s\nwant %s", tc.name, path, sort, dir, gotJSON, wantJSON)
					}
				}
			}
		}
	}
}
