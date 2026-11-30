package kindle

import (
	"net/http"
	"regexp"
	"strings"
)

// The same rule as the boot script in app/utils/spaBootScript.ts: a Kindle
// Build token, or a Kindle product token without Silk or Kindle Fire,
// which mark the Fire tablets.
var (
	kindleBuild   = regexp.MustCompile(`(?i)(^|[ (;])Kindle Build/[0-9]`)
	kindleProduct = regexp.MustCompile(`(?i)(^|[ (;])Kindle(/[0-9]|[ );]|$)`)
	fireTablet    = regexp.MustCompile(`(?i)Silk/|Kindle Fire`)
)

// IsEInkReader reports whether a user agent belongs to a Kindle e-reader.
func IsEInkReader(userAgent string) bool {
	return kindleBuild.MatchString(userAgent) ||
		(kindleProduct.MatchString(userAgent) && !fireTablet.MatchString(userAgent))
}

// FullAppCookie records that a reader on a Kindle chose the full app.
const FullAppCookie = "delb-full-app"

// ChooseFullApp keeps a Kindle on the full app until the reader opens the
// Kindle view again.
func ChooseFullApp(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: FullAppCookie, Value: "1", Path: "/", MaxAge: 400 * 24 * 60 * 60,
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}

// ChooseKindleView makes the Kindle view the default again.
func ChooseKindleView(w http.ResponseWriter, r *http.Request) {
	if _, err := r.Cookie(FullAppCookie); err == nil {
		http.SetCookie(w, &http.Cookie{
			Name: FullAppCookie, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode,
		})
	}
}

// PreferKindleView sends Kindle e-readers from a page of the full app to the
// matching Kindle view page, unless the reader chose the full app. The full
// app is known to fail on some Kindles.
func PreferKindleView(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if target, ok := kindleViewPath(r.URL.Path); ok && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			w.Header().Add("Vary", "User-Agent, Cookie")
			if _, chose := r.Cookie(FullAppCookie); chose != nil && IsEInkReader(r.UserAgent()) {
				w.Header().Set("Cache-Control", "private, no-store")
				http.Redirect(w, r, target, http.StatusFound)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// kindleViewPath maps a full app page to its Kindle view page.
func kindleViewPath(path string) (string, bool) {
	switch path {
	case "/":
		return "/kindle", true
	case "/login":
		return "/kindle/sign-in", true
	case "/books", "/to-be-read", "/shelves":
		return "/kindle" + path, true
	}
	for _, prefix := range []string{"/books/", "/shelves/"} {
		if id, ok := strings.CutPrefix(path, prefix); ok && id != "" && !strings.Contains(id, "/") {
			return "/kindle" + path, true
		}
	}
	return "", false
}
