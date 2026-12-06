package opds

import (
	"crypto/sha256"
	"database/sql"
	"encoding/xml"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/lancewilhelm/delb"
	"github.com/lancewilhelm/delb/internal/db"
	"github.com/lancewilhelm/delb/internal/ereader"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

const testPassword = "synthetic-password"

type testCatalog struct {
	db     *sql.DB
	root   string
	server http.Handler
}

func newTestCatalog(t *testing.T) testCatalog {
	t.Helper()
	opened, err := db.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { opened.DB.Close() })
	if _, err := db.Migrate(t.Context(), opened.DB, opened.FilePath, opened.IsMemory, delb.MigrationsFS); err != nil {
		t.Fatal(err)
	}
	logger := slog.Default()
	root := t.TempDir()
	opds := NewServer(Options{
		DB: opened.DB, Connections: ereader.NewStore(opened.DB, logger),
		LibraryDir: root, Logger: logger,
	})
	handler := httpapi.NewHandler(httpapi.RouterOptions{
		Services: []httpapi.RouteRegistrar{opds},
		WebFS:    fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("SPA shell")}},
		Logger:   logger,
	})
	catalog := testCatalog{db: opened.DB, root: root, server: handler}
	catalog.exec(t, `INSERT INTO users (id, name, email, email_verified, created_at, updated_at, role) VALUES
		('reader','Reader','reader@example.invalid',1,0,0,'reader'),
		('other','Other','other@example.invalid',1,0,0,'reader'),
		('owner','Owner','owner@example.invalid',1,0,0,'owner')`)
	catalog.exec(t, `INSERT INTO reader_connections (id,user_id,name,username,secret_sha256,kosync_key_sha256,created_at)
		VALUES ('device','reader','Device','reader-device',?,'',0), ('owner-device','owner','Device','owner-device',?,'',0)`,
		fmt.Sprintf("%x", sha256.Sum256([]byte(testPassword))), fmt.Sprintf("%x", sha256.Sum256([]byte(testPassword))))
	return catalog
}

func (c testCatalog) exec(t *testing.T, stmt string, args ...any) {
	t.Helper()
	if _, err := c.db.ExecContext(t.Context(), stmt, args...); err != nil {
		t.Fatal(err)
	}
}

func (c testCatalog) request(t *testing.T, path, username string, want int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "http://delb.example.invalid"+path, nil)
	if username != "" {
		req.SetBasicAuth(username, testPassword)
	}
	res := httptest.NewRecorder()
	c.server.ServeHTTP(res, req)
	if res.Code != want {
		t.Fatalf("GET %s = %d, want %d; %s", path, res.Code, want, res.Body)
	}
	return res
}

type parsedFeed struct {
	XMLName xml.Name
	Entries []struct {
		Title      string         `xml:"title"`
		Updated    string         `xml:"updated"`
		Authors    []atomAuthor   `xml:"author"`
		Language   string         `xml:"http://purl.org/dc/terms/ language"`
		Publisher  string         `xml:"http://purl.org/dc/terms/ publisher"`
		Issued     string         `xml:"http://purl.org/dc/terms/ issued"`
		Identifier string         `xml:"http://purl.org/dc/terms/ identifier"`
		Content    atomContent    `xml:"content"`
		Categories []atomCategory `xml:"category"`
		Links      []atomLink     `xml:"link"`
	} `xml:"entry"`
	Links []atomLink `xml:"link"`
}

func (f parsedFeed) titles() []string {
	titles := make([]string, 0, len(f.Entries))
	for _, entry := range f.Entries {
		titles = append(titles, entry.Title)
	}
	return titles
}

func (c testCatalog) feed(t *testing.T, path, mediaType string, titles ...string) parsedFeed {
	t.Helper()
	res := c.request(t, path, "reader-device", 200)
	if got := res.Header().Get("Content-Type"); got != mediaType+"; charset=utf-8" {
		t.Fatalf("%s content type = %q", path, got)
	}
	var feed parsedFeed
	if err := xml.Unmarshal(res.Body.Bytes(), &feed); err != nil || feed.XMLName != (xml.Name{Space: atomNamespace, Local: "feed"}) {
		t.Fatalf("%s is not an Atom feed: %+v, %v", path, feed.XMLName, err)
	}
	if got := feed.titles(); !slices.Equal(got, titles) {
		t.Fatalf("%s titles = %q, want %q", path, got, titles)
	}
	return feed
}

