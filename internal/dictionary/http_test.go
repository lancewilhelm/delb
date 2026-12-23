package dictionary

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/auth"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/testfixture"
)

func TestLookupNeedsAnAccount(t *testing.T) {
	db := testfixture.OpenMigratedDB(t, t.TempDir()).DB
	testfixture.OpenRegistration(t, db)
	authSvc := auth.NewService(auth.ServiceOptions{DB: db, Secret: "synthetic-dictionary-secret-0123456789"})
	server := httptest.NewServer(httpapi.NewHandler(httpapi.RouterOptions{
		AuthService: authSvc,
		Services:    []httpapi.RouteRegistrar{NewHTTPHandlers(authSvc, nil)},
	}))
	t.Cleanup(server.Close)
	_, cookie := testfixture.SignUp(t, server.URL, "Example reader", "reader@example.invalid", "SyntheticPassword123!")

	for _, tc := range []struct {
		query, cookie string
		status        int
		contains      string
	}{
		{"?word=lanterns", "", http.StatusUnauthorized, "Unauthorized"},
		{"?word=lanterns", cookie, http.StatusOK, `"word":"lantern"`},
		{"?word=qzxv", cookie, http.StatusOK, `"entries":[]`},
		{"?word=", cookie, http.StatusBadRequest, "Look up a word"},
		{"?word=" + strings.Repeat("a", 200), cookie, http.StatusBadRequest, "Look up a word"},
	} {
		req, err := http.NewRequest(http.MethodGet, server.URL+"/api/dictionary"+tc.query, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", tc.cookie)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != tc.status || !strings.Contains(string(body), tc.contains) {
			t.Errorf("GET %.30q = %d %s", tc.query, resp.StatusCode, body)
		}
	}
}
