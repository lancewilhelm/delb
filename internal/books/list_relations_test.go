package books_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestBookListKeepsNamedRelationsAcrossLibraryAndBrowse(t *testing.T) {
	env := newBooksTestEnv(t, "list-relations.db", "list-relations-secret-0123456789abcdef")
	req := func(method, path string, body any) map[string]any {
		t.Helper()
		resp, result := env.doJSON(method, path, body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s %s returned %d: %v", method, path, resp.StatusCode, result)
		}
		return result
	}
	req(http.MethodPost, "/api/auth/sign-up/email", map[string]any{
		"name": "List Owner", "email": "list-owner@example.invalid", "password": "SyntheticPassword123!",
	})
	related := req(http.MethodPost, "/api/books", map[string]any{
		"title": "With relations", "authors": []string{"Zora Writer", "Ada Writer"},
		"publisherName": "Fixture Press", "seriesName": "Fixture Series",
		"tags": []string{"Zulu", "Alpha"}, "genres": []string{"Western", "Fantasy"},
	})["data"].(map[string]any)["book"].(map[string]any)["id"]
	standalone := req(http.MethodPost, "/api/books", map[string]any{
		"title": "Standalone", "authors": []string{"Ada Writer"},
	})["data"].(map[string]any)["book"].(map[string]any)["id"]

	find := func(result map[string]any, id any) map[string]any {
		t.Helper()
		for _, record := range result["data"].(map[string]any)["books"].([]any) {
			book := record.(map[string]any)
			if book["id"] == id {
				return book
			}
		}
		t.Fatalf("missing book %v in %v", id, result)
		return nil
	}
	wantJSON := func(value any, want string) {
		t.Helper()
		got, err := json.Marshal(value)
		if err != nil || string(got) != want {
			t.Fatalf("got %s, want %s (%v)", got, want, err)
		}
	}
	library := req(http.MethodGet, "/api/books", nil)
	book := find(library, related)
	other := find(library, standalone)
	wantJSON(other["publisher"], "null")
	wantJSON(other["series"], "null")
	wantJSON(other["tags"], "[]")
	wantJSON(other["genres"], "[]")
	publisher := book["publisher"].(map[string]any)
	browse := req(http.MethodGet, "/api/publishers/"+publisher["id"].(string)+"/books", nil)
	for _, row := range []map[string]any{book, find(browse, related)} {
		wantJSON(row["authorNames"], `["Zora Writer","Ada Writer"]`)
		wantJSON(row["publisher"].(map[string]any)["name"], `"Fixture Press"`)
		wantJSON(row["series"].(map[string]any)["name"], `"Fixture Series"`)
		for field, want := range map[string]string{"tags": `["Alpha","Zulu"]`, "genres": `["Fantasy","Western"]`} {
			var names []any
			for _, record := range row[field].([]any) {
				names = append(names, record.(map[string]any)["name"])
			}
			wantJSON(names, want)
		}
	}
}

func TestListAuthorPositionTiesAndNulls(t *testing.T) {
	e := newReadingEnv(t)
	id := e.bookWithPages("Author order", 200)
	if _, err := e.db.Exec("UPDATE book_authors SET position = NULL WHERE book_id = ?", id); err != nil {
		t.Fatal(err)
	}
	check := func(first string) {
		t.Helper()
		var out struct {
			Data struct {
				Books []struct {
					Author      string
					AuthorNames []string
				}
			}
		}
		e.do(http.MethodGet, "/api/books", nil, &out)
		b := out.Data.Books[0]
		if b.Author != first || len(b.AuthorNames) != 2 || b.AuthorNames[0] != first {
			t.Fatalf("unexpected authors: %+v", b)
		}
	}
	check("Ada Example")
	if _, err := e.db.Exec("UPDATE book_authors SET position = 1 WHERE book_id = ? AND author_id IN (SELECT id FROM authors WHERE name = 'Ben Sample')", id); err != nil {
		t.Fatal(err)
	}
	check("Ben Sample")
}