func TestAuthenticationAndOpenSearch(t *testing.T) {
	c := newTestCatalog(t)
	for _, route := range []string{"/opds", "/opds/", searchPath, "/opds/not-a-route", "/opds/books/b/download/f"} {
		res := c.request(t, route, "", 401)
		if got := res.Header().Get("WWW-Authenticate"); got != challenge {
			t.Fatalf("challenge for %s = %q", route, got)
		}
	}
	c.request(t, "/opds/not-a-route", "reader-device", 404)
	c.request(t, "/opds-other", "", 200)

	c.feed(t, "/opds", navigation, "All Books", "Recently Added", "Authors", "Series", "Shelves", "To Be Read", "Tags", "Genres")
	req := httptest.NewRequest(http.MethodGet, "http://proxy.example.invalid"+searchPath, nil)
	req.SetBasicAuth("reader-device", testPassword)
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("X-Forwarded-Host", "delb.example.invalid")
	res := httptest.NewRecorder()
	c.server.ServeHTTP(res, req)
	var description openSearchDescription
	if res.Code != 200 || res.Header().Get("Content-Type") != openSearch+"; charset=utf-8" {
		t.Fatalf("unexpected OpenSearch response: %d %s", res.Code, res.Body)
	}
	if err := xml.Unmarshal(res.Body.Bytes(), &description); err != nil ||
		description.XMLName.Space != "http://a9.com/-/spec/opensearch/1.1/" ||
		description.URL.Type != acquisition || description.URL.Template != "https://delb.example.invalid/opds/search?q={searchTerms}" {
		t.Fatalf("OpenSearch definition = %+v, %v", description, err)
	}

	for range 30 {
		c.request(t, "/opds", "wrong-username", 401)
	}
	if response := c.request(t, "/opds", "wrong-username", 401); response.Header().Get("Retry-After") == "" {
		t.Fatal("failed authentication was not throttled")
	}
}

func (c testCatalog) seedBooks(t *testing.T) {
	t.Helper()
	for _, sql := range []string{
		`INSERT INTO publishers (id,name,created_at,updated_at) VALUES ('pub','Visible Press',0,0)`,
		`INSERT INTO series (id,name,created_at,updated_at) VALUES ('s','Shared Series',0,0),('private-series','Hidden Series',0,0)`,
		`INSERT INTO books (id,title,series_id,series_index,publisher_id,description,language,published,cover_image_path,created_at,updated_at) VALUES
		 ('b','A & B <Book>','s',5,'pub','<p>Wave &amp; wind.</p><p>A description.</p>','en','2024-02-12','library/b/thumb.webp',3,4),
		 ('a','Zebra','s',2,NULL,NULL,NULL,NULL,NULL,1,2),
		 ('hidden','Hidden Book','s',4,NULL,NULL,NULL,NULL,'library/b/thumb.webp',6,7),
		 ('hidden-2','Hidden Sequel','private-series',1,NULL,NULL,NULL,NULL,NULL,8,9),
		 ('reference','Reference only',NULL,NULL,NULL,NULL,NULL,NULL,NULL,5,5)`,
		`INSERT INTO book_files (id,book_id,format,relative_path,created_at) VALUES
		 ('b-epub','b','epub','library/b/book.epub',1),('b-pdf','b','pdf','b/book.pdf',2),('b-mobi','b','mobi','b/book.mobi',3),
		 ('b-azw','b','azw3','b/book.azw3',4),('b-text','b','txt','b/book.txt',5),('a-epub','a','epub','b/book.epub',1),
		 ('hidden-epub','hidden','epub','b/book.epub',1),('hidden-2-epub','hidden-2','epub','b/book.epub',1)`,
		`INSERT INTO authors (id,name,created_at,updated_at) VALUES ('primary','Z. Author',0,0),('second','A. Coauthor',0,0),('hidden-author','Hidden Author',0,0)`,
		`INSERT INTO book_authors (book_id,author_id,position) VALUES ('b','second',2),('b','primary',1),('hidden','primary',1),('hidden','hidden-author',2)`,
		`INSERT INTO tags (id,name,created_at,updated_at) VALUES ('allowed','Visible Tag',0,0),('private','Hidden Tag',0,0)`,
		`INSERT INTO book_tags (book_id,tag_id) VALUES ('b','allowed'),('hidden','private'),('hidden','allowed'),('hidden-2','private')`,
		`INSERT INTO genres (id,name,created_at,updated_at) VALUES ('genre','Visible Genre',0,0),('hidden-genre','Hidden Genre',0,0)`,
		`INSERT INTO book_genres (book_id,genre_id) VALUES ('b','genre'),('hidden','genre'),('hidden','hidden-genre')`,
		`INSERT INTO book_identifiers (book_id,type,value) VALUES ('b','isbn','978-1234567897'),('hidden','isbn','9789999999999')`,
		`INSERT INTO user_tag_rules (user_id,tag_id,mode,created_at) VALUES ('reader','private','block',0)`,
		`INSERT INTO personal_shelves (id,owner_id,name,created_at) VALUES
		 ('shelf','reader','Own shelf',0),('empty','reader','Empty shelf',0),('other-shelf','other','Other shelf',0)`,
		`INSERT INTO personal_shelf_books (shelf_id,book_id,added_at) VALUES ('shelf','b',0),('shelf','hidden',0),('other-shelf','b',0)`,
		`INSERT INTO user_book_status (user_id,book_id,status,updated_at,tbr_rank) VALUES
		 ('reader','hidden','to_be_read',0,1),('reader','a','to_be_read',0,2),('reader','b','to_be_read',0,3),
		 ('other','b','to_be_read',0,1)`,
	} {
		c.exec(t, sql)
	}
}

