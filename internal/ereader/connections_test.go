package ereader

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lancewilhelm/delb"
	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/db"
	"github.com/lancewilhelm/delb/internal/testfixture"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	ctx := t.Context()
	opened, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { opened.DB.Close() })
	if _, err := db.Migrate(ctx, opened.DB, opened.FilePath, opened.IsMemory, delb.MigrationsFS); err != nil {
		t.Fatal(err)
	}
	testfixture.OpenRegistration(t, opened.DB)
	return NewStore(opened.DB, slog.Default())
}

func TestConnectionManagement(t *testing.T) {
	store := testStore(t)
	const origin = "http://delb.example.invalid"
	authService := auth.NewService(auth.ServiceOptions{DB: store.db, BaseURL: origin, Secret: "synthetic-auth-test-secret"})
	mux := http.NewServeMux()
	authService.RegisterRoutes(mux)
	NewHTTPHandlers(store, authService).RegisterRoutes(mux)

	request := func(method, route, body, requestOrigin string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, origin+route, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if requestOrigin != "" {
			req.Header.Set("Origin", requestOrigin)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s = %d, want %d; response %s", method, route, rec.Code, want, rec.Body)
		}
		return rec
	}
	signUp := func(email, wantRole string) *http.Cookie {
		t.Helper()
		res := request("POST", "/api/auth/sign-up/email",
			fmt.Sprintf(`{"name":"Synthetic Account","email":%q,"password":"synthetic-user-password"}`, email),
			origin, nil, 200)
		if !strings.Contains(res.Body.String(), `"role":"`+wantRole+`"`) {
			t.Fatalf("signup role: %s", res.Body)
		}
		for _, cookie := range res.Result().Cookies() {
			if strings.HasSuffix(cookie.Name, ".session_token") {
				return cookie
			}
		}
		t.Fatal("signup did not return session cookie")
		return nil
	}

	path := "/api/reader-connections"
	request("GET", path, "", "", nil, 401)
	request("POST", path, `{"name":"Guest"}`, origin, nil, 401)
	owner := signUp("owner@example.invalid", "owner")
	reader := signUp("reader@example.invalid", "reader")
	request("POST", path, `{"name":"Kobo"}`, "", reader, 403)
	request("POST", path, `{"name":"Kobo"}`, "http://other.example.invalid", reader, 403)
	for _, body := range []string{
		`{}`, `{"name":" "}`, `{"name":"Kobo","username":null}`, `{"name":"Kobo","username":""}`,
		`{"name":"Kobo","username":"XX"}`, `{"name":"Kobo","username":"white space"}`,
		fmt.Sprintf(`{"name":%q}`, strings.Repeat("a", 81)),
	} {
		request("POST", path, body, origin, reader, 400)
	}

	resp := request("POST", path, `{"name":"  My Kobo  ","username":"my-kobo.1_a"}`, origin, reader, 201)
	var created createdConnection
	if err := json.Unmarshal(resp.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Name != "My Kobo" || created.Username != "my-kobo.1_a" || created.ID == "" || created.CreatedAt.IsZero() {
		t.Fatalf("unexpected creation metadata: %+v", created.Connection)
	}
	secret, err := base64.RawURLEncoding.DecodeString(created.Password)
	if err != nil || len(secret) != 24 || resp.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("expected a private creation response with a 24-byte URL-safe password")
	}
	request("POST", path, `{"name":"Other account","username":"my-kobo.1_a"}`, origin, owner, 409)
	if res := request("GET", path, "", "", owner, 200); strings.TrimSpace(res.Body.String()) != "[]" {
		t.Fatal("owner can see a reader's connection")
	}
	request("DELETE", path, `{"id":"`+created.ID+`"}`, origin, owner, 200)
	request("DELETE", path, `{"id":"`+created.ID+`"}`, "", reader, 403)

	resp = request("GET", path, "", "", reader, 200)
	var listed []listedConnection
	if err := json.Unmarshal(resp.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].ID != created.ID || listed[0].LastUsedAt != nil {
		t.Fatalf("unexpected connections: %+v", listed)
	}
	for _, private := range []string{created.Password, "password", "secret_sha256", "kosync_key_sha256"} {
		if strings.Contains(resp.Body.String(), private) {
			t.Fatal("list leaked a credential")
		}
	}

	principal, err := store.VerifyBasic(t.Context(), created.Username, created.Password)
	if err != nil || principal == nil {
		t.Fatalf("VerifyBasic = %+v, %v", principal, err)
	}
	resp = request("GET", path, "", "", reader, 200)
	if err := json.Unmarshal(resp.Body.Bytes(), &listed); err != nil || listed[0].LastUsedAt == nil {
		t.Fatalf("last use was not recorded: %+v, %v", listed, err)
	}
	request("DELETE", path, `{"id":"`+created.ID+`"}`, origin, reader, 200)
	assertPrincipal(t, store.VerifyBasic, created.Username, created.Password, "")
}

