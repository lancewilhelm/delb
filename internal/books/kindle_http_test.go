package books_test

import (
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb"
	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/db"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/kindle"
	"github.com/lancewilhelm/delb/internal/testfixture"
)

const (
	kindleAgent = "Mozilla/5.0 (X11; U; Linux armv7l like Android; en-us) AppleWebKit/537.36 (KHTML, like Gecko) Version/5.0 Safari/537.36 Kindle Build/1.0"
	formType    = "application/x-www-form-urlencoded"
)

// kindleSite is a Delb server with one signed-up reader whose tag rules hide
// one book. The reader's cookies live in client.
type kindleSite struct {
	t       *testing.T
	db      *sql.DB
	server  *httptest.Server
	client  *http.Client
	library string
}

const kindleTestSecret = "synthetic-kindle-0123456789abcdef0123456789"

func newKindleSite(t *testing.T, smtp *kindle.SMTP) *kindleSite {
	t.Helper()
	return buildKindleSite(t, smtp, "")
}

// buildKindleSite also connects Gmail to the fake Google at googleURL when
// googleURL is set.
func buildKindleSite(t *testing.T, smtp *kindle.SMTP, googleURL string) *kindleSite {
	t.Helper()
	opened, err := db.Open(t.Context(), "file:"+filepath.Join(t.TempDir(), "kindle.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.DB.Close() })
	if _, err := db.Migrate(t.Context(), opened.DB, opened.FilePath, opened.IsMemory, delb.MigrationsFS); err != nil {
		t.Fatal(err)
	}
	testfixture.OpenRegistration(t, opened.DB)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	authSvc := auth.NewService(auth.ServiceOptions{
		DB: opened.DB, Secret: kindleTestSecret, Logger: logger,
	})
	var gmail *kindle.Gmail
	if googleURL != "" {
		gmail = kindle.NewGmail(opened.DB, kindleTestSecret, kindle.GoogleEndpointsAt(googleURL), nil)
	}
	library := t.TempDir()
	bookSvc := books.NewService(books.ServiceOptions{
		DB: opened.DB, AuthService: authSvc, LibraryDir: library, Logger: logger, KindleSMTP: smtp, KindleGmail: gmail,
		KindleSMTPSettings: kindle.NewSMTPSettings(opened.DB, kindleTestSecret),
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
	site := &kindleSite{t: t, db: opened.DB, server: server, library: library, client: &http.Client{
		Jar: jar,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
	site.do("POST", "/api/auth/sign-up/email", "application/json",
		`{"name":"Example reader","email":"reader@example.invalid","password":"SyntheticPassword123!"}`, server.URL, "", 200)
	site.exec(
		`UPDATE users SET role = 'reader' WHERE email = 'reader@example.invalid'`,
		`INSERT INTO tags (id, name, created_at, updated_at) VALUES ('private-tag', 'Private', 0, 0)`,
		`INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		 SELECT id, 'private-tag', 'block', 0 FROM users WHERE email = 'reader@example.invalid'`,
		`INSERT INTO books (id, title, sort_title, description, created_at, updated_at)
		 VALUES ('visible', 'Colour & Ink', 'Colour & Ink', '<p>First <b>part</b>.</p><script>alert(1)</script><p>Second &amp; last.</p>', 0, 0),
		        ('hidden', 'Hidden Book', 'Hidden Book', NULL, 0, 0)`,
		`INSERT INTO book_tags (book_id, tag_id) VALUES ('hidden', 'private-tag')`,
		`INSERT INTO book_files (id, book_id, format, relative_path, created_at)
		 VALUES ('visible-file', 'visible', 'epub', 'visible/book.epub', 0),
		        ('unsupported-file', 'visible', 'mobi', 'visible/book.mobi', 0),
		        ('hidden-file', 'hidden', 'epub', 'hidden/book.epub', 0)`,
	)
	return site
}

func (s *kindleSite) exec(statements ...string) {
	s.t.Helper()
	for _, statement := range statements {
		if _, err := s.db.ExecContext(s.t.Context(), statement); err != nil {
			s.t.Fatal(err)
		}
	}
}

// do sends one request and fails the test unless the response has status want.
func (s *kindleSite) do(method, path, contentType, body, origin, agent string, want int) (http.Header, string) {
	s.t.Helper()
	req, err := http.NewRequestWithContext(s.t.Context(), method, s.server.URL+path, strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Origin", origin)
	req.Header.Set("User-Agent", agent)
	resp, err := s.client.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		s.t.Fatal(err)
	}
	if resp.StatusCode != want {
		s.t.Fatalf("%s %s returned %d, want %d: %s", method, path, resp.StatusCode, want, raw)
	}
	return resp.Header, string(raw)
}

func (s *kindleSite) page(path string, want int) string {
	s.t.Helper()
	_, html := s.do("GET", path, "", "", "", kindleAgent, want)
	return html
}

func (s *kindleSite) post(path string, form url.Values, want int) http.Header {
	s.t.Helper()
	header, _ := s.do("POST", path, formType, form.Encode(), s.server.URL, kindleAgent, want)
	return header
}

func (s *kindleSite) signIn() {
	s.t.Helper()
	s.post("/kindle/sign-in", url.Values{"email": {"reader@example.invalid"}, "password": {"SyntheticPassword123!"}}, 303)
}

func (s *kindleSite) signOut() {
	s.t.Helper()
	s.post("/kindle/sign-out", nil, 303)
}

func TestKindlePagesShowOnlyVisibleBooksToTheReader(t *testing.T) {
	site := newKindleSite(t, nil)
	site.exec(
		`INSERT INTO user_book_status (user_id, book_id, status, updated_at, tbr_rank)
		 SELECT id, book, 'to_be_read', 0, rank FROM users, (SELECT 'visible' AS book, 1 AS rank UNION SELECT 'hidden', 2)`,
		`INSERT INTO personal_shelves (id, owner_id, name, created_at)
		 SELECT 'mine', id, 'Winter reading', 0 FROM users`,
		`INSERT INTO personal_shelf_books (shelf_id, book_id, added_at) VALUES ('mine', 'visible', 0), ('mine', 'hidden', 0)`,
		`INSERT INTO users (id, name, email, email_verified, created_at, updated_at, role)
		 VALUES ('other', 'Other reader', 'other@example.invalid', 0, 0, 0, 'reader')`,
		`INSERT INTO personal_shelves (id, owner_id, name, created_at) VALUES ('theirs', 'other', 'Not yours', 0)`,
	)
	pages := []string{"/kindle", "/kindle/books", "/kindle/books/visible", "/kindle/to-be-read", "/kindle/shelves", "/kindle/shelves/mine"}

	site.signOut()
	for _, path := range pages {
		header, _ := site.do("GET", path, "", "", "", kindleAgent, 303)
		if header.Get("Location") != "/kindle/sign-in" {
			t.Fatalf("guest at %s went to %q, want the sign-in page", path, header.Get("Location"))
		}
	}
	if html := site.page("/kindle/sign-in", 200); !strings.Contains(html, `action="/kindle/sign-in"`) {
		t.Fatalf("sign-in page has no form: %s", html)
	}

	site.signIn()
	for _, path := range pages {
		html := site.page(path, 200)
		if !strings.Contains(html, "Colour &amp; Ink") || strings.Contains(html, "Hidden Book") || strings.Contains(html, "<script") {
			t.Fatalf("%s should list only the visible book:\n%s", path, html)
		}
	}
	site.page("/kindle/books/hidden", 404)
	site.page("/kindle/shelves/theirs", 404)

	if html := site.page("/kindle/books?q=missing", 200); !strings.Contains(html, "No books found") {
		t.Fatalf("search did not filter the list: %s", html)
	}
	if html := site.page("/kindle/books?q=colour", 200); !strings.Contains(html, "Colour &amp; Ink") {
		t.Fatalf("search did not find the title: %s", html)
	}
	book := site.page("/kindle/books/visible", 200)
	for _, want := range []string{"<p>First part.</p>", "<p>Second &amp; last.</p>"} {
		if !strings.Contains(book, want) {
			t.Fatalf("description should render as plain paragraphs, missing %q:\n%s", want, book)
		}
	}
	if strings.Contains(book, "alert(1)") || strings.Contains(book, "<b>") {
		t.Fatalf("description markup reached the page:\n%s", book)
	}
}

func TestKindleSendToKindle(t *testing.T) {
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
	site := newKindleSite(t, smtp)
	site.exec(`INSERT INTO user_settings (user_id, settings, updated_at)
		SELECT id, '{"kindleEmail":"reader@kindle.com"}', 1 FROM users WHERE email = 'reader@example.invalid'`)
	site.signOut()
	site.do("GET", "/api/kindle", "", "", "", "", 401)

	signIn := url.Values{"email": {"reader@example.invalid"}, "password": {"SyntheticPassword123!"}}.Encode()
	site.do("POST", "/kindle/sign-in", formType, signIn, "", kindleAgent, 403)
	site.signIn()
	site.do("GET", "/api/kindle", "", "", "", "", 200)

	if html := site.page("/kindle/books/visible", 200); !strings.Contains(html, "reader@kindle.com") || !strings.Contains(html, "visible-file") {
		t.Fatalf("missing the Kindle send form: %s", html)
	}
	api := func(bookID, payload string, status int) {
		t.Helper()
		site.do("POST", "/api/books/"+bookID+"/send-to-kindle", "application/json", payload, site.server.URL, "", status)
	}
	api("visible", `{"fileId":"hidden-file"}`, 404)
	api("hidden", `{"fileId":"hidden-file"}`, 404)
	api("visible", `{"fileId":"unsupported-file"}`, 400)
	api("visible", `{"fileId":"visible-file","email":"reader@example.invalid"}`, 400)
	api("visible", `{"fileId":"visible-file"}`, 404)
	site.do("POST", "/kindle/books/visible/send", formType, "fileId=visible-file", "https://elsewhere.example.invalid", kindleAgent, 403)
	site.signOut()
	site.do("GET", "/api/kindle", "", "", "", "", 401)
}

func TestKindleReadingFormsChangeTheReadersData(t *testing.T) {
	site := newKindleSite(t, nil)
	reading := func() (status, rating string) {
		t.Helper()
		_, body := site.do("GET", "/api/books/visible", "", "", "", "", 200)
		var book struct {
			Data struct {
				Book struct {
					UserStatus *string `json:"userStatus"`
					UserRating *int    `json:"userRating"`
				} `json:"book"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(body), &book); err != nil {
			t.Fatal(err)
		}
		if book.Data.Book.UserStatus != nil {
			status = *book.Data.Book.UserStatus
		}
		if book.Data.Book.UserRating != nil {
			rating = strconv.Itoa(*book.Data.Book.UserRating)
		}
		return status, rating
	}

	header := site.post("/kindle/books/visible/status", url.Values{"status": {"reading"}}, 303)
	if header.Get("Location") != "/kindle/books/visible?done=status" {
		t.Fatalf("status form redirected to %q", header.Get("Location"))
	}
	site.post("/kindle/books/visible/rating", url.Values{"rating": {"7"}}, 303)
	if status, rating := reading(); status != "reading" || rating != "7" {
		t.Fatalf("after the forms the API reports status %q and rating %q", status, rating)
	}
	html := site.page("/kindle/books/visible?done=status", 200)
	if !strings.Contains(html, "Your status is saved.") || !strings.Contains(html, "★★★½") {
		t.Fatalf("book page does not show the saved reading data:\n%s", html)
	}

	// Forms from another site, bad values, and hidden books change nothing.
	site.do("POST", "/kindle/books/visible/status", formType, "status=finished", "https://elsewhere.example.invalid", kindleAgent, 403)
	site.do("POST", "/kindle/books/visible/rating", formType, "rating=2", "", kindleAgent, 403)
	site.post("/kindle/books/visible/status", url.Values{"status": {"lost"}}, 400)
	site.post("/kindle/books/visible/rating", url.Values{"rating": {"11"}}, 400)
	site.post("/kindle/books/hidden/status", url.Values{"status": {"reading"}}, 404)
	site.post("/kindle/books/hidden/rating", url.Values{"rating": {"4"}}, 404)
	if status, rating := reading(); status != "reading" || rating != "7" {
		t.Fatalf("rejected forms changed the data: status %q, rating %q", status, rating)
	}
	var hidden int
	if err := site.db.QueryRowContext(t.Context(), `SELECT
		(SELECT COUNT(*) FROM user_book_status WHERE book_id = 'hidden') +
		(SELECT COUNT(*) FROM book_ratings WHERE book_id = 'hidden')`).Scan(&hidden); err != nil || hidden != 0 {
		t.Fatalf("hidden book has %d reading rows (err %v)", hidden, err)
	}

	site.post("/kindle/books/visible/status", url.Values{"status": {""}}, 303)
	site.post("/kindle/books/visible/rating", url.Values{"rating": {"0"}}, 303)
	if status, rating := reading(); status != "" || rating != "" {
		t.Fatalf("clearing left status %q and rating %q", status, rating)
	}
}

func TestKindleViewIsTheDefaultOnKindlesUntilTheReaderChoosesTheFullApp(t *testing.T) {
	site := newKindleSite(t, nil)
	home := func(agent string) string {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), "GET", site.server.URL+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("User-Agent", agent)
		resp, err := site.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if location := resp.Header.Get("Location"); location != "" {
			return location
		}
		body, _ := io.ReadAll(resp.Body)
		return string(body)
	}

	if got := home(kindleAgent); got != "/kindle" {
		t.Fatalf("a Kindle opening / got %q, want the Kindle view", got)
	}
	const desktop = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"
	if got := home(desktop); got != "regular app" {
		t.Fatalf("a desktop browser opening / got %q, want the full app", got)
	}

	header, _ := site.do("GET", "/kindle/full-app", "", "", "", kindleAgent, 303)
	if header.Get("Location") != "/" {
		t.Fatalf("Full app went to %q", header.Get("Location"))
	}
	if got := home(kindleAgent); got != "regular app" {
		t.Fatalf("after choosing the full app, / got %q", got)
	}

	site.page("/kindle", 200)
	if got := home(kindleAgent); got != "/kindle" {
		t.Fatalf("after opening the Kindle view again, / got %q", got)
	}
}

func TestKindleProgressReviewAndNotesBelongToTheReader(t *testing.T) {
	site := newKindleSite(t, nil)
	site.exec(
		`UPDATE books SET pages = 320 WHERE id = 'visible'`,
		`INSERT INTO users (id, name, email, email_verified, created_at, updated_at, role)
		 VALUES ('other', 'Other reader', 'other@example.invalid', 0, 0, 0, 'reader')`,
		`INSERT INTO book_notes (id, user_id, book_id, text, created_at, updated_at)
		 VALUES ('their-note', 'other', 'visible', 'Another reader wrote this note', 0, 0)`,
		`INSERT INTO user_book_reviews (user_id, book_id, text, contains_spoilers, created_at, updated_at)
		 VALUES ('other', 'visible', 'Another reader wrote this review', 0, 0, 0)`,
	)
	api := func(path string, into any) {
		t.Helper()
		_, body := site.do("GET", path, "", "", "", "", 200)
		if err := json.Unmarshal([]byte(body), into); err != nil {
			t.Fatal(err)
		}
	}
	type progressEntry struct {
		ProgressPercent float64 `json:"progressPercent"`
		PageNumber      *int    `json:"pageNumber"`
		OccurredDate    string  `json:"occurredDate"`
	}
	progress := func() (latest *progressEntry, history []progressEntry) {
		t.Helper()
		var out struct {
			Data struct {
				Latest  *progressEntry  `json:"latest"`
				History []progressEntry `json:"history"`
			} `json:"data"`
		}
		api("/api/books/visible/progress", &out)
		return out.Data.Latest, out.Data.History
	}
	type note struct {
		ID, Text string
	}
	notes := func() []note {
		t.Helper()
		var out struct {
			Data []note `json:"data"`
		}
		api("/api/books/visible/notes", &out)
		return out.Data
	}
	review := func() (text string, spoilers bool) {
		t.Helper()
		var out struct {
			Data struct {
				Text             string `json:"text"`
				ContainsSpoilers bool   `json:"containsSpoilers"`
			} `json:"data"`
		}
		api("/api/books/visible/review", &out)
		return out.Data.Text, out.Data.ContainsSpoilers
	}

	// Log your page: by page on a chosen date, then by percent today.
	header := site.post("/kindle/books/visible/progress", url.Values{"value": {"120"}, "unit": {"page"}, "date": {"2026-11-02"}}, 303)
	if header.Get("Location") != "/kindle/books/visible?done=progress#my-reading" {
		t.Fatalf("progress form redirected to %q", header.Get("Location"))
	}
	if latest, _ := progress(); latest == nil || latest.PageNumber == nil || *latest.PageNumber != 120 ||
		latest.ProgressPercent != 37.5 || latest.OccurredDate != "2026-11-02" {
		t.Fatalf("after logging page 120 the API reports %+v", latest)
	}
	site.post("/kindle/books/visible/progress", url.Values{"value": {"50"}, "unit": {"percent"}, "date": {""}}, 303)
	if latest, history := progress(); latest == nil || latest.ProgressPercent != 50 || latest.PageNumber != nil || len(history) != 2 {
		t.Fatalf("after logging 50%% the API reports %+v and %d entries", latest, len(history))
	}
	html := site.page("/kindle/books/visible?done=progress", 200)
	for _, want := range []string{"Your progress is saved.", "Latest progress: </span>50<small", "Page 120", "Manually logged", "&#43;12.5%"} {
		if !strings.Contains(html, want) {
			t.Fatalf("book page is missing %q:\n%s", want, html)
		}
	}

	// The review is plain text: markup is stored as typed and shown escaped.
	site.post("/kindle/books/visible/review", url.Values{"text": {"  A <b>bold</b> claim.\r\nSecond line.  "}, "spoilers": {"on"}}, 303)
	if text, spoilers := review(); text != "A <b>bold</b> claim.\nSecond line." || !spoilers {
		t.Fatalf("the API reads the review as %q with spoilers %v", text, spoilers)
	}

	// Notes: add one at a page, edit it, and see only the reader's own.
	header = site.post("/kindle/books/visible/notes", url.Values{"text": {"Lovely passage."}, "page": {"41"}}, 303)
	if header.Get("Location") != "/kindle/books/visible?done=note#notes" {
		t.Fatalf("note form redirected to %q", header.Get("Location"))
	}
	added := notes()
	if len(added) != 1 || added[0].Text != "p. 41 — Lovely passage." {
		t.Fatalf("the API lists the notes %+v", added)
	}
	site.post("/kindle/books/visible/notes/"+added[0].ID, url.Values{"text": {"p. 41 — Edited passage."}}, 303)
	if edited := notes(); len(edited) != 1 || edited[0].Text != "p. 41 — Edited passage." {
		t.Fatalf("after the edit the API lists %+v", edited)
	}
	html = site.page("/kindle/books/visible", 200)
	for _, want := range []string{"A &lt;b&gt;bold&lt;/b&gt; claim.\nSecond line.", "Contains spoilers", "p. 41", "Edited passage."} {
		if !strings.Contains(html, want) {
			t.Fatalf("book page is missing %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, "<b>bold") || strings.Contains(html, "Another reader") {
		t.Fatalf("book page shows markup or another reader's writing:\n%s", html)
	}

	// Forms from another site, bad values, other readers' notes, and hidden
	// books change nothing.
	for _, path := range []string{"progress", "review", "notes", "notes/" + added[0].ID, "notes/" + added[0].ID + "/delete"} {
		site.do("POST", "/kindle/books/visible/"+path, formType, "value=10&unit=page&text=x", "https://elsewhere.example.invalid", kindleAgent, 403)
	}
	for _, form := range []url.Values{
		{"value": {""}, "unit": {"page"}},
		{"value": {"12.5"}, "unit": {"page"}},
		{"value": {"321"}, "unit": {"page"}},
		{"value": {"-1"}, "unit": {"page"}},
		{"value": {"101"}, "unit": {"percent"}},
		{"value": {"NaN"}, "unit": {"percent"}},
		{"value": {"10"}, "unit": {"page"}, "date": {"someday"}},
	} {
		site.post("/kindle/books/visible/progress", form, 400)
	}
	site.post("/kindle/books/visible/review", url.Values{"text": {strings.Repeat("x", 50001)}}, 400)
	site.post("/kindle/books/visible/notes", url.Values{"text": {"   "}, "page": {"3"}}, 400)
	site.post("/kindle/books/visible/notes", url.Values{"text": {"A note"}, "page": {"0"}}, 400)
	site.post("/kindle/books/visible/notes/"+added[0].ID, url.Values{"text": {" "}}, 400)
	site.post("/kindle/books/visible/notes/their-note", url.Values{"text": {"Taken over"}}, 404)
	site.post("/kindle/books/visible/notes/their-note/delete", nil, 404)
	site.post("/kindle/books/hidden/progress", url.Values{"value": {"10"}, "unit": {"percent"}}, 404)
	site.post("/kindle/books/hidden/review", url.Values{"text": {"Hidden thoughts"}}, 404)
	site.post("/kindle/books/hidden/notes", url.Values{"text": {"Hidden note"}}, 404)
	if _, history := progress(); len(history) != 2 {
		t.Fatalf("rejected forms changed the progress history to %d entries", len(history))
	}
	if text, _ := review(); text != "A <b>bold</b> claim.\nSecond line." {
		t.Fatalf("rejected forms changed the review to %q", text)
	}
	var stray int
	if err := site.db.QueryRowContext(t.Context(), `SELECT
		(SELECT COUNT(*) FROM user_book_progress_log WHERE book_id = 'hidden') +
		(SELECT COUNT(*) FROM user_book_reviews WHERE book_id = 'hidden') +
		(SELECT COUNT(*) FROM book_notes WHERE book_id = 'hidden') +
		(SELECT COUNT(*) FROM book_notes WHERE id = 'their-note' AND text = 'Another reader wrote this note')`).Scan(&stray); err != nil || stray != 1 {
		t.Fatalf("hidden or other readers' rows changed: count %d, err %v", stray, err)
	}

	// An empty review clears it, and Delete removes the note.
	site.post("/kindle/books/visible/review", url.Values{"text": {""}}, 303)
	site.post("/kindle/books/visible/notes/"+added[0].ID+"/delete", nil, 303)
	if text, _ := review(); text != "" {
		t.Fatalf("clearing left the review %q", text)
	}
	if left := notes(); len(left) != 0 {
		t.Fatalf("delete left the notes %+v", left)
	}
}

func TestKindleCatalogPagesCountOnlyVisibleBooks(t *testing.T) {
	site := newKindleSite(t, nil)
	site.exec(
		`INSERT INTO books (id, title, sort_title, created_at, updated_at)
		 VALUES ('prequel', 'Before the Ink', 'Before the Ink', 0, 0)`,
		`INSERT INTO authors (id, name, created_at, updated_at)
		 VALUES ('a-shared', 'Shared Author', 0, 0), ('a-hidden', 'Secret Author', 0, 0)`,
		`INSERT INTO book_authors (book_id, author_id) VALUES ('visible', 'a-shared'), ('hidden', 'a-shared'), ('hidden', 'a-hidden')`,
		`INSERT INTO series (id, name, created_at, updated_at)
		 VALUES ('s-shared', 'Shared Series', 0, 0), ('s-hidden', 'Secret Series', 0, 0)`,
		`UPDATE books SET series_id = 's-shared', series_index = 2 WHERE id = 'visible'`,
		`UPDATE books SET series_id = 's-shared', series_index = 1.5 WHERE id = 'prequel'`,
		`UPDATE books SET series_id = 's-shared', series_index = 0.5 WHERE id = 'hidden'`,
		`INSERT INTO publishers (id, name, created_at, updated_at)
		 VALUES ('p-shared', 'Shared Press', 0, 0), ('p-hidden', 'Secret Press', 0, 0)`,
		`UPDATE books SET publisher_id = 'p-shared' WHERE id = 'visible'`,
		`UPDATE books SET publisher_id = 'p-hidden' WHERE id = 'hidden'`,
		`INSERT INTO genres (id, name, created_at, updated_at)
		 VALUES ('g-shared', 'Shared Genre', 0, 0), ('g-hidden', 'Secret Genre', 0, 0)`,
		`INSERT INTO book_genres (book_id, genre_id) VALUES ('visible', 'g-shared'), ('hidden', 'g-shared'), ('hidden', 'g-hidden')`,
		`INSERT INTO tags (id, name, created_at, updated_at) VALUES ('t-shared', 'Shared Tag', 0, 0)`,
		`INSERT INTO book_tags (book_id, tag_id) VALUES ('visible', 't-shared'), ('hidden', 't-shared')`,
	)
	pages := []string{"/kindle/more"}
	for _, kind := range []string{"authors", "series", "publishers", "genres", "tags"} {
		pages = append(pages, "/kindle/"+kind, "/kindle/"+kind+"/"+kind[:1]+"-shared")
	}

	site.signOut()
	for _, path := range pages {
		header, _ := site.do("GET", path, "", "", "", kindleAgent, 303)
		if header.Get("Location") != "/kindle/sign-in" {
			t.Fatalf("guest at %s went to %q, want the sign-in page", path, header.Get("Location"))
		}
	}

	site.signIn()
	for _, path := range pages {
		html := site.page(path, 200)
		if strings.Contains(html, "Hidden Book") || strings.Contains(html, "Secret") || strings.Contains(html, "Private") {
			t.Fatalf("%s shows a hidden book or a term with only hidden books:\n%s", path, html)
		}
	}
	more := site.page("/kindle/more", 200)
	for _, kind := range []string{"authors", "series", "publishers", "genres", "tags"} {
		if !strings.Contains(more, `href="/kindle/`+kind+`"`) {
			t.Fatalf("More does not link to %s:\n%s", kind, more)
		}
		index := site.page("/kindle/"+kind, 200)
		term := site.page("/kindle/"+kind+"/"+kind[:1]+"-shared", 200)
		count := "1 book"
		if kind == "series" {
			count = "2 books"
		}
		for _, html := range []string{index, term} {
			if !strings.Contains(html, "Shared") || !strings.Contains(html, ">"+count+"<") {
				t.Fatalf("%s should show the shared term with %q:\n%s", kind, count, html)
			}
		}
		if !strings.Contains(term, "Colour &amp; Ink") {
			t.Fatalf("the %s page does not list the visible book:\n%s", kind, term)
		}
	}
	for _, path := range []string{"/kindle/authors/a-hidden", "/kindle/series/s-hidden", "/kindle/publishers/p-hidden",
		"/kindle/genres/g-hidden", "/kindle/tags/private-tag", "/kindle/tags/missing"} {
		site.page(path, 404)
	}

	series := site.page("/kindle/series/s-shared", 200)
	prequel, sequel := strings.Index(series, "Before the Ink"), strings.Index(series, "Colour &amp; Ink")
	if prequel < 0 || sequel < prequel || !strings.Contains(series, `class="rank">1.5<`) {
		t.Fatalf("the series page should list books by series position:\n%s", series)
	}
	if html := site.page("/kindle/authors?q=shared", 200); !strings.Contains(html, "Shared Author") {
		t.Fatalf("the filter did not find the author:\n%s", html)
	}
	if html := site.page("/kindle/authors?q=nobody", 200); !strings.Contains(html, "No authors match") {
		t.Fatalf("the filter did not narrow the list:\n%s", html)
	}

	book := site.page("/kindle/books/visible", 200)
	for _, link := range []string{"/kindle/authors/a-shared", "/kindle/series/s-shared", "/kindle/publishers/p-shared",
		"/kindle/genres/g-shared", "/kindle/tags/t-shared"} {
		if !strings.Contains(book, `href="`+link+`"`) {
			t.Fatalf("the book page does not link to %s:\n%s", link, book)
		}
	}
}
