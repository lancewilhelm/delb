package books_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// fakeGoogleBooks answers each query with the volumes registered for it.
type fakeGoogleBooks struct {
	mu      sync.Mutex
	volumes map[string]string
	queries []string
	down    bool
}

func newScanEnv(t *testing.T) (*metadataTestEnv, *fakeGoogleBooks) {
	t.Helper()
	fake := &fakeGoogleBooks{volumes: map[string]string{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		q := r.URL.Query().Get("q")
		fake.queries = append(fake.queries, q)
		if fake.down {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, `{"items":[`+fake.volumes[q]+`]}`)
	}))
	t.Cleanup(srv.Close)
	env := newMetadataTestEnv(t, srv.URL, nil)
	env.signUpOwner()
	return env, fake
}

func volume(title, author, isbn string) string {
	ids := ""
	if isbn != "" {
		ids = fmt.Sprintf(`,"industryIdentifiers":[{"type":"ISBN_13","identifier":%q}]`, isbn)
	}
	return fmt.Sprintf(`{"id":"v","volumeInfo":{"title":%q,"authors":[%q]%s}}`, title, author, ids)
}

func (e *metadataTestEnv) scan(isbn string) map[string]any {
	e.t.Helper()
	code, raw, out := e.doJSON(http.MethodPost, "/api/books/scan", map[string]any{"isbn": isbn})
	if code != http.StatusOK {
		e.t.Fatalf("scan %s = %d (%s)", isbn, code, raw)
	}
	return out["data"].(map[string]any)
}

func (e *metadataTestEnv) wantOutcome(isbn, want string) map[string]any {
	e.t.Helper()
	got := e.scan(isbn)
	if got["outcome"] != want {
		e.t.Fatalf("scan %s = %v, want %s", isbn, got, want)
	}
	return got
}

func (e *metadataTestEnv) addBook(title, author, identifiers string) string {
	e.t.Helper()
	body := map[string]any{"title": title, "authors": []string{author}}
	if identifiers != "" {
		body["identifiers"] = identifiers
	}
	code, raw, out := e.doJSON(http.MethodPost, "/api/books", body)
	if code != http.StatusOK {
		e.t.Fatalf("add %s = %d (%s)", title, code, raw)
	}
	return out["data"].(map[string]any)["book"].(map[string]any)["id"].(string)
}

