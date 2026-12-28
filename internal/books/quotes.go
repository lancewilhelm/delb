package books

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
)

// MaxQuoteLength is the longest saved quote, in UTF-16 code units, that Delb stores.
const MaxQuoteLength = 10000

// MaxQuoteLocationLength is the longest quote location, in UTF-16 code units.
const MaxQuoteLocationLength = 100

// MaxQuoteAnchorLength is the longest place of a highlight, in UTF-16 code units.
const MaxQuoteAnchorLength = 2000

var highlightColors = []string{"yellow", "green", "blue", "pink"}

// QuoteDTO is one passage that a reader saved from a book. A passage that was
// highlighted in the reader also has an anchor, which is the place of its
// first and last character in the book file, and a color.
type QuoteDTO struct {
	ID        string   `json:"id"`
	Text      string   `json:"text"`
	Location  string   `json:"location"`
	Anchor    string   `json:"anchor"`
	Color     string   `json:"color"`
	Note      string   `json:"note"`
	Progress  *float64 `json:"progress"`
	CreatedAt string   `json:"createdAt"`
	UpdatedAt string   `json:"updatedAt"`
}

type quoteInput struct {
	text     string
	location string
	anchor   string
	color    *string
	note     *string
	progress *float64
}

var (
	errInvalidQuote         = httpapi.NewError(http.StatusBadRequest, "A quote must be text of 1 to 10,000 characters.")
	errInvalidQuoteLocation = httpapi.NewError(http.StatusBadRequest, "A quote location can be at most 100 characters.")
	errInvalidQuoteNote     = httpapi.NewError(http.StatusBadRequest, "A note on a quote can be at most 10,000 characters.")
	errInvalidHighlight     = httpapi.NewError(http.StatusBadRequest, "The highlight has an invalid place or color.")
	errQuoteNotFound        = httpapi.NewError(http.StatusNotFound, "Quote not found")
)

func parseQuoteInput(r *http.Request) (quoteInput, error) {
	var body struct {
		Text     *string  `json:"text"`
		Location string   `json:"location"`
		Anchor   string   `json:"anchor"`
		Color    *string  `json:"color"`
		Note     *string  `json:"note"`
		Progress *float64 `json:"progress"`
	}
	if err := httpapi.DecodeJSON(r, &body, httpapi.DefaultMaxBodyBytes, true); err != nil || body.Text == nil {
		return quoteInput{}, errInvalidQuote
	}
	in := quoteInput{
		text: strings.TrimSpace(*body.Text), location: strings.TrimSpace(body.Location),
		anchor: body.Anchor, color: body.Color, note: body.Note, progress: body.Progress,
	}
	if in.text == "" || utf16Len(in.text) > MaxQuoteLength {
		return quoteInput{}, errInvalidQuote
	}
	if utf16Len(in.location) > MaxQuoteLocationLength {
		return quoteInput{}, errInvalidQuoteLocation
	}
	if in.note != nil {
		note := strings.TrimSpace(*in.note)
		if utf16Len(note) > MaxQuoteLength {
			return quoteInput{}, errInvalidQuoteNote
		}
		in.note = &note
	}
	if utf16Len(in.anchor) > MaxQuoteAnchorLength ||
		(in.color != nil && *in.color != "" && !slices.Contains(highlightColors, *in.color)) ||
		!validProgress(in.progress) {
		return quoteInput{}, errInvalidHighlight
	}
	return in, nil
}

func validProgress(progress *float64) bool {
	return progress == nil || (*progress >= 0 && *progress <= 100)
}

const quoteColumns = `id, text, location, anchor, color, note, progress, created_at, updated_at`

func scanQuote(row rowScanner) (QuoteDTO, error) {
	var q QuoteDTO
	var c, u int64
	err := row.Scan(&q.ID, &q.Text, &q.Location, &q.Anchor, &q.Color, &q.Note, &q.Progress, &c, &u)
	q.CreatedAt = formatUnixSecISO(c)
	q.UpdatedAt = formatUnixSecISO(u)
	return q, err
}

// listQuotes returns highlights in reading order, then quotes that were typed in.
func listQuotes(ctx context.Context, db *sql.DB, userID, bookID string) ([]QuoteDTO, error) {
	return queryList(ctx, db, `
		SELECT `+quoteColumns+`
		FROM book_quotes WHERE user_id = ? AND book_id = ?
		ORDER BY progress IS NULL, progress ASC, created_at ASC, id ASC
	`, []any{userID, bookID}, scanQuote)
}

