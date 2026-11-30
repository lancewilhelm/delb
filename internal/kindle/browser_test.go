package kindle_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lancewilhelm/delb/internal/kindle"
)

const (
	colorsoft = "Mozilla/5.0 (X11; U; Linux armv7l like Android; en-us) AppleWebKit/537.36 (KHTML, like Gecko) Version/5.0 Safari/537.36 Kindle Build/1.0"
	silkBuild = "Mozilla/5.0 (Linux; Android 9; Kindle Build/1.0) AppleWebKit/537.36 (KHTML, like Gecko) Silk/80.4.14 like Chrome/80.0.3987.119 Safari/537.36"
	classic   = "Mozilla/5.0 (X11; Linux armv7l) AppleWebKit/535 Safari/535 Kindle/5.0"
	desktop   = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"
	fire      = "Mozilla/5.0 (Linux; Android 11; KFTRWI Build/RS8321) AppleWebKit/537.36 Silk/130.3 Safari/537.36"
	fireOld   = "Mozilla/5.0 Silk/130 Kindle Fire"
)

func TestIsEInkReader(t *testing.T) {
	for agent, want := range map[string]bool{
		colorsoft: true, silkBuild: true, classic: true,
		desktop: false, fire: false, fireOld: false, "": false,
	} {
		if got := kindle.IsEInkReader(agent); got != want {
			t.Errorf("IsEInkReader(%q) = %v, want %v", agent, got, want)
		}
	}
}

func TestPreferKindleView(t *testing.T) {
	handler := kindle.PreferKindleView(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "full app")
	}))
	for _, tc := range []struct {
		path, agent string
		fullApp     bool
		want        string // the redirect target, or "" for the full app
	}{
		{"/", colorsoft, false, "/kindle"},
		{"/", silkBuild, false, "/kindle"},
		{"/books/abc", colorsoft, false, "/kindle/books/abc"},
		{"/shelves", colorsoft, false, "/kindle/shelves"},
		{"/login", colorsoft, false, "/kindle/sign-in"},
		{"/", colorsoft, true, ""},
		{"/", desktop, false, ""},
		{"/", fire, false, ""},
		{"/settings", colorsoft, false, ""},
		{"/books/abc/read", colorsoft, false, ""},
		{"/assets/index.js", colorsoft, false, ""},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Header.Set("User-Agent", tc.agent)
		if tc.fullApp {
			req.AddCookie(&http.Cookie{Name: kindle.FullAppCookie, Value: "1"})
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if got := rec.Header().Get("Location"); got != tc.want {
			t.Errorf("%s with %q (full app %v) went to %q, want %q", tc.path, tc.agent, tc.fullApp, got, tc.want)
		}
		if tc.want == "" && rec.Body.String() != "full app" {
			t.Errorf("%s with %q did not reach the full app", tc.path, tc.agent)
		}
	}
}
