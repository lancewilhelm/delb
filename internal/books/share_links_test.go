package books_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

var (
	sharedEpubBytes  = []byte("PK synthetic epub bytes for a shared link")
	sharedCoverBytes = []byte("synthetic cover bytes")
)

// sharedFixture is a book with one EPUB file and a cover on disk.
type sharedFixture struct {
	owner  *readingEnv
	bookID string
	fileID string
}

func newSharedFixture(t *testing.T) sharedFixture {
	t.Helper()
	owner := newReadingEnv(t)
	bookID := owner.book("Synthetic Lighthouse")
	dir := filepath.Join(owner.lib, "shared-fixture")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "book.epub"), sharedEpubBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cover.jpg"), sharedCoverBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`INSERT INTO book_files (id, book_id, format, relative_path, created_at) VALUES ('shared-file', '` + bookID + `', 'epub', 'shared-fixture/book.epub', 0)`,
		`UPDATE books SET cover_image_path = 'library/shared-fixture/cover.jpg' WHERE id = '` + bookID + `'`,
	} {
		if _, err := owner.db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	return sharedFixture{owner: owner, bookID: bookID, fileID: "shared-file"}
}

type createdLink struct {
	ID        string `json:"id"`
	URL       string `json:"url"`
	ExpiresAt string `json:"expiresAt"`
}

func (e *readingEnv) createLink(bookID string, minutes int) (int, createdLink) {
	e.t.Helper()
	b, _ := json.Marshal(map[string]any{"expiresInMinutes": minutes})
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/books/"+bookID+"/share-links", bytes.NewReader(b))
	req.Header.Set("Origin", e.srv.URL)
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Data createdLink `json:"data"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out.Data
}

func (e *readingEnv) mustCreateLink(bookID string) (token string, link createdLink) {
	e.t.Helper()
	code, link := e.createLink(bookID, 60)
	if code != http.StatusOK || !strings.HasPrefix(link.URL, "/s/") {
		e.t.Fatalf("create link = %d %+v", code, link)
	}
	return strings.TrimPrefix(link.URL, "/s/"), link
}

// anonymous sends a request with no session cookie.
func anonymous(t *testing.T, srv string, method, path string) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, srv+path, strings.NewReader(`{"title":"Changed"}`))
	req.Header.Set("Origin", srv)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, body
}

func blockBookFor(t *testing.T, e *readingEnv, bookID, email string) {
	t.Helper()
	for _, stmt := range []string{
		`INSERT INTO tags (id, name, created_at, updated_at) VALUES ('t-private', 'private', 0, 0)`,
		`INSERT INTO book_tags (book_id, tag_id) VALUES ('` + bookID + `', 't-private')`,
		`INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		 SELECT id, 't-private', 'block', 0 FROM users WHERE email = '` + email + `'`,
	} {
		if _, err := e.db.Exec(stmt); err != nil {
			t.Fatalf("block rule: %v", err)
		}
	}
}

func TestCreateShareLinkValidatesExpiryAndVisibility(t *testing.T) {
	f := newSharedFixture(t)
	for _, minutes := range []int{0, -5, 1441} {
		if code, _ := f.owner.createLink(f.bookID, minutes); code != http.StatusBadRequest {
			t.Fatalf("expiresInMinutes=%d: status %d, want 400", minutes, code)
		}
	}
	if code, _ := f.owner.createLink(f.bookID, 1440); code != http.StatusOK {
		t.Fatalf("24-hour link: status %d, want 200", code)
	}

	reader := f.owner.newReader("Blocked Reader", "blocked@example.invalid")
	blockBookFor(t, f.owner, f.bookID, "blocked@example.invalid")
	if code, _ := reader.createLink(f.bookID, 60); code != http.StatusNotFound {
		t.Fatalf("hidden book: status %d, want 404", code)
	}
}

func TestSharedLinkServesTheBookWithoutASession(t *testing.T) {
	f := newSharedFixture(t)
	token, _ := f.owner.mustCreateLink(f.bookID)
	srv := f.owner.srv.URL

	resp, body := anonymous(t, srv, http.MethodGet, "/api/shared/"+token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("summary = %d %s", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if got := resp.Header.Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("Referrer-Policy = %q", got)
	}
	var summary struct {
		Data struct {
			Book struct {
				Title    string `json:"title"`
				HasCover bool   `json:"hasCover"`
				Authors  []struct {
					Name string `json:"name"`
				} `json:"authors"`
			} `json:"book"`
			Files []struct {
				ID     string `json:"id"`
				Format string `json:"format"`
			} `json:"files"`
			ExpiresAt string `json:"expiresAt"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &summary); err != nil {
		t.Fatal(err)
	}
	d := summary.Data
	if d.Book.Title != "Synthetic Lighthouse" || !d.Book.HasCover || len(d.Book.Authors) != 1 || d.Book.Authors[0].Name != "Author" {
		t.Fatalf("book = %+v", d.Book)
	}
	if len(d.Files) != 1 || d.Files[0].ID != f.fileID || d.Files[0].Format != "epub" || d.ExpiresAt == "" {
		t.Fatalf("files = %+v expiresAt = %q", d.Files, d.ExpiresAt)
	}
	for _, private := range []string{"relativePath", "userStatus", "userRating", "canEdit", "createdByUserId", "addedByUserId", f.bookID} {
		if bytes.Contains(body, []byte(private)) {
			t.Fatalf("summary exposes %q: %s", private, body)
		}
	}

	resp, body = anonymous(t, srv, http.MethodGet, "/api/shared/"+token+"/download?fileId="+f.fileID)
	if resp.StatusCode != http.StatusOK || !bytes.Equal(body, sharedEpubBytes) {
		t.Fatalf("download = %d %q", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/epub+zip" {
		t.Fatalf("download Content-Type = %q", got)
	}
	resp, body = anonymous(t, srv, http.MethodGet, "/api/shared/"+token+"/cover?variant=source")
	if resp.StatusCode != http.StatusOK || !bytes.Equal(body, sharedCoverBytes) {
		t.Fatalf("cover = %d %q", resp.StatusCode, body)
	}

	// The link reads only. No method changes the book through it.
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		for _, path := range []string{"/api/shared/" + token, "/api/shared/" + token + "/cover", "/api/shared/" + token + "/download"} {
			if resp, _ := anonymous(t, srv, method, path); resp.StatusCode < 400 {
				t.Fatalf("%s %s = %d, want an error", method, path, resp.StatusCode)
			}
		}
	}
	var title string
	var files int
	if err := f.owner.db.QueryRow(`SELECT title, (SELECT count(*) FROM book_files WHERE book_id = books.id) FROM books WHERE id = ?`, f.bookID).Scan(&title, &files); err != nil || title != "Synthetic Lighthouse" || files != 1 {
		t.Fatalf("book after write attempts = (%q, %d, %v)", title, files, err)
	}
}

