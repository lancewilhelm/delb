package books_test

import (
	"net/http"
	"slices"
	"testing"
)

// links lists a book's authors with positions, then its tags and genres, by
// reading the link tables.
func (e *readingEnv) links(bookID string) (authors, tags, genres []string) {
	e.t.Helper()
	read := func(query string) []string {
		rows, err := e.db.Query(query, bookID)
		if err != nil {
			e.t.Fatalf("read links: %v", err)
		}
		defer rows.Close()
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
	authors = read(`SELECT a.name || '@' || COALESCE(ba.position, 'null') FROM book_authors ba
		JOIN authors a ON a.id = ba.author_id WHERE ba.book_id = ? ORDER BY ba.position, a.name`)
	tags = read(`SELECT t.name FROM book_tags bt JOIN tags t ON t.id = bt.tag_id WHERE bt.book_id = ? ORDER BY t.name`)
	genres = read(`SELECT g.name FROM book_genres bg JOIN genres g ON g.id = bg.genre_id WHERE bg.book_id = ? ORDER BY g.name`)
	return authors, tags, genres
}

func (e *readingEnv) expectLinks(step, bookID string, authors, tags, genres []string) {
	e.t.Helper()
	gotAuthors, gotTags, gotGenres := e.links(bookID)
	if !slices.Equal(gotAuthors, authors) || !slices.Equal(gotTags, tags) || !slices.Equal(gotGenres, genres) {
		e.t.Fatalf("%s: links = %v %v %v, want %v %v %v", step, gotAuthors, gotTags, gotGenres, authors, tags, genres)
	}
}

// Every writer links repeated and case-variant names once, and authors keep
// their input positions.
func TestBookWritersLinkEachNameOnce(t *testing.T) {
	env := newBooksTestEnv(t, "book-links.db", "book-links-secret-0123456789abcdef01234")
	env.do(http.MethodPost, "/api/auth/sign-up/email", map[string]any{
		"name": "Link Owner", "email": "link-owner@example.invalid", "password": "SyntheticPassword123!",
	}, nil)
	names := []string{"Ann Writer", "Ben Writer", "Ann Writer", "ann writer"}

	var created struct {
		Data struct {
			Book struct {
				ID string `json:"id"`
			} `json:"book"`
		} `json:"data"`
	}
	env.do(http.MethodPost, "/api/books", map[string]any{
		"title": "Created", "authors": names,
		"tags": []string{"Mystery", "mystery", "Mystery"}, "genres": []string{"Noir", "noir", "Noir"},
	}, &created)
	env.expectLinks("create", created.Data.Book.ID,
		[]string{"Ann Writer@1", "Ben Writer@2", "ann writer@4"}, []string{"Mystery", "mystery"}, []string{"Noir", "noir"})

	env.do(http.MethodPut, "/api/books/"+created.Data.Book.ID, map[string]any{
		"authors": []string{"Cy Writer", "ann writer", "Ann Writer", "Cy Writer"},
		"tags":    []string{"Thriller", "thriller", "Mystery"}, "genres": []string{"Pulp", "PULP", "noir"},
	}, nil)
	env.expectLinks("update", created.Data.Book.ID,
		[]string{"Cy Writer@1", "ann writer@2"}, []string{"Mystery", "Thriller"}, []string{"Pulp", "noir"})
	for _, orphan := range []struct{ table, name string }{{"authors", "Ann Writer"}, {"authors", "Ben Writer"}, {"genres", "Noir"}} {
		if got := env.entityCount(orphan.table, orphan.name); got != 0 {
			t.Fatalf("update left orphan %s %q", orphan.table, orphan.name)
		}
	}

	const endpoint = "/api/books/metadata-import/create"
	item := func(authors, categories []string) map[string]any {
		return map[string]any{
			"id": "link-fixture",
			"volumeInfo": map[string]any{
				"title": "Imported", "authors": authors, "categories": categories,
				"industryIdentifiers": []map[string]string{{"type": "ISBN_13", "identifier": "9780000000002"}},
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
		"item": item(names, []string{"Noir", "noir", "Pulp"}),
	}, &imported)
	env.expectLinks("import", imported.Data.Book.ID,
		[]string{"Ann Writer@1", "Ben Writer@2"}, nil, []string{"Noir", "Pulp"})

	env.do(http.MethodPost, endpoint, map[string]any{
		"provider": "googleBooks", "duplicateAction": "replace_existing", "existingBookId": imported.Data.Book.ID,
		"item": item([]string{"Dee Writer", "dee writer", "Ann Writer"}, []string{"Cozy", "COZY", "Pulp"}),
	}, nil)
	env.expectLinks("replace existing", imported.Data.Book.ID,
		[]string{"Dee Writer@1", "Ann Writer@2"}, nil, []string{"Cozy", "Pulp"})
	if got := env.entityCount("authors", "Ben Writer"); got != 1 {
		t.Fatalf("replace existing changed orphan cleanup: Ben Writer count = %d", got)
	}
}
