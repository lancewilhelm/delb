package kindle

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/mail"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lancewilhelm/delb"
	"github.com/lancewilhelm/delb/internal/db"
	"github.com/lancewilhelm/delb/internal/kindle/googletest"
)

const (
	testSecret   = "synthetic-kindle-0123456789abcdef0123456789"
	clientID     = "12345-synthetic.apps.googleusercontent.com"
	clientSecret = "GOCSPX-synthetic-client-secret"
	redirectURI  = "http://127.0.0.1:3000/api/settings/admin/kindle-gmail/callback"
	sender       = "books@example.invalid"
)

var (
	adminA = Admin{UserID: "admin-a", SessionID: "session-admin-a"}
	adminB = Admin{UserID: "admin-b", SessionID: "session-admin-b"}
)

type gmailFixture struct {
	t      *testing.T
	db     *sql.DB
	google *googletest.Google
	gmail  *Gmail
	clock  time.Time
}

func newGmailFixture(t *testing.T) *gmailFixture {
	t.Helper()
	opened, err := db.Open(t.Context(), "file:"+filepath.Join(t.TempDir(), "gmail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.DB.Close() })
	if _, err := db.Migrate(t.Context(), opened.DB, opened.FilePath, opened.IsMemory, delb.MigrationsFS); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{adminA.UserID, adminB.UserID} {
		if _, err := opened.DB.Exec(`INSERT INTO users (id, name, email, email_verified, created_at, updated_at, role)
			VALUES (?, ?, ?, 1, 0, 0, 'admin')`, id, id, id+"@example.invalid"); err != nil {
			t.Fatal(err)
		}
	}
	google := googletest.New(t)
	f := &gmailFixture{t: t, db: opened.DB, google: google, clock: time.Unix(1_800_000_000, 0)}
	f.gmail = NewGmail(opened.DB, testSecret, GoogleEndpointsAt(google.URL), nil)
	f.gmail.now = func() time.Time { return f.clock }
	return f
}

func credentials() GmailCredentials {
	return GmailCredentials{Address: sender, ClientID: clientID, ClientSecret: clientSecret}
}

// consent visits the auth URL as a browser would and returns the state and
// code that Google sends back to the redirect URI.
func (f *gmailFixture) consent(authURL string) (state, code string) {
	f.t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(authURL)
	if err != nil {
		f.t.Fatal(err)
	}
	resp.Body.Close()
	back, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || !strings.HasPrefix(back.String(), redirectURI) {
		f.t.Fatalf("consent redirect = %q, %v", resp.Header.Get("Location"), err)
	}
	return back.Query().Get("state"), back.Query().Get("code")
}

func (f *gmailFixture) connect(admin Admin) {
	f.t.Helper()
	authURL, err := f.gmail.Start(f.t.Context(), admin, redirectURI, credentials())
	if err != nil {
		f.t.Fatal(err)
	}
	state, code := f.consent(authURL)
	if err := f.gmail.Finish(f.t.Context(), admin, state, code); err != nil {
		f.t.Fatal(err)
	}
}

func (f *gmailFixture) rows() int {
	f.t.Helper()
	var n int
	if err := f.db.QueryRow(`SELECT count(*) FROM kindle_gmail_sender`).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func TestGmailConsentRequestsOnlyGmailSendWithPKCEAndState(t *testing.T) {
	f := newGmailFixture(t)
	authURL, err := f.gmail.Start(t.Context(), adminA, redirectURI, credentials())
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(authURL)
	query := parsed.Query()
	if parsed.Path != "/o/oauth2/v2/auth" || query.Get("scope") != GmailSendScope || len(query["scope"]) != 1 {
		t.Fatalf("auth URL = %s", authURL)
	}
	if query.Has("include_granted_scopes") || query.Get("access_type") != "offline" || query.Get("prompt") != "consent" {
		t.Fatalf("auth URL options = %v", query)
	}
	if query.Get("client_id") != clientID || query.Get("redirect_uri") != redirectURI || query.Get("response_type") != "code" {
		t.Fatalf("auth URL client = %v", query)
	}
	if query.Get("code_challenge_method") != "S256" || len(query.Get("code_challenge")) != 43 || len(query.Get("state")) < 43 {
		t.Fatalf("auth URL PKCE and state = %v", query)
	}
	if strings.Contains(authURL, clientSecret) {
		t.Fatal("the auth URL carries the client secret")
	}

	state, code := f.consent(authURL)
	if err := f.gmail.Finish(t.Context(), adminA, state, code); err != nil {
		t.Fatal(err)
	}
	forms, _, _ := f.google.Snapshot()
	verifier := sha256.Sum256([]byte(forms[0].Get("code_verifier")))
	if base64.RawURLEncoding.EncodeToString(verifier[:]) != query.Get("code_challenge") || forms[0].Get("redirect_uri") != redirectURI {
		t.Fatalf("token exchange = %v", forms[0])
	}
}

func TestGmailRejectsBadReusedExpiredAndForeignStates(t *testing.T) {
	f := newGmailFixture(t)
	start := func() (string, string) {
		authURL, err := f.gmail.Start(t.Context(), adminA, redirectURI, credentials())
		if err != nil {
			t.Fatal(err)
		}
		return f.consent(authURL)
	}
	finish := func(admin Admin, state, code string) error {
		return f.gmail.Finish(t.Context(), admin, state, code)
	}

	if err := finish(adminA, "made-up-state", googletest.Code); !errors.Is(err, ErrGmailState) {
		t.Fatalf("bad state = %v", err)
	}
	state, code := start()
	if err := finish(adminB, state, code); !errors.Is(err, ErrGmailState) {
		t.Fatalf("another admin's state = %v", err)
	}
	if err := finish(adminA, state, code); !errors.Is(err, ErrGmailState) {
		t.Fatalf("a state tried once by someone else = %v", err)
	}
	state, code = start()
	if err := finish(Admin{UserID: adminA.UserID, SessionID: "other-session"}, state, code); !errors.Is(err, ErrGmailState) {
		t.Fatalf("another session = %v", err)
	}
	state, code = start()
	f.clock = f.clock.Add(gmailAttemptLifetime + time.Second)
	if err := finish(adminA, state, code); !errors.Is(err, ErrGmailState) {
		t.Fatalf("expired state = %v", err)
	}
	state, code = start()
	if err := finish(adminA, state, code); err != nil {
		t.Fatal(err)
	}
	if err := finish(adminA, state, code); !errors.Is(err, ErrGmailState) {
		t.Fatalf("reused state = %v", err)
	}
	state, _ = start()
	if err := finish(adminA, state, ""); !errors.Is(err, ErrGmailDenied) {
		t.Fatalf("denied consent = %v", err)
	}
}

func TestGmailRefusesTokensWithAnyOtherScope(t *testing.T) {
	for _, scope := range []string{
		GmailSendScope + " https://www.googleapis.com/auth/gmail.readonly",
		"openid " + GmailSendScope,
		"https://www.googleapis.com/auth/gmail.readonly",
		"https://mail.google.com/",
		"",
	} {
		f := newGmailFixture(t)
		f.google.SetScope(scope)
		authURL, err := f.gmail.Start(t.Context(), adminA, redirectURI, credentials())
		if err != nil {
			t.Fatal(err)
		}
		state, code := f.consent(authURL)
		if err := f.gmail.Finish(t.Context(), adminA, state, code); !errors.Is(err, ErrGmailScope) {
			t.Fatalf("scope %q: Finish = %v, want ErrGmailScope", scope, err)
		}
		if f.rows() != 0 {
			t.Fatalf("scope %q: stored a connection", scope)
		}
		if _, revoked, _ := f.google.Snapshot(); len(revoked) != 1 {
			t.Fatalf("scope %q: revoked %v, want the refused grant revoked", scope, revoked)
		}
		if sender, err := f.gmail.Sender(t.Context()); sender != nil || err != nil {
			t.Fatalf("scope %q: Sender = %v, %v", scope, sender, err)
		}
	}
}

func TestGmailStoresTheSecretAndRefreshTokenEncrypted(t *testing.T) {
	f := newGmailFixture(t)
	f.connect(adminA)
	var dump strings.Builder
	rows, err := f.db.Query(`SELECT * FROM kindle_gmail_sender`)
	if err != nil {
		t.Fatal(err)
	}
	columns, _ := rows.Columns()
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			t.Fatal(err)
		}
		for _, value := range values {
			dump.WriteString(strings.TrimSpace(strings.ReplaceAll(string(asBytes(value)), "\n", " ")) + "|")
		}
	}
	rows.Close()
	stored := dump.String()
	if strings.Contains(stored, clientSecret) || strings.Contains(stored, googletest.RefreshToken) || strings.Contains(stored, "synthetic-access-token") {
		t.Fatalf("plaintext credential at rest: %s", stored)
	}
	if !strings.Contains(stored, clientID) || !strings.Contains(stored, sender) || !strings.Contains(stored, GmailSendScope) || !strings.Contains(stored, adminA.UserID) {
		t.Fatalf("row is missing its public fields: %s", stored)
	}
	status, err := f.gmail.Status(t.Context())
	if err != nil || status != (GmailStatus{Available: true, Connected: true, Address: sender, ClientID: clientID}) {
		t.Fatalf("Status = %+v, %v", status, err)
	}
}

func asBytes(value any) []byte {
	switch v := value.(type) {
	case string:
		return []byte(v)
	case []byte:
		return v
	default:
		return nil
	}
}

func TestGmailSendsTheBookToTheKindleAsRFC822(t *testing.T) {
	f := newGmailFixture(t)
	f.connect(adminA)
	sender, err := f.gmail.Sender(t.Context())
	if err != nil || sender == nil {
		t.Fatalf("Sender = %v, %v", sender, err)
	}
	if sender.MaxAttachmentBytes() != 23<<20 {
		t.Fatalf("MaxAttachmentBytes = %d", sender.MaxAttachmentBytes())
	}
	content := bytes.Repeat([]byte("Synthetic EPUB bytes.\x00\xff"), 5000)
	delivery := Delivery{To: "reader@kindle.com", File: Attachment{
		Disposition: `attachment; filename="Example.epub"`, ContentType: "application/epub+zip",
		Size: int64(len(content)), Body: bytes.NewReader(content),
	}}
	if err := sender.Send(t.Context(), delivery); err != nil {
		t.Fatal(err)
	}
	_, _, messages := f.google.Snapshot()
	if len(messages) != 1 || messages[0].ContentType != "message/rfc822" || messages[0].UploadType != "media" || !strings.HasPrefix(messages[0].Authorization, "Bearer synthetic-access-token-") {
		t.Fatalf("Gmail requests = %+v", messages)
	}
	if got := attachmentOf(t, messages[0].Body, sender.From()); !bytes.Equal(got, content) {
		t.Fatal("the attachment bytes differ from the file")
	}

	other := delivery
	other.To = "someone@example.invalid"
	if err := sender.Send(t.Context(), other); !errors.Is(err, ErrNotKindle) {
		t.Fatalf("non-Kindle recipient = %v", err)
	}
	if _, _, messages := f.google.Snapshot(); len(messages) != 1 {
		t.Fatalf("Gmail received %d messages, want 1", len(messages))
	}
}

// attachmentOf checks the message headers and returns the decoded attachment.
func attachmentOf(t *testing.T, raw []byte, from string) []byte {
	t.Helper()
	message, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if message.Header.Get("To") != "reader@kindle.com" || message.Header.Get("From") != from {
		t.Fatalf("message headers = %v", message.Header)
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
	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(string(encoded), "\r\n", ""))
	if err != nil {
		t.Fatal(err)
	}
	return decoded
}

func TestGmailRefreshesAndRefusesARefreshWithAChangedScope(t *testing.T) {
	f := newGmailFixture(t)
	f.connect(adminA)
	sender, _ := f.gmail.Sender(t.Context())
	send := func() error {
		return sender.Send(t.Context(), Delivery{To: "reader@kindle.com", File: Attachment{
			Disposition: "attachment", ContentType: "application/pdf", Size: 3, Body: strings.NewReader("pdf"),
		}})
	}
	f.clock = f.clock.Add(2 * time.Hour)
	if err := send(); err != nil {
		t.Fatalf("send after expiry: %v", err)
	}
	forms, _, messages := f.google.Snapshot()
	if len(forms) != 2 || forms[1].Get("grant_type") != "refresh_token" || forms[1].Get("refresh_token") != googletest.RefreshToken || forms[1].Get("client_secret") != clientSecret {
		t.Fatalf("token requests = %v", forms)
	}
	if messages[0].Authorization != "Bearer synthetic-access-token-2" {
		t.Fatalf("send used %q, want the refreshed token", messages[0].Authorization)
	}

	f.google.SetScope(GmailSendScope + " https://mail.google.com/")
	f.clock = f.clock.Add(2 * time.Hour)
	if err := send(); !errors.Is(err, ErrGmailScope) {
		t.Fatalf("send after a widened refresh = %v, want ErrGmailScope", err)
	}
	if _, revoked, messages := f.google.Snapshot(); len(messages) != 1 || len(revoked) != 1 {
		t.Fatalf("Gmail received %d messages and revoked %v, want 1 message and the widened grant revoked", len(messages), revoked)
	}
	if f.rows() != 0 {
		t.Fatal("kept the connection after a widened refresh")
	}
}

func TestGmailDisconnectRevokesAndDeletes(t *testing.T) {
	f := newGmailFixture(t)
	f.connect(adminA)
	authURL, err := f.gmail.Start(t.Context(), adminB, redirectURI, credentials())
	if err != nil {
		t.Fatal(err)
	}
	state, code := f.consent(authURL)
	revoked, err := f.gmail.Disconnect(t.Context())
	if err != nil || !revoked {
		t.Fatalf("Disconnect = %v, %v", revoked, err)
	}
	if _, tokens, _ := f.google.Snapshot(); len(tokens) != 1 || tokens[0] != googletest.RefreshToken {
		t.Fatalf("revoked tokens = %v", tokens)
	}
	if sender, err := f.gmail.Sender(t.Context()); sender != nil || err != nil {
		t.Fatalf("Sender after disconnect = %v, %v", sender, err)
	}
	if err := f.gmail.Finish(t.Context(), adminB, state, code); !errors.Is(err, ErrGmailState) {
		t.Fatalf("reconnect started before disconnect = %v, want ErrGmailState", err)
	}
	if f.rows() != 0 {
		t.Fatalf("rows = %d after disconnect", f.rows())
	}
}

func TestGmailIsOneServerConnectionThatOutlivesItsAdmin(t *testing.T) {
	f := newGmailFixture(t)
	f.connect(adminA)
	f.connect(adminB)
	var connectedBy sql.NullString
	if err := f.db.QueryRow(`SELECT connected_by FROM kindle_gmail_sender`).Scan(&connectedBy); err != nil || connectedBy.String != adminB.UserID || f.rows() != 1 {
		t.Fatalf("after two admins connected: %d rows, connected_by %v, %v", f.rows(), connectedBy, err)
	}
	if _, err := f.db.Exec(`DELETE FROM users WHERE id = ?`, adminB.UserID); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRow(`SELECT connected_by FROM kindle_gmail_sender`).Scan(&connectedBy); err != nil || connectedBy.Valid {
		t.Fatalf("connected_by after deleting the admin = %v, %v", connectedBy, err)
	}
	if got, err := f.gmail.Sender(t.Context()); got == nil || err != nil || got.From() != sender {
		t.Fatalf("Sender after deleting the admin = %v, %v", got, err)
	}
}

func TestGmailRequiresDisconnectBeforeChangingTheSender(t *testing.T) {
	f := newGmailFixture(t)
	f.connect(adminA)
	again := credentials()
	again.ClientSecret = ""
	if _, err := f.gmail.Start(t.Context(), adminB, redirectURI, again); err != nil {
		t.Fatalf("reconnect with the saved secret: %v", err)
	}

	for _, replacement := range []GmailCredentials{
		{Address: "replacement@example.invalid", ClientID: clientID, ClientSecret: clientSecret},
		{Address: sender, ClientID: "67890-other.apps.googleusercontent.com", ClientSecret: clientSecret},
	} {
		var input GmailInputError
		if _, err := f.gmail.Start(t.Context(), adminA, redirectURI, replacement); !errors.As(err, &input) {
			t.Fatalf("replacement while connected = %v, want a validation error", err)
		}
	}
	if _, err := f.gmail.Disconnect(t.Context()); err != nil {
		t.Fatal(err)
	}
	again.Address = "replacement@example.invalid"
	again.ClientSecret = clientSecret
	if _, err := f.gmail.Start(t.Context(), adminA, redirectURI, again); err != nil {
		t.Fatalf("replacement after disconnect: %v", err)
	}
}

func TestGmailRefusesAndClearsAWidenedReconnect(t *testing.T) {
	f := newGmailFixture(t)
	f.connect(adminA)
	f.google.SetScope(GmailSendScope + " https://mail.google.com/")
	authURL, err := f.gmail.Start(t.Context(), adminA, redirectURI, credentials())
	if err != nil {
		t.Fatal(err)
	}
	state, code := f.consent(authURL)
	if err := f.gmail.Finish(t.Context(), adminA, state, code); !errors.Is(err, ErrGmailScope) {
		t.Fatalf("reconnect with a wider grant = %v, want ErrGmailScope", err)
	}
	if _, revoked, _ := f.google.Snapshot(); len(revoked) != 1 || f.rows() != 0 {
		t.Fatalf("after a widened reconnect: revoked %v, %d stored connections", revoked, f.rows())
	}
}

func TestGmailAsksToReconnectAfterGoogleRevokesTheGrant(t *testing.T) {
	f := newGmailFixture(t)
	f.connect(adminA)
	sender, _ := f.gmail.Sender(t.Context())
	if !f.gmail.revoke(t.Context(), googletest.RefreshToken) {
		t.Fatal("the fake did not revoke")
	}
	f.clock = f.clock.Add(2 * time.Hour)
	err := sender.Send(t.Context(), Delivery{To: "reader@kindle.com", File: Attachment{
		Disposition: "attachment", ContentType: "application/pdf", Size: 3, Body: strings.NewReader("pdf"),
	}})
	if !errors.Is(err, ErrGmailReconnect) {
		t.Fatalf("send after Google revoked the grant = %v, want ErrGmailReconnect", err)
	}
}
