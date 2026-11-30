package books

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"strings"

	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/kindle"
	"github.com/lancewilhelm/delb/internal/storage"
)

const (
	kindleAccepted      = "The mail server accepted the book. Sync your Kindle to check for delivery."
	kindleNotConfigured = "Send to Kindle is not set up. Connect Gmail in the full app under Settings → Connections → Kindle, or ask your Delb host to configure email delivery"
)

type kindleDelivery struct {
	FileID string `json:"fileId"`
	Email  string `json:"email"`
}

func (s *Service) handleSendToKindle(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.ValidateCSRF(r); err != nil {
		httpapi.WriteError(w, err.Status, err.Message)
		return
	}
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
		httpapi.WriteError(w, http.StatusUnsupportedMediaType, "Expected a JSON request")
		return
	}

	var input kindleDelivery
	if err := httpapi.DecodeJSON(r, &input, 4096, false); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	if err := s.sendToKindle(r.Context(), userID, r.PathValue("id"), input); err != nil {
		s.writeErr(w, "send to Kindle failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"message": kindleAccepted})
}

func (s *Service) savedKindleEmail(ctx context.Context, userID string) (string, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, "SELECT settings FROM user_settings WHERE user_id = ?", userID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var settings struct {
		KindleEmail string `json:"kindleEmail"`
	}
	if json.Unmarshal([]byte(raw), &settings) != nil || !kindle.ValidAddress(settings.KindleEmail) {
		return "", nil
	}
	return settings.KindleEmail, nil
}

func (s *Service) sendToKindle(ctx context.Context, userID, bookID string, input kindleDelivery) error {
	sender, _, err := s.kindleSender(ctx, userID)
	if err != nil {
		return err
	}
	if sender == nil {
		return httpapi.NewError(http.StatusServiceUnavailable, kindleNotConfigured)
	}
	var title, format, relativePath string
	err = s.db.QueryRowContext(ctx, `
		SELECT b.title, f.format, f.relative_path
		FROM books b
		JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
		JOIN book_files f ON f.book_id = b.id
		WHERE b.id = ? AND f.id = ?
	`, userID, bookID, input.FileID).Scan(&title, &format, &relativePath)
	if errors.Is(err, sql.ErrNoRows) {
		return httpapi.NewError(http.StatusNotFound, "Book file not found")
	}
	if err != nil {
		return err
	}
	format = strings.ToLower(strings.TrimSpace(format))
	if !kindle.SupportedFormat(format) {
		return httpapi.NewError(http.StatusBadRequest, "Send to Kindle supports EPUB and PDF files")
	}
	to := strings.TrimSpace(input.Email)
	if to == "" {
		to, err = s.savedKindleEmail(ctx, userID)
		if err != nil {
			return err
		}
	}
	if !kindle.ValidAddress(to) {
		return httpapi.NewError(http.StatusBadRequest, "Enter a valid @kindle.com email address")
	}

	if relativePath == "" {
		return httpapi.NewError(http.StatusNotFound, "Book file not found")
	}
	absolutePath, err := storage.ResolveUnderLibrary(s.libraryDir, relativePath)
	if err != nil {
		return err
	}
	file, err := os.Open(absolutePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return httpapi.NewError(http.StatusNotFound, "Book file not found")
		}
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return httpapi.NewError(http.StatusNotFound, "Book file is missing or empty")
	}
	limit := sender.MaxAttachmentBytes()
	if info.Size() > limit {
		return httpapi.NewError(http.StatusRequestEntityTooLarge, fmt.Sprintf("This book exceeds the %d MiB Kindle email limit", limit>>20))
	}

	// Keep the MIME header within the mail line limit, including encoded filenames.
	titleRunes := []rune(title)
	title = string(titleRunes[:min(len(titleRunes), 60)])
	err = sender.Send(ctx, kindle.Delivery{To: to, File: kindle.Attachment{
		Disposition: storage.BookDownloadDisposition(title, format),
		ContentType: downloadMimeByFormat[format],
		Size:        info.Size(),
		Body:        file,
	}})
	switch {
	case err == nil:
		return nil
	case errors.Is(err, kindle.ErrBusy):
		return httpapi.NewError(http.StatusTooManyRequests, "Kindle mail delivery is busy. Try again in a moment")
	case errors.Is(err, kindle.ErrGmailReconnect):
		return httpapi.NewError(http.StatusConflict, "Gmail access expired or was revoked. Reconnect Gmail in Settings → Connections → Kindle")
	case errors.Is(err, kindle.ErrGmailScope):
		return httpapi.NewError(http.StatusConflict, "Google reported access beyond sending email, so Delb revoked it and removed the connection. Connect Gmail again with only the gmail.send scope")
	case errors.Is(err, kindle.ErrGmailRejected):
		return httpapi.NewError(http.StatusBadGateway, "Gmail refused the book. Check that the Gmail address in Kindle settings is the account that you connected")
	default:
		s.logger.WarnContext(ctx, "Kindle mail delivery failed", "error", err, "bookId", bookID)
		return httpapi.NewError(http.StatusBadGateway, "Could not confirm that the mail server accepted the book. Check your Kindle library before trying again")
	}
}
