package books

import (
	"context"
	"errors"
	"mime"
	"net/http"

	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/kindle"
)

const smtpAdminPath = "/api/settings/admin/kindle-smtp"

type smtpAdminStatus struct {
	Available          bool                `json:"available"`
	SMTP               *kindle.SMTPDetails `json:"smtp"`
	EnvironmentAddress string              `json:"environmentAddress"`
	ActiveSender       string              `json:"activeSender"`
	ActiveAddress      string              `json:"activeAddress"`
}

func (s *Service) readKindleSMTP(ctx context.Context) (kindle.SMTPSelection, error) {
	if s.kindleSMTPSettings == nil {
		return kindle.SMTPSelection{}, nil
	}
	return s.kindleSMTPSettings.Read(ctx)
}

func (s *Service) handleSMTPStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	selection, err := s.readKindleSMTP(r.Context())
	if err != nil {
		s.writeErr(w, "read SMTP configuration failed", err)
		return
	}
	sender, kind, err := s.selectKindleSender(r.Context(), selection)
	if err != nil {
		s.writeErr(w, "read active Kindle sender failed", err)
		return
	}
	status := smtpAdminStatus{Available: s.kindleSMTPSettings.Available(), SMTP: selection.Details, ActiveSender: kind}
	if s.kindleSMTP != nil {
		status.EnvironmentAddress = s.kindleSMTP.From()
	}
	if sender != nil {
		status.ActiveAddress = sender.From()
	}
	httpapi.WriteJSON(w, http.StatusOK, status)
}

func (s *Service) handleSaveSMTP(w http.ResponseWriter, r *http.Request) {
	var form kindle.SMTPForm
	if !s.decodeSMTPChange(w, r, &form) {
		return
	}
	err := s.kindleSMTPSettings.Save(r.Context(), form)
	var invalid kindle.SMTPInputError
	switch {
	case errors.Is(err, kindle.ErrSMTPUnavailable):
		httpapi.WriteError(w, http.StatusServiceUnavailable, err.Error())
	case errors.As(err, &invalid):
		httpapi.WriteError(w, http.StatusBadRequest, invalid.Error())
	case err != nil:
		s.writeErr(w, "save SMTP settings failed", err)
	default:
		s.handleSMTPStatus(w, r)
	}
}

func (s *Service) handleSMTPPreference(w http.ResponseWriter, r *http.Request) {
	var form struct {
		PreferSMTP *bool `json:"preferSMTP"`
	}
	if !s.decodeSMTPChange(w, r, &form) {
		return
	}
	if form.PreferSMTP == nil {
		httpapi.WriteError(w, http.StatusBadRequest, "Choose SMTP or Gmail OAuth")
		return
	}
	if err := s.kindleSMTPSettings.PreferSMTP(r.Context(), *form.PreferSMTP); err != nil {
		s.writeErr(w, "save Kindle delivery preference failed", err)
		return
	}
	s.handleSMTPStatus(w, r)
}

func (s *Service) handleRemoveSMTP(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.ValidateCSRF(r); err != nil {
		httpapi.WriteError(w, err.Status, err.Message)
		return
	}
	if err := s.kindleSMTPSettings.Remove(r.Context()); err != nil {
		s.writeErr(w, "remove SMTP settings failed", err)
		return
	}
	s.handleSMTPStatus(w, r)
}

func (s *Service) decodeSMTPChange(w http.ResponseWriter, r *http.Request, form any) bool {
	if err := s.auth.ValidateCSRF(r); err != nil {
		httpapi.WriteError(w, err.Status, err.Message)
		return false
	}
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
		httpapi.WriteError(w, http.StatusUnsupportedMediaType, "Expected a JSON request")
		return false
	}
	if err := httpapi.DecodeJSON(r, form, 4096, false); err != nil {
		httpapi.WriteHTTPError(w, err)
		return false
	}
	return true
}
