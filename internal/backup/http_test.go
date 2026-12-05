package backup

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/testfixture"
)

const testSecret = "synthetic-backup-test-secret-0123456789"

func TestBackupAPIIsForAdministratorsOnly(t *testing.T) {
	f := newFixture(t)
	authSvc := auth.NewService(auth.ServiceOptions{DB: f.db, Secret: testSecret, Logger: quietLogger()})
	server := httptest.NewServer(httpapi.NewHandler(httpapi.RouterOptions{
		AuthService: authSvc,
		Logger:      quietLogger(),
		Services:    []httpapi.RouteRegistrar{NewHTTPHandlers(f.svc, authSvc)},
	}))
	t.Cleanup(server.Close)
	// t.Context is cancelled before cleanups run, so Wait sees the scheduler stop.
	f.svc.Start(t.Context(), nil)
	t.Cleanup(f.svc.Wait)

	_, adminCookie := testfixture.SignUp(t, server.URL, "Example admin", "admin@example.invalid", "SyntheticPassword123!")
	_, readerCookie := testfixture.SignUp(t, server.URL, "Example reader", "reader@example.invalid", "SyntheticPassword123!")
	if _, err := f.db.Exec(`UPDATE users SET role = 'admin' WHERE email = 'admin@example.invalid'`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE users SET role = 'reader' WHERE email = 'reader@example.invalid'`); err != nil {
		t.Fatal(err)
	}

	call := func(method, path, cookie, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", cookie)
		req.Header.Set("Origin", server.URL)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw)
	}

	dir := t.TempDir()
	settings := `{"enabled":false,"frequency":"weekly","timeOfDay":"04:15","weekday":1,"intervalHours":24,"timeZone":"Europe/Berlin","directory":` + jsonString(dir) + `,"keep":3}`
	for _, tc := range []struct{ method, path, body string }{
		{"GET", adminPath, ""},
		{"PUT", adminPath, settings},
		{"POST", adminPath + "/run", ""},
	} {
		if code, _ := call(tc.method, tc.path, readerCookie, tc.body); code != http.StatusForbidden {
			t.Fatalf("reader %s %s = %d, want 403", tc.method, tc.path, code)
		}
		if code, _ := call(tc.method, tc.path, "", tc.body); code != http.StatusUnauthorized {
			t.Fatalf("anonymous %s %s = %d, want 401", tc.method, tc.path, code)
		}
	}

	if code, body := call("PUT", adminPath, adminCookie, `{"frequency":"hourly"}`); code != http.StatusBadRequest {
		t.Fatalf("invalid PUT = %d %s, want 400", code, body)
	}
	code, body := call("PUT", adminPath, adminCookie, settings)
	if code != http.StatusOK {
		t.Fatalf("PUT = %d %s", code, body)
	}
	var st Status
	if err := json.Unmarshal([]byte(body), &st); err != nil {
		t.Fatal(err)
	}
	if st.Settings.TimeZone != "Europe/Berlin" || st.Settings.Weekday != 1 || st.Directory != dir {
		t.Fatalf("saved status = %+v", st)
	}

	if code, body := call("POST", adminPath+"/run", adminCookie, ""); code != http.StatusAccepted {
		t.Fatalf("run = %d %s, want 202", code, body)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, body := call("GET", adminPath, adminCookie, "")
		if err := json.Unmarshal([]byte(body), &st); err != nil {
			t.Fatal(err)
		}
		if !st.Running && st.LastSuccess != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("backup did not finish: %s", body)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(st.Backups) != 1 || st.Backups[0].Name != st.LastSuccess.FileName || st.LastSuccess.Trigger != TriggerManual {
		t.Fatalf("status after run = %+v", st)
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