func (e *metadataTestEnv) count(query string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.opened.DB.QueryRow(query, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestScanAddsABookOnceAndRemembersItsISBN(t *testing.T) {
	env, fake := newScanEnv(t)
	// The provider record has no ISBN of its own.
	fake.volumes["isbn:9780306406157"] = volume("The Paper Orchard", "Mira Vale", "")

	added := env.wantOutcome("978-0-306-40615-7", "added")
	id := added["book"].(map[string]any)["id"].(string)
	if n := env.count(`SELECT count(*) FROM books b JOIN book_identifiers i ON i.book_id = b.id
		WHERE b.id = ? AND b.has_physical_copy = 1 AND i.type = 'isbn13' AND i.value = '9780306406157'`, id); n != 1 {
		t.Fatal("the new book is not marked as physical with the scanned ISBN")
	}

	// The library answers a repeat scan, in either form, without the provider.
	fake.down = true
	for _, isbn := range []string{"9780306406157", "0306406152", "978030640615751800"} {
		again := env.wantOutcome(isbn, "already")
		if again["book"].(map[string]any)["id"] != id {
			t.Fatalf("scan %s found %v, want %s", isbn, again, id)
		}
	}
	if len(fake.queries) != 1 {
		t.Fatalf("provider queries = %v, want one", fake.queries)
	}
}

func TestScanMarksABookTheLibraryAlreadyHas(t *testing.T) {
	env, fake := newScanEnv(t)
	byISBN := env.addBook("Lanterns at Low Tide", "Oren Pike", "isbn:0-306-40615-2")
	if got := env.wantOutcome("9780306406157", "marked"); got["book"].(map[string]any)["id"] != byISBN {
		t.Fatalf("marked %v, want %s", got, byISBN)
	}

	// An ebook edition has another ISBN but the same title and author.
	byTitle := env.addBook("Salt and Signal", "Ines Marlow", "")
	fake.volumes["isbn:9780000000019"] = volume("Salt and signal", "Ines Marlow", "9780000000019")
	if got := env.wantOutcome("9780000000019", "marked"); got["book"].(map[string]any)["id"] != byTitle {
		t.Fatalf("marked %v, want %s", got, byTitle)
	}
	env.wantOutcome("9780000000019", "already")
	if n := env.count(`SELECT count(*) FROM books`); n != 2 {
		t.Fatalf("books = %d, want 2", n)
	}
}

func TestScanLeavesUncertainMatchesForReview(t *testing.T) {
	for name, tc := range map[string]struct{ owned, scanned, want string }{
		"print edition has a subtitle": {"Glass Harbor Light", "Glass Harbor Light: A Novel", "review"},
		"owned edition has a subtitle": {"Glass Harbor Light: A Novel", "Glass Harbor Light", "review"},
		"another volume":               {"Night Ferry 1", "Night Ferry 2", "review"},
		"another book in the series":   {"Tide Wars: The First Lamp", "Tide Wars: A Cold Harbor", "added"},
	} {
		t.Run(name, func(t *testing.T) {
			env, fake := newScanEnv(t)
			owned := env.addBook(tc.owned, "Tess Arden", "")
			fake.volumes["isbn:9780000000019"] = volume(tc.scanned, "Tess Arden", "9780000000019")
			got := env.wantOutcome("9780000000019", tc.want)
			if tc.want != "review" {
				return
			}
			if n := env.count(`SELECT count(*) FROM books WHERE has_physical_copy = 1`); n != 0 {
				t.Fatal("a review changed the library")
			}

			// The reviewed item goes back through the import endpoint.
			code, raw, _ := env.doJSON(http.MethodPost, "/api/books/metadata-import/create", map[string]any{
				"provider": got["provider"], "item": got["item"], "hasPhysicalCopy": true,
				"duplicateAction": "use_existing", "existingBookId": owned,
			})
			if code != http.StatusOK || env.count(`SELECT count(*) FROM books WHERE id = ? AND has_physical_copy = 1`, owned) != 1 {
				t.Fatalf("resolve = %d (%s)", code, raw)
			}
		})
	}
}

func TestScanRejectsWrongRecordsAndNumbers(t *testing.T) {
	env, fake := newScanEnv(t)
	fake.volumes["isbn:9780306406157"] = volume("A Bibliography", "Some Compiler", "9780000000019")
	env.wantOutcome("9780306406157", "not_found")
	env.wantOutcome("9780000000026", "not_found")

	for _, isbn := range []string{"", "hello", "9780306406158", "0306406153", "5012345678900", "97803064061579780000000019"} {
		if code, raw, _ := env.doJSON(http.MethodPost, "/api/books/scan", map[string]any{"isbn": isbn}); code != http.StatusBadRequest {
			t.Errorf("scan %q = %d (%s), want 400", isbn, code, raw)
		}
	}
	fake.down = true
	if code, raw, _ := env.doJSON(http.MethodPost, "/api/books/scan", map[string]any{"isbn": "9780306406157"}); code != http.StatusBadGateway {
		t.Errorf("scan while the provider is down = %d (%s), want 502", code, raw)
	}
	if n := env.count(`SELECT count(*) FROM books`); n != 0 {
		t.Fatalf("books = %d, want 0", n)
	}
}

func TestScanRequiresAnEditorAndHidesInvisibleBooks(t *testing.T) {
	env, _ := newScanEnv(t)
	hidden := env.addBook("Hidden Ledger", "Ada Moss", "isbn:9780306406157")
	for _, q := range []string{
		`INSERT INTO tags (id, name, created_at, updated_at) VALUES ('secret', 'Secret', 0, 0)`,
		`INSERT INTO book_tags (book_id, tag_id) VALUES ('` + hidden + `', 'secret')`,
		`UPDATE users SET role = 'editor'`,
		`INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at) SELECT id, 'secret', 'block', 0 FROM users`,
	} {
		if _, err := env.opened.DB.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	env.wantOutcome("9780306406157", "not_found")

	if _, err := env.opened.DB.Exec(`UPDATE users SET role = 'reader'`); err != nil {
		t.Fatal(err)
	}
	if code, raw, _ := env.doJSON(http.MethodPost, "/api/books/scan", map[string]any{"isbn": "9780306406157"}); code != http.StatusForbidden {
		t.Fatalf("reader scan = %d (%s), want 403", code, raw)
	}
	env.client.Jar = nil
	if code, raw, _ := env.doJSON(http.MethodPost, "/api/books/scan", map[string]any{"isbn": "9780306406157"}); code != http.StatusUnauthorized {
		t.Fatalf("guest scan = %d (%s), want 401", code, raw)
	}
}

func TestScanWithHardcoverChecksTheISBN(t *testing.T) {
	hits := `{"hits":[
		{"document":{"id":3,"title":"No ISBN","author_names":["Someone"]}},
		{"document":{"id":1,"title":"Wrong Book","author_names":["Someone"],"isbns":["9780000000019"]}},
		{"document":{"id":2,"title":"North of Evening","author_names":["Lena Croft"],"isbns":["0306406152"]}}]}`
	client := &http.Client{Transport: metadataTransportFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"data":{"search":{"results":` + hits + `}}}`))}, nil
	})}
	env := newMetadataTestEnv(t, "", client)
	env.signUpOwner()
	for endpoint, body := range map[string]any{
		"/api/settings/global":                map[string]any{"settings": map[string]any{"metadataProvider": "hardcover"}},
		"/api/settings/admin/hardcover-token": map[string]any{"token": "hardcover-fixture-token"},
	} {
		if code, raw, _ := env.doJSON(http.MethodPut, endpoint, body); code != http.StatusOK {
			t.Fatalf("set %s = %d (%s)", endpoint, code, raw)
		}
	}
	got := env.wantOutcome("9780306406157", "added")
	if got["book"].(map[string]any)["title"] != "North of Evening" {
		t.Fatalf("added %v", got)
	}
	env.wantOutcome("9780306406157", "already")
}

func TestScanFallsBackToTheOtherProvider(t *testing.T) {
	const isbn = "9780306406157"
	googleHit := volume("North of Evening", "Lena Croft", isbn)
	googleOther := volume("Wrong Book", "Someone", "9780000000019")
	hardcoverHit := `{"document":{"id":2,"title":"North of Evening","author_names":["Lena Croft"],"isbns":["0306406152"]}}`
	hardcoverOther := `{"document":{"id":1,"title":"Wrong Book","author_names":["Someone"],"isbns":["9780000000019"]}},
		{"document":{"id":3,"title":"No ISBN","author_names":["Someone"]}}`
	for name, tc := range map[string]struct {
		hardcoverFirst, noToken bool
		google, hardcover       string // "down" makes the provider fail.
		want                    string // "" means that the scan fails.
		asked                   string
	}{
		"Google misses":                      {hardcover: hardcoverHit, want: "added", asked: "google hardcover"},
		"Google has another ISBN":            {google: googleOther, hardcover: hardcoverHit, want: "added", asked: "google hardcover"},
		"Google misses without a token":      {noToken: true, hardcover: hardcoverHit, want: "not_found", asked: "google"},
		"Google hits":                        {google: googleHit, hardcover: hardcoverHit, want: "added", asked: "google"},
		"Google is down":                     {google: "down", hardcover: hardcoverHit, asked: "google"},
		"Hardcover misses":                   {hardcoverFirst: true, google: googleHit, want: "added", asked: "hardcover google"},
		"Hardcover has another ISBN":         {hardcoverFirst: true, hardcover: hardcoverOther, google: googleHit, want: "added", asked: "hardcover google"},
		"both have only other ISBNs":         {hardcoverFirst: true, hardcover: hardcoverOther, google: googleOther, want: "not_found", asked: "hardcover google"},
		"Hardcover fallback has other ISBNs": {hardcover: hardcoverOther, want: "not_found", asked: "google hardcover"},
		"the fallback is down":               {hardcoverFirst: true, google: "down", want: "not_found", asked: "hardcover google"},
	} {
		t.Run(name, func(t *testing.T) {
			var asked []string
			client := &http.Client{Transport: metadataTransportFunc(func(r *http.Request) (*http.Response, error) {
				provider, records, format := "google", tc.google, `{"items":[%s]}`
				if r.URL.Host == "api.hardcover.app" {
					provider, records, format = "hardcover", tc.hardcover, `{"data":{"search":{"results":{"hits":[%s]}}}}`
				}
				asked = append(asked, provider)
				status := http.StatusOK
				if records == "down" {
					status = http.StatusServiceUnavailable
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(format, records)))}, nil
			})}
			env := newMetadataTestEnv(t, "http://google.example.invalid", client)
			env.signUpOwner()
			settings := map[string]any{}
			if tc.hardcoverFirst {
				settings["/api/settings/global"] = map[string]any{"settings": map[string]any{"metadataProvider": "hardcover"}}
			}
			if !tc.noToken {
				settings["/api/settings/admin/hardcover-token"] = map[string]any{"token": "hardcover-fixture-token"}
			}
			for endpoint, body := range settings {
				if code, raw, _ := env.doJSON(http.MethodPut, endpoint, body); code != http.StatusOK {
					t.Fatalf("set %s = %d (%s)", endpoint, code, raw)
				}
			}
			if tc.want == "" {
				if code, raw, _ := env.doJSON(http.MethodPost, "/api/books/scan", map[string]any{"isbn": isbn}); code != http.StatusBadGateway {
					t.Fatalf("scan = %d (%s), want 502", code, raw)
				}
			} else if got := env.wantOutcome(isbn, tc.want); tc.want == "added" && got["book"].(map[string]any)["title"] != "North of Evening" {
				t.Fatalf("added %v", got)
			}
			if got := strings.Join(asked, " "); got != tc.asked {
				t.Fatalf("asked %q, want %q", got, tc.asked)
			}
		})
	}
}

func TestMetadataMatchesReportOnlyBooksTheLibraryHas(t *testing.T) {
	env, _ := newScanEnv(t)
	byISBN := env.addBook("Lanterns at Low Tide", "Oren Pike", "isbn13:9780306406157")
	byTitle := env.addBook("Glass Harbor Light", "Tess Arden", "")
	item := func(title, author, isbn string) map[string]any {
		return map[string]any{
			"title": title, "authors": []string{author},
			"industryIdentifiers": []map[string]string{{"type": "ISBN_13", "identifier": isbn}},
		}
	}
	code, raw, out := env.doJSON(http.MethodPost, "/api/books/metadata/matches", map[string]any{"items": []any{
		item("Another Title", "Someone", "9780306406157"),
		item("Glass Harbor Light", "Tess Arden", "9780000000019"),
		item("Glass Harbor Light: A Novel", "Tess Arden", "9780000000026"),
		item("Unrelated", "Someone", "9780000000033"),
	}})
	if code != http.StatusOK {
		t.Fatalf("matches = %d (%s)", code, raw)
	}
	var got []any
	for _, m := range out["data"].(map[string]any)["matches"].([]any) {
		if book, ok := m.(map[string]any); ok {
			got = append(got, book["id"])
		} else {
			got = append(got, nil)
		}
	}
	if want := []any{byISBN, byTitle, nil, nil}; !reflect.DeepEqual(got, want) {
		t.Fatalf("matches = %v, want %v", got, want)
	}

	if _, err := env.opened.DB.Exec(`UPDATE users SET role = 'reader'`); err != nil {
		t.Fatal(err)
	}
	if code, raw, _ := env.doJSON(http.MethodPost, "/api/books/metadata/matches", map[string]any{"items": []any{}}); code != http.StatusForbidden {
		t.Fatalf("reader matches = %d (%s), want 403", code, raw)
	}
}

func TestManualEntryCanBeAPhysicalCopy(t *testing.T) {
	env, _ := newScanEnv(t)
	body := map[string]any{"title": "Letters from the Weir", "authors": []string{"Hana Brook"}, "hasPhysicalCopy": true}
	if code, raw, _ := env.doJSON(http.MethodPost, "/api/books", body); code != http.StatusOK {
		t.Fatalf("create = %d (%s)", code, raw)
	}
	if env.count(`SELECT count(*) FROM books WHERE has_physical_copy = 1`) != 1 {
		t.Fatal("the entry is not marked as a physical copy")
	}
	body["hasPhysicalCopy"] = "yes"
	if code, raw, _ := env.doJSON(http.MethodPost, "/api/books", body); code != http.StatusBadRequest {
		t.Fatalf("invalid flag = %d (%s), want 400", code, raw)
	}
}