func TestCoverSourceSelection(t *testing.T) {
	f := newSharedFixture(t)
	token, _ := f.owner.mustCreateLink(f.bookID)
	reader := f.owner.newReader("Blocked Reader", "blocked@example.invalid")
	blockBookFor(t, f.owner, f.bookID, "blocked@example.invalid")

	var ownerID, readerID string
	for email, id := range map[string]*string{"dates@example.test": &ownerID, "blocked@example.invalid": &readerID} {
		if err := f.owner.db.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(id); err != nil {
			t.Fatal(err)
		}
	}
	bookPath := f.owner.srv.URL + "/api/books/" + f.bookID + "/cover?variant=source"
	sharedPath := f.owner.srv.URL + "/api/shared/" + token + "/cover?variant=source"
	wantsHTTP := func(t *testing.T, client *http.Client, url string, status int, content string) {
		t.Helper()
		response, err := client.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != status || (status == http.StatusOK && string(body) != content) {
			t.Fatalf("cover response = %d %q, want status %d and content %q", response.StatusCode, body, status, content)
		}
	}
	wantsPathError := func(t *testing.T, err error) {
		t.Helper()
		var httpErr *httpapi.HTTPError
		if !errors.As(err, &httpErr) || httpErr.Status != http.StatusNotFound {
			t.Fatalf("cover source error = %v, want 404", err)
		}
	}

	t.Run("access", func(t *testing.T) {
		wantsHTTP(t, http.DefaultClient, bookPath, http.StatusUnauthorized, "")
		wantsHTTP(t, reader.client, bookPath, http.StatusNotFound, "")
		_, err := books.ResolveBookCoverSourcePath(context.Background(), f.owner.db, f.owner.lib, readerID, f.bookID)
		wantsPathError(t, err)
	})

	for _, tt := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"competing sources", map[string]string{"cover.jpg": "first source", "cover.png": "second source", "thumb.webp": "thumb"}, "cover.jpg"},
		{"empty preferred source", map[string]string{"cover.jpg": "", "cover.png": "second source", "thumb.webp": "thumb"}, "cover.png"},
		{"thumbnail fallback", map[string]string{"thumb.webp": "thumb"}, "thumb.webp"},
		{"all sources unavailable", map[string]string{"cover.jpg": ""}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			subdir := filepath.Base(t.Name())
			dir := filepath.Join(f.owner.lib, "cover-candidates", subdir)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			for name, data := range tt.files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			storedPath := "library/cover-candidates/" + subdir + "/cover.jpg"
			if _, err := f.owner.db.Exec(`UPDATE books SET cover_image_path = ? WHERE id = ?`, storedPath, f.bookID); err != nil {
				t.Fatal(err)
			}

			got, err := books.ResolveBookCoverSourcePath(context.Background(), f.owner.db, f.owner.lib, ownerID, f.bookID)
			status := http.StatusOK
			if tt.want == "" {
				wantsPathError(t, err)
				status = http.StatusNotFound
			} else if want := filepath.Join(dir, tt.want); err != nil || got != want {
				t.Fatalf("cover source = (%q, %v), want %q", got, err, want)
			}
			wantsHTTP(t, f.owner.client, bookPath, status, tt.files[tt.want])
			wantsHTTP(t, http.DefaultClient, sharedPath, status, tt.files[tt.want])
		})
	}
}

