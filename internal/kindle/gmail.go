package kindle

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lancewilhelm/delb/internal/secretbox"
)

// GmailSendScope is the only Google permission Delb requests or accepts. It
// can send mail but cannot read, list, or delete it.
const GmailSendScope = "https://www.googleapis.com/auth/gmail.send"

// Personal Gmail accounts can send 25 MB of attachments, and the Gmail API
// accepts media uploads of up to 35 MB. A 23 MiB file stays under the first,
// and its base64 message stays under the second.
const gmailMaxAttachmentBytes = 23 << 20

const gmailAttemptLifetime = 10 * time.Minute

var (
	ErrGmailUnavailable = errors.New("the server's auth secret is too short to store Gmail credentials")
	ErrGmailState       = errors.New("the Gmail sign-in is invalid, already used, or expired")
	ErrGmailDenied      = errors.New("Google did not grant access")
	ErrGmailScope       = errors.New("Google granted access other than gmail.send alone")
	ErrGmailExchange    = errors.New("Google did not complete the sign-in")
	ErrGmailReconnect   = errors.New("the Gmail connection must be reconnected")
	ErrGmailRejected    = errors.New("Gmail refused the message")
)

// GmailInputError explains which credential the admin must correct.
type GmailInputError string

func (e GmailInputError) Error() string { return string(e) }

// GoogleEndpoints are the Google URLs that the Gmail connection calls.
type GoogleEndpoints struct {
	Auth, Token, Revoke, Send string
}

// GoogleEndpointsAt returns Google's endpoints, or the same paths under base
// when base is set. Only tests and the verification demo set base.
func GoogleEndpointsAt(base string) GoogleEndpoints {
	if base == "" {
		return GoogleEndpoints{
			Auth:   "https://accounts.google.com/o/oauth2/v2/auth",
			Token:  "https://oauth2.googleapis.com/token",
			Revoke: "https://oauth2.googleapis.com/revoke",
			Send:   "https://gmail.googleapis.com/upload/gmail/v1/users/me/messages/send",
		}
	}
	base = strings.TrimRight(base, "/")
	return GoogleEndpoints{
		Auth:   base + "/o/oauth2/v2/auth",
		Token:  base + "/token",
		Revoke: base + "/revoke",
		Send:   base + "/upload/gmail/v1/users/me/messages/send",
	}
}

// GmailCredentials are what an admin enters to connect Gmail. An empty
// ClientSecret reuses the saved secret for the same client ID.
type GmailCredentials struct {
	Address      string `json:"address"`
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
}

// GmailStatus describes the server's Gmail connection. It never carries the
// client secret or a token.
type GmailStatus struct {
	Available bool   `json:"available"`
	Connected bool   `json:"connected"`
	Address   string `json:"address"`
	ClientID  string `json:"clientId"`
}

// Gmail holds the server's one Gmail connection, which an admin makes with
// their own OAuth client, and sends every reader's Kindle deliveries through
// it. The refresh token and client secret are stored encrypted; the access
// token lives only in memory.
type Gmail struct {
	db        *sql.DB
	box       *secretbox.Box
	endpoints GoogleEndpoints
	client    *http.Client
	throttle  throttle
	now       func() time.Time

	// Serialize consent completion, revocation, and token refresh for the one sender.
	mu       sync.Mutex
	attempts map[string]gmailAttempt
	token    accessToken
}

// Admin is the signed-in admin who connects Gmail. The OAuth state belongs to
// their session, and their user ID is recorded as connected_by.
type Admin struct {
	UserID, SessionID string
}

type gmailAttempt struct {
	admin                 Admin
	redirectURI, verifier string
	credentials           GmailCredentials
	expires               time.Time
}

type accessToken struct {
	value   string
	from    string
	expires time.Time
}

type gmailConnection struct {
	address, clientID, clientSecret, refreshToken string
}

func NewGmail(db *sql.DB, authSecret string, endpoints GoogleEndpoints, client *http.Client) *Gmail {
	box, _ := secretbox.New(authSecret, "delb-kindle-gmail-v1")
	if client == nil {
		client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirects are not allowed")
		}}
	}
	return &Gmail{
		db: db, box: box, endpoints: endpoints, client: client, throttle: newThrottle(), now: time.Now,
		attempts: make(map[string]gmailAttempt),
	}
}

