package mcp_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

func createMetadataBook(t *testing.T, env *mcpEnv, owner actorUser, fields map[string]any) string {
	t.Helper()
	fields["title"] = "Synthetic book"
	fields["authors"] = []string{"Synthetic author"}
	status, raw := env.reqJSON(&owner, http.MethodPost, "/api/books", fields)
	var out struct {
		Data struct {
			Book struct{ ID string }
		}
	}
	if status != http.StatusOK || json.Unmarshal(raw, &out) != nil || out.Data.Book.ID == "" {
		t.Fatalf("create synthetic book: %d %s", status, raw)
	}
	return out.Data.Book.ID
}

func connectMetadataClient(t *testing.T, env *mcpEnv, user actorUser, canEdit bool) *sdkmcp.ClientSession {
	t.Helper()
	status, raw := env.reqJSON(&user, http.MethodPost, "/api/mcp-connections", map[string]any{
		"name": "Metadata test", "canWrite": false, "canEditMetadata": canEdit,
	})
	var out struct{ Token string }
	if status != http.StatusOK || json.Unmarshal(raw, &out) != nil || out.Token == "" {
		t.Fatalf("create synthetic MCP connection: HTTP %d", status)
	}
	return env.connectMCP(out.Token)
}

func TestMCPMetadataEditNameLists(t *testing.T) {
	env := newMCPEnv(t)
	owner := env.signUp("Owner", "owner@example.invalid")
	client := connectMetadataClient(t, env, owner, true)
	limitName := strings.Repeat("📚", 150)
	for _, field := range []struct {
		key, item string
	}{
		{"authors", "author"},
		{"tags", "tag"},
		{"genres", "genre"},
	} {
		t.Run(field.key, func(t *testing.T) {
			bookID := createMetadataBook(t, env, owner, map[string]any{
				"tags": []string{"Original tag"}, "genres": []string{"Original genre"},
			})
			bookArgs := map[string]any{"bookId": bookID}
			before := callToolJSON(t, client, "get_book", bookArgs)
			args := map[string]any{"bookId": bookID, "expectedVersion": before["metadataVersion"]}
			pluralErr := "Invalid " + field.key + "."
			singularErr := "Invalid " + field.item + "."
			tooMany := 1_001
			if field.key == "authors" {
				tooMany = 101
			}
			type invalidList struct {
				name string
				list any
				want string
			}
			invalid := []invalidList{
				{"non-array", "Wrong shape", pluralErr},
				{"non-string element", []any{" ", 7}, pluralErr},
				{"too many elements", make([]string, tooMany), pluralErr},
				{"blank element", []string{" \t\u2002"}, singularErr},
				{"null element", []any{nil}, singularErr},
				{"over UTF-16 limit", []string{limitName + "x"}, singularErr},
			}
			if field.key == "authors" {
				invalid = append(invalid,
					invalidList{"null", nil, pluralErr},
					invalidList{"empty", []string{}, pluralErr},
				)
			}
			for _, tc := range invalid {
				t.Run(tc.name, func(t *testing.T) {
					args["changes"] = map[string]any{field.key: tc.list, "title": "Should stay unchanged"}
					if got := callToolExpectErr(t, client, "update_book_metadata", args); got != tc.want {
						t.Fatalf("error = %q, want %q", got, tc.want)
					}
					if stored := callToolJSON(t, client, "get_book", bookArgs); !reflect.DeepEqual(stored, before) {
						t.Fatalf("rejected edit changed the book: %v", stored)
					}
				})
			}

			if field.key != "authors" {
				args["changes"] = map[string]any{field.key: nil}
				cleared := callToolJSON(t, client, "update_book_metadata", args)["book"].(map[string]any)
				if !reflect.DeepEqual(cleared[field.key], []any{}) {
					t.Fatalf("null edit returned %v, want an empty array", cleared[field.key])
				}
				args["expectedVersion"] = cleared["metadataVersion"]
			}

			// The first spelling wins when names differ only in case.
			args["changes"] = map[string]any{field.key: []string{" Zeta ", "Alpha", "zETA", " " + limitName + " "}}
			updated := callToolJSON(t, client, "update_book_metadata", args)
			saved := updated["book"].(map[string]any)
			if stored := callToolJSON(t, client, "get_book", bookArgs); !reflect.DeepEqual(stored, saved) {
				t.Fatalf("book readback = %v, edit returned %v", stored, saved)
			}
			var names []string
			for _, name := range saved[field.key].([]any) {
				names = append(names, name.(string))
			}
			want := []string{"Zeta", "Alpha", limitName}
			if field.key != "authors" {
				slices.Sort(names)
				want = []string{"Alpha", "Zeta", limitName}
			}
			if !slices.Equal(names, want) {
				t.Fatalf("saved %s = %q, want %q", field.key, names, want)
			}

			if field.key != "authors" {
				args["expectedVersion"] = saved["metadataVersion"]
				args["changes"] = map[string]any{field.key: []string{}}
				cleared := callToolJSON(t, client, "update_book_metadata", args)["book"].(map[string]any)
				if stored := callToolJSON(t, client, "get_book", bookArgs); !reflect.DeepEqual(stored, cleared) || !reflect.DeepEqual(stored[field.key], []any{}) {
					t.Fatalf("empty edit did not save an empty array: %v", stored)
				}
			}
		})
	}

	bookID := createMetadataBook(t, env, owner, map[string]any{})
	detail := callToolJSON(t, client, "get_book", map[string]any{"bookId": bookID})
	changes := map[string]any{"authors": nil, "tags": []any{nil}, "genres": "", "identifiers": "bad"}
	args := map[string]any{"bookId": bookID, "expectedVersion": detail["metadataVersion"], "changes": changes}
	for _, tc := range []struct{ key, want string }{
		{"authors", "Invalid authors."},
		{"tags", "Invalid tag."},
		{"genres", "Invalid genres."},
		{"identifiers", "Invalid identifiers."},
	} {
		if got := callToolExpectErr(t, client, "update_book_metadata", args); got != tc.want {
			t.Fatalf("validation order with %s present: error = %q, want %q", tc.key, got, tc.want)
		}
		delete(changes, tc.key)
	}
}