func TestSharedLinkStopsWorking(t *testing.T) {
	cases := []struct {
		name string
		kill func(t *testing.T, f sharedFixture, creator *readingEnv, link createdLink)
	}{
		{"after it expires", func(t *testing.T, f sharedFixture, _ *readingEnv, link createdLink) {
			if _, err := f.owner.db.Exec(`UPDATE book_share_links SET expires_at = unixepoch() - 1 WHERE id = ?`, link.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{"after it is revoked", func(t *testing.T, f sharedFixture, creator *readingEnv, link createdLink) {
			creator.do(http.MethodDelete, "/api/books/"+f.bookID+"/share-links/"+link.ID, nil, nil)
		}},
		{"after its creator loses sight of the book", func(t *testing.T, f sharedFixture, _ *readingEnv, _ createdLink) {
			blockBookFor(t, f.owner, f.bookID, "creator@example.invalid")
		}},
		{"after the book is deleted", func(t *testing.T, f sharedFixture, _ *readingEnv, _ createdLink) {
			f.owner.do(http.MethodDelete, "/api/books/"+f.bookID, nil, nil)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newSharedFixture(t)
			creator := f.owner.newReader("Link Creator", "creator@example.invalid")
			token, link := creator.mustCreateLink(f.bookID)
			srv := f.owner.srv.URL
			if resp, body := anonymous(t, srv, http.MethodGet, "/api/shared/"+token); resp.StatusCode != http.StatusOK {
				t.Fatalf("live link = %d %s", resp.StatusCode, body)
			}

			tc.kill(t, f, creator, link)

			_, unknown := anonymous(t, srv, http.MethodGet, "/api/shared/not-a-real-token")
			for _, path := range []string{"", "/cover", "/download"} {
				resp, body := anonymous(t, srv, http.MethodGet, "/api/shared/"+token+path)
				if resp.StatusCode != http.StatusNotFound {
					t.Fatalf("GET %s = %d %s, want 404", path, resp.StatusCode, body)
				}
				if path == "" && !bytes.Equal(body, unknown) {
					t.Fatalf("dead link body %s differs from unknown token body %s", body, unknown)
				}
			}
		})
	}
}

func TestShareLinkListAndRevokePermissions(t *testing.T) {
	f := newSharedFixture(t)
	creator := f.owner.newReader("Link Creator", "creator@example.invalid")
	other := f.owner.newReader("Other Reader", "other@example.invalid")
	token, link := creator.mustCreateLink(f.bookID)
	revokePath := "/api/books/" + f.bookID + "/share-links/" + link.ID

	type listed struct {
		Data struct {
			Links []struct {
				ID            string `json:"id"`
				CreatedByName string `json:"createdByName"`
				CreatedByYou  bool   `json:"createdByYou"`
			} `json:"links"`
		} `json:"data"`
	}
	var mine, theirs, admin listed
	creator.do(http.MethodGet, "/api/books/"+f.bookID+"/share-links", nil, &mine)
	other.do(http.MethodGet, "/api/books/"+f.bookID+"/share-links", nil, &theirs)
	f.owner.do(http.MethodGet, "/api/books/"+f.bookID+"/share-links", nil, &admin)
	if len(mine.Data.Links) != 1 || !mine.Data.Links[0].CreatedByYou {
		t.Fatalf("creator list = %+v", mine.Data.Links)
	}
	if len(theirs.Data.Links) != 0 {
		t.Fatalf("other reader sees %+v", theirs.Data.Links)
	}
	if len(admin.Data.Links) != 1 || admin.Data.Links[0].CreatedByName != "Link Creator" || admin.Data.Links[0].CreatedByYou {
		t.Fatalf("owner list = %+v", admin.Data.Links)
	}

	if code := other.statusCode(http.MethodDelete, revokePath); code != http.StatusForbidden {
		t.Fatalf("other reader revoke = %d, want 403", code)
	}
	if resp, _ := anonymous(t, f.owner.srv.URL, http.MethodGet, "/api/shared/"+token); resp.StatusCode != http.StatusOK {
		t.Fatalf("link after refused revoke = %d", resp.StatusCode)
	}
	if code := f.owner.statusCode(http.MethodDelete, revokePath); code != http.StatusOK {
		t.Fatalf("owner revoke = %d, want 200", code)
	}
	if code := f.owner.statusCode(http.MethodDelete, revokePath); code != http.StatusOK {
		t.Fatalf("second revoke = %d, want 200", code)
	}
	if resp, _ := anonymous(t, f.owner.srv.URL, http.MethodGet, "/api/shared/"+token); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("link after revoke = %d, want 404", resp.StatusCode)
	}
	if code := f.owner.statusCode(http.MethodDelete, "/api/books/"+f.bookID+"/share-links/missing"); code != http.StatusNotFound {
		t.Fatalf("revoke unknown link = %d, want 404", code)
	}
}
