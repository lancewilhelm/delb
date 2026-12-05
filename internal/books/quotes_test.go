package books_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/books"
)

type quoteDTO struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Location  string `json:"location"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

func (e *readingEnv) quotes(bookID string) []quoteDTO {
	e.t.Helper()
	var out struct {
		Data []quoteDTO `json:"data"`
	}
	e.do(http.MethodGet, "/api/books/"+bookID+"/quotes", nil, &out)
	return out.Data
}

func (e *readingEnv) backdateQuoteSoItSortsFirst(quoteID string) {
	e.t.Helper()
	if _, err := e.db.Exec(`UPDATE book_quotes SET created_at = 1000, updated_at = 1000 WHERE id = ?`, quoteID); err != nil {
		e.t.Fatal(err)
	}
}

func (e *readingEnv) saveQuote(method, path string, body map[string]any) quoteDTO {
	e.t.Helper()
	var out struct {
		Data quoteDTO `json:"data"`
	}
	e.do(method, path, body, &out)
	return out.Data
}

func (e *readingEnv) quoteStatus(method, path string, body any) int {
	e.t.Helper()
	resp, _ := e.requestJSON(method, path, body)
	return resp.StatusCode
}

func TestQuotesCreateListUpdateDelete(t *testing.T) {
	e := newReadingEnv(t)
	id := e.book("Synthetic Quotations")
	path := "/api/books/" + id + "/quotes"

	if got := e.quotes(id); len(got) != 0 {
		t.Fatalf("new book quotes = %+v, want none", got)
	}
	first := e.saveQuote(http.MethodPost, path, map[string]any{"text": "  It was a bright cold day.\nThe clocks struck.  ", "location": " p. 41 "})
	second := e.saveQuote(http.MethodPost, path, map[string]any{"text": "A quote with no location"})
	e.backdateQuoteSoItSortsFirst(first.ID)
	got := e.quotes(id)
	if len(got) != 2 || got[0].ID != first.ID || got[1].ID != second.ID {
		t.Fatalf("quotes = %+v, want the two saved quotes oldest first", got)
	}
	if got[0].Text != "It was a bright cold day.\nThe clocks struck." || got[0].Location != "p. 41" {
		t.Fatalf("first quote = %+v, want trimmed text and location", got[0])
	}
	if got[1].Text != "A quote with no location" || got[1].Location != "" {
		t.Fatalf("second quote = %+v", got[1])
	}

	created := got[0].CreatedAt
	updated := e.saveQuote(http.MethodPut, path+"/"+first.ID, map[string]any{"text": "Edited passage", "location": "Chapter 3"})
	after := e.quotes(id)[0]
	if updated != after {
		t.Fatalf("PUT returned %+v, list has %+v", updated, after)
	}
	if after.Text != "Edited passage" || after.Location != "Chapter 3" || after.CreatedAt != created || after.UpdatedAt == created {
		t.Fatalf("edited quote = %+v, want new text and location with createdAt %s kept", after, created)
	}

	e.do(http.MethodDelete, path+"/"+first.ID, nil, nil)
	if got := e.quotes(id); len(got) != 1 || got[0].ID != second.ID {
		t.Fatalf("quotes after delete = %+v, want only the second quote", got)
	}
	if code := e.quoteStatus(http.MethodDelete, path+"/"+first.ID, nil); code != http.StatusNotFound {
		t.Fatalf("deleting a deleted quote = %d, want 404", code)
	}
}

func TestQuotesBelongOnlyToTheirReader(t *testing.T) {
	owner := newReadingEnv(t)
	id := owner.book("Shared Synthetic")
	path := "/api/books/" + id + "/quotes"
	quote := owner.saveQuote(http.MethodPost, path, map[string]any{"text": "Owner's passage", "location": "p. 7"})

	other := owner.newReader("Other reader", "other@example.invalid")
	if got := other.quotes(id); len(got) != 0 {
		t.Fatalf("other reader sees %+v, want no quotes", got)
	}
	if code := other.quoteStatus(http.MethodPut, path+"/"+quote.ID, map[string]any{"text": "Overwritten"}); code != http.StatusNotFound {
		t.Fatalf("other reader PUT = %d, want 404", code)
	}
	if code := other.quoteStatus(http.MethodDelete, path+"/"+quote.ID, nil); code != http.StatusNotFound {
		t.Fatalf("other reader DELETE = %d, want 404", code)
	}
	if got := owner.quotes(id); len(got) != 1 || got[0] != quote {
		t.Fatalf("owner quotes = %+v, want %+v unchanged", got, quote)
	}
}

func TestQuotesRequireAVisibleBook(t *testing.T) {
	owner := newReadingEnv(t)
	id := owner.book("Hidden Synthetic")
	path := "/api/books/" + id + "/quotes"
	stranger := owner.newReader("Stranger", "stranger@example.invalid")
	for _, stmt := range []string{
		`INSERT INTO tags (id, name, created_at, updated_at) VALUES ('t-hidden', 'hidden', 0, 0)`,
		`INSERT INTO book_tags (book_id, tag_id) VALUES ('` + id + `', 't-hidden')`,
		`INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		 SELECT id, 't-hidden', 'block', 0 FROM users WHERE email = 'stranger@example.invalid'`,
	} {
		if _, err := owner.db.Exec(stmt); err != nil {
			t.Fatalf("seed rule: %v", err)
		}
	}
	if code := stranger.quoteStatus(http.MethodGet, path, nil); code != http.StatusNotFound {
		t.Fatalf("hidden book list = %d, want 404", code)
	}
	if code := stranger.quoteStatus(http.MethodPost, path, map[string]any{"text": "Sneaky"}); code != http.StatusNotFound {
		t.Fatalf("hidden book create = %d, want 404", code)
	}
	if got := owner.quotes(id); len(got) != 0 {
		t.Fatalf("hidden book has quotes %+v, want none", got)
	}
}

func TestQuotesRejectInvalidInput(t *testing.T) {
	e := newReadingEnv(t)
	id := e.book("Synthetic Limits")
	path := "/api/books/" + id + "/quotes"
	longestQuoteOfEmoji := strings.Repeat("\U0001F600", books.MaxQuoteLength/2)

	for name, body := range map[string]map[string]any{
		"missing text":       {"location": "p. 1"},
		"blank text":         {"text": "  \n\t "},
		"text over limit":    {"text": longestQuoteOfEmoji + "a"},
		"location too long":  {"text": "Fine", "location": strings.Repeat("x", 101)},
		"text is not string": {"text": 42},
	} {
		if code := e.quoteStatus(http.MethodPost, path, body); code != http.StatusBadRequest {
			t.Errorf("%s: POST = %d, want 400", name, code)
		}
	}
	if got := e.quotes(id); len(got) != 0 {
		t.Fatalf("rejected input saved %+v", got)
	}

	saved := e.saveQuote(http.MethodPost, path, map[string]any{"text": longestQuoteOfEmoji, "location": strings.Repeat("x", 100)})
	if code := e.quoteStatus(http.MethodPut, path+"/"+saved.ID, map[string]any{"text": " "}); code != http.StatusBadRequest {
		t.Fatalf("blank PUT = %d, want 400", code)
	}
	if got := e.quotes(id); len(got) != 1 || got[0].Text != longestQuoteOfEmoji {
		t.Fatalf("quotes = %+v, want the at-limit quote unchanged", got)
	}
}

func TestDeletingABookRemovesItsQuotes(t *testing.T) {
	e := newReadingEnv(t)
	id := e.book("Synthetic Discard")
	e.saveQuote(http.MethodPost, "/api/books/"+id+"/quotes", map[string]any{"text": "Gone soon"})
	e.do(http.MethodDelete, "/api/books/"+id, nil, nil)

	var left int
	if err := e.db.QueryRow(`SELECT count(*) FROM book_quotes WHERE book_id = ?`, id).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("book_quotes rows after book delete = %d, want 0", left)
	}
}
