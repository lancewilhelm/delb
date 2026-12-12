package books_test

import (
	"net/http"
	"testing"
)

// Replacing a book through metadata import deletes the authors, genres,
// publisher, and series that no book uses afterward, and keeps the ones that
// another book still uses.
func TestMetadataImportReplaceExistingDeletesOrphans(t *testing.T) {
	env := newBooksTestEnv(t, "import-orphans.db", "import-orphans-secret-0123456789abcdef0123")
	env.do(http.MethodPost, "/api/auth/sign-up/email", map[string]any{
		"name": "Orphan Owner", "email": "orphan-owner@example.invalid", "password": "SyntheticPassword123!",
	}, nil)

	env.do(http.MethodPost, "/api/books", map[string]any{
		"title": "Neighbor", "authors": []string{"Shared Writer"}, "genres": []string{"Shared Genre"},
		"publisherName": "Shared House", "seriesName": "Shared Saga",
	}, nil)

	const endpoint = "/api/books/metadata-import/create"
	item := func(authors, categories []string, publisher, series string) map[string]any {
		return map[string]any{
			"id": "orphan-fixture",
			"volumeInfo": map[string]any{
				"title": "Imported", "authors": authors, "categories": categories,
				"publisher": publisher, "series": series,
				"industryIdentifiers": []map[string]string{{"type": "ISBN_13", "identifier": "9780000000019"}},
			},
		}
	}
	var imported struct {
		Data struct {
			Book struct {
				ID string `json:"id"`
			} `json:"book"`
		} `json:"data"`
	}
	env.do(http.MethodPost, endpoint, map[string]any{
		"provider": "googleBooks", "duplicateAction": "add_new",
		"item": item([]string{"Old Writer", "Shared Writer"}, []string{"Old Genre", "Shared Genre"}, "Old House", "Old Saga"),
	}, &imported)
	env.do(http.MethodPost, endpoint, map[string]any{
		"provider": "googleBooks", "duplicateAction": "replace_existing", "existingBookId": imported.Data.Book.ID,
		"item": item([]string{"New Writer"}, []string{"New Genre"}, "New House", "New Saga"),
	}, nil)

	for _, want := range []struct {
		table, name string
		count       int
	}{
		{"authors", "Old Writer", 0}, {"genres", "Old Genre", 0}, {"publishers", "Old House", 0}, {"series", "Old Saga", 0},
		{"authors", "Shared Writer", 1}, {"genres", "Shared Genre", 1}, {"publishers", "Shared House", 1}, {"series", "Shared Saga", 1},
		{"authors", "New Writer", 1}, {"genres", "New Genre", 1}, {"publishers", "New House", 1}, {"series", "New Saga", 1},
	} {
		if got := env.entityCount(want.table, want.name); got != want.count {
			t.Errorf("%s %q count = %d, want %d", want.table, want.name, got, want.count)
		}
	}
}
