package books_test

import (
	"net/http"
	"testing"
)

// TestReadingNumberFieldsAcceptNumbersAndNumericStrings pins how the rating,
// status, and reading-position endpoints read their number fields.
func TestReadingNumberFieldsAcceptNumbersAndNumericStrings(t *testing.T) {
	e := newReadingEnv(t)
	bookID := e.book("Number Fields")
	path := "/api/books/" + bookID

	for _, tc := range []struct {
		name   string
		method string
		route  string
		body   map[string]any
		want   int
		field  string
		value  any
	}{
		{"rating number", http.MethodPost, "/rating", map[string]any{"rating": 7}, 200, "rating", 7.0},
		{"rating numeric string", http.MethodPost, "/rating", map[string]any{"rating": " 8 "}, 200, "rating", 8.0},
		{"rating empty string", http.MethodPost, "/rating", map[string]any{"rating": ""}, 400, "", nil},
		{"rating word", http.MethodPost, "/rating", map[string]any{"rating": "many"}, 400, "", nil},
		{"rating NaN string", http.MethodPost, "/rating", map[string]any{"rating": "NaN"}, 400, "", nil},
		{"rating fraction", http.MethodPost, "/rating", map[string]any{"rating": 2.5}, 400, "", nil},
		{"rating null clears", http.MethodPost, "/rating", map[string]any{"rating": nil}, 200, "rating", nil},
		{"rating zero clears", http.MethodPost, "/rating", map[string]any{"rating": 0}, 200, "rating", nil},

		{"rank numeric string", http.MethodPost, "/status", map[string]any{"status": "to_be_read", "tbrRank": "1"}, 200, "tbrRank", 1.0},
		{"rank null", http.MethodPost, "/status", map[string]any{"status": "to_be_read", "tbrRank": nil}, 200, "tbrRank", 1.0},
		{"rank empty string", http.MethodPost, "/status", map[string]any{"status": "to_be_read", "tbrRank": ""}, 200, "tbrRank", 1.0},
		{"rank zero", http.MethodPost, "/status", map[string]any{"status": "to_be_read", "tbrRank": 0}, 400, "", nil},
		{"rank fraction string", http.MethodPost, "/status", map[string]any{"status": "to_be_read", "tbrRank": "1.5"}, 400, "", nil},
		{"rank word", http.MethodPost, "/status", map[string]any{"status": "to_be_read", "tbrRank": "first"}, 400, "", nil},

		{"date string", http.MethodPost, "/status", map[string]any{"status": "reading", "startedAt": "2024-03-01"}, 200, "status", "reading"},
		{"bad startedAt", http.MethodPost, "/status", map[string]any{"startedAt": "soon"}, 400, "", nil},
		{"bad finishedAt", http.MethodPost, "/status", map[string]any{"finishedAt": true}, 400, "", nil},
		{"bad dnfAt", http.MethodPost, "/status", map[string]any{"dnfAt": "later"}, 400, "", nil},

		{"progress numeric string", http.MethodPut, "/reading-position", map[string]any{"location": "a", "progress": "42.5"}, 200, "progress", 42.5},
		{"progress null", http.MethodPut, "/reading-position", map[string]any{"location": "b", "progress": nil}, 200, "progress", nil},
		{"progress empty string", http.MethodPut, "/reading-position", map[string]any{"location": "c", "progress": ""}, 400, "", nil},
		{"progress word", http.MethodPut, "/reading-position", map[string]any{"location": "d", "progress": "half"}, 400, "", nil},
		{"progress too large", http.MethodPut, "/reading-position", map[string]any{"location": "e", "progress": "101"}, 400, "", nil},
	} {
		resp, body := e.doJSON(tc.method, path+tc.route, tc.body)
		if resp.StatusCode != tc.want {
			t.Fatalf("%s: status = %d, want %d (%v)", tc.name, resp.StatusCode, tc.want, body)
		}
		if tc.field == "" {
			continue
		}
		data, _ := body["data"].(map[string]any)
		if got := data[tc.field]; got != tc.value {
			t.Fatalf("%s: %s = %#v, want %#v", tc.name, tc.field, got, tc.value)
		}
	}
}