func TestMCPMetadataEditExistingRelationLimits(t *testing.T) {
	env := newMCPEnv(t)
	owner := env.signUp("Owner", "owner@example.invalid")
	client := connectMetadataClient(t, env, owner, true)
	var names, identifiers []string
	for i := 1; i <= 1_001; i++ {
		names = append(names, fmt.Sprintf("Example %04d", i))
		identifiers = append(identifiers, fmt.Sprintf("example_%04d:value%04d", i, i))
	}
	for _, field := range []string{"tags", "genres", "identifiers"} {
		for _, count := range []int{100, 101, 1_000, 1_001} {
			t.Run(fmt.Sprintf("%s/%d", field, count), func(t *testing.T) {
				var seed, replacement any = names[:count], []string{"Replacement"}
				if field == "identifiers" {
					seed = strings.Join(identifiers[:count], "\n")
					replacement = []map[string]string{{"type": "example", "value": "replacement"}}
				}
				bookID := createMetadataBook(t, env, owner, map[string]any{field: seed})
				bookArgs := map[string]any{"bookId": bookID}
				before := callToolJSON(t, client, "get_book", bookArgs)
				if len(before[field].([]any)) != 100 || before[field+"Truncated"] != (count > 100) {
					t.Fatalf("compact read returned %d %s, truncated %v", len(before[field].([]any)), field, before[field+"Truncated"])
				}
				full := callToolJSON(t, client, "get_book", map[string]any{"bookId": bookID, "full": true})
				if len(full[field].([]any)) != min(count, 1_000) || full[field+"Truncated"] != (count > 1_000) {
					t.Fatalf("full read returned %d %s, truncated %v", len(full[field].([]any)), field, full[field+"Truncated"])
				}
				if full["metadataVersion"] != before["metadataVersion"] {
					t.Fatal("full and compact reads returned different metadata versions")
				}
				args := map[string]any{
					"bookId": bookID, "expectedVersion": before["metadataVersion"],
					"changes": map[string]any{field: replacement, "title": "Edited title"},
				}
				if count > 1_000 {
					want := "This book has more " + field + " than MCP can show. Edit " + field + " in Delb instead."
					if got := callToolExpectErr(t, client, "update_book_metadata", args); got != want {
						t.Fatalf("error = %q, want %q", got, want)
					}
					if stored := callToolJSON(t, client, "get_book", bookArgs); !reflect.DeepEqual(stored, before) {
						t.Fatalf("rejected edit changed the book: %v", stored)
					}
					return
				}
				edit := callToolJSON(t, client, "update_book_metadata", args)["book"].(map[string]any)
				got := callToolJSON(t, client, "get_book", bookArgs)
				want := any([]any{"Replacement"})
				if field == "identifiers" {
					want = []any{map[string]any{"type": "example", "value": "replacement"}}
				}
				if !reflect.DeepEqual(got, edit) || !reflect.DeepEqual(got[field], want) || got[field+"Truncated"] != false || got["title"] != "Edited title" {
					t.Fatalf("edit at the limit returned %v, then read %v", edit, got)
				}
			})
		}
	}

	bookID := createMetadataBook(t, env, owner, map[string]any{
		"description": strings.Repeat("a", 200_001), "tags": names, "genres": names,
		"identifiers": strings.Join(identifiers, "\n"),
	})
	bookArgs := map[string]any{"bookId": bookID}
	before := callToolJSON(t, client, "get_book", bookArgs)
	changes := map[string]any{"description": "Short", "tags": nil, "genres": []string{}, "identifiers": nil}
	args := map[string]any{"bookId": bookID, "expectedVersion": before["metadataVersion"], "changes": changes}
	for _, tc := range []struct{ key, want string }{
		{"description", "Description exceeds the MCP read limit. Edit it in Delb instead."},
		{"tags", "This book has more tags than MCP can show. Edit tags in Delb instead."},
		{"genres", "This book has more genres than MCP can show. Edit genres in Delb instead."},
		{"identifiers", "This book has more identifiers than MCP can show. Edit identifiers in Delb instead."},
	} {
		if got := callToolExpectErr(t, client, "update_book_metadata", args); got != tc.want {
			t.Fatalf("limit precedence with %s present: error = %q, want %q", tc.key, got, tc.want)
		}
		delete(changes, tc.key)
	}

	changes["tags"] = nil
	args["expectedVersion"] = strings.Repeat("0", 64)
	if got := callToolExpectErr(t, client, "update_book_metadata", args); got != "This book has more tags than MCP can show. Edit tags in Delb instead." {
		t.Fatalf("oversized tags with a stale version received %q", got)
	}
	args["expectedVersion"] = before["metadataVersion"]

	deniedClient := connectMetadataClient(t, env, owner, false)
	if got := callToolExpectErr(t, deniedClient, "update_book_metadata", args); got != "Connection does not permit this change." {
		t.Fatalf("connection without edit permission received %q", got)
	}
	editor := env.signUp("Editor", "editor@example.invalid")
	if _, err := env.db.Exec("UPDATE users SET role = 'editor' WHERE id = ?", editor.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`
		INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		SELECT ?, id, 'block', 0 FROM tags WHERE name = ?
	`, editor.ID, names[0]); err != nil {
		t.Fatal(err)
	}
	hiddenClient := connectMetadataClient(t, env, editor, true)
	if got := callToolExpectErr(t, hiddenClient, "update_book_metadata", args); got != "Book or shelf not found." {
		t.Fatalf("editor of a hidden book received %q", got)
	}
	if stored := callToolJSON(t, client, "get_book", bookArgs); !reflect.DeepEqual(stored, before) {
		t.Fatalf("rejected edits changed the book: %v", stored)
	}

	args["changes"] = map[string]any{"pages": 250}
	saved := callToolJSON(t, client, "update_book_metadata", args)["book"].(map[string]any)
	got := callToolJSON(t, client, "get_book", bookArgs)
	if !reflect.DeepEqual(got, saved) || got["pages"] != float64(250) || got["metadataVersion"] == before["metadataVersion"] {
		t.Fatalf("edit of an unrelated field returned %v, then read %v", saved, got)
	}
	before["pages"] = got["pages"]
	before["metadataVersion"] = got["metadataVersion"]
	if !reflect.DeepEqual(got, before) {
		t.Fatalf("edit also changed unrequested metadata: %v", got)
	}
}

