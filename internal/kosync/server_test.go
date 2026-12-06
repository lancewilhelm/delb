package kosync

import (
	"crypto/md5"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lancewilhelm/delb"
	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/db"
	"github.com/lancewilhelm/delb/internal/ereader"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

const (
	testOrigin = "http://delb.example.invalid"
	testSecret = "synthetic-session-secret"
	reader     = "reader"
	other      = "other"
)

var testKey = fmt.Sprintf("%x", md5.Sum([]byte("synthetic-device-password")))

type testServer struct {
	root    string
	db      *sql.DB
	handler http.Handler
}

func newTestServer(t *testing.T) testServer {
	t.Helper()
	opened, err := db.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { opened.DB.Close() })
	if _, err := db.Migrate(t.Context(), opened.DB, opened.FilePath, opened.IsMemory, delb.MigrationsFS); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	logger := slog.Default()
	authService := auth.NewService(auth.ServiceOptions{DB: opened.DB, Secret: testSecret, BaseURL: testOrigin})
	connections := ereader.NewStore(opened.DB, logger)
	server := testServer{
		root: root, db: opened.DB,
		handler: httpapi.NewHandler(httpapi.RouterOptions{
			Logger: logger, AuthService: authService,
			Services: []httpapi.RouteRegistrar{
				NewServer(Options{DB: opened.DB, Connections: connections, LibraryDir: root, Logger: logger}),
				ereader.NewHTTPHandlers(connections, authService),
				books.NewService(books.ServiceOptions{DB: opened.DB, AuthService: authService, LibraryDir: root}),
			},
		}),
	}
	server.exec(t, `
		INSERT INTO users (id, name, email, email_verified, created_at, updated_at, role)
		VALUES ('reader', 'Reader', 'reader@example.invalid', 1, 0, 0, 'reader'),
			('other', 'Other', 'other@example.invalid', 1, 0, 0, 'reader')
	`)
	for _, user := range []string{reader, other} {
		server.exec(t, `
			INSERT INTO reader_connections (id, user_id, name, username, secret_sha256, kosync_key_sha256, created_at)
			VALUES (?, ?, 'Test device', ?, '', ?, 0)
		`, user+"-device", user, user, fmt.Sprintf("%x", sha256.Sum256([]byte(testKey))))
	}
	return server
}

func (s testServer) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := s.db.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func (s testServer) scan(t *testing.T, query string, dest ...any) {
	t.Helper()
	if err := s.db.QueryRowContext(t.Context(), query).Scan(dest...); err != nil {
		t.Fatal(err)
	}
}

func (s testServer) file(t *testing.T, bookID, title, filename, contents string) (string, string) {
	t.Helper()
	dir := filepath.Join(s.root, bookID)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, filename)
	if err := os.WriteFile(name, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	s.exec(t, `INSERT INTO books (id, title, created_at, updated_at) VALUES (?, ?, 0, 0)`, bookID, title)
	s.exec(t, `
		INSERT INTO book_files (id, book_id, format, relative_path, created_at)
		VALUES (?, ?, 'epub', ?, 0)
	`, bookID+"-file", bookID, "library/"+bookID+"/"+filename)
	return name, fmt.Sprintf("%x", md5.Sum([]byte(contents)))
}

func (s testServer) request(t *testing.T, method, route, user, key, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, testOrigin+basePath+route, strings.NewReader(body))
	if user != "" {
		req.Header.Set("X-Auth-User", user)
		req.Header.Set("x-auth-key", key)
	}
	res := httptest.NewRecorder()
	s.handler.ServeHTTP(res, req)
	if res.Code != status {
		t.Fatalf("%s %s = %d, want %d: %s", method, route, res.Code, status, res.Body)
	}
	return res
}

