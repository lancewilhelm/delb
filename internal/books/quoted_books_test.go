package books_test

import (
	"net/http"
	"testing"
)

type quotedBook struct {
	ID      string         `json:"id"`
	Title   string         `json:"title"`
	Authors []string       `json:"authors"`
	Quotes  []highlightDTO `json:"quotes"`
}

func TestQuotedBooksGroupPassagesByBook(t *testing.T) {
	e := newReadingEnv(t)
	if got := fetch[[]quotedBook](e, http.MethodGet, "/api/quotes", nil); got == nil || len(got) != 0 {
		t.Fatalf("no quotes = %#v, want an empty list", got)
	}
	older, newer, hidden := e.book("Older"), e.book("Newer"), e.book("Hidden")
	e.book("Without quotes")
	save := func(e *readingEnv, bookID string, body map[string]any, createdAt int) {
		q := fetch[highlightDTO](e, http.MethodPost, "/api/books/"+bookID+"/quotes", body)
		if _, err := e.db.Exec(`UPDATE book_quotes SET created_at = ? WHERE id = ?`, createdAt, q.ID); err != nil {
			t.Fatal(err)
		}
	}
	save(e, older, map[string]any{"text": "Typed in"}, 1000)
	save(e, older, map[string]any{"text": "Late", "anchor": "pdf:9:0-4", "color": "blue", "progress": 80}, 1001)
	save(e, older, map[string]any{"text": "Early", "anchor": "pdf:1:0-5", "color": "pink", "progress": 5}, 1002)
	save(e, newer, map[string]any{"text": "Newest"}, 2000)
	got := fetch[[]quotedBook](e, http.MethodGet, "/api/quotes", nil)
	if len(got) != 2 || got[0].Title != "Newer" || got[1].Title != "Older" {
		t.Fatalf("books = %+v, want the books, newest passage first", got)
	}
	q := got[1].Quotes
	if len(q) != 3 || q[0].Text != "Early" || q[1].Text != "Late" || q[2].Text != "Typed in" {
		t.Fatalf("passages = %+v, want reading order and then the typed quote", q)
	}

	// Tag rules do not limit the server owner, so another reader checks them.
	other := e.newReader("Other Reader", "other@example.invalid")
	save(other, newer, map[string]any{"text": "Theirs"}, 1000)
	save(other, hidden, map[string]any{"text": "Unseen"}, 3000)
	for _, stmt := range []string{
		`INSERT INTO tags (id, name, created_at, updated_at) VALUES ('t-hidden', 'hidden', 0, 0)`,
		`INSERT INTO book_tags (book_id, tag_id) VALUES ('` + hidden + `', 't-hidden')`,
		`INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		 SELECT id, 't-hidden', 'block', 0 FROM users WHERE email = 'other@example.invalid'`,
	} {
		if _, err := e.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	got = fetch[[]quotedBook](other, http.MethodGet, "/api/quotes", nil)
	if len(got) != 1 || got[0].Title != "Newer" || len(got[0].Quotes) != 1 || got[0].Quotes[0].Text != "Theirs" {
		t.Fatalf("another reader's books = %+v, want only their own passage from a visible book", got)
	}
}
