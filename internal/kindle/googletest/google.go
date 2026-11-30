// Package googletest is a fake of Google's OAuth and Gmail send endpoints for
// tests. It runs on loopback and never calls Google.
package googletest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
)

const (
	Code         = "synthetic-auth-code"
	RefreshToken = "synthetic-refresh-token-1f6c"
	accessPrefix = "synthetic-access-token-"
)

// Sent is one message that the fake Gmail endpoint accepted.
type Sent struct {
	Authorization, ContentType, UploadType string
	Body                                   []byte
}

type Google struct {
	URL string

	mu         sync.Mutex
	scope      string
	challenge  string
	issued     map[string]bool
	authQuery  url.Values
	tokenForms []url.Values
	revoked    []string
	messages   []Sent
}

// New starts the fake. It grants gmail.send until SetScope changes that.
func New(t *testing.T) *Google {
	g := &Google{scope: "https://www.googleapis.com/auth/gmail.send", issued: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /o/oauth2/v2/auth", g.authorize)
	mux.HandleFunc("POST /token", g.token)
	mux.HandleFunc("POST /revoke", g.revoke)
	mux.HandleFunc("POST /upload/gmail/v1/users/me/messages/send", g.send)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	g.URL = server.URL
	return g
}

// SetScope sets the scope string that later token responses report.
func (g *Google) SetScope(scope string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.scope = scope
}

// authorize plays the consent screen: it approves at once and redirects back.
func (g *Google) authorize(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	g.mu.Lock()
	g.authQuery = query
	g.challenge = query.Get("code_challenge")
	g.mu.Unlock()
	back, err := url.Parse(query.Get("redirect_uri"))
	if err != nil {
		http.Error(w, "bad redirect_uri", http.StatusBadRequest)
		return
	}
	back.RawQuery = url.Values{"code": {Code}, "state": {query.Get("state")}, "scope": {query.Get("scope")}}.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound)
}

func (g *Google) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.tokenForms = append(g.tokenForms, r.PostForm)
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		verifier := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if r.PostForm.Get("code") != Code || base64.RawURLEncoding.EncodeToString(verifier[:]) != g.challenge {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
			return
		}
	case "refresh_token":
		if r.PostForm.Get("refresh_token") != RefreshToken || contains(g.revoked, RefreshToken) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
			return
		}
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unsupported_grant_type"})
		return
	}
	access := accessPrefix + strconv.Itoa(len(g.tokenForms))
	g.issued[access] = true
	body := map[string]any{"access_token": access, "expires_in": 3599, "scope": g.scope, "token_type": "Bearer"}
	if r.PostForm.Get("grant_type") == "authorization_code" {
		body["refresh_token"] = RefreshToken
	}
	writeJSON(w, http.StatusOK, body)
}

func (g *Google) revoke(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	g.mu.Lock()
	g.revoked = append(g.revoked, r.PostForm.Get("token"))
	g.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

func (g *Google) send(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "read", http.StatusBadRequest)
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	auth := r.Header.Get("Authorization")
	if len(auth) < 7 || !g.issued[auth[7:]] {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": map[string]any{"code": 401}})
		return
	}
	g.messages = append(g.messages, Sent{
		Authorization: auth, ContentType: r.Header.Get("Content-Type"),
		UploadType: r.URL.Query().Get("uploadType"), Body: body,
	})
	writeJSON(w, http.StatusOK, map[string]any{"id": "synthetic-message", "labelIds": []string{"SENT"}})
}

// AuthQuery returns the query of the last consent request.
func (g *Google) AuthQuery() url.Values {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.authQuery
}

// Snapshot returns copies of what the fake has recorded.
func (g *Google) Snapshot() (tokenForms []url.Values, revoked []string, messages []Sent) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]url.Values(nil), g.tokenForms...), append([]string(nil), g.revoked...), append([]Sent(nil), g.messages...)
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
