package books

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lancewilhelm/delb/internal/db/sqlutil"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
)

// maxShareLinkMinutes caps how long a temporary link stays live.
const maxShareLinkMinutes = 24 * 60

// sharedLinkGoneMessage is the one answer for an unknown, expired, revoked, or
// otherwise dead token, so a response never tells which of those it was.
const sharedLinkGoneMessage = "This link has expired or is no longer available"

// liveShareLinkFilter is an SQL predicate for a book_share_links row aliased
// l. It takes one argument: the current time in Unix seconds. A link is live
// until it expires or is revoked, and only while its creator can still see the
// book, so a link never grants more than its creator can see.
const liveShareLinkFilter = `l.revoked_at IS NULL AND l.expires_at > ?
	AND EXISTS (SELECT 1 FROM visible_books vb WHERE vb.user_id = l.created_by_user_id AND vb.book_id = l.book_id)`

func (s *Service) registerShareLinkRoutes(mux *http.ServeMux, reqSess func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/books/{id}/share-links", reqSess(s.handleCreateShareLink))
	mux.HandleFunc("GET /api/books/{id}/share-links", reqSess(s.handleListShareLinks))
	mux.HandleFunc("DELETE /api/books/{id}/share-links/{linkId}", reqSess(s.handleRevokeShareLink))

	// Public: the token is the only credential, and these routes only read.
	mux.HandleFunc("GET /api/shared/{token}", sharedResponse(s.handleSharedBook))
	mux.HandleFunc("GET /api/shared/{token}/cover", sharedResponse(s.handleSharedCover))
	mux.HandleFunc("GET /api/shared/{token}/download", sharedResponse(s.handleSharedDownload))
}

// sharedResponse keeps shared responses out of caches and keeps the token out
// of Referer headers.
func sharedResponse(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next(w, r)
	}
}

func hashShareToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// sharedBook is what a live token grants: one book, until expiresAt.
type sharedBook struct {
	ID             string
	Title          string
	CoverImagePath sql.NullString
	ExpiresAt      int64
}

// resolveShareToken is the single gate for every public shared endpoint. It
// returns a 404 error for any token that is not live.
func (s *Service) resolveShareToken(ctx context.Context, token string) (sharedBook, error) {
	var b sharedBook
	err := s.db.QueryRowContext(ctx, `
		SELECT b.id, b.title, b.cover_image_path, l.expires_at
		FROM book_share_links l
		INNER JOIN books b ON b.id = l.book_id
		WHERE l.token_hash = ? AND `+liveShareLinkFilter+`
		LIMIT 1
	`, hashShareToken(token), time.Now().Unix()).Scan(&b.ID, &b.Title, &b.CoverImagePath, &b.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return b, httpapi.NewError(http.StatusNotFound, sharedLinkGoneMessage)
	}
	return b, err
}

// POST /api/books/{id}/share-links
func (s *Service) handleCreateShareLink(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	bookID := r.PathValue("id")
	if err := library.AssertBookVisible(ctx, s.db, userID, bookID); err != nil {
		s.writeErr(w, "POST /api/books/{id}/share-links visibility failed", err)
		return
	}
	var body struct {
		ExpiresInMinutes int `json:"expiresInMinutes"`
	}
	if err := httpapi.DecodeJSON(r, &body, 0, false); err != nil {
		s.writeErr(w, "POST /api/books/{id}/share-links decode failed", err)
		return
	}
	if body.ExpiresInMinutes < 1 || body.ExpiresInMinutes > maxShareLinkMinutes {
		httpapi.WriteError(w, http.StatusBadRequest, "Choose an expiry between 1 minute and 24 hours")
		return
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		s.writeErr(w, "POST /api/books/{id}/share-links token failed", err)
		return
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	id := uuid.NewString()
	now := time.Now().Unix()
	expiresAt := now + int64(body.ExpiresInMinutes)*60
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO book_share_links (id, token_hash, book_id, created_by_user_id, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, id, hashShareToken(token), bookID, userID, now, expiresAt); err != nil {
		s.writeErr(w, "POST /api/books/{id}/share-links insert failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"id":        id,
			"url":       "/s/" + token,
			"createdAt": formatUnixSecISO(now),
			"expiresAt": formatUnixSecISO(expiresAt),
		},
	})
}

