package books_test

import (
	"net/http"
	"testing"
)

type fieldErrorCase struct {
	name    string
	body    map[string]any
	status  int
	message string
}

func (e *readingEnv) assertFieldErrors(method, path string, cases []fieldErrorCase) {
	e.t.Helper()
	for _, tc := range cases {
		resp, out := e.doJSON(method, path, tc.body)
		if resp.StatusCode != tc.status {
			e.t.Errorf("%s %s %s: status = %d, want %d (%v)", method, path, tc.name, resp.StatusCode, tc.status, out)
			continue
		}
		if tc.message != "" && out["message"] != tc.message {
			e.t.Errorf("%s %s %s: message = %v, want %q", method, path, tc.name, out["message"], tc.message)
		}
	}
}

func TestCreateBookFieldErrors(t *testing.T) {
	owner := newReadingEnv(t)
	valid := func(extra map[string]any) map[string]any {
		body := map[string]any{"title": "Field Pin", "authors": []string{"Pin Author"}}
		for k, v := range extra {
			body[k] = v
		}
		return body
	}
	const (
		badString  = "Invalid string value"
		badNumber  = "Invalid number value"
		badInteger = "Invalid integer value"
	)
	owner.assertFieldErrors(http.MethodPost, "/api/books", []fieldErrorCase{
		{"title wrong type", map[string]any{"title": 5, "authors": []string{"A"}}, 400, badString},
		{"title missing", map[string]any{"authors": []string{"A"}}, 400, "Title is required"},
		{"title blank", map[string]any{"title": "  ", "authors": []string{"A"}}, 400, "Title is required"},
		{"authors wrong type", map[string]any{"title": "T", "authors": "A"}, 400, "Invalid authors value"},
		{"authors missing", map[string]any{"title": "T"}, 400, "At least one author is required"},
		{"authors blank", map[string]any{"title": "T", "authors": []any{" ", 5}}, 400, "At least one author is required"},
		{"description", valid(map[string]any{"description": 5}), 400, badString},
		{"published", valid(map[string]any{"published": 5}), 400, badString},
		{"language", valid(map[string]any{"language": 5}), 400, badString},
		{"pages wrong type", valid(map[string]any{"pages": "x"}), 400, badNumber},
		{"pages fractional", valid(map[string]any{"pages": 1.5}), 400, badInteger},
		{"pages negative", valid(map[string]any{"pages": -1}), 400, badInteger},
		{"publisherName", valid(map[string]any{"publisherName": 5}), 400, badString},
		{"seriesName", valid(map[string]any{"seriesName": 5}), 400, badString},
		{"seriesIndex", valid(map[string]any{"seriesIndex": "x"}), 400, badNumber},
		{"tags", valid(map[string]any{"tags": "x"}), 400, "Invalid tags value"},
		{"genres", valid(map[string]any{"genres": "x"}), 400, "Invalid genres value"},
		{"identifiers", valid(map[string]any{"identifiers": 5}), 400, badString},

		// Required-field errors come before errors in other fields.
		{"title before description", map[string]any{"title": "", "authors": []string{"A"}, "description": 5}, 400, "Title is required"},
		{"authors before description", map[string]any{"title": "T", "description": 5}, 400, "At least one author is required"},
		{"authors type before description", map[string]any{"title": "T", "authors": "A", "description": 5}, 400, "Invalid authors value"},
		{"seriesIndex before tags", valid(map[string]any{"seriesIndex": "x", "tags": "x"}), 400, badNumber},
		{"tags before genres", valid(map[string]any{"tags": "x", "genres": "x"}), 400, "Invalid tags value"},
		{"genres before identifiers", valid(map[string]any{"genres": "x", "identifiers": 5}), 400, "Invalid genres value"},

		// Create ignores update-only fields, whatever their type.
		{"update-only fields ignored", valid(map[string]any{"coverImagePath": 5, "publisherId": 5, "seriesId": 5, "author": 5}), 200, ""},
	})

	reader := owner.newReader("Field Reader", "field-reader@example.invalid")
	reader.assertFieldErrors(http.MethodPost, "/api/books", []fieldErrorCase{
		{"reader invalid description", valid(map[string]any{"description": 5}), 403, ""},
		{"reader missing title", map[string]any{"authors": []string{"A"}}, 400, "Title is required"},
	})
}