func (g *Gmail) Status(ctx context.Context) (GmailStatus, error) {
	status := GmailStatus{Available: g.box != nil}
	err := g.db.QueryRowContext(ctx,
		`SELECT sender_address, client_id FROM kindle_gmail_sender WHERE id = 1`,
	).Scan(&status.Address, &status.ClientID)
	if errors.Is(err, sql.ErrNoRows) {
		return status, nil
	}
	status.Connected = err == nil
	return status, err
}

// Start returns Google's consent URL for the admin. The state in it is bound
// to the admin's session, works once, and expires after ten minutes.
func (g *Gmail) Start(ctx context.Context, admin Admin, redirectURI string, in GmailCredentials) (string, error) {
	if g.box == nil {
		return "", ErrGmailUnavailable
	}
	in = GmailCredentials{
		Address:      strings.TrimSpace(in.Address),
		ClientID:     strings.TrimSpace(in.ClientID),
		ClientSecret: strings.TrimSpace(in.ClientSecret),
	}
	if !isMailbox(in.Address) {
		return "", GmailInputError("Enter the Gmail address that you will connect")
	}
	if len(in.ClientID) > 256 || strings.ContainsAny(in.ClientID, " \t\r\n") || !strings.HasSuffix(in.ClientID, ".apps.googleusercontent.com") {
		return "", GmailInputError("Enter the client ID from Google Cloud. It ends in .apps.googleusercontent.com")
	}
	if len(in.ClientSecret) > 256 || strings.ContainsAny(in.ClientSecret, " \t\r\n") {
		return "", GmailInputError("Enter the client secret from Google Cloud")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	status, err := g.Status(ctx)
	if err != nil {
		return "", err
	}
	if status.Connected && (!strings.EqualFold(status.Address, in.Address) || status.ClientID != in.ClientID) {
		return "", GmailInputError("Disconnect Gmail before changing the Gmail address or client ID")
	}
	if in.ClientSecret == "" {
		saved, err := g.connection(ctx)
		if err != nil && !errors.Is(err, ErrGmailReconnect) {
			return "", err
		}
		if saved == nil || saved.clientID != in.ClientID {
			return "", GmailInputError("Enter the client secret from Google Cloud")
		}
		in.ClientSecret = saved.clientSecret
	}

	state, verifier := randomToken(), randomToken()
	challenge := sha256.Sum256([]byte(verifier))
	now := g.now()
	for key, attempt := range g.attempts {
		if now.After(attempt.expires) {
			delete(g.attempts, key)
		}
	}
	g.attempts[state] = gmailAttempt{
		admin: admin, redirectURI: redirectURI, verifier: verifier,
		credentials: in, expires: now.Add(gmailAttemptLifetime),
	}

	query := url.Values{
		"client_id":             {in.ClientID},
		"redirect_uri":          {redirectURI},
		"response_type":         {"code"},
		"scope":                 {GmailSendScope},
		"access_type":           {"offline"},
		"prompt":                {"consent"},
		"login_hint":            {in.Address},
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}
	return g.endpoints.Auth + "?" + query.Encode(), nil
}

// Finish completes the sign-in that Start began for the same admin session. It
// stores the connection only when Google granted gmail.send and nothing else.
func (g *Gmail) Finish(ctx context.Context, admin Admin, state, code string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	attempt, ok := g.attempts[state]
	delete(g.attempts, state)
	if !ok || attempt.admin != admin || g.now().After(attempt.expires) {
		return ErrGmailState
	}
	if code == "" {
		return ErrGmailDenied
	}
	creds := attempt.credentials
	token, err := g.requestToken(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {attempt.verifier},
		"redirect_uri":  {attempt.redirectURI},
		"client_id":     {creds.ClientID},
		"client_secret": {creds.ClientSecret},
	})
	if errors.Is(err, ErrGmailReconnect) {
		return ErrGmailExchange
	}
	if errors.Is(err, ErrGmailScope) {
		// Revocation can invalidate a previous grant for the same project.
		g.token = accessToken{}
		clear(g.attempts)
		if _, dropErr := g.db.ExecContext(ctx, `DELETE FROM kindle_gmail_sender WHERE id = 1`); dropErr != nil {
			return dropErr
		}
	}
	if err != nil {
		return err
	}
	if token.RefreshToken == "" {
		return ErrGmailExchange
	}
	sealedSecret, err := g.box.Seal([]byte(creds.ClientSecret), clientSecretData)
	if err != nil {
		return err
	}
	sealedRefresh, err := g.box.Seal([]byte(token.RefreshToken), refreshTokenData)
	if err != nil {
		return err
	}
	now := g.now().UnixMilli()
	if _, err := g.db.ExecContext(ctx, `
		INSERT INTO kindle_gmail_sender
			(id, sender_address, client_id, encrypted_client_secret, encrypted_refresh_token, granted_scope, connected_by, created_at, updated_at)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			sender_address = excluded.sender_address,
			client_id = excluded.client_id,
			encrypted_client_secret = excluded.encrypted_client_secret,
			encrypted_refresh_token = excluded.encrypted_refresh_token,
			granted_scope = excluded.granted_scope,
			connected_by = excluded.connected_by,
			updated_at = excluded.updated_at
	`, creds.Address, creds.ClientID, sealedSecret, sealedRefresh, GmailSendScope, attempt.admin.UserID, now, now); err != nil {
		return err
	}
	g.cacheToken(token, creds.Address)
	clear(g.attempts)
	return nil
}

