package books_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// linkedNames returns the names of a kind that a book has, in credit order for
// authors.
func (e *readingEnv) linkedNames(table, bookID string) []string {
	e.t.Helper()
	query := map[string]string{
		"authors":    `SELECT e.name FROM book_authors l JOIN authors e ON e.id = l.author_id WHERE l.book_id = ? ORDER BY l.position`,
		"tags":       `SELECT e.name FROM book_tags l JOIN tags e ON e.id = l.tag_id WHERE l.book_id = ?`,
		"genres":     `SELECT e.name FROM book_genres l JOIN genres e ON e.id = l.genre_id WHERE l.book_id = ?`,
		"publishers": `SELECT e.name FROM books b JOIN publishers e ON e.id = b.publisher_id WHERE b.id = ?`,
		"series":     `SELECT e.name FROM books b JOIN series e ON e.id = b.series_id WHERE b.id = ?`,
	}[table]
	rows, err := e.db.Query(query, bookID)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, name)
	}
	return out
}

func TestRenameAndMergeEveryCatalogKind(t *testing.T) {
	e := newReadingEnv(t)
	first, second := e.catalogBook("First", "Kept"), e.catalogBook("Second", "Spare")
	reader := e.newReader("Plain Reader", "plain@example.invalid")

	for _, kind := range catalogKinds {
		kept, spare := "Kept "+kind.noun, "Spare "+kind.noun
		keptID, spareID := e.entityID(kind.table, kept), e.entityID(kind.table, spare)
		path := "/api/" + kind.table + "/"
		rename := func(id, name string) (int, any) {
			resp, body := e.doJSON(http.MethodPatch, path+id, map[string]any{"name": name})
			return resp.StatusCode, body["message"]
		}

		// Names are unique without regard to case, and a clash names the other entry.
		if code, message := rename(spareID, strings.ToUpper(kept)); code != http.StatusConflict || !strings.Contains(message.(string), "“"+kept+"” already exists") {
			t.Errorf("%s clash = %d %v", kind.table, code, message)
		}
		for name, want := range map[string]int{"  ": 400, strings.Repeat("x", 501): 400} {
			if code, _ := rename(spareID, name); code != want {
				t.Errorf("%s rename to %d characters = %d, want %d", kind.table, len(name), code, want)
			}
		}
		if code, _ := rename("missing", "Anything"); code != http.StatusNotFound {
			t.Errorf("%s missing rename = %d, want 404", kind.table, code)
		}
		if code := reader.jsonStatus(http.MethodPatch, path+spareID, map[string]any{"name": "Mine"}); code != http.StatusForbidden {
			t.Errorf("%s reader rename = %d, want 403", kind.table, code)
		}
		if code := reader.jsonStatus(http.MethodPost, path+spareID+"/merge", map[string]any{"targetId": keptID}); code != http.StatusForbidden {
			t.Errorf("%s reader merge = %d, want 403", kind.table, code)
		}

		// Changing only the case is a rename of the same entry.
		if code, message := rename(spareID, strings.ToUpper(spare)); code != http.StatusOK {
			t.Errorf("%s case change = %d %v", kind.table, code, message)
		}
		if code, message := rename(spareID, "  Better   "+kind.noun+" "); code != http.StatusOK {
			t.Errorf("%s rename = %d %v", kind.table, code, message)
		}
		if got := e.linkedNames(kind.table, second); !slices.Equal(got, []string{"Better " + kind.noun}) {
			t.Errorf("%s after rename = %v", kind.table, got)
		}

		if code := e.jsonStatus(http.MethodPost, path+spareID+"/merge", map[string]any{"targetId": keptID}); code != http.StatusOK {
			t.Errorf("%s merge = %d", kind.table, code)
		}
		for _, book := range []string{first, second} {
			if got := e.linkedNames(kind.table, book); !slices.Equal(got, []string{kept}) {
				t.Errorf("%s after merge = %v", kind.table, got)
			}
		}
		if e.entityCount(kind.table, "Better "+kind.noun) != 0 {
			t.Errorf("%s source still exists after the merge", kind.table)
		}
	}
}

func TestAuthorRenameAndMergeKeepOrder(t *testing.T) {
	e := newReadingEnv(t)
	book := e.book("Shared Credit")
	e.do(http.MethodPut, "/api/books/"+book, map[string]any{
		"authors": []string{"Oldacre, Maren", "Teodor Vance", "Maren Oldacre"},
	}, nil)
	target := e.entityID("authors", "Maren Oldacre")
	e.do(http.MethodPost, "/api/authors/"+e.entityID("authors", "Oldacre, Maren")+"/merge", map[string]any{"targetId": target}, nil)
	if got := e.linkedNames("authors", book); !slices.Equal(got, []string{"Maren Oldacre", "Teodor Vance"}) {
		t.Fatalf("authors = %v, want the earlier place in the credit order", got)
	}

	e.do(http.MethodPatch, "/api/authors/"+target, map[string]any{"name": "Maren Zell"}, nil)
	var sortName string
	if err := e.db.QueryRow(`SELECT sort_name FROM authors WHERE id = ?`, target).Scan(&sortName); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(strings.ToLower(sortName), "zell") {
		t.Fatalf("sort name = %q, want it to follow the new name", sortName)
	}
}

func TestSeriesMergeKeepsNumbersAndMovesSavedFilters(t *testing.T) {
	e := newReadingEnv(t)
	book, other := e.book("Numbered"), e.book("Other")
	e.do(http.MethodPut, "/api/books/"+book, map[string]any{"seriesName": "Salt Cycle", "seriesIndex": 2}, nil)
	e.do(http.MethodPut, "/api/books/"+other, map[string]any{"seriesName": "The Salt Cycle", "seriesIndex": 1}, nil)
	source, target := e.entityID("series", "Salt Cycle"), e.entityID("series", "The Salt Cycle")
	e.do(http.MethodPost, "/api/saved-filters", map[string]any{"name": "Salt", "query": "series=" + source}, nil)

	e.do(http.MethodPost, "/api/series/"+source+"/merge", map[string]any{"targetId": target}, nil)
	if got := e.seriesBooks(target); len(got) != 2 {
		t.Fatalf("series books = %+v, want both", got)
	}
	var index float64
	if err := e.db.QueryRow(`SELECT series_index FROM books WHERE id = ?`, book).Scan(&index); err != nil || index != 2 {
		t.Fatalf("series number = %v %v, want 2", index, err)
	}
	if got := e.savedFilters(); len(got) != 1 || got[0].Query != "series="+target {
		t.Fatalf("saved filters = %+v, want the destination series", got)
	}
}
