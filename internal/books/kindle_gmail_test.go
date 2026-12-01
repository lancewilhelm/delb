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
	gmailSender       = "books@example.invalid"
	gmailConnect      = `{"address":"` + gmailSender + `","clientId":"` + gmailClientID + `","clientSecret":"` + gmailClientSecret + `"}`
	gmailAdminPath    = "/api/settings/admin/kindle-gmail"
)

type kindleAvailability struct {
	Available          bool   `json:"available"`
	MaxAttachmentBytes int64  `json:"maxAttachmentBytes"`
	Sender             string `json:"sender"`
	SenderAddress      string `json:"senderAddress"`
}

type gmailAdminStatus struct {
	Available      bool   `json:"available"`
	Connected      bool   `json:"connected"`
	Address        string `json:"address"`
	ClientID       string `json:"clientId"`
	RedirectURI    string `json:"redirectUri"`
	SMTPConfigured bool   `json:"smtpConfigured"`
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

// gmailStatus reads the admin's view of the Gmail connection.
func (s *kindleSite) gmailStatus() gmailAdminStatus {
	s.t.Helper()
	_, raw := s.do("GET", gmailAdminPath, "", "", "", "", 200)
	assertNoCredential(s.t, raw)
	var out gmailAdminStatus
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

// startGmail starts the connection as this account, plays Google's consent
// screen, and returns the callback request URI that Google redirects to.
func (s *kindleSite) startGmail(body string) string {
	s.t.Helper()
	_, raw := s.do("POST", gmailAdminPath, "application/json", body, s.server.URL, "", 200)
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
	if err != nil || callback.Path != gmailAdminPath+"/callback" {
		s.t.Fatalf("consent redirected to %q", resp.Header.Get("Location"))
	}
	return callback.RequestURI()
}

// connectGmail runs the whole connection and returns the outcome in the
// settings URL that the callback redirects to.
func (s *kindleSite) connectGmail(body string) string {
	s.t.Helper()
	header, _ := s.do("GET", s.startGmail(body), "", "", "", "", 303)
	return header.Get("Location")
}

// account signs up another person with their own cookies and gives them role.
func (s *kindleSite) account(email, role string) *kindleSite {
	s.t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		s.t.Fatal(err)
	}
	other := *s
	other.client = &http.Client{Jar: jar, CheckRedirect: s.client.CheckRedirect}
	other.do("POST", "/api/auth/sign-up/email", "application/json",
		`{"name":"Synthetic person","email":"`+email+`","password":"SyntheticPassword123!"}`, s.server.URL, "", 200)
	s.exec(`UPDATE users SET role = '` + role + `' WHERE email = '` + email + `'`)
	return &other
}

func (s *kindleSite) gmailRows() int {
	s.t.Helper()
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM kindle_gmail_sender`).Scan(&n); err != nil {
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

func writeBook(t *testing.T, site *kindleSite, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(site.library, "visible"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site.library, "visible", "book.epub"), content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGmailAdminEndpointsRefuseEveryoneButAdmins(t *testing.T) {
	google := googletest.New(t)
	site := buildKindleSite(t, nil, google.URL)
	admin := site.account("admin@example.invalid", "admin")
	callback := admin.startGmail(gmailConnect)
	editor := site.account("editor@example.invalid", "editor")
	guest := site.account("guest@example.invalid", "reader")
	guest.signOut()

	requests := []struct{ method, path, contentType, body string }{
		{"GET", gmailAdminPath, "", ""},
		{"POST", gmailAdminPath, "application/json", gmailConnect},
		{"DELETE", gmailAdminPath, "", ""},
		{"GET", callback, "", ""},
	}
	for _, who := range []struct {
		name string
		site *kindleSite
		want int
	}{{"reader", site, 403}, {"editor", editor, 403}, {"guest", guest, 401}} {
		for _, req := range requests {
			_, raw := who.site.do(req.method, req.path, req.contentType, req.body, site.server.URL, "", who.want)
			assertNoCredential(t, raw)
		}
	}
	if site.gmailRows() != 0 {
		t.Fatal("a callback from a non-admin session stored a connection")
	}
	if forms, revoked, _ := google.Snapshot(); len(forms) != 0 || len(revoked) != 0 {
		t.Fatalf("non-admin requests reached Google: %d token requests, revoked %v", len(forms), revoked)
	}

	site.exec(`UPDATE users SET role = 'reader' WHERE email = 'admin@example.invalid'`)
	admin.do("GET", callback, "", "", "", "", 403)
	if site.gmailRows() != 0 {
		t.Fatal("the callback stored a connection for an admin who became a reader")
	}
	site.exec(`UPDATE users SET role = 'admin' WHERE email = 'admin@example.invalid'`)
	if status := admin.gmailStatus(); !status.Available || status.Connected {
		t.Fatalf("admin status = %+v", status)
	}
}

func TestAdminGmailSendsEveryReadersBooks(t *testing.T) {
	google := googletest.New(t)
	site := buildKindleSite(t, nil, google.URL)
	epub := bytes.Repeat([]byte("PK synthetic EPUB\x00\x01\x02"), 4000)
	writeBook(t, site, epub)
	admin := site.account("admin@example.invalid", "owner")

	if view := site.availability(); view.Available || view.Sender != "" || view.SenderAddress != "" || view.MaxAttachmentBytes != 0 {
		t.Fatalf("before connecting: %+v", view)
	}
	if html := site.page("/kindle/books/visible", 200); !strings.Contains(html, "Ask a Delb admin to set up Send to Kindle") {
		t.Fatalf("the Kindle view does not point to an admin: %s", html)
	}
	_, raw := site.do("POST", "/api/books/visible/send-to-kindle", "application/json", `{"fileId":"visible-file","email":"reader@kindle.com"}`, site.server.URL, "", 503)
	if !strings.Contains(raw, "Ask a Delb admin") {
		t.Fatalf("not configured message = %s", raw)
	}
	before := admin.gmailStatus()
	if before.RedirectURI != site.server.URL+gmailAdminPath+"/callback" || before.SMTPConfigured {
		t.Fatalf("admin status before connecting = %+v", before)
	}
	admin.do("POST", gmailAdminPath, "application/json", `{"address":"books@example.invalid","clientId":"not-a-client","clientSecret":"x"}`, site.server.URL, "", 400)
	admin.do("POST", gmailAdminPath, "application/json", gmailConnect, "https://elsewhere.example.invalid", "", 403)

	if outcome := admin.connectGmail(gmailConnect); outcome != "/settings/admin/kindle?gmail=connected" {
		t.Fatalf("callback outcome = %q", outcome)
	}
	if status := admin.gmailStatus(); !status.Connected || status.Address != gmailSender || status.ClientID != gmailClientID {
		t.Fatalf("admin status after connecting = %+v", status)
	}
	view := site.availability()
	if !view.Available || view.Sender != "gmail" || view.SenderAddress != gmailSender || view.MaxAttachmentBytes != 23<<20 {
		t.Fatalf("the reader's view after connecting: %+v", view)
	}

	_, raw = site.do("POST", "/api/books/visible/send-to-kindle", "application/json", `{"fileId":"visible-file","email":"reader@kindle.com"}`, site.server.URL, "", 200)
	assertNoCredential(t, raw)
	site.do("POST", "/api/books/visible/send-to-kindle", "application/json", `{"fileId":"visible-file","email":"someone@example.invalid"}`, site.server.URL, "", 400)
	html := site.page("/kindle/books/visible", 200)
	if !strings.Contains(html, `action="/kindle/books/visible/send"`) || !strings.Contains(html, "<strong>"+gmailSender+"</strong>") {
		t.Fatalf("the Kindle view has no send form or sender: %s", html)
	}
	site.post("/kindle/books/visible/send", url.Values{"fileId": {"visible-file"}, "email": {"reader@kindle.com"}}, 303)

	// The connection belongs to the server, so it outlives the admin who made it.
	site.exec(`DELETE FROM users WHERE email = 'admin@example.invalid'`)
	site.do("POST", "/api/books/visible/send-to-kindle", "application/json", `{"fileId":"visible-file","email":"reader@kindle.com"}`, site.server.URL, "", 200)

	_, _, messages := google.Snapshot()
	if len(messages) != 3 {
		t.Fatalf("Gmail received %d messages, want 3", len(messages))
	}
	for _, sent := range messages {
		to, from, content := attachedBytes(t, sent)
		if sent.ContentType != "message/rfc822" || sent.UploadType != "media" || to != "reader@kindle.com" || from != gmailSender || !bytes.Equal(content, epub) {
			t.Fatalf("Gmail message: type %q upload %q to %q from %q, %d bytes", sent.ContentType, sent.UploadType, to, from, len(content))
		}
	}

	other := site.account("other-admin@example.invalid", "admin")
	_, raw = other.do("DELETE", gmailAdminPath, "", "", site.server.URL, "", 200)
	if raw = strings.TrimSpace(raw); raw != `{"revoked":true}` {
		t.Fatalf("disconnect = %s", raw)
	}
	if _, revoked, _ := google.Snapshot(); len(revoked) != 1 || revoked[0] != googletest.RefreshToken || site.gmailRows() != 0 {
		t.Fatalf("disconnect revoked %v and left %d rows", revoked, site.gmailRows())
	}
	if view := site.availability(); view.Available || view.Sender != "" {
		t.Fatalf("after disconnecting: %+v", view)
	}
}

func TestGmailCallbackRefusesExtraScopesAndBadStates(t *testing.T) {
	google := googletest.New(t)
	site := buildKindleSite(t, nil, google.URL)
	admin := site.account("admin@example.invalid", "admin")

	google.SetScope(kindle.GmailSendScope + " https://www.googleapis.com/auth/gmail.readonly")
	if outcome := admin.connectGmail(gmailConnect); outcome != "/settings/admin/kindle?gmail=scope" {
		t.Fatalf("extra scope outcome = %q", outcome)
	}
	if _, revoked, _ := google.Snapshot(); len(revoked) != 1 || site.gmailRows() != 0 || admin.gmailStatus().Connected {
		t.Fatalf("extra scopes: revoked %v, %d rows", revoked, site.gmailRows())
	}

	header, _ := admin.do("GET", gmailAdminPath+"/callback?state=made-up&code="+googletest.Code, "", "", "", "", 303)
	if header.Get("Location") != "/settings/admin/kindle?gmail=expired" {
		t.Fatalf("bad state outcome = %q", header.Get("Location"))
	}
	header, _ = admin.do("GET", gmailAdminPath+"/callback?error=access_denied", "", "", "", "", 303)
	if header.Get("Location") != "/settings/admin/kindle?gmail=expired" {
		t.Fatalf("denied without a state outcome = %q", header.Get("Location"))
	}
}

func TestGmailWinsOverSMTPAndSMTPRemainsTheFallback(t *testing.T) {
	t.Setenv("DELB_KINDLE_SMTP_HOST", "127.0.0.1")
	t.Setenv("DELB_KINDLE_SMTP_PORT", "1")
	t.Setenv("DELB_KINDLE_FROM", "relay@example.invalid")
	t.Setenv("DELB_KINDLE_SMTP_USER", "")
	t.Setenv("DELB_KINDLE_SMTP_PASSWORD", "")
	t.Setenv("DELB_KINDLE_MAX_ATTACHMENT_MIB", "17")
	smtp, err := kindle.LoadSMTP()
	if err != nil {
		t.Fatal(err)
	}
	google := googletest.New(t)
	site := buildKindleSite(t, smtp, google.URL)
	writeBook(t, site, []byte("synthetic"))
	admin := site.account("admin@example.invalid", "admin")

	if view := site.availability(); !view.Available || view.Sender != "smtp" || view.SenderAddress != "relay@example.invalid" || view.MaxAttachmentBytes != 17<<20 {
		t.Fatalf("SMTP only: %+v", view)
	}
	_, raw := site.do("POST", "/api/books/visible/send-to-kindle", "application/json", `{"fileId":"visible-file","email":"reader@kindle.com"}`, site.server.URL, "", 502)
	if !strings.Contains(raw, "mail server") {
		t.Fatalf("SMTP failure message = %s", raw)
	}
	if !admin.gmailStatus().SMTPConfigured {
		t.Fatal("the admin status does not report the SMTP relay")
	}
	admin.connectGmail(gmailConnect)
	if view := site.availability(); view.Sender != "gmail" || view.SenderAddress != gmailSender {
		t.Fatalf("Gmail connected: %+v", view)
	}
	site.do("POST", "/api/books/visible/send-to-kindle", "application/json", `{"fileId":"visible-file","email":"reader@kindle.com"}`, site.server.URL, "", 200)
	if _, _, messages := google.Snapshot(); len(messages) != 1 {
		t.Fatalf("Gmail received %d messages, want 1", len(messages))
	}
	admin.do("DELETE", gmailAdminPath, "", "", site.server.URL, "", 200)
	if view := site.availability(); view.Sender != "smtp" || view.SenderAddress != "relay@example.invalid" {
		t.Fatalf("after disconnecting: %+v", view)
	}
}