// The additional data that binds each sealed column to its purpose.
const (
	clientSecretData = "kindle-gmail/client_secret"
	refreshTokenData = "kindle-gmail/refresh_token"
)

// Disconnect revokes the server's grant at Google when it can, then deletes
// the stored credentials. It reports whether Google confirmed the revoke.
func (g *Gmail) Disconnect(ctx context.Context) (revoked bool, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.token = accessToken{}
	clear(g.attempts)
	saved, err := g.connection(ctx)
	if err != nil && !errors.Is(err, ErrGmailReconnect) {
		return false, err
	}
	if saved != nil && saved.refreshToken != "" {
		revoked = g.revoke(ctx, saved.refreshToken)
	}
	_, err = g.db.ExecContext(ctx, `DELETE FROM kindle_gmail_sender WHERE id = 1`)
	return revoked, err
}

// Sender returns the server's Gmail sender, or nil when no admin has
// connected Gmail.
func (g *Gmail) Sender(ctx context.Context) (Sender, error) {
	status, err := g.Status(ctx)
	if err != nil || !status.Connected {
		return nil, err
	}
	return &gmailSender{gmail: g, from: status.Address}, nil
}

type gmailSender struct {
	gmail *Gmail
	from  string
}

func (s *gmailSender) MaxAttachmentBytes() int64 { return gmailMaxAttachmentBytes }

func (s *gmailSender) From() string { return s.from }

// Send uploads the delivery to Gmail as one RFC 822 message.
func (s *gmailSender) Send(ctx context.Context, delivery Delivery) error {
	if !ValidAddress(delivery.To) {
		return ErrNotKindle
	}
	g := s.gmail
	release, err := g.throttle.acquire()
	if err != nil {
		return err
	}
	defer release()
	token, err := g.accessToken(ctx, s.from)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	msg := newMessage(s.from, delivery)
	size, err := msg.size()
	if err != nil {
		return err
	}
	body, writer := io.Pipe()
	written := make(chan struct{})
	go func() {
		defer close(written)
		_ = writer.CloseWithError(msg.writeTo(writer, delivery.File.Body))
	}()
	// The writer reads the caller's file, so it must stop before Send returns.
	defer func() {
		_ = body.Close()
		<-written
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.endpoints.Send+"?uploadType=media", body)
	if err != nil {
		return err
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", "message/rfc822")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := g.client.Do(req)
	if err != nil {
		return errors.New("upload the message to Gmail")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		g.forgetToken(token)
		return ErrGmailReconnect
	case resp.StatusCode == http.StatusBadRequest:
		return ErrGmailRejected
	default:
		return errors.New("Gmail answered " + strconv.Itoa(resp.StatusCode))
	}
}

// accessToken returns a cached access token or refreshes one. A refresh whose
// scope is not gmail.send alone is refused, revoked, and deleted.
func (g *Gmail) accessToken(ctx context.Context, from string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	cached := g.token
	if cached.from == from && cached.value != "" && g.now().Add(time.Minute).Before(cached.expires) {
		return cached.value, nil
	}
	saved, err := g.connection(ctx)
	if err != nil {
		return "", err
	}
	if saved == nil || saved.address != from {
		return "", ErrGmailReconnect
	}
	token, err := g.requestToken(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {saved.refreshToken},
		"client_id":     {saved.clientID},
		"client_secret": {saved.clientSecret},
	})
	if errors.Is(err, ErrGmailScope) {
		// The grant changed under Delb and is now revoked. Drop the
		// connection so an admin reconnects with gmail.send alone.
		g.token = accessToken{}
		clear(g.attempts)
		if _, dropErr := g.db.ExecContext(ctx, `DELETE FROM kindle_gmail_sender WHERE id = 1`); dropErr != nil {
			return "", dropErr
		}
		return "", err
	}
	if err != nil {
		return "", err
	}
	if token.RefreshToken != "" && token.RefreshToken != saved.refreshToken {
		sealed, err := g.box.Seal([]byte(token.RefreshToken), refreshTokenData)
		if err != nil {
			return "", err
		}
		if _, err := g.db.ExecContext(ctx,
			`UPDATE kindle_gmail_sender SET encrypted_refresh_token = ?, updated_at = ? WHERE id = 1`,
			sealed, g.now().UnixMilli()); err != nil {
			return "", err
		}
	}
	g.cacheToken(token, from)
	return token.AccessToken, nil
}