func (s testServer) webRequest(t *testing.T, method, route, user, body string, status int) {
	t.Helper()
	session, err := auth.NewStore(s.db).CreateSession(t.Context(), user, "", "")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, testOrigin+route, strings.NewReader(body))
	req.Header.Set("Origin", testOrigin)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName(false), Value: auth.SignCookieValue(session.Token, testSecret)})
	res := httptest.NewRecorder()
	s.handler.ServeHTTP(res, req)
	if res.Code != status {
		t.Fatalf("%s %s = %d, want %d: %s", method, route, res.Code, status, res.Body)
	}
}

func (s testServer) push(t *testing.T, user, document string, fraction float64) int64 {
	t.Helper()
	body := fmt.Sprintf(`{"document":%q,"progress":"/body/DocFragment[3]/body/p[2]","percentage":%v,"device":"Synthetic Kobo","device_id":"device"}`,
		document, fraction)
	res := s.request(t, http.MethodPut, "/syncs/progress", user, testKey, body, http.StatusOK)
	var ack struct {
		Document  string `json:"document"`
		Timestamp int64  `json:"timestamp"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &ack); err != nil || ack.Document != document || ack.Timestamp <= 0 {
		t.Fatalf("invalid progress acknowledgement: %s (%v)", res.Body, err)
	}
	return ack.Timestamp
}

func (s testServer) pull(t *testing.T, user, document string) *progressRecord {
	t.Helper()
	res := s.request(t, http.MethodGet, "/syncs/progress/"+document, user, testKey, "", http.StatusOK)
	if strings.TrimSpace(res.Body.String()) == "{}" {
		return nil
	}
	var record progressRecord
	if err := json.Unmarshal(res.Body.Bytes(), &record); err != nil || record.Document != document || record.Timestamp <= 0 {
		t.Fatalf("invalid progress response: %s (%v)", res.Body, err)
	}
	return &record
}

func TestKOSyncAuthentication(t *testing.T) {
	s := newTestServer(t)
	response := s.request(t, http.MethodPost, "/users/create", "", "", "", http.StatusForbidden)
	if got := strings.TrimSpace(response.Body.String()); got != `{"message":"Create an e-reader connection in Delb Settings -\u003e Connections instead."}` {
		t.Fatalf("registration response = %s", got)
	}
	response = s.request(t, http.MethodGet, "/users/auth", reader, testKey, "", http.StatusOK)
	if got := strings.TrimSpace(response.Body.String()); got != `{"authorized":"OK"}` {
		t.Fatalf("auth response = %s", got)
	}
	var lastUsed int64
	s.scan(t, `SELECT last_used_at FROM reader_connections WHERE id = 'reader-device'`, &lastUsed)
	if lastUsed <= 0 {
		t.Fatal("successful auth did not record use")
	}
	for _, key := range []string{"", "incorrect", "synthetic-device-password"} {
		response = s.request(t, http.MethodGet, "/users/auth", reader, key, "", http.StatusUnauthorized)
		if got := strings.TrimSpace(response.Body.String()); got != `{"message":"Unauthorized"}` {
			t.Fatalf("auth failure response = %s", got)
		}
	}
	s.request(t, http.MethodPut, "/syncs/progress", "", "", "", http.StatusUnauthorized)
	s.request(t, http.MethodGet, "/syncs/progress/"+strings.Repeat("0", 32), "", "", "", http.StatusUnauthorized)
	s.webRequest(t, http.MethodDelete, "/api/reader-connections", reader, `{"id":"reader-device"}`, http.StatusOK)
	s.request(t, http.MethodGet, "/users/auth", reader, testKey, "", http.StatusUnauthorized)
}

func TestKOSyncThrottlesFailedAuthentication(t *testing.T) {
	s := newTestServer(t)
	for range 30 {
		s.request(t, http.MethodGet, "/users/auth", reader, "invalid", "", http.StatusUnauthorized)
	}
	res := s.request(t, http.MethodGet, "/users/auth", reader, testKey, "", http.StatusUnauthorized)
	if res.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After during throttle window")
	}
}

func TestKOSyncProgressRoundTrip(t *testing.T) {
	s := newTestServer(t)
	_, document := s.file(t, "book", "Book", "book.epub", "synthetic EPUB bytes")
	s.exec(t, `
		INSERT INTO user_book_status (user_id, book_id, status, tbr_rank, updated_at)
		VALUES ('reader', 'book', 'to_be_read', 1, 1), ('other', 'book', 'finished', NULL, 1)
	`)
	if s.pull(t, reader, document) != nil {
		t.Fatal("unexpected progress before first sync")
	}
	ts := s.push(t, reader, document, 0.42)
	p := s.pull(t, reader, document)
	if p == nil || p.Percentage != 0.42 || p.Timestamp != ts || p.Progress != "/body/DocFragment[3]/body/p[2]" ||
		p.Device != "Synthetic Kobo" || p.DeviceID != "device" {
		t.Fatalf("progress round trip: %+v", p)
	}
	s.push(t, reader, document, 0.42)
	var count int
	s.scan(t, `SELECT count(*) FROM user_book_progress_log WHERE user_id = 'reader' AND book_id = 'book'`, &count)
	if count != 1 {
		t.Fatalf("identical pushes created %d history entries", count)
	}
	var percent float64
	var source string
	s.scan(t, `SELECT progress_percent, source FROM user_book_progress_log WHERE user_id = 'reader'`, &percent, &source)
	if percent != 42 || source != "kosync" {
		t.Fatalf("Delb progress log: %v, %q", percent, source)
	}
	var status string
	var started int64
	var rank sql.NullInt64
	s.scan(t, `SELECT status, started_at, tbr_rank FROM user_book_status WHERE user_id = 'reader'`, &status, &started, &rank)
	if status != "reading" || started != ts || rank.Valid {
		t.Fatalf("reading transition: %s, started %d, rank %v", status, started, rank)
	}

	if got := s.pull(t, other, document); got != nil {
		t.Fatalf("another reader got private progress: %+v", got)
	}
	s.scan(t, `SELECT count(*) FROM user_book_progress_log WHERE user_id = 'other'`, &count)
	if count != 0 {
		t.Fatal("reader sync wrote to another reader's progress history")
	}
	s.push(t, other, document, 0.7)
	s.scan(t, `SELECT status FROM user_book_status WHERE user_id = 'other'`, &status)
	if status != "finished" {
		t.Fatalf("push overwrote finished status: %q", status)
	}
	if p := s.pull(t, reader, document); p == nil || p.Percentage != 0.42 {
		t.Fatalf("another reader overwrote progress: %+v", p)
	}

	// Use an explicit web log time so that this test needn't wait for a new second.
	newer := time.Unix(time.Now().Unix()+1, 0)
	body := fmt.Sprintf(`{"progressPercent":75,"occurredAt":%q}`, newer.Format(time.RFC3339))
	s.webRequest(t, http.MethodPost, "/api/books/book/progress-logs", reader, body, http.StatusOK)
	if p := s.pull(t, reader, document); p == nil || p.Percentage != 0.75 || p.Progress != "" ||
		p.Device != "Delb" || p.DeviceID != "delb-web" || p.Timestamp != newer.Unix() {
		t.Fatalf("newer web progress: %+v", p)
	}
}

func TestKOSyncVisibilityAndExternalDocuments(t *testing.T) {
	s := newTestServer(t)
	_, document := s.file(t, "book", "Book", "book.epub", "synthetic restricted EPUB")
	s.exec(t, `INSERT INTO tags (id, name, created_at, updated_at) VALUES ('private', 'Private', 0, 0)`)
	s.exec(t, `INSERT INTO book_tags (book_id, tag_id) VALUES ('book', 'private')`)
	s.exec(t, `INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at) VALUES ('other', 'private', 'block', 0)`)

	s.push(t, other, document, 0.3)
	var cached, count int
	var association sql.NullString
	s.scan(t, `SELECT count(*) FROM book_file_koreader_hashes`, &cached)
	s.scan(t, `SELECT count(*) FROM user_book_progress_log WHERE user_id = 'other'`, &count)
	s.scan(t, `SELECT book_id FROM kosync_progress WHERE user_id = 'other'`, &association)
	if cached != 0 || count != 0 || association.Valid {
		t.Fatalf("hidden book was matched: cache %d, log %d, association %v", cached, count, association)
	}
	if p := s.pull(t, other, document); p == nil || p.Percentage != 0.3 || p.Device != "Synthetic Kobo" {
		t.Fatalf("external progress: %+v", p)
	}

	s.push(t, reader, document, 0.6)
	s.exec(t, `INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at) VALUES ('reader', 'private', 'block', 0)`)
	if p := s.pull(t, reader, document); p != nil {
		t.Fatalf("a hidden book exposed its linked progress: %+v", p)
	}
	s.push(t, reader, document, 0.8)
	if p := s.pull(t, reader, document); p != nil {
		t.Fatalf("a hidden book lost its visibility protection: %+v", p)
	}
	s.scan(t, `SELECT count(*) FROM user_book_progress_log WHERE user_id = 'reader'`, &count)
	if count != 1 {
		t.Fatalf("a hidden book received progress history: %d entries", count)
	}
	s.exec(t, `DELETE FROM user_tag_rules WHERE user_id = 'reader'`)
	if p := s.pull(t, reader, document); p == nil || p.Percentage != 0.6 {
		t.Fatalf("linked progress changed while the book was hidden: %+v", p)
	}
}

func TestKOSyncMatchingAndCacheRefresh(t *testing.T) {
	s := newTestServer(t)
	name, original := s.file(t, "book", "Download Title", "managed.epub", "original")
	s.webRequest(t, http.MethodPost, "/api/books/book/progress-logs", reader, `{"progressPercent":10}`, http.StatusOK)
	for _, doc := range []string{original, filenameDigest("Download Title.epub"), filenameDigest("managed.epub")} {
		if p := s.pull(t, reader, doc); p == nil || p.Percentage != 0.1 || p.Device != "Delb" {
			t.Fatalf("match for %s without a prior push: %+v", doc, p)
		}
	}
	var cached string
	var size, mtime int64
	s.scan(t, `SELECT partial_md5, file_size, file_mtime_ns FROM book_file_koreader_hashes`, &cached, &size, &mtime)
	if cached != original || size != 8 {
		t.Fatalf("initial cache = %s, %d bytes", cached, size)
	}

	replacement := "rewrites"
	if err := os.WriteFile(name, []byte(replacement), 0o600); err != nil {
		t.Fatal(err)
	}
	at := time.Unix(0, mtime).Add(time.Second)
	if err := os.Chtimes(name, at, at); err != nil {
		t.Fatal(err)
	}
	if p := s.pull(t, reader, original); p != nil {
		t.Fatalf("old content hash still matches: %+v", p)
	}
	newDigest := fmt.Sprintf("%x", md5.Sum([]byte(replacement)))
	if p := s.pull(t, reader, newDigest); p == nil || p.Percentage != 0.1 {
		t.Fatalf("replacement content hash did not match: %+v", p)
	}
	var newMtime int64
	s.scan(t, `SELECT partial_md5, file_size, file_mtime_ns FROM book_file_koreader_hashes`, &cached, &size, &newMtime)
	if cached != newDigest || size != 8 || newMtime == mtime {
		t.Fatalf("cache after rewrite = %s, %d, %d", cached, size, newMtime)
	}
}

func TestKOSyncValidatesProgress(t *testing.T) {
	s := newTestServer(t)
	for _, payload := range []string{
		`{"document":"bad","percentage":0.42,"progress":"x"}`,
		`{"document":"0123456789abcdef0123456789abcdef","percentage":1e999,"progress":"x"}`,
		`{"document":"0123456789abcdef0123456789abcdef","percentage":1.5,"progress":"x"}`,
		`{"document":"0123456789abcdef0123456789abcdef","percentage":null,"progress":"x"}`,
		`{"document":"0123456789abcdef0123456789abcdef","percentage":0.42}`,
	} {
		s.request(t, http.MethodPut, "/syncs/progress", reader, testKey, payload, http.StatusBadRequest)
	}
}