// quotedBookDTO is one book with the passages that the reader saved from it.
type quotedBookDTO struct {
	ID             string     `json:"id"`
	Title          string     `json:"title"`
	Authors        []string   `json:"authors"`
	CoverImagePath *string    `json:"coverImagePath"`
	UpdatedAt      string     `json:"updatedAt"`
	Quotes         []QuoteDTO `json:"quotes"`
}

// listQuotedBooks returns every passage that the reader saved from a visible
// book. The book with the newest passage comes first, and the passages of a
// book are in the order of listQuotes.
func listQuotedBooks(ctx context.Context, db *sql.DB, userID string) ([]quotedBookDTO, error) {
	quotes := map[string][]QuoteDTO{}
	if err := queryEach(ctx, db, `
		SELECT book_id, `+quoteColumns+`
		FROM book_quotes WHERE user_id = ?
		ORDER BY progress IS NULL, progress ASC, created_at ASC, id ASC
	`, []any{userID}, func(row rowScanner) error {
		var bookID string
		quote, err := scanQuote(prefixedRow{row, &bookID})
		quotes[bookID] = append(quotes[bookID], quote)
		return err
	}); err != nil {
		return nil, err
	}
	return queryList(ctx, db, `
		SELECT b.id, b.title, b.cover_image_path, b.updated_at,
			(SELECT group_concat(name, char(31)) FROM (
				SELECT a.name FROM book_authors ba JOIN authors a ON a.id = ba.author_id
				WHERE ba.book_id = b.id
				ORDER BY ba.position IS NULL, ba.position, a.sort_name
			))
		FROM books b
		JOIN (
			SELECT book_id, MAX(created_at) AS newest FROM book_quotes WHERE user_id = ? GROUP BY book_id
		) saved ON saved.book_id = b.id
		WHERE `+library.VisibleBookFilter("b")+`
		ORDER BY saved.newest DESC, b.id ASC
	`, []any{userID, userID}, func(row rowScanner) (quotedBookDTO, error) {
		book := quotedBookDTO{Authors: []string{}}
		var updatedAt int64
		var authors sql.NullString
		err := row.Scan(&book.ID, &book.Title, &book.CoverImagePath, &updatedAt, &authors)
		if authors.String != "" {
			book.Authors = strings.Split(authors.String, authorSeparator)
		}
		book.UpdatedAt = formatUnixSecISO(updatedAt)
		// A passage saved between the two queries has no text here yet.
		book.Quotes = append([]QuoteDTO{}, quotes[book.ID]...)
		return book, err
	})
}

// prefixedRow scans the first column of a row into first and the rest as usual.
type prefixedRow struct {
	row   rowScanner
	first any
}

func (p prefixedRow) Scan(dest ...any) error {
	return p.row.Scan(append([]any{p.first}, dest...)...)
}

func createQuote(ctx context.Context, db *sql.DB, userID, bookID string, in quoteInput) (QuoteDTO, error) {
	now := time.Now().UTC().Unix()
	return scanQuote(db.QueryRowContext(ctx, `
		INSERT INTO book_quotes (id, user_id, book_id, text, location, anchor, color, note, progress, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, COALESCE(?, ''), COALESCE(?, ''), ?, ?, ?)
		RETURNING `+quoteColumns,
		uuid.NewString(), userID, bookID, in.text, in.location, in.anchor, in.color, in.note, in.progress, now, now))
}

// updateQuote keeps the words of a highlight, because the reader draws it only
// where the book still has them. It keeps the color and the note when the
// request leaves them out.
func updateQuote(ctx context.Context, db *sql.DB, userID, bookID, quoteID string, in quoteInput) (QuoteDTO, error) {
	quote, err := scanQuote(db.QueryRowContext(ctx, `
		UPDATE book_quotes SET
			text = CASE WHEN anchor = '' THEN ? ELSE text END,
			location = ?, color = COALESCE(?, color), note = COALESCE(?, note), updated_at = ?
		WHERE id = ? AND user_id = ? AND book_id = ?
		RETURNING `+quoteColumns,
		in.text, in.location, in.color, in.note, time.Now().UTC().Unix(), quoteID, userID, bookID))
	if errors.Is(err, sql.ErrNoRows) {
		return QuoteDTO{}, errQuoteNotFound
	}
	return quote, err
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

// GET /api/quotes
func (s *Service) handleListQuotedBooks(w http.ResponseWriter, r *http.Request) {
	books, err := listQuotedBooks(r.Context(), s.db, httpapi.SessionFromContext(r.Context()).User.ID)
	if err != nil {
		s.writeErr(w, "GET /api/quotes query failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": books})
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
