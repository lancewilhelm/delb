package httpapi_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/lancewilhelm/delb/internal/httpapi"
)

type cspRoute struct{}

func (cspRoute) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/strict", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.WriteHeader(http.StatusOK)
	})
}

func TestEveryResponseCarriesSecurityHeaders(t *testing.T) {
	handler := httpapi.NewHandler(httpapi.RouterOptions{
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Services: []httpapi.RouteRegistrar{cspRoute{}},
		WebFS: fstest.MapFS{
			"index.html": {Data: []byte("<!doctype html><title>Delb</title>")},
		},
	})

	for _, path := range []string{"/", "/books", "/api/unknown"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		for name, want := range map[string]string{
			"X-Content-Type-Options": "nosniff",
			"X-Frame-Options":        "SAMEORIGIN",
			"Referrer-Policy":        "same-origin",
		} {
			if got := rec.Header().Get(name); got != want {
				t.Errorf("GET %s: %s = %q, want %q", path, name, got, want)
			}
		}
	}

	// A handler can replace a default with a stricter value.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/strict", nil))
	if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("handler override: X-Frame-Options = %q, want DENY", got)
	}
}
