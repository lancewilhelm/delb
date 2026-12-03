package books_test

import (
	"net/http"
	"testing"
)

func TestBookCreateEditAndClearIdentifiers(t *testing.T) {
	env := newBooksTestEnv(t, "identifiers.db", "identifiers-test-secret-0123456789abcdef")
	req := func(method, path string, body any) map[string]any {
		t.Helper()
		resp, result := env.doJSON(method, path, body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s %s returned %d: %v", method, path, resp.StatusCode, result)
		}
		return result
	}
	req(http.MethodPost, "/api/auth/sign-up/email", map[string]any{
		"name": "Identifier Owner", "email": "identifier-owner@example.invalid", "password": "SyntheticPassword123!",
	})
	id := req(http.MethodPost, "/api/books", map[string]any{
		"title": "Fixture Identifiers", "authors": []string{"Fixture Author"},
		"identifiers": "ISBN: 978-0-143-12774-1\nUUID: first-id",
	})["data"].(map[string]any)["book"].(map[string]any)["id"].(string)
	path := "/api/books/" + id
	assertIdentifiers := func(want map[string]string) {
		t.Helper()
		rows := req(http.MethodGet, path, nil)["data"].(map[string]any)["book"].(map[string]any)["identifiers"].([]any)
		if len(rows) != len(want) {
			t.Fatalf("got %v, want %v", rows, want)
		}
		for _, row := range rows {
			ref := row.(map[string]any)
			if got := ref["value"]; got != want[ref["type"].(string)] {
				t.Fatalf("got %v, want %v", rows, want)
			}
		}
	}
	assertIdentifiers(map[string]string{"isbn": "9780143127741", "uuid": "first-id"})
	req(http.MethodPut, path, map[string]any{"identifiers": "ISBN: 978-0-441-17271-9"})
	assertIdentifiers(map[string]string{"isbn": "9780441172719"})
	req(http.MethodPut, path, map[string]any{"identifiers": ""})
	assertIdentifiers(map[string]string{})
}
