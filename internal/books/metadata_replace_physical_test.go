package books_test

import (
	"net/http"
	"testing"
)

// TestMetadataReplaceExistingMarksPhysicalCopyOnlyWhenAsked pins that a
// replace_existing import rewrites the metadata and sets the physical copy
// flag only when the request asks for it.
func TestMetadataReplaceExistingMarksPhysicalCopyOnlyWhenAsked(t *testing.T) {
	env := newReadingEnv(t)
	const endpoint = "/api/books/metadata-import/create"
	item := func(title string) map[string]any {
		return map[string]any{
			"id": "physical-fixture",
			"volumeInfo": map[string]any{
				"title": title, "authors": []string{"Pat Writer"}, "pageCount": 120,
				"industryIdentifiers": []map[string]string{{"type": "ISBN_13", "identifier": "9780000000077"}},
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
		"provider": "googleBooks", "duplicateAction": "add_new", "item": item("First Title"),
	}, &imported)
	bookID := imported.Data.Book.ID

	for _, step := range []struct {
		title        string
		physical     bool
		wantPhysical int
	}{
		{"Second Title", false, 0},
		{"Third Title", true, 1},
		{"Fourth Title", false, 1},
	} {
		env.do(http.MethodPost, endpoint, map[string]any{
			"provider": "googleBooks", "duplicateAction": "replace_existing", "existingBookId": bookID,
			"hasPhysicalCopy": step.physical, "item": item(step.title),
		}, nil)
		var title string
		var pages, physical int
		if err := env.db.QueryRow(`SELECT title, pages, has_physical_copy FROM books WHERE id = ?`, bookID).Scan(&title, &pages, &physical); err != nil {
			t.Fatal(err)
		}
		if title != step.title || pages != 120 || physical != step.wantPhysical {
			t.Fatalf("after replace with hasPhysicalCopy=%v: title=%q pages=%d physical=%d, want %q 120 %d",
				step.physical, title, pages, physical, step.title, step.wantPhysical)
		}
	}
}
