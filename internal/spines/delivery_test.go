package spines_test

import (
	"crypto/sha1"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSpineDeliveryCacheAndVisibility(t *testing.T) {
	opened, libDir, handler, owner, reader, bookID := setupSpineTestEnv(t)
	const revision = "synthetic-revision"
	bookURL := "/api/books/" + bookID
	routes := []struct {
		path     string
		etagPart string
	}{
		{"/spine", ":"},
		{"/mini-cover/spine", ":mini:"},
	}
	get := func(t *testing.T, route string, actor *http.Cookie, etag string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, route, nil)
		if actor != nil {
			req.AddCookie(actor)
		}
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("GET %s = %d %s, want %d", route, rec.Code, rec.Body, want)
		}
		return rec
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := opened.DB.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}

	const noMetadata = `{"edits":null,"exists":false,"revision":null}`
	exec(`INSERT INTO book_mini_covers (book_id, updated_at) VALUES (?, 0)`, bookID)
	for _, route := range routes {
		rec := get(t, bookURL+route.path+"?variant=metadata", reader, "", http.StatusOK)
		if strings.TrimSpace(rec.Body.String()) != noMetadata || rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("%s missing metadata = %s %v", route.path, rec.Body, rec.Header())
		}
	}
	rec := get(t, bookURL+"/mini-cover", reader, "", http.StatusOK)
	if !strings.Contains(rec.Body.String(), `"hasSpine":false`) {
		t.Fatalf("incorrect mini-cover settings response: %s", rec.Body)
	}

	const edits = `{"left":2}`
	const image = "synthetic spine image"
	const source = "synthetic spine source"
	for rel, body := range map[string]string{"fixture.webp": image, "fixture.png": source} {
		if err := os.WriteFile(filepath.Join(libDir, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO book_spines (book_id, original_base64, original_type, image_base64, edits, revision, image_path, original_path)
		VALUES (?, '', 'image/png', '', ?, '', 'fixture.webp', 'fixture.png')`, bookID, edits)
	rec = get(t, bookURL+"/spine?variant=metadata", reader, "", http.StatusOK)
	if got := strings.TrimSpace(rec.Body.String()); got != `{"edits":{"left":2},"exists":true,"revision":""}` {
		t.Fatalf("bookshelf spine with empty revision = %s", got)
	}
	exec(`UPDATE book_spines SET revision = ? WHERE book_id = ?`, revision, bookID)
	exec(`UPDATE book_mini_covers SET spine_image_path = 'fixture.webp', spine_source_path = 'fixture.png',
		spine_original_type = 'image/png', spine_edits = ?, spine_revision = ? WHERE book_id = ?`, edits, revision, bookID)

	for _, route := range routes {
		t.Run(route.path, func(t *testing.T) {
			endpoint := bookURL + route.path
			wantMetadata := `{"edits":{"left":2},"exists":true,"revision":"` + revision + `"}`
			meta := get(t, endpoint+"?variant=metadata", reader, "", http.StatusOK)
			if got := strings.TrimSpace(meta.Body.String()); got != wantMetadata || meta.Header().Get("ETag") != "" {
				t.Fatalf("spine metadata = %s %v", got, meta.Header())
			}
			etag := fmt.Sprintf(`"%x"`, sha1.Sum([]byte(bookID+route.etagPart+"image:"+revision)))
			const pinned = "private, max-age=300, stale-while-revalidate=3600"
			const revalidate = "private, max-age=0, must-revalidate"
			for _, cache := range []struct{ query, control string }{
				{"", revalidate}, {"?v=stale", revalidate}, {"?v=+" + revision + "+", pinned},
			} {
				rec := get(t, endpoint+cache.query, reader, "", http.StatusOK)
				h := rec.Header()
				if rec.Body.String() != image || h.Get("ETag") != etag || h.Get("Cache-Control") != cache.control ||
					h.Get("Vary") != "Cookie" || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Type") != "image/webp" {
					t.Fatalf("incorrect image response: %s %v", rec.Body, h)
				}
				rec = get(t, endpoint+cache.query, reader, `"unmatched", `+etag, http.StatusNotModified)
				if rec.Body.Len() != 0 || rec.Header().Get("ETag") != etag || rec.Header().Get("Cache-Control") != cache.control {
					t.Fatalf("incorrect conditional response: %s %v", rec.Body, rec.Header())
				}
			}

			sourceETag := fmt.Sprintf(`"%x"`, sha1.Sum([]byte(bookID+route.etagPart+"source:"+revision)))
			src := get(t, endpoint+"?variant=source", owner, "", http.StatusOK)
			if src.Body.String() != source || src.Header().Get("Content-Type") != "image/png" || src.Header().Get("ETag") != sourceETag {
				t.Fatalf("incorrect source response: %s %v", src.Body, src.Header())
			}
			forbidden := get(t, endpoint+"?variant=source", reader, sourceETag, http.StatusForbidden)
			if forbidden.Header().Get("ETag") != "" {
				t.Fatal("restricted source included its ETag")
			}
		})
	}
	// The revision check is earlier than the file read, including for a missing image file.
	if err := os.Remove(filepath.Join(libDir, "fixture.webp")); err != nil {
		t.Fatal(err)
	}
	for _, route := range routes {
		get(t, bookURL+route.path, reader, "*", http.StatusNotModified)
		get(t, bookURL+route.path, reader, "", http.StatusNotFound)
	}

	exec(`UPDATE users SET role = 'editor' WHERE email = 'reader@example.invalid'`)
	for _, route := range routes {
		get(t, bookURL+route.path+"?variant=source", reader, "", http.StatusOK)
	}
	exec(`INSERT INTO tags (id, name, created_at, updated_at) VALUES ('fixture-tag', 'private fixture', 0, 0)`)
	exec(`INSERT INTO book_tags (book_id, tag_id) VALUES (?, 'fixture-tag')`, bookID)
	exec(`INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		SELECT id, 'fixture-tag', 'block', 0 FROM users WHERE email = 'reader@example.invalid'`)
	for _, suffix := range []string{"/spine?variant=source", "/mini-cover/spine?variant=source", "/mini-cover"} {
		get(t, bookURL+suffix, nil, "", http.StatusUnauthorized)
		missing := get(t, "/api/books/missing"+suffix, owner, "", http.StatusNotFound)
		hidden := get(t, bookURL+suffix, reader, "*", http.StatusNotFound)
		if hidden.Body.String() != missing.Body.String() || !strings.Contains(hidden.Body.String(), "Book not found") {
			t.Fatalf("%s hidden response %s differs from missing %s", suffix, hidden.Body, missing.Body)
		}
		get(t, bookURL+suffix, owner, "", http.StatusOK)
	}
}
