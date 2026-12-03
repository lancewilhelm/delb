package testfixture

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb"
	"github.com/lancewilhelm/delb/internal/db"
)

// OpenMigratedDB opens an isolated database in the caller's temporary directory.
func OpenMigratedDB(t *testing.T, dir string) *db.OpenResult {
	t.Helper()
	ctx := context.Background()
	opened, err := db.Open(ctx, "file:"+filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = opened.DB.Close() })
	if _, err := db.Migrate(ctx, opened.DB, opened.FilePath, opened.IsMemory, delb.MigrationsFS); err != nil {
		t.Fatalf("db.Migrate: %v", err)
	}
	return opened
}

// SignUp creates a synthetic account through the caller's HTTP server.
func SignUp(t *testing.T, serverURL, name, email, password string) (id, cookie string) {
	t.Helper()
	payload, _ := json.Marshal(map[string]string{"name": name, "email": email, "password": password})
	req, err := http.NewRequest(http.MethodPost, serverURL+"/api/auth/sign-up/email", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("signup %s: %v", email, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", serverURL)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("signup %s: %v", email, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("signup %s: %d %s", email, resp.StatusCode, body)
	}
	var result struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode signup for %s: %v", email, err)
	}
	var cookies []string
	for _, c := range resp.Cookies() {
		cookies = append(cookies, c.Name+"="+c.Value)
	}
	return result.User.ID, strings.Join(cookies, "; ")
}
