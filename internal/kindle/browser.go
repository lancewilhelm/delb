package kindle

import (
	"net/http"
	"regexp"
	"strings"
)

var kindleProduct = regexp.MustCompile(`(?i)(^|[ (;])kindle(/[0-9]|[ );]|$)`)

// RedirectHome selects the Kindle view at the site entry point. Firmware
// that reports a generic browser can still open /kindle directly.
func RedirectHome(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && r.URL.Path == "/" {
			w.Header().Add("Vary", "User-Agent")
			ua := strings.ToLower(r.UserAgent())
			if kindleProduct.MatchString(ua) && !strings.Contains(ua, "silk/") &&
				!strings.Contains(ua, "kindle fire") && r.URL.Query().Get("view") != "full" {
				w.Header().Set("Cache-Control", "private, no-store")
				http.Redirect(w, r, "/kindle", http.StatusFound)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
