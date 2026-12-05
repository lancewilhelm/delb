package books

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

// MaxQuoteLength is the longest saved quote, in UTF-16 code units, that Delb stores.
const MaxQuoteLength = 10000

// MaxQuoteLocationLength is the longest quote location, in UTF-16 code units.
const MaxQuoteLocationLength = 100

// QuoteDTO is one passage that a reader saved from a book.
type QuoteDTO struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Location  string `json:"location"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// quoteInput is a quote's text and location, already trimmed and within limits.
type quoteInput struct {
	text     string
	location string
}

var (
	errInvalidQuote         = httpapi.NewError(http.StatusBadRequest, "A quote must be text of 1 to 10,000 characters.")
	errInvalidQuoteLocation = httpapi.NewError(http.StatusBadRequest, "A quote location can be at most 100 characters.")
	errQuoteNotFound        = httpapi.NewError(http.StatusNotFound, "Quote not found")
)

func parseQuoteInput(r *http.Request) (quoteInput, error) {
	var body struct {
		Text     *string `json:"text"`
		Location string  `json:"location"`
	}
	if err := httpapi.DecodeJSON(r, &body, httpapi.DefaultMaxBodyBytes, true); err != nil || body.Text == nil {
		return quoteInput{}, errInvalidQuote
	}
	in := quoteInput{text: strings.TrimSpace(*body.Text), location: strings.TrimSpace(body.Location)}
	if in.text == "" || utf16Len(in.text) > MaxQuoteLength {
		return quoteInput{}, errInvalidQuote
	}
	if utf16Len(in.location) > MaxQuoteLocationLength {
		return quoteInput{}, errInvalidQuoteLocation
	}
	return in, nil
}

func listQuotes(ctx context.Context, db *sql.DB, userID, bookID string) ([]QuoteDTO, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, text, location, created_at, updated_at
		FROM book_quotes WHERE user_id = ? AND book_id = ?
		ORDER BY created_at ASC, id ASC
	`, userID, bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]QuoteDTO, 0)
	for rows.Next() {
		var q QuoteDTO
		var c, u int64
		if err := rows.Scan(&q.ID, &q.Text, &q.Location, &c, &u); err != nil {
			return nil, err
		}
		q.CreatedAt = formatUnixSecISO(c)
		q.UpdatedAt = formatUnixSecISO(u)
		out = append(out, q)
	}
	return out, rows.Err()
}

func createQuote(ctx context.Context, db *sql.DB, userID, bookID string, in quoteInput) (QuoteDTO, error) {
	now := time.Now().UTC().Unix()
	quote := QuoteDTO{ID: uuid.NewString(), Text: in.text, Location: in.location, CreatedAt: formatUnixSecISO(now), UpdatedAt: formatUnixSecISO(now)}
	_, err := db.ExecContext(ctx, `
		INSERT INTO book_quotes (id, user_id, book_id, text, location, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, quote.ID, userID, bookID, in.text, in.location, now, now)
	return quote, err
}

func updateQuote(ctx context.Context, db *sql.DB, userID, bookID, quoteID string, in quoteInput) (QuoteDTO, error) {
	now := time.Now().UTC().Unix()
	var createdAt int64
	err := db.QueryRowContext(ctx, `
		UPDATE book_quotes SET text = ?, location = ?, updated_at = ?
		WHERE id = ? AND user_id = ? AND book_id = ?
		RETURNING created_at
	`, in.text, in.location, now, quoteID, userID, bookID).Scan(&createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return QuoteDTO{}, errQuoteNotFound
	}
	if err != nil {
		return QuoteDTO{}, err
	}
	return QuoteDTO{ID: quoteID, Text: in.text, Location: in.location, CreatedAt: formatUnixSecISO(createdAt), UpdatedAt: formatUnixSecISO(now)}, nil
}

func deleteQuote(ctx context.Context, db *sql.DB, userID, bookID, quoteID string) error {
	res, err := db.ExecContext(ctx, `
		DELETE FROM book_quotes WHERE id = ? AND user_id = ? AND book_id = ?
	`, quoteID, userID, bookID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errQuoteNotFound
	}
	return nil
}

// GET /api/books/{id}/quotes
func (s *Service) handleListQuotes(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	bookID := strings.TrimSpace(r.PathValue("id"))
	if !s.requireVisibleBook(w, r, userID, bookID, "GET /api/books/{id}/quotes") {
		return
	}
	quotes, err := listQuotes(r.Context(), s.db, userID, bookID)
	if err != nil {
		s.writeErr(w, "GET /api/books/{id}/quotes query failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": quotes})
}

// POST /api/books/{id}/quotes
func (s *Service) handleCreateQuote(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	bookID := strings.TrimSpace(r.PathValue("id"))
	in, err := parseQuoteInput(r)
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	if !s.requireVisibleBook(w, r, userID, bookID, "POST /api/books/{id}/quotes") {
		return
	}
	quote, err := createQuote(r.Context(), s.db, userID, bookID, in)
	if err != nil {
		s.writeErr(w, "POST /api/books/{id}/quotes failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": quote})
}

// PUT /api/books/{id}/quotes/{quoteId}
func (s *Service) handleUpdateQuote(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	bookID := strings.TrimSpace(r.PathValue("id"))
	in, err := parseQuoteInput(r)
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	if !s.requireVisibleBook(w, r, userID, bookID, "PUT /api/books/{id}/quotes/{quoteId}") {
		return
	}
	quote, err := updateQuote(r.Context(), s.db, userID, bookID, strings.TrimSpace(r.PathValue("quoteId")), in)
	if err != nil {
		s.writeErr(w, "PUT /api/books/{id}/quotes/{quoteId} failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": quote})
}

// DELETE /api/books/{id}/quotes/{quoteId}
func (s *Service) handleDeleteQuote(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	bookID := strings.TrimSpace(r.PathValue("id"))
	if !s.requireVisibleBook(w, r, userID, bookID, "DELETE /api/books/{id}/quotes/{quoteId}") {
		return
	}
	if err := deleteQuote(r.Context(), s.db, userID, bookID, strings.TrimSpace(r.PathValue("quoteId"))); err != nil {
		s.writeErr(w, "DELETE /api/books/{id}/quotes/{quoteId} failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
}