func TestMCPLargeMetadataRoundTrip(t *testing.T) {
	env := newMCPEnv(t)
	owner := env.signUp("Owner", "owner@example.invalid")
	client := connectMetadataClient(t, env, owner, true)

	// Each book emoji is two UTF-16 units and four UTF-8 bytes, so this is the
	// longest description allowed and far more than 64 KiB.
	longest := strings.Repeat("📚", 100_000)
	var tags, genres []string
	var identifiers []map[string]string
	for i := range 1_000 {
		tags = append(tags, fmt.Sprintf("Tag %04d", i))
		genres = append(genres, fmt.Sprintf("Genre %04d", i))
		identifiers = append(identifiers, map[string]string{"type": fmt.Sprintf("example_%04d", i), "value": "value"})
	}
	bookID := createMetadataBook(t, env, owner, map[string]any{"description": strings.Repeat("a", 12_001)})
	compactArgs := map[string]any{"bookId": bookID}
	fullArgs := map[string]any{"bookId": bookID, "full": true}

	compact := callToolJSON(t, client, "get_book", compactArgs)
	if len(compact["description"].(string)) != 12_000 || compact["descriptionTruncated"] != true {
		t.Fatalf("compact description has %d characters, truncated %v", len(compact["description"].(string)), compact["descriptionTruncated"])
	}
	if got := callToolJSON(t, client, "get_book", map[string]any{"bookId": bookID, "full": false}); !reflect.DeepEqual(got, compact) {
		t.Fatal("full: false differs from the default")
	}
	full := callToolJSON(t, client, "get_book", fullArgs)
	if len(full["description"].(string)) != 12_001 || full["descriptionTruncated"] != false {
		t.Fatalf("full description has %d characters, truncated %v", len(full["description"].(string)), full["descriptionTruncated"])
	}
	if got := callToolExpectErr(t, client, "get_book", map[string]any{"bookId": bookID, "full": "yes"}); got != "Invalid full flag." {
		t.Fatalf("invalid full flag received %q", got)
	}

	args := map[string]any{"bookId": bookID, "expectedVersion": full["metadataVersion"]}
	for _, tc := range []struct {
		key   string
		value any
	}{
		{"description", longest + "a"},
		{"identifiers", append(slices.Clone(identifiers), map[string]string{"type": "extra", "value": "value"})},
	} {
		args["changes"] = map[string]any{tc.key: tc.value}
		if got, want := callToolExpectErr(t, client, "update_book_metadata", args), "Invalid "+tc.key+"."; got != want {
			t.Fatalf("error = %q, want %q", got, want)
		}
	}

	args["changes"] = map[string]any{"description": longest, "tags": tags, "genres": genres, "identifiers": identifiers}
	edited := callToolJSON(t, client, "update_book_metadata", args)["book"].(map[string]any)
	if got := callToolJSON(t, client, "get_book", compactArgs); !reflect.DeepEqual(got, edited) {
		t.Fatal("the edit did not return the compact book")
	}
	for _, field := range []string{"description", "tags", "genres", "identifiers"} {
		if edited[field+"Truncated"] != true {
			t.Fatalf("compact %s is not marked as truncated", field)
		}
	}
	full = callToolJSON(t, client, "get_book", fullArgs)
	if full["description"] != longest || full["descriptionTruncated"] != false {
		t.Fatal("full read did not return the longest description")
	}
	for _, field := range []string{"tags", "genres", "identifiers"} {
		if len(full[field].([]any)) != 1_000 || full[field+"Truncated"] != false {
			t.Fatalf("full read returned %d %s, truncated %v", len(full[field].([]any)), field, full[field+"Truncated"])
		}
	}

	// The largest readable fields can still be replaced.
	args["expectedVersion"] = full["metadataVersion"]
	args["changes"] = map[string]any{"description": "Short", "tags": []string{"Only"}}
	edited = callToolJSON(t, client, "update_book_metadata", args)["book"].(map[string]any)
	if edited["description"] != "Short" || !reflect.DeepEqual(edited["tags"], []any{"Only"}) {
		t.Fatalf("edit returned description %v and tags %v", edited["description"], edited["tags"])
	}

	oversized := createMetadataBook(t, env, owner, map[string]any{"description": longest + "a"})
	full = callToolJSON(t, client, "get_book", map[string]any{"bookId": oversized, "full": true})
	if full["description"] != longest || full["descriptionTruncated"] != true {
		t.Fatal("full read did not cut the oversized description at the limit")
	}
}
