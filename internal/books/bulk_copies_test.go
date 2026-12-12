package books_test

import (
	"net/http"
	"testing"
)

// TestBulkCopiesSetsOnlyTheRequestedFlags pins how POST /api/books/bulk/copies
// validates its body and which copy columns it changes.
func TestBulkCopiesSetsOnlyTheRequestedFlags(t *testing.T) {
	e := newReadingEnv(t)
	first, second := e.book("Copy One"), e.book("Copy Two")
	flags := func(id string) (physical, audiobook int) {
		t.Helper()
		if err := e.db.QueryRow(`SELECT has_physical_copy, has_audiobook_copy FROM books WHERE id = ?`, id).Scan(&physical, &audiobook); err != nil {
			t.Fatal(err)
		}
		return physical, audiobook
	}

	for _, body := range []map[string]any{
		{"bookIds": []string{first}},
		{"bookIds": []string{first}, "physical": nil},
		{"bookIds": []string{first}, "audiobook": "yes"},
		{"bookIds": []string{}, "physical": true},
	} {
		if resp, out := e.doJSON(http.MethodPost, "/api/books/bulk/copies", body); resp.StatusCode != http.StatusBadRequest ||
			out["message"] != "Choose books and at least one copy change" {
			t.Fatalf("bulk copies %v = %d %v", body, resp.StatusCode, out)
		}
	}

	for _, step := range []struct {
		body                    map[string]any
		wantPhysical, wantAudio int
	}{
		{map[string]any{"physical": true}, 1, 0},
		{map[string]any{"audiobook": true}, 1, 1},
		{map[string]any{"physical": false, "audiobook": false}, 0, 0},
	} {
		step.body["bookIds"] = []string{first, second, first, "missing-book"}
		var out struct {
			Data struct {
				Updated int `json:"updated"`
				Skipped int `json:"skipped"`
			} `json:"data"`
		}
		e.do(http.MethodPost, "/api/books/bulk/copies", step.body, &out)
		if out.Data.Updated != 2 || out.Data.Skipped != 1 {
			t.Fatalf("bulk copies %v counts = %+v, want 2 updated and 1 skipped", step.body, out.Data)
		}
		for _, id := range []string{first, second} {
			if physical, audio := flags(id); physical != step.wantPhysical || audio != step.wantAudio {
				t.Fatalf("after %v: flags = (%d, %d), want (%d, %d)", step.body, physical, audio, step.wantPhysical, step.wantAudio)
			}
		}
	}
}