func TestUpdateBookFieldErrors(t *testing.T) {
	owner := newReadingEnv(t)
	bookID := owner.book("Update Field Pin")
	path := "/api/books/" + bookID
	const (
		badString  = "Invalid string value"
		badNumber  = "Invalid number value"
		badInteger = "Invalid integer value"
	)
	owner.assertFieldErrors(http.MethodPut, path, []fieldErrorCase{
		{"title wrong type", map[string]any{"title": 5}, 400, badString},
		{"title blank", map[string]any{"title": " "}, 400, "Title is required"},
		{"description", map[string]any{"description": 5}, 400, badString},
		{"published", map[string]any{"published": 5}, 400, badString},
		{"language", map[string]any{"language": 5}, 400, badString},
		{"coverImagePath", map[string]any{"coverImagePath": 5}, 400, badString},
		{"publisherName", map[string]any{"publisherName": 5}, 400, badString},
		{"publisherId", map[string]any{"publisherId": 5}, 400, badString},
		{"seriesName", map[string]any{"seriesName": 5}, 400, badString},
		{"seriesId", map[string]any{"seriesId": 5}, 400, badString},
		{"seriesIndex", map[string]any{"seriesIndex": "x"}, 400, badNumber},
		{"pages wrong type", map[string]any{"pages": "x"}, 400, badNumber},
		{"pages fractional", map[string]any{"pages": 1.5}, 400, badInteger},
		{"pages negative", map[string]any{"pages": -1}, 400, badInteger},
		{"tags", map[string]any{"tags": "x"}, 400, "Invalid tags value"},
		{"genres", map[string]any{"genres": "x"}, 400, "Invalid genres value"},
		{"identifiers", map[string]any{"identifiers": 5}, 400, badString},
		{"author", map[string]any{"author": 5}, 400, badString},
		{"authors wrong type", map[string]any{"authors": "A"}, 400, "Invalid authors value"},
		{"authors empty", map[string]any{"authors": []string{}}, 400, "At least one author is required"},
		{"author blank", map[string]any{"author": " "}, 400, "At least one author is required"},
		{"authors win over author", map[string]any{"authors": []string{}, "author": "Kept"}, 400, "At least one author is required"},
		{"nothing to update", map[string]any{"unknown": 1}, 400, "No updatable fields provided"},

		// The first invalid field in parse order wins.
		{"seriesIndex before pages", map[string]any{"seriesIndex": "x", "pages": 1.5}, 400, badNumber},
		{"publisherName before pages", map[string]any{"publisherName": 5, "pages": 1.5}, 400, badString},
		{"pages before tags", map[string]any{"pages": 1.5, "tags": "x"}, 400, badInteger},
		{"tags before genres", map[string]any{"tags": "x", "genres": "x"}, 400, "Invalid tags value"},
		{"genres before identifiers", map[string]any{"genres": "x", "identifiers": 5}, 400, "Invalid genres value"},
		{"author before authors", map[string]any{"author": 5, "authors": "A"}, 400, badString},
		{"parse errors before missing authors", map[string]any{"authors": []string{}, "tags": "x"}, 400, "Invalid tags value"},
		{"missing authors before blank title", map[string]any{"authors": []string{}, "title": ""}, 400, "At least one author is required"},
	})

	reader := owner.newReader("Field Reader", "field-reader@example.invalid")
	reader.assertFieldErrors(http.MethodPut, path, []fieldErrorCase{
		{"reader invalid description", map[string]any{"description": 5}, 403, ""},
		{"reader blank title", map[string]any{"title": ""}, 403, ""},
	})
}