// cacheToken runs under mu with the connection that issued the token.
func (g *Gmail) cacheToken(token tokenResponse, from string) {
	g.token = accessToken{value: token.AccessToken, from: from, expires: g.now().Add(time.Duration(token.ExpiresIn) * time.Second)}
}

func (g *Gmail) forgetToken(value string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.token.value == value {
		g.token = accessToken{}
	}
}

// connection reads and decrypts the stored credentials. It returns nil when
// there are none and ErrGmailReconnect when they cannot be opened.
func (g *Gmail) connection(ctx context.Context) (*gmailConnection, error) {
	if g.box == nil {
		return nil, ErrGmailUnavailable
	}
	var saved gmailConnection
	var sealedSecret, sealedRefresh string
	err := g.db.QueryRowContext(ctx, `
		SELECT sender_address, client_id, encrypted_client_secret, encrypted_refresh_token
		FROM kindle_gmail_sender WHERE id = 1
	`).Scan(&saved.address, &saved.clientID, &sealedSecret, &sealedRefresh)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	secret, err := g.box.Open(sealedSecret, clientSecretData)
	if err != nil {
		return nil, ErrGmailReconnect
	}
	refresh, err := g.box.Open(sealedRefresh, refreshTokenData)
	if err != nil {
		return nil, ErrGmailReconnect
	}
	saved.clientSecret, saved.refreshToken = string(secret), string(refresh)
	return &saved, nil
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
}

// requestToken posts to Google's token endpoint and parses the answer. It
// refuses and revokes any grant whose scope is not exactly gmail.send.
func (g *Gmail) requestToken(ctx context.Context, form url.Values) (tokenResponse, error) {
	var token tokenResponse
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.endpoints.Token, strings.NewReader(form.Encode()))
	if err != nil {
		return token, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := g.client.Do(req)
	if err != nil {
		return token, ErrGmailExchange
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return token, ErrGmailExchange
	}
	if resp.StatusCode != http.StatusOK {
		var failure struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &failure) == nil && failure.Error == "invalid_grant" {
			return token, ErrGmailReconnect
		}
		return token, ErrGmailExchange
	}
	if json.Unmarshal(raw, &token) != nil || token.AccessToken == "" {
		return token, ErrGmailExchange
	}
	if !onlyGmailSend(token.Scope) {
		// Revoking either token ends the whole grant, so Delb never keeps
		// access wider than gmail.send, even unused.
		grant := token.RefreshToken
		if grant == "" {
			grant = token.AccessToken
		}
		g.revoke(ctx, grant)
		return tokenResponse{}, ErrGmailScope
	}
	if token.ExpiresIn <= 0 {
		token.ExpiresIn = 3600
	}
	return token, nil
}

func onlyGmailSend(scope string) bool {
	scopes := strings.Fields(scope)
	for _, granted := range scopes {
		if granted != GmailSendScope {
			return false
		}
	}
	return len(scopes) > 0
}

func (g *Gmail) revoke(ctx context.Context, token string) bool {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.endpoints.Revoke, strings.NewReader(url.Values{"token": {token}}.Encode()))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := g.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode == http.StatusOK
}

func randomToken() string {
	var raw [32]byte
	_, _ = rand.Read(raw[:])
	return base64.RawURLEncoding.EncodeToString(raw[:])
}
