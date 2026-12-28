package books

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/lancewilhelm/delb/internal/httpapi"
)

const (
	maxSavedFilters        = 50
	maxSavedFilterName     = 80
	maxSavedFilterQueryLen = 8000
)

// savedFilterKeys are the parameters of GET /api/books that a saved filter can
// hold. The Shelf, sort order, and paging belong to the page instead.
var savedFilterKeys = []string{
	"title", "status", "files", "lengths", "genres", "tags", "authors", "series",
	"physical", "audiobook", "addedStart", "addedEnd", "finishedStart", "finishedEnd",
}

// savedFilter belongs to one reader. Query holds the filters in the form that
// GET /api/books takes.
type savedFilter struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Query string `json:"query"`
}

// GET /api/saved-filters
func (s *Service) handleListSavedFilters(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	filters, err := queryList(r.Context(), s.db, `
		SELECT id, name, query FROM saved_book_filters WHERE user_id = ? ORDER BY created_at, name
	`, []any{userID}, func(rows rowScanner) (savedFilter, error) {
		var f savedFilter
		err := rows.Scan(&f.ID, &f.Name, &f.Query)
		return f, err
	})
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/saved-filters failed", "Failed to load saved filters", err)
		return
	}
	if filters == nil {
		filters = []savedFilter{}
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{"filters": filters}})
}

func validateSavedFilter(name, query string) error {
	if name == "" || utf8.RuneCountInString(name) > maxSavedFilterName {
		return httpapi.NewError(http.StatusBadRequest, "Enter a name of up to 80 characters")
	}
	values, err := url.ParseQuery(query)
	if err != nil || len(values) == 0 || len(query) > maxSavedFilterQueryLen {
		return httpapi.NewError(http.StatusBadRequest, "Choose at least one filter to save")
	}
	for key := range values {
		if !slices.Contains(savedFilterKeys, key) {
			return httpapi.NewError(http.StatusBadRequest, "Unknown filter: "+key)
		}
	}
	_, err = parseBookFilters(values)
	return err
}

// POST /api/saved-filters saves filters under a name. A name that the reader
// already uses gets the new filters.
func (s *Service) handleSaveFilter(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	var body struct {
		Name  string `json:"name"`
		Query string `json:"query"`
	}
	if err := httpapi.DecodeJSON(r, &body, httpapi.DefaultMaxBodyBytes, true); err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, "Invalid request")
		return
	}
	body.Name = normalizeSpaces(body.Name)
	saved, err := s.saveFilter(r.Context(), userID, body.Name, body.Query)
	if err != nil {
		s.writeErrWithFallback(w, "POST /api/saved-filters failed", "Failed to save the filters", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{"filter": saved}})
}

func (s *Service) saveFilter(ctx context.Context, userID, name, query string) (savedFilter, error) {
	saved := savedFilter{Name: name, Query: query}
	if err := validateSavedFilter(name, query); err != nil {
		return saved, err
	}
	// One statement checks the limit, so concurrent requests cannot pass it.
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO saved_book_filters (id, user_id, name, query, created_at)
		SELECT ?, ?, ?, ?, ?
		WHERE (SELECT count(*) FROM saved_book_filters WHERE user_id = ? AND name <> ?) < ?
		ON CONFLICT(user_id, name) DO UPDATE SET query = excluded.query
		RETURNING id
	`, uuid.NewString(), userID, name, query, time.Now().Unix(), userID, name, maxSavedFilters).Scan(&saved.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return saved, httpapi.NewError(http.StatusConflict, "You can save up to 50 filters. Delete one first.")
	}
	return saved, err
}

// DELETE /api/saved-filters/{id}
func (s *Service) handleDeleteSavedFilter(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	result, err := s.db.ExecContext(r.Context(), `
		DELETE FROM saved_book_filters WHERE id = ? AND user_id = ?
	`, r.PathValue("id"), userID)
	if err != nil {
		s.writeErrWithFallback(w, "DELETE /api/saved-filters/{id} failed", "Failed to delete the saved filter", err)
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		httpapi.WriteError(w, http.StatusNotFound, "Saved filter not found")
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
}

// moveSavedFilters points every reader's saved filters at the destination of a
// catalog merge. IDs are UUIDs, so they cannot match other text in a query.
func moveSavedFilters(ctx context.Context, tx *sql.Tx, sourceID, targetID string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE saved_book_filters SET query = replace(query, ?, ?) WHERE instr(query, ?) > 0
	`, sourceID, targetID, sourceID)
	return err
}
