package books_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb"
	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/db"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/kindle"
)

func TestKindleRoutesShareSessionsAndVisibility(t *testing.T) {
	opened, err := db.Open(t.Context(), "file:"+filepath.Join(t.TempDir(), "kindle.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.DB.Close() })
	if _, err := db.Migrate(t.Context(), opened.DB, opened.FilePath, opened.IsMemory, delb.MigrationsFS); err != nil {
		t.Fatal(err)
	}

	t.Setenv("DELB_KINDLE_SMTP_HOST", "127.0.0.1")
	t.Setenv("DELB_KINDLE_SMTP_PORT", "587")
	t.Setenv("DELB_KINDLE_FROM", "books@example.invalid")
	t.Setenv("DELB_KINDLE_SMTP_USER", "")
	t.Setenv("DELB_KINDLE_SMTP_PASSWORD", "")
	t.Setenv("DELB_KINDLE_MAX_ATTACHMENT_MIB", "17")
	smtp, err := kindle.LoadSMTP()
	if err != nil {
		t.Fatal(err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	authSvc := auth.NewService(auth.ServiceOptions{
		DB: opened.DB, Secret: "synthetic-kindle-0123456789abcdef0123456789", Logger: logger,
	})
	bookSvc := books.NewService(books.ServiceOptions{
		DB: opened.DB, AuthService: authSvc, LibraryDir: t.TempDir(), Logger: logger, KindleSMTP: smtp,
	})
	server := httptest.NewServer(httpapi.NewHandler(httpapi.RouterOptions{
		AuthService: authSvc, Logger: logger, Services: []httpapi.RouteRegistrar{bookSvc},
		Upstream: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "regular app")
		}),
	}))
	t.Cleanup(server.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	request := func(method, path, contentType, body, origin, agent string, want int) (http.Header, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Origin", origin)
		req.Header.Set("User-Agent", agent)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != want {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, resp.StatusCode, want, raw)
		}
		return resp.Header, string(raw)
	}

	const kindleAgent = "Mozilla/5.0 (X11; Linux armv7l) AppleWebKit/535 Safari/535 Kindle/5.0"
	header, _ := request("GET", "/", "", "", "", kindleAgent, 302)
	if header.Get("Location") != "/kindle" || !strings.Contains(strings.Join(header.Values("Vary"), ","), "User-Agent") {
		t.Fatalf("unexpected Kindle redirect headers: %v", header)
	}
	request("GET", "/", "", "", "", "Mozilla/5.0 Silk/130 Kindle Fire", 200)
	request("GET", "/?view=full", "", "", "", kindleAgent, 200)
	header, _ = request("GET", "/kindle", "", "", "", "", 303)
	if header.Get("Location") != "/kindle/sign-in" {
		t.Fatalf("guest redirect: %v", header)
	}
	request("POST", "/api/auth/sign-up/email", "application/json",
		`{"name":"Example reader","email":"reader@example.invalid","password":"SyntheticPassword123!"}`, server.URL, "", 200)
	request("POST", "/api/auth/sign-out", "application/json", "", server.URL, "", 200)

	request("GET", "/api/kindle", "", "", "", "", 401)

	const formType = "application/x-www-form-urlencoded"
	signIn := url.Values{"email": {"reader@example.invalid"}, "password": {"SyntheticPassword123!"}}.Encode()
	request("POST", "/kindle/sign-in", formType, signIn, "", kindleAgent, 403)
	request("POST", "/kindle/sign-in", formType, signIn, server.URL, kindleAgent, 303)
	request("GET", "/api/kindle", "", "", "", "", 200)

	for _, statement := range []string{
		`UPDATE users SET role = 'reader' WHERE email = 'reader@example.invalid'`,
		`INSERT INTO tags (id, name, created_at, updated_at) VALUES ('private-tag', 'Private', 0, 0)`,
		`INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		 SELECT id, 'private-tag', 'block', 0 FROM users WHERE email = 'reader@example.invalid'`,
		`INSERT INTO books (id, title, sort_title, created_at, updated_at)
		 VALUES ('visible', 'Colour & Ink', 'Colour & Ink', 0, 0), ('hidden', 'Hidden Book', 'Hidden Book', 0, 0)`,
		`INSERT INTO book_tags (book_id, tag_id) VALUES ('hidden', 'private-tag')`,
		`INSERT INTO book_files (id, book_id, format, relative_path, created_at)
		 VALUES ('visible-file', 'visible', 'epub', 'visible/book.epub', 0),
		        ('unsupported-file', 'visible', 'mobi', 'visible/book.mobi', 0),
		        ('hidden-file', 'hidden', 'epub', 'hidden/book.epub', 0)`,
		`INSERT INTO user_settings (user_id, settings, updated_at)
		  SELECT id, '{"kindleEmail":"reader@kindle.com"}', 1 FROM users WHERE email = 'reader@example.invalid'`,
	} {
		if _, err := opened.DB.ExecContext(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}

	_, html := request("GET", "/kindle", "", "", "", kindleAgent, 200)
	if !strings.Contains(html, "Colour &amp; Ink") || strings.Contains(html, "Hidden Book") || strings.Contains(html, "<script") {
		t.Fatalf("unexpected Kindle library HTML: %s", html)
	}
	_, html = request("GET", "/kindle?q=missing", "", "", "", kindleAgent, 200)
	if !strings.Contains(html, "No books found") {
		t.Fatalf("search did not filter the list: %s", html)
	}
	_, html = request("GET", "/kindle/books/visible", "", "", "", kindleAgent, 200)
	if !strings.Contains(html, "reader@kindle.com") || !strings.Contains(html, "visible-file") {
		t.Fatalf("missing the Kindle send form: %s", html)
	}
	request("GET", "/kindle/books/hidden", "", "", "", kindleAgent, 404)

	api := func(bookID, payload string, status int) {
		t.Helper()
		request("POST", "/api/books/"+bookID+"/send-to-kindle", "application/json", payload, server.URL, "", status)
	}
	api("visible", `{"fileId":"hidden-file"}`, 404)
	api("hidden", `{"fileId":"hidden-file"}`, 404)
	api("visible", `{"fileId":"unsupported-file"}`, 400)
	api("visible", `{"fileId":"visible-file","email":"reader@example.invalid"}`, 400)
	api("visible", `{"fileId":"visible-file"}`, 404)
	request("POST", "/kindle/books/visible/send", formType, "fileId=visible-file", "https://elsewhere.example.invalid", kindleAgent, 403)
	request("POST", "/kindle/sign-out", formType, "", server.URL, kindleAgent, 303)
	request("GET", "/api/kindle", "", "", "", "", 401)
}
