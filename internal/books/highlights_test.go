package books_test

import (
	"net/http"
	"strings"
	"testing"
)

type highlightDTO struct {
	ID       string   `json:"id"`
	Text     string   `json:"text"`
	Location string   `json:"location"`
	Anchor   string   `json:"anchor"`
	Color    string   `json:"color"`
	Note     string   `json:"note"`
	Progress *float64 `json:"progress"`
}

type bookmarkDTO struct {
	ID       string  `json:"id"`
	Location string  `json:"location"`
	Label    string  `json:"label"`
	Progress float64 `json:"progress"`
}

func fetch[T any](e *readingEnv, method, path string, body any) T {
	e.t.Helper()
	var out struct {
		Data T `json:"data"`
	}
	e.do(method, path, body, &out)
	return out.Data
}

func TestHighlightsKeepTheirPlaceAndWords(t *testing.T) {
	e := newReadingEnv(t)
	path := "/api/books/" + e.book("Synthetic Highlights") + "/quotes"

	fetch[highlightDTO](e, http.MethodPost, path, map[string]any{"text": "Typed in"})
	late := fetch[highlightDTO](e, http.MethodPost, path, map[string]any{
		"text": "Later words", "anchor": "pdf:9:0-11", "color": "blue", "progress": 80,
	})
	early := fetch[highlightDTO](e, http.MethodPost, path, map[string]any{
		"text": "Early words", "anchor": "pdf:1:0-11", "color": "yellow", "note": " Why? ", "progress": 12.5,
	})
	if early.Note != "Why?" || early.Progress == nil || *early.Progress != 12.5 {
		t.Fatalf("saved highlight = %+v", early)
	}
	list := fetch[[]highlightDTO](e, http.MethodGet, path, nil)
	if len(list) != 3 || list[0].ID != early.ID || list[1].ID != late.ID || list[2].Text != "Typed in" {
		t.Fatalf("quotes = %+v, want highlights in reading order and then the typed quote", list)
	}

	// The book page sends only text and location.
	got := fetch[highlightDTO](e, http.MethodPut, path+"/"+early.ID, map[string]any{"text": "Changed", "location": "Chapter 1"})
	if got.Text != "Early words" || got.Location != "Chapter 1" || got.Color != "yellow" || got.Note != "Why?" || got.Anchor != early.Anchor {
		t.Fatalf("edited highlight = %+v, want its words, color, note, and place kept", got)
	}
	got = fetch[highlightDTO](e, http.MethodPut, path+"/"+early.ID, map[string]any{"text": "Early words", "color": "pink", "note": ""})
	if got.Color != "pink" || got.Note != "" {
		t.Fatalf("recolored highlight = %+v", got)
	}

	for name, body := range map[string]map[string]any{
		"color":    {"text": "Fine", "color": "url(x)"},
		"progress": {"text": "Fine", "progress": 101},
		"anchor":   {"text": "Fine", "anchor": strings.Repeat("x", 2001)},
		"note":     {"text": "Fine", "note": strings.Repeat("x", 10001)},
	} {
		if code := e.quoteStatus(http.MethodPost, path, body); code != http.StatusBadRequest {
			t.Errorf("invalid %s: POST = %d, want 400", name, code)
		}
	}
}

func TestBookmarksBelongToTheirReader(t *testing.T) {
	owner := newReadingEnv(t)
	id := owner.book("Synthetic Bookmarks")
	path := "/api/books/" + id + "/bookmarks"

	late := fetch[bookmarkDTO](owner, http.MethodPost, path, map[string]any{"location": "pdf:9", "label": " Page 9 ", "progress": 90})
	early := fetch[bookmarkDTO](owner, http.MethodPost, path, map[string]any{"location": "pdf:2", "progress": 20})
	list := fetch[[]bookmarkDTO](owner, http.MethodGet, path, nil)
	if len(list) != 2 || list[0] != early || list[1] != late || late.Label != "Page 9" {
		t.Fatalf("bookmarks = %+v, want reading order", list)
	}
	for name, body := range map[string]map[string]any{
		"no place":    {"progress": 20},
		"no progress": {"location": "pdf:2"},
		"past end":    {"location": "pdf:2", "progress": 101},
	} {
		if code := owner.quoteStatus(http.MethodPost, path, body); code != http.StatusBadRequest {
			t.Errorf("%s: POST = %d, want 400", name, code)
		}
	}

	other := owner.newReader("Other reader", "other@example.invalid")
	if got := fetch[[]bookmarkDTO](other, http.MethodGet, path, nil); len(got) != 0 {
		t.Fatalf("other reader sees %+v", got)
	}
	if code := other.quoteStatus(http.MethodDelete, path+"/"+early.ID, nil); code != http.StatusNotFound {
		t.Fatalf("other reader DELETE = %d, want 404", code)
	}
	owner.do(http.MethodDelete, path+"/"+early.ID, nil, nil)
	if got := fetch[[]bookmarkDTO](owner, http.MethodGet, path, nil); len(got) != 1 || got[0] != late {
		t.Fatalf("bookmarks after delete = %+v", got)
	}

	for _, stmt := range []string{
		`INSERT INTO tags (id, name, created_at, updated_at) VALUES ('t-hidden', 'hidden', 0, 0)`,
		`INSERT INTO book_tags (book_id, tag_id) VALUES ('` + id + `', 't-hidden')`,
		`INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		 SELECT id, 't-hidden', 'block', 0 FROM users WHERE email = 'other@example.invalid'`,
	} {
		if _, err := owner.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	for method, body := range map[string]any{
		http.MethodGet:  nil,
		http.MethodPost: map[string]any{"location": "pdf:2", "progress": 20},
	} {
		if code := other.quoteStatus(method, path, body); code != http.StatusNotFound {
			t.Errorf("hidden book %s = %d, want 404", method, code)
		}
	}

	owner.do(http.MethodDelete, "/api/books/"+id, nil, nil)
	var left int
	if err := owner.db.QueryRow(`SELECT count(*) FROM book_bookmarks`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("bookmarks after the book is deleted = %d, %v", left, err)
	}
}
