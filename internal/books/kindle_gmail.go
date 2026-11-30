package books

import (
	"context"
	"errors"
	"mime"
	"net/http"

	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/kindle"
)

const gmailCallbackPath = "/api/kindle/gmail/callback"

// kindleSender picks the reader's sender: their connected Gmail first, then
// the host's SMTP relay. It returns nil when neither is available.
func (s *Service) kindleSender(ctx context.Context, userID string) (kindle.Sender, string, error) {
	if s.kindleGmail != nil {
		sender, err := s.kindleGmail.Sender(ctx, userID)
		if err != nil {
			return nil, "", err
		}
		if sender != nil {
			return sender, "gmail", nil
		}
	}
	if s.kindleSMTP != nil {
		return s.kindleSMTP, "smtp", nil
	}
	return nil, "", nil
}

type gmailSettings struct {
	kindle.GmailStatus
	RedirectURI string `json:"redirectUri"`
}

func (s *Service) handleKindleAvailability(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	sender, name, err := s.kindleSender(r.Context(), userID)
	if err != nil {
		s.writeErr(w, "check Kindle senders failed", err)
		return
	}
	body := map[string]any{"maxAttachmentBytes": int64(0), "sender": name}
	if sender != nil {
		body["maxAttachmentBytes"] = sender.MaxAttachmentBytes()
	}
	if s.kindleGmail != nil {
		status, err := s.kindleGmail.Status(r.Context(), userID)
		if err != nil {
			s.writeErr(w, "read Gmail connection failed", err)
			return
		}
		body["gmail"] = gmailSettings{GmailStatus: status, RedirectURI: s.auth.PublicOrigin(r) + gmailCallbackPath}
	}
	httpapi.WriteJSON(w, http.StatusOK, body)
}

func (s *Service) handleGmailConnect(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.ValidateCSRF(r); err != nil {
		httpapi.WriteError(w, err.Status, err.Message)
		return
	}
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
		httpapi.WriteError(w, http.StatusUnsupportedMediaType, "Expected a JSON request")
		return
	}
	if s.kindleGmail == nil {
		httpapi.WriteError(w, http.StatusNotFound, "Gmail delivery is not available")
		return
	}
	var input kindle.GmailCredentials
	if err := httpapi.DecodeJSON(r, &input, 4096, false); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	swu := httpapi.SessionFromContext(r.Context())
	authURL, err := s.kindleGmail.Start(r.Context(), swu.User.ID, swu.Session.ID, s.auth.PublicOrigin(r)+gmailCallbackPath, input)
	var invalid kindle.GmailInputError
	switch {
	case errors.As(err, &invalid):
		httpapi.WriteError(w, http.StatusBadRequest, invalid.Error())
	case errors.Is(err, kindle.ErrGmailUnavailable):
		httpapi.WriteError(w, http.StatusServiceUnavailable, "This Delb server needs a BETTER_AUTH_SECRET of at least 32 characters to store Gmail credentials")
	case err != nil:
		s.writeErr(w, "start Gmail connection failed", err)
	default:
		httpapi.WriteJSON(w, http.StatusOK, map[string]string{"url": authURL})
	}
}

// handleGmailCallback finishes the sign-in that Google redirects back to and
// returns the reader to Kindle settings with the outcome.
func (s *Service) handleGmailCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	outcome := "expired"
	swu, err := s.auth.Authenticate(w, r)
	if err == nil && swu != nil && s.kindleGmail != nil {
		query := r.URL.Query()
		err = s.kindleGmail.Finish(r.Context(), swu.User.ID, swu.Session.ID, query.Get("state"), query.Get("code"))
		switch {
		case err == nil:
			outcome = "connected"
		case errors.Is(err, kindle.ErrGmailState):
			outcome = "expired"
		case errors.Is(err, kindle.ErrGmailDenied):
			outcome = "denied"
		case errors.Is(err, kindle.ErrGmailScope):
			outcome = "scope"
		default:
			outcome = "failed"
			s.logger.WarnContext(r.Context(), "Gmail connection failed", "error", err)
		}
	}
	http.Redirect(w, r, "/settings/connections?gmail="+outcome, http.StatusSeeOther)
}

func (s *Service) handleGmailDisconnect(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.ValidateCSRF(r); err != nil {
		httpapi.WriteError(w, err.Status, err.Message)
		return
	}
	if s.kindleGmail == nil {
		httpapi.WriteError(w, http.StatusNotFound, "Gmail delivery is not available")
		return
	}
	revoked, err := s.kindleGmail.Disconnect(r.Context(), httpapi.SessionFromContext(r.Context()).User.ID)
	if err != nil {
		s.writeErr(w, "disconnect Gmail failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]bool{"revoked": revoked})
}
