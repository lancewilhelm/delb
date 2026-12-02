package spines

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/lancewilhelm/delb/internal/httpapi"
)

func setSpineResponseHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func writeSpineMetadata(w http.ResponseWriter, revision *string, editsRaw string) {
	var edits any
	if revision != nil {
		_ = json.Unmarshal([]byte(editsRaw), &edits)
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"exists":   revision != nil,
		"revision": revision,
		"edits":    edits,
	})
}

// writeSpineAssetCache sets the asset cache headers and reports whether it wrote a 304 response.
func writeSpineAssetCache(w http.ResponseWriter, r *http.Request, etagKey, revision string) bool {
	sum := sha1.Sum([]byte(etagKey))
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	w.Header().Set("ETag", etag)
	if v := strings.TrimSpace(r.URL.Query().Get("v")); v != "" && v == revision {
		w.Header().Set("Cache-Control", "private, max-age=300, stale-while-revalidate=3600")
	} else {
		w.Header().Set("Cache-Control", "private, max-age=0, must-revalidate")
	}
	if !httpapi.MatchesIfNoneMatch(r.Header.Get("If-None-Match"), etag) {
		return false
	}
	w.WriteHeader(http.StatusNotModified)
	return true
}