func assertPrincipal(t *testing.T, verify func(context.Context, string, string) (*Principal, error), username, secret, wantID string) {
	t.Helper()
	principal, err := verify(t.Context(), username, secret)
	if err != nil || (wantID == "" && principal != nil) ||
		(wantID != "" && (principal == nil || principal.UserID != wantID)) {
		t.Fatalf("credential principal = %+v, %v; want user %q", principal, err, wantID)
	}
}

func TestVerifyBasicAndKOSync(t *testing.T) {
	store := testStore(t)
	ctx := t.Context()
	exec := func(stmt string, args ...any) {
		t.Helper()
		if _, err := store.db.ExecContext(ctx, stmt, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users (id, name, email, email_verified, created_at, updated_at, role)
	      VALUES ('reader', 'Reader', 'device@example.invalid', 1, 0, 0, 'reader')`)
	created, err := store.create(ctx, "reader", "Synthetic device", nil)
	if err != nil || !strings.HasPrefix(created.Username, "reader-") || !usernamePattern.MatchString(created.Username) {
		t.Fatalf("generated username = %q, %v", created.Username, err)
	}
	md5sum := md5.Sum([]byte(created.Password))
	key := hex.EncodeToString(md5sum[:])
	var basicDigest, syncDigest string
	if err := store.db.QueryRowContext(ctx, `SELECT secret_sha256, kosync_key_sha256 FROM reader_connections WHERE id = ?`, created.ID).
		Scan(&basicDigest, &syncDigest); err != nil {
		t.Fatal(err)
	}
	if basicDigest != fmt.Sprintf("%x", sha256.Sum256([]byte(created.Password))) ||
		syncDigest != fmt.Sprintf("%x", sha256.Sum256([]byte(key))) {
		t.Fatal("stored digests do not match the credential derivations")
	}
	assertPrincipal(t, store.VerifyBasic, created.Username, key, "")
	assertPrincipal(t, store.VerifyKOSync, created.Username, created.Password, "")
	assertPrincipal(t, store.VerifyKOSync, created.Username, strings.ToUpper(key), "")
	assertPrincipal(t, store.VerifyBasic, "absent-username", created.Password, "")
	assertPrincipal(t, store.VerifyKOSync, created.Username, key, "reader")

	lastUsed := func() int64 {
		t.Helper()
		var ms int64
		if err := store.db.QueryRowContext(ctx, `SELECT last_used_at FROM reader_connections WHERE id = ?`, created.ID).Scan(&ms); err != nil {
			t.Fatal(err)
		}
		return ms
	}
	first := lastUsed()
	assertPrincipal(t, store.VerifyBasic, created.Username, created.Password, "reader")
	if lastUsed() != first {
		t.Fatal("successful use wrote the timestamp inside the throttle interval")
	}
	exec(`UPDATE reader_connections SET last_used_at = 0 WHERE id = ?`, created.ID)
	assertPrincipal(t, store.VerifyBasic, created.Username, created.Password, "reader")
	if lastUsed() < first {
		t.Fatal("successful use did not update the old timestamp")
	}

	exec(`UPDATE users SET banned = 1 WHERE id = 'reader'`)
	assertPrincipal(t, store.VerifyBasic, created.Username, created.Password, "")
	assertPrincipal(t, store.VerifyKOSync, created.Username, key, "")
	exec(`UPDATE users SET ban_expires = ? WHERE id = 'reader'`, time.Now().Add(-time.Minute).Unix())
	assertPrincipal(t, store.VerifyKOSync, created.Username, key, "reader")
	exec(`DELETE FROM users WHERE id = 'reader'`)
	assertPrincipal(t, store.VerifyBasic, created.Username, created.Password, "")
	connections, err := store.list(ctx, "reader")
	if err != nil || len(connections) != 0 {
		t.Fatal("deleting the account did not cascade to its connections")
	}
}

func TestConcurrentUsernameClaim(t *testing.T) {
	store := testStore(t)
	if _, err := store.db.ExecContext(t.Context(), `
		INSERT INTO users (id, name, email, email_verified, created_at, updated_at, role)
		VALUES ('reader', 'Reader', 'device@example.invalid', 1, 0, 0, 'reader')`); err != nil {
		t.Fatal(err)
	}

	username := "shared-name"
	results := make([]int, 4)
	var requests sync.WaitGroup
	for i := range results {
		requests.Go(func() {
			_, err := store.create(t.Context(), "reader", "Device", &username)
			rec := httptest.NewRecorder()
			if err != nil {
				NewHTTPHandlers(store, nil).writeError(rec, httptest.NewRequest("POST", "/", nil), err)
				results[i] = rec.Code
				return
			}
			results[i] = http.StatusCreated
		})
	}
	requests.Wait()
	slices.Sort(results)
	if !slices.Equal(results, []int{201, 409, 409, 409}) {
		t.Fatalf("simultaneous create results = %v", results)
	}
}
