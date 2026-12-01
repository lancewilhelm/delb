package books

import (
	"context"
	"errors"
	"mime"
	"net/http"

	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/kindle"
)

const (
	gmailAdminPath    = "/api/settings/admin/kindle-gmail"
	gmailCallbackPath = gmailAdminPath + "/callback"
)

func (s *Service) registerKindleMailRoutes(mux *http.ServeMux) {
	reqAdmin := func(h http.HandlerFunc) http.HandlerFunc {
		return httpapi.RequireAdminFunc(s.auth, s.logger, h)
	}
	mux.HandleFunc("GET "+gmailAdminPath, reqAdmin(s.handleGmailStatus))
	mux.HandleFunc("POST "+gmailAdminPath, reqAdmin(s.handleGmailConnect))
	mux.HandleFunc("DELETE "+gmailAdminPath, reqAdmin(s.handleGmailDisconnect))
	mux.HandleFunc("GET "+gmailCallbackPath, reqAdmin(s.handleGmailCallback))
	if s.kindleSMTPSettings != nil {
		mux.HandleFunc("GET "+smtpAdminPath, reqAdmin(s.handleSMTPStatus))
		mux.HandleFunc("PUT "+smtpAdminPath, reqAdmin(s.handleSaveSMTP))
		mux.HandleFunc("DELETE "+smtpAdminPath, reqAdmin(s.handleRemoveSMTP))
		mux.HandleFunc("PUT "+smtpAdminPath+"/preference", reqAdmin(s.handleSMTPPreference))
	}
}

func (s *Service) kindleSender(ctx context.Context) (kindle.Sender, string, error) {
	selection, err := s.readKindleSMTP(ctx)
	if err != nil {
		return nil, "", err
	}
	return s.selectKindleSender(ctx, selection)
}

func (s *Service) selectKindleSender(ctx context.Context, selection kindle.SMTPSelection) (kindle.Sender, string, error) {
	relay := selection.Sender
	if relay == nil {
		relay = s.kindleSMTP
	}
	if relay != nil && selection.PreferSMTP {
		return relay, "smtp", nil
	}
	if s.kindleGmail != nil {
		sender, err := s.kindleGmail.Sender(ctx)
		if err != nil {
			return nil, "", err
		}
		if sender != nil {
			return sender, "gmail", nil
		}
	}
	if relay != nil {
		return relay, "smtp", nil
	}
	return nil, "", nil
}

// handleKindleAvailability tells a signed-in reader whether Send to Kindle
// works and which address to approve in Amazon.
func (s *Service) handleKindleAvailability(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	sender, kind, err := s.kindleSender(r.Context())
	if err != nil {
		s.writeErr(w, "check Kindle senders failed", err)
		return
	}
	body := map[string]any{"available": sender != nil, "maxAttachmentBytes": int64(0), "sender": kind, "senderAddress": ""}
	if sender != nil {
		body["maxAttachmentBytes"] = sender.MaxAttachmentBytes()
		body["senderAddress"] = sender.From()
	}
	httpapi.WriteJSON(w, http.StatusOK, body)
}

type gmailAdminStatus struct {
	kindle.GmailStatus
	RedirectURI    string `json:"redirectUri"`
	SMTPConfigured bool   `json:"smtpConfigured"`
}

func (s *Service) handleGmailStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if s.kindleGmail == nil {
		httpapi.WriteError(w, http.StatusNotFound, "Gmail delivery is not available")
		return
	}
	status, err := s.kindleGmail.Status(r.Context())
	if err != nil {
		s.writeErr(w, "read Gmail connection failed", err)
		return
	}
	selection, err := s.readKindleSMTP(r.Context())
	if err != nil {
		s.writeErr(w, "read SMTP configuration failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, gmailAdminStatus{
		GmailStatus:    status,
		RedirectURI:    s.auth.PublicOrigin(r) + gmailCallbackPath,
		SMTPConfigured: selection.Sender != nil || s.kindleSMTP != nil,
	})
}

func adminOf(r *http.Request) kindle.Admin {
	swu := httpapi.SessionFromContext(r.Context())
	return kindle.Admin{UserID: swu.User.ID, SessionID: swu.Session.ID}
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
	authURL, err := s.kindleGmail.Start(r.Context(), adminOf(r), s.auth.PublicOrigin(r)+gmailCallbackPath, input)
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
// returns the admin to the Kindle admin settings with the outcome.
func (s *Service) handleGmailCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	outcome := "expired"
	if s.kindleGmail != nil {
		query := r.URL.Query()
		err := s.kindleGmail.Finish(r.Context(), adminOf(r), query.Get("state"), query.Get("code"))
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
	http.Redirect(w, r, "/settings/admin/kindle?gmail="+outcome, http.StatusSeeOther)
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
	revoked, err := s.kindleGmail.Disconnect(r.Context())
	if err != nil {
		s.writeErr(w, "disconnect Gmail failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]bool{"revoked": revoked})
}