func TestCatalogVisibilityAndMetadata(t *testing.T) {
	c := newTestCatalog(t)
	c.seedBooks(t)
	const title = "A & B <Book>"
	entry := c.feed(t, "/opds/books", acquisition, title, "Zebra").Entries[0]
	if entry.Language != "en" || entry.Publisher != "Visible Press" || entry.Issued != "2024-02-12" ||
		entry.Identifier != "urn:isbn:978-1234567897" || entry.Content.Text != "Wave & wind. A description." ||
		!slices.Equal(entry.Authors, []atomAuthor{{Name: "Z. Author"}, {Name: "A. Coauthor"}}) {
		t.Fatalf("book metadata = %+v", entry)
	}
	if !slices.Contains(entry.Categories, atomCategory{Term: "Shared Series", Label: "Shared Series #5", Scheme: "urn:delb:series"}) ||
		!slices.Contains(entry.Categories, atomCategory{Term: "Visible Tag", Scheme: "urn:delb:tag"}) ||
		!slices.Contains(entry.Categories, atomCategory{Term: "Visible Genre", Scheme: "urn:delb:genre"}) {
		t.Fatalf("book categories = %+v", entry.Categories)
	}
	if !slices.Contains(entry.Links, atomLink{Rel: opdsRel + "image", Href: "/opds/books/b/cover"}) ||
		!slices.Contains(entry.Links, atomLink{Rel: opdsRel + "image/thumbnail", Href: "/opds/books/b/cover?variant=thumb"}) {
		t.Fatalf("book cover links = %+v", entry.Links)
	}
	var formats []string
	for _, link := range entry.Links {
		if link.Rel == opdsRel+"acquisition" {
			formats = append(formats, link.Type)
		}
	}
	if !slices.Equal(formats, []string{"application/epub+zip", "application/pdf", "application/x-mobipocket-ebook", "application/vnd.amazon.ebook"}) {
		t.Fatalf("acquisition types = %q", formats)
	}
	c.feed(t, "/opds/recent", acquisition, title, "Zebra")
	c.feed(t, "/opds/tbr", acquisition, "Zebra", title)
	for _, term := range []string{"A & B", "Z. Author", "Visible Press", "Visible Tag", "Visible Genre", "9781234567897", "978-1234567897"} {
		c.feed(t, "/opds/search?q="+url.QueryEscape(term), acquisition, title)
	}
	c.feed(t, "/opds/search?q=Shared+Series", acquisition, title, "Zebra")
	for _, term := range []string{"Hidden", "9789999999999", "%", "_", "---"} {
		c.feed(t, "/opds/search?q="+url.QueryEscape(term), acquisition)
	}
	for _, group := range []struct{ kind, id, name string }{
		{"authors", "primary", "Z. Author"}, {"tags", "allowed", "Visible Tag"}, {"genres", "genre", "Visible Genre"},
		{"shelves", "shelf", "Own shelf"},
	} {
		titles := []string{group.name}
		if group.kind == "authors" {
			titles = append([]string{"A. Coauthor"}, titles...)
		}
		if group.kind == "shelves" {
			titles = append([]string{"Empty shelf"}, titles...)
		}
		index := c.feed(t, "/opds/"+group.kind, navigation, titles...)
		if count := index.Entries[len(titles)-1].Content.Text; count != "1 book" {
			t.Fatalf("%s counts = %s", group.kind, count)
		}
		c.feed(t, "/opds/"+group.kind+"/"+group.id, acquisition, title)
	}
	c.feed(t, "/opds/series", navigation, "Shared Series")
	c.feed(t, "/opds/series/s", acquisition, "Zebra", title)
	c.feed(t, "/opds/shelves/empty", acquisition)
	for _, path := range []string{"/opds/shelves/other-shelf", "/opds/tags/private", "/opds/genres/hidden-genre",
		"/opds/authors/hidden-author", "/opds/series/private-series"} {
		c.request(t, path, "reader-device", 404)
	}
	if res := c.request(t, "/opds/books", "owner-device", 200); !strings.Contains(res.Body.String(), "Hidden Book") {
		t.Fatal("owner should still see the hidden book")
	}
}

