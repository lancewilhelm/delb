package httpapi

import "net/http"

// SecurityHeadersMiddleware sets browser protections that every response
// should carry. It sets them before the handler runs, so a handler that needs
// a stricter policy, such as the book publication routes, replaces them.
//
//   - X-Content-Type-Options stops browsers from running a file as a script
//     or style sheet when its Content-Type says otherwise.
//   - X-Frame-Options keeps other sites from framing Delb to trick a signed-in
//     user into clicking its controls. The reader frames its own pages, which
//     SAMEORIGIN allows.
//   - Referrer-Policy keeps Delb paths, which name books, out of requests to
//     other sites.
func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
