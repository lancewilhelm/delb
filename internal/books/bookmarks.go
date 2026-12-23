package books

import (
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

// BookmarkDTO is a page that a reader marked in a book.
type BookmarkDTO struct {
	ID        string  `json:"id"`
	Location  string  `json:"location"`
	Label     string  `json:"label"`
	Progress  float64 `json:"progress"`
	CreatedAt string  `json:"createdAt"`
}

const bookmarkColumns = `id, location, label, progress, created_at`

var (
	errInvalidBookmark  = httpapi.NewError(http.StatusBadRequest, "A bookmark needs a place in the book.")
	errBookmarkNotFound = httpapi.NewError(http.StatusNotFound, "Bookmark not found")
)

func scanBookmark(row rowScanner) (BookmarkDTO, error) {
	var b BookmarkDTO
	var created int64
	err := row.Scan(&b.ID, &b.Location, &b.Label, &b.Progress, &created)
	b.CreatedAt = formatUnixSecISO(created)
	return b, err
}

// GET /api/books/{id}/bookmarks
func (s *Service) handleListBookmarks(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	bookID := strings.TrimSpace(r.PathValue("id"))
	if !s.requireVisibleBook(w, r, userID, bookID, "GET /api/books/{id}/bookmarks") {
		return
	}
	bookmarks, err := queryList(r.Context(), s.db, `
		SELECT `+bookmarkColumns+` FROM book_bookmarks
		WHERE user_id = ? AND book_id = ? ORDER BY progress ASC, created_at ASC, id ASC
	`, []any{userID, bookID}, scanBookmark)
	if err != nil {
		s.writeErr(w, "GET /api/books/{id}/bookmarks query failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": bookmarks})
}

// POST /api/books/{id}/bookmarks
func (s *Service) handleCreateBookmark(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	bookID := strings.TrimSpace(r.PathValue("id"))
	var in struct {
		Location string   `json:"location"`
		Label    string   `json:"label"`
		Progress *float64 `json:"progress"`
	}
	err := httpapi.DecodeJSON(r, &in, httpapi.DefaultMaxBodyBytes, true)
	in.Label = strings.TrimSpace(in.Label)
	if err != nil || in.Location == "" || utf16Len(in.Location) > MaxQuoteAnchorLength ||
		utf16Len(in.Label) > MaxQuoteLocationLength || in.Progress == nil || !validProgress(in.Progress) {
		httpapi.WriteHTTPError(w, errInvalidBookmark)
		return
	}
	if !s.requireVisibleBook(w, r, userID, bookID, "POST /api/books/{id}/bookmarks") {
		return
	}
	bookmark, err := scanBookmark(s.db.QueryRowContext(r.Context(), `
		INSERT INTO book_bookmarks (id, user_id, book_id, location, label, progress, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING `+bookmarkColumns,
		uuid.NewString(), userID, bookID, in.Location, in.Label, *in.Progress, time.Now().UTC().Unix()))
	if err != nil {
		s.writeErr(w, "POST /api/books/{id}/bookmarks failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": bookmark})
}

// DELETE /api/books/{id}/bookmarks/{bookmarkId}
func (s *Service) handleDeleteBookmark(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	bookID := strings.TrimSpace(r.PathValue("id"))
	if !s.requireVisibleBook(w, r, userID, bookID, "DELETE /api/books/{id}/bookmarks/{bookmarkId}") {
		return
	}
	res, err := s.db.ExecContext(r.Context(),
		`DELETE FROM book_bookmarks WHERE id = ? AND user_id = ? AND book_id = ?`,
		strings.TrimSpace(r.PathValue("bookmarkId")), userID, bookID)
	if err != nil {
		s.writeErr(w, "DELETE /api/books/{id}/bookmarks/{bookmarkId} failed", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httpapi.WriteHTTPError(w, errBookmarkNotFound)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
}