func TestAcquisitionPaging(t *testing.T) {
	c := newTestCatalog(t)
	for i := range 51 {
		id := fmt.Sprintf("paged-%02d", i)
		c.exec(t, `INSERT INTO books (id,title,created_at,updated_at) VALUES (?,?,1,1)`, id, id)
		c.exec(t, `INSERT INTO book_files (id,book_id,format,relative_path,created_at) VALUES (?,?,'epub','book.epub',1)`, id, id)
	}
	titles := make([]string, 50)
	for i := range titles {
		titles[i] = fmt.Sprintf("paged-%02d", i)
	}
	first := c.feed(t, "/opds/search?q=paged", acquisition, titles...)
	if !slices.Contains(first.Links, atomLink{Rel: "next", Href: "/opds/search?page=2&q=paged", Type: acquisition}) {
		t.Fatalf("missing search next link: %+v", first.Links)
	}
	second := c.feed(t, "/opds/search?page=2&q=paged", acquisition, "paged-50")
	if !slices.Contains(second.Links, atomLink{Rel: "previous", Href: "/opds/search?page=1&q=paged", Type: acquisition}) ||
		slices.ContainsFunc(second.Links, func(link atomLink) bool { return link.Rel == "next" }) {
		t.Fatalf("unexpected second page links: %+v", second.Links)
	}
	c.request(t, "/opds/books?page=0", "reader-device", 400)
	c.request(t, "/opds/books?page=bogus", "reader-device", 400)
}

func TestCoverAndDownloadAccess(t *testing.T) {
	c := newTestCatalog(t)
	c.seedBooks(t)
	if err := os.MkdirAll(filepath.Join(c.root, "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"book.epub": "epub bytes", "cover.jpg": "source cover", "thumb.webp": "thumbnail"} {
		if err := os.WriteFile(filepath.Join(c.root, "b", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	res := c.request(t, "/opds/books/b/download/b-epub", "reader-device", 200)
	if res.Body.String() != "epub bytes" || res.Header().Get("Content-Type") != "application/epub+zip" ||
		!strings.Contains(res.Header().Get("Content-Disposition"), "attachment;") ||
		!strings.Contains(res.Header().Get("Content-Disposition"), ".epub") {
		t.Fatalf("download = %s, headers = %v", res.Body, res.Header())
	}
	for _, cover := range []struct{ route, content, mediaType string }{
		{"/opds/books/b/cover", "source cover", "image/jpeg"},
		{"/opds/books/b/cover?variant=thumb", "thumbnail", "image/webp"},
	} {
		res := c.request(t, cover.route, "reader-device", 200)
		if res.Body.String() != cover.content || res.Header().Get("Content-Type") != cover.mediaType {
			t.Fatalf("cover = %s, headers = %v", res.Body, res.Header())
		}
	}
	for _, path := range []string{"/opds/books/hidden/cover", "/opds/books/hidden/download/hidden-epub",
		"/opds/books/b/download/hidden-epub", "/opds/books/b/download/b-text", "/opds/books/b/download/missing"} {
		c.request(t, path, "reader-device", 404)
	}

	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("outside library"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(c.root, "escape")); err != nil {
		t.Fatal(err)
	}
	c.exec(t, `UPDATE book_files SET relative_path = 'escape/secret' WHERE id = 'b-epub'`)
	c.request(t, "/opds/books/b/download/b-epub", "reader-device", 404)
	c.exec(t, `UPDATE book_files SET relative_path = '../secret' WHERE id = 'b-epub'`)
	c.request(t, "/opds/books/b/download/b-epub", "reader-device", 404)
	c.exec(t, `UPDATE books SET cover_image_path = 'library/escape/secret' WHERE id = 'b'`)
	c.request(t, "/opds/books/b/cover", "reader-device", 404)
	c.exec(t, `DELETE FROM reader_connections WHERE id = 'device'`)
	c.request(t, "/opds", "reader-device", 401)
}
