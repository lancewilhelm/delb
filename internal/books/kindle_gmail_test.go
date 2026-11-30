package books_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/kindle"
	"github.com/lancewilhelm/delb/internal/kindle/googletest"
)

const (
	gmailClientID     = "12345-synthetic.apps.googleusercontent.com"
	gmailClientSecret = "GOCSPX-synthetic-client-secret"
	gmailConnect      = `{"address":"reader@example.invalid","clientId":"` + gmailClientID + `","clientSecret":"` + gmailClientSecret + `"}`
)

type kindleAvailability struct {
	MaxAttachmentBytes int64  `json:"maxAttachmentBytes"`
	Sender             string `json:"sender"`
	Gmail              struct {
		Available   bool   `json:"available"`
		Connected   bool   `json:"connected"`
		Address     string `json:"address"`
		ClientID    string `json:"clientId"`
		RedirectURI string `json:"redirectUri"`
	} `json:"gmail"`
}

// availability reads GET /api/kindle and fails if it carries a credential.
func (s *kindleSite) availability() kindleAvailability {
	s.t.Helper()
	_, raw := s.do("GET", "/api/kindle", "", "", "", "", 200)
	assertNoCredential(s.t, raw)
	var out kindleAvailability
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		s.t.Fatal(err)
	}
	return out
}

func assertNoCredential(t *testing.T, raw string) {
	t.Helper()
	for _, secret := range []string{gmailClientSecret, googletest.RefreshToken, "synthetic-access-token", googletest.Code} {
		if strings.Contains(raw, secret) {
			t.Fatalf("response carries a credential: %s", raw)
		}
	}
}

// connectGmail starts the connection, plays Google's consent screen, follows
// the redirect to the callback, and returns the outcome in the settings URL.
func (s *kindleSite) connectGmail(body string) string {
	s.t.Helper()
	_, raw := s.do("POST", "/api/kindle/gmail", "application/json", body, s.server.URL, "", 200)
	assertNoCredential(s.t, raw)
	var started struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal([]byte(raw), &started); err != nil {
		s.t.Fatal(err)
	}
	resp, err := s.client.Get(started.URL)
	if err != nil {
		s.t.Fatal(err)
	}
	resp.Body.Close()
	callback, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || callback.Path != "/api/kindle/gmail/callback" {
		s.t.Fatalf("consent redirected to %q", resp.Header.Get("Location"))
	}
	header, _ := s.do("GET", callback.RequestURI(), "", "", "", "", 303)
	return header.Get("Location")
}

// otherReader signs up a second reader with their own cookies.
func (s *kindleSite) otherReader() *kindleSite {
	s.t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		s.t.Fatal(err)
	}
	other := *s
	other.client = &http.Client{Jar: jar, CheckRedirect: s.client.CheckRedirect}
	other.do("POST", "/api/auth/sign-up/email", "application/json",
		`{"name":"Other reader","email":"other@example.invalid","password":"SyntheticPassword123!"}`, s.server.URL, "", 200)
	return &other
}

