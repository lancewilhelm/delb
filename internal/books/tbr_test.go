package books_test

import (
	"net/http"
	"testing"
)

func TestTbrQueueCarriesBookFieldsAndRationaleInRankOrder(t *testing.T) {
	env := newBooksTestEnv(t, "tbr-fields.db", "tbr-fields-secret-0123456789abcdef0123456789abcdef")
	do := func(method, path string, body any) map[string]any {
		t.Helper()
		resp, out := env.doJSON(method, path, body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s %s status = %d body = %v", method, path, resp.StatusCode, out)
		}
		return out
	}
	do(http.MethodPost, "/api/auth/sign-up/email", map[string]any{
		"name": "Reader", "email": "reader@example.test", "password": "StrongPassword123!",
	})

	add := func(title string, pages int, authors ...string) string {
		t.Helper()
		created := do(http.MethodPost, "/api/books", map[string]any{
			"title": title, "pages": pages, "authors": authors, "tags": []string{"travel"},
		})
		id := created["data"].(map[string]any)["book"].(map[string]any)["id"].(string)
		do(http.MethodPost, "/api/books/"+id+"/status", map[string]any{"status": "to_be_read"})
		return id
	}
	first := add("Salt", 412, "Iris Vale", "Tomas Reed")
	second := add("Copper", 288, "Jun Halloran")
	do(http.MethodPut, "/api/books/"+second+"/rationale", map[string]any{"rationale": "Book club"})
	do(http.MethodPost, "/api/books/"+second+"/status", map[string]any{"tbrRank": 1})

	queue := do(http.MethodGet, "/api/tbr", nil)["data"].(map[string]any)["books"].([]any)
	if len(queue) != 2 {
		t.Fatalf("queue has %d books, want one entry for each of 2", len(queue))
	}
	want := []struct {
		id, rationale string
		pages         float64
		authors       int
	}{{second, "Book club", 288, 1}, {first, "", 412, 2}}
	for i, w := range want {
		got := queue[i].(map[string]any)
		if got["id"] != w.id || got["rank"] != float64(i+1) || got["rationale"] != w.rationale ||
			got["pages"] != w.pages || got["status"] != "to_be_read" ||
			len(got["authors"].([]any)) != w.authors || len(got["tags"].([]any)) != 1 {
			t.Errorf("queue[%d] = %v, want %+v", i, got, w)
		}
	}
}