type shareLinkJSON struct {
	ID            string `json:"id"`
	CreatedAt     string `json:"createdAt"`
	ExpiresAt     string `json:"expiresAt"`
	CreatedByName string `json:"createdByName"`
	CreatedByYou  bool   `json:"createdByYou"`
}

// GET /api/books/{id}/share-links lists the live links on a book: the
// caller's own, or every link for an administrator.
func (s *Service) handleListShareLinks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	bookID := r.PathValue("id")
	if err := library.AssertBookVisible(ctx, s.db, userID, bookID); err != nil {
		s.writeErr(w, "GET /api/books/{id}/share-links visibility failed", err)
		return
	}
	role, err := library.UserRole(ctx, s.db, userID)
	if err != nil {
		s.writeErr(w, "GET /api/books/{id}/share-links role failed", err)
		return
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.id, l.created_at, l.expires_at, u.name, l.created_by_user_id = ?
		FROM book_share_links l
		INNER JOIN users u ON u.id = l.created_by_user_id
		WHERE l.book_id = ? AND (? OR l.created_by_user_id = ?) AND `+liveShareLinkFilter+`
		ORDER BY l.expires_at ASC
	`, userID, bookID, library.IsAdminRole(role), userID, time.Now().Unix())
	if err != nil {
		s.writeErr(w, "GET /api/books/{id}/share-links query failed", err)
		return
	}
	defer func() { _ = rows.Close() }()
	links := make([]shareLinkJSON, 0)
	for rows.Next() {
		var l shareLinkJSON
		var createdAt, expiresAt int64
		if err := rows.Scan(&l.ID, &createdAt, &expiresAt, &l.CreatedByName, &l.CreatedByYou); err != nil {
			s.writeErr(w, "GET /api/books/{id}/share-links scan failed", err)
			return
		}
		l.CreatedAt = formatUnixSecISO(createdAt)
		l.ExpiresAt = formatUnixSecISO(expiresAt)
		links = append(links, l)
	}
	if err := rows.Err(); err != nil {
		s.writeErr(w, "GET /api/books/{id}/share-links rows failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    map[string]any{"links": links},
	})
}

// DELETE /api/books/{id}/share-links/{linkId} revokes a link. The creator or an
// administrator may revoke it, and revoking it again changes nothing.
func (s *Service) handleRevokeShareLink(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	bookID, linkID := r.PathValue("id"), r.PathValue("linkId")
	if err := library.AssertBookVisible(ctx, s.db, userID, bookID); err != nil {
		s.writeErr(w, "DELETE /api/books/{id}/share-links visibility failed", err)
		return
	}
	var creatorID string
	err := s.db.QueryRowContext(ctx, `
		SELECT created_by_user_id FROM book_share_links WHERE id = ? AND book_id = ?
	`, linkID, bookID).Scan(&creatorID)
	if errors.Is(err, sql.ErrNoRows) {
		httpapi.WriteError(w, http.StatusNotFound, "Link not found")
		return
	}
	if err != nil {
		s.writeErr(w, "DELETE /api/books/{id}/share-links query failed", err)
		return
	}
	if creatorID != userID {
		if err := library.RequireAdmin(ctx, s.db, userID); err != nil {
			s.writeErr(w, "DELETE /api/books/{id}/share-links role failed", err)
			return
		}
	}
	if _, err := s.db.ExecContext(ctx, `
		UPDATE book_share_links SET revoked_at = COALESCE(revoked_at, ?) WHERE id = ?
	`, time.Now().Unix(), linkID); err != nil {
		s.writeErr(w, "DELETE /api/books/{id}/share-links update failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
}

type sharedBookJSON struct {
	Title       string           `json:"title"`
	Description *string          `json:"description"`
	Published   *string          `json:"published"`
	Language    *string          `json:"language"`
	Pages       *int64           `json:"pages"`
	HasCover    bool             `json:"hasCover"`
	Authors     []sharedNameJSON `json:"authors"`
	Publisher   *sharedNameJSON  `json:"publisher"`
	Series      *sharedSeries    `json:"series"`
}

type sharedNameJSON struct {
	Name string `json:"name"`
}

type sharedSeries struct {
	Name  string   `json:"name"`
	Index *float64 `json:"index"`
}

type sharedFileJSON struct {
	ID           string `json:"id"`
	Format       string `json:"format"`
	SizeBytes    *int64 `json:"sizeBytes,omitempty"`
	DownloadName string `json:"downloadName"`
}

// GET /api/shared/{token} returns the catalog facts of the shared book. It
// leaves out every account's reading data and every internal ID except file
// IDs, which the download link needs.
func (s *Service) handleSharedBook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	shared, err := s.resolveShareToken(ctx, r.PathValue("token"))
	if err != nil {
		s.writeErr(w, "GET /api/shared/{token} resolve failed", err)
		return
	}
	book, err := scanBookRow(s.db.QueryRowContext(ctx, `SELECT `+bookSelectColumns+` FROM books b WHERE b.id = ?`, shared.ID))
	if err != nil {
		s.writeErr(w, "GET /api/shared/{token} book failed", err)
		return
	}
	out := sharedBookJSON{
		Title:       book.Title,
		Description: sqlutil.NullStringPtr(book.Description),
		Published:   sqlutil.NullStringPtr(book.Published),
		Language:    sqlutil.NullStringPtr(book.Language),
		Pages:       sqlutil.NullInt64Ptr(book.Pages),
		HasCover:    strings.TrimSpace(book.CoverImagePath.String) != "",
		Authors:     make([]sharedNameJSON, 0),
	}
	var publisher, series sql.NullString
	if err := s.db.QueryRowContext(ctx, `
		SELECT (SELECT name FROM publishers WHERE id = ?), (SELECT name FROM series WHERE id = ?)
	`, book.PublisherID, book.SeriesID).Scan(&publisher, &series); err != nil {
		s.writeErr(w, "GET /api/shared/{token} publisher failed", err)
		return
	}
	if publisher.Valid {
		out.Publisher = &sharedNameJSON{Name: publisher.String}
	}
	if series.Valid {
		out.Series = &sharedSeries{Name: series.String, Index: sqlutil.NullFloat64Ptr(book.SeriesIndex)}
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.name FROM book_authors ba
		INNER JOIN authors a ON a.id = ba.author_id
		WHERE ba.book_id = ?
		ORDER BY ba.position ASC, a.name ASC
	`, shared.ID)
	if err != nil {
		s.writeErr(w, "GET /api/shared/{token} authors failed", err)
		return
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var a sharedNameJSON
		if err := rows.Scan(&a.Name); err != nil {
			s.writeErr(w, "GET /api/shared/{token} author scan failed", err)
			return
		}
		out.Authors = append(out.Authors, a)
	}
	if err := rows.Err(); err != nil {
		s.writeErr(w, "GET /api/shared/{token} authors failed", err)
		return
	}
	files, err := s.listBookFilesWithSizes(ctx, shared.ID, book.Title)
	if err != nil {
		s.writeErr(w, "GET /api/shared/{token} files failed", err)
		return
	}
	filesOut := make([]sharedFileJSON, 0, len(files))
	for _, f := range files {
		if isSupportedBookFormat(f.Format) {
			filesOut = append(filesOut, sharedFileJSON{ID: f.ID, Format: f.Format, SizeBytes: f.SizeBytes, DownloadName: f.DownloadName})
		}
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"book":      out,
			"files":     filesOut,
			"expiresAt": formatUnixSecISO(shared.ExpiresAt),
		},
	})
}

// GET /api/shared/{token}/cover
func (s *Service) handleSharedCover(w http.ResponseWriter, r *http.Request) {
	shared, err := s.resolveShareToken(r.Context(), r.PathValue("token"))
	if err != nil {
		s.writeErr(w, "GET /api/shared/{token}/cover resolve failed", err)
		return
	}
	variant, ok := coverVariant(r)
	if !ok {
		httpapi.WriteError(w, http.StatusBadRequest, "Invalid variant")
		return
	}
	if strings.TrimSpace(shared.CoverImagePath.String) == "" {
		httpapi.WriteError(w, http.StatusNotFound, "Not found")
		return
	}
	s.serveBookCover(w, r, shared.ID, shared.CoverImagePath.String, variant, "private, no-store")
}

// GET /api/shared/{token}/download
func (s *Service) handleSharedDownload(w http.ResponseWriter, r *http.Request) {
	shared, err := s.resolveShareToken(r.Context(), r.PathValue("token"))
	if err != nil {
		s.writeErr(w, "GET /api/shared/{token}/download resolve failed", err)
		return
	}
	s.serveBookFile(w, r, shared.ID, shared.Title)
}