func (s *kindleSite) gmailRows() int {
	s.t.Helper()
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM kindle_gmail_connections`).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

func attachedBytes(t *testing.T, sent googletest.Sent) (to, from string, content []byte) {
	t.Helper()
	message, err := mail.ReadMessage(bytes.NewReader(sent.Body))
	if err != nil {
		t.Fatal(err)
	}
	_, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	part, err := multipart.NewReader(message.Body, params["boundary"]).NextPart()
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := io.ReadAll(part)
	if err != nil {
		t.Fatal(err)
	}
	content, err = base64.StdEncoding.DecodeString(strings.ReplaceAll(string(encoded), "\r\n", ""))
	if err != nil {
		t.Fatal(err)
	}
	return message.Header.Get("To"), message.Header.Get("From"), content
}

func TestGmailConnectionSendsTheReadersBooks(t *testing.T) {
	google := googletest.New(t)
	site := buildKindleSite(t, nil, google.URL)
	epub := bytes.Repeat([]byte("PK synthetic EPUB\x00\x01\x02"), 4000)
	if err := os.MkdirAll(filepath.Join(site.library, "visible"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site.library, "visible", "book.epub"), epub, 0o644); err != nil {
		t.Fatal(err)
	}

	before := site.availability()
	if before.Sender != "" || before.MaxAttachmentBytes != 0 || !before.Gmail.Available || before.Gmail.Connected {
		t.Fatalf("before connecting: %+v", before)
	}
	if before.Gmail.RedirectURI != site.server.URL+"/api/kindle/gmail/callback" {
		t.Fatalf("redirect URI = %q", before.Gmail.RedirectURI)
	}
	if html := site.page("/kindle/books/visible", 200); !strings.Contains(html, "Connect Gmail in the full") {
		t.Fatalf("the Kindle view does not point to Gmail settings: %s", html)
	}
	site.do("POST", "/api/books/visible/send-to-kindle", "application/json", `{"fileId":"visible-file","email":"reader@kindle.com"}`, site.server.URL, "", 503)
	site.do("POST", "/api/kindle/gmail", "application/json", `{"address":"reader@example.invalid","clientId":"not-a-client","clientSecret":"x"}`, site.server.URL, "", 400)
	site.do("POST", "/api/kindle/gmail", "application/json", gmailConnect, "https://elsewhere.example.invalid", "", 403)

	if outcome := site.connectGmail(gmailConnect); outcome != "/settings/connections?gmail=connected" {
		t.Fatalf("callback outcome = %q", outcome)
	}
	after := site.availability()
	if after.Sender != "gmail" || after.MaxAttachmentBytes != 23<<20 || !after.Gmail.Connected ||
		after.Gmail.Address != "reader@example.invalid" || after.Gmail.ClientID != gmailClientID {
		t.Fatalf("after connecting: %+v", after)
	}

	_, raw := site.do("POST", "/api/books/visible/send-to-kindle", "application/json", `{"fileId":"visible-file","email":"reader@kindle.com"}`, site.server.URL, "", 200)
	assertNoCredential(t, raw)
	site.do("POST", "/api/books/visible/send-to-kindle", "application/json", `{"fileId":"visible-file","email":"someone@example.invalid"}`, site.server.URL, "", 400)
	if html := site.page("/kindle/books/visible", 200); !strings.Contains(html, `action="/kindle/books/visible/send"`) {
		t.Fatalf("the Kindle view has no send form: %s", html)
	}
	site.post("/kindle/books/visible/send", url.Values{"fileId": {"visible-file"}, "email": {"reader@kindle.com"}}, 303)

	_, _, messages := google.Snapshot()
	if len(messages) != 2 {
		t.Fatalf("Gmail received %d messages, want 2", len(messages))
	}
	for _, sent := range messages {
		to, from, content := attachedBytes(t, sent)
		if sent.ContentType != "message/rfc822" || sent.UploadType != "media" || to != "reader@kindle.com" || from != "reader@example.invalid" || !bytes.Equal(content, epub) {
			t.Fatalf("Gmail message: type %q upload %q to %q from %q, %d bytes", sent.ContentType, sent.UploadType, to, from, len(content))
		}
	}

	other := site.otherReader()
	if view := other.availability(); view.Gmail.Connected || view.Sender != "" || view.Gmail.ClientID != "" {
		t.Fatalf("another reader sees the connection: %+v", view)
	}
	other.do("POST", "/api/books/visible/send-to-kindle", "application/json", `{"fileId":"visible-file","email":"other@kindle.com"}`, site.server.URL, "", 503)
	other.do("DELETE", "/api/kindle/gmail", "", "", site.server.URL, "", 200)
	if _, revoked, _ := google.Snapshot(); len(revoked) != 0 || site.gmailRows() != 1 {
		t.Fatalf("another reader's disconnect touched the connection: revoked %v", revoked)
	}

	_, raw = site.do("DELETE", "/api/kindle/gmail", "", "", site.server.URL, "", 200)
	if raw = strings.TrimSpace(raw); raw != `{"revoked":true}` {
		t.Fatalf("disconnect = %s", raw)
	}
	if _, revoked, _ := google.Snapshot(); len(revoked) != 1 || revoked[0] != googletest.RefreshToken || site.gmailRows() != 0 {
		t.Fatalf("disconnect revoked %v and left %d rows", revoked, site.gmailRows())
	}
	if view := site.availability(); view.Gmail.Connected || view.Sender != "" {
		t.Fatalf("after disconnecting: %+v", view)
	}
}

func TestGmailCallbackRefusesExtraScopesAndBadStates(t *testing.T) {
	google := googletest.New(t)
	site := buildKindleSite(t, nil, google.URL)

	google.SetScope(kindle.GmailSendScope + " https://www.googleapis.com/auth/gmail.readonly")
	if outcome := site.connectGmail(gmailConnect); outcome != "/settings/connections?gmail=scope" {
		t.Fatalf("extra scope outcome = %q", outcome)
	}
	if site.gmailRows() != 0 || site.availability().Gmail.Connected {
		t.Fatal("stored a connection with extra scopes")
	}

	header, _ := site.do("GET", "/api/kindle/gmail/callback?state=made-up&code="+googletest.Code, "", "", "", "", 303)
	if header.Get("Location") != "/settings/connections?gmail=expired" {
		t.Fatalf("bad state outcome = %q", header.Get("Location"))
	}
	header, _ = site.do("GET", "/api/kindle/gmail/callback?error=access_denied", "", "", "", "", 303)
	if header.Get("Location") != "/settings/connections?gmail=expired" {
		t.Fatalf("denied without a state outcome = %q", header.Get("Location"))
	}
	site.signOut()
	header, _ = site.do("GET", "/api/kindle/gmail/callback?state=x&code=y", "", "", "", "", 303)
	if header.Get("Location") != "/settings/connections?gmail=expired" {
		t.Fatalf("signed-out callback outcome = %q", header.Get("Location"))
	}
}

func TestSMTPRemainsTheFallbackWithoutGmail(t *testing.T) {
	t.Setenv("DELB_KINDLE_SMTP_HOST", "127.0.0.1")
	t.Setenv("DELB_KINDLE_SMTP_PORT", "1")
	t.Setenv("DELB_KINDLE_FROM", "books@example.invalid")
	t.Setenv("DELB_KINDLE_SMTP_USER", "")
	t.Setenv("DELB_KINDLE_SMTP_PASSWORD", "")
	t.Setenv("DELB_KINDLE_MAX_ATTACHMENT_MIB", "17")
	smtp, err := kindle.LoadSMTP()
	if err != nil {
		t.Fatal(err)
	}
	google := googletest.New(t)
	site := buildKindleSite(t, smtp, google.URL)
	if err := os.MkdirAll(filepath.Join(site.library, "visible"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site.library, "visible", "book.epub"), []byte("synthetic"), 0o644); err != nil {
		t.Fatal(err)
	}

	if view := site.availability(); view.Sender != "smtp" || view.MaxAttachmentBytes != 17<<20 {
		t.Fatalf("SMTP only: %+v", view)
	}
	_, raw := site.do("POST", "/api/books/visible/send-to-kindle", "application/json", `{"fileId":"visible-file","email":"reader@kindle.com"}`, site.server.URL, "", 502)
	if !strings.Contains(raw, "mail server") {
		t.Fatalf("SMTP failure message = %s", raw)
	}
	site.connectGmail(gmailConnect)
	if view := site.availability(); view.Sender != "gmail" {
		t.Fatalf("Gmail connected: %+v", view)
	}
	site.do("POST", "/api/books/visible/send-to-kindle", "application/json", `{"fileId":"visible-file","email":"reader@kindle.com"}`, site.server.URL, "", 200)
	site.do("DELETE", "/api/kindle/gmail", "", "", site.server.URL, "", 200)
	if view := site.availability(); view.Sender != "smtp" {
		t.Fatalf("after disconnecting: %+v", view)
	}
}
