package books

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
)

type bulkListChange struct {
	Mode    string   `json:"mode"`
	Add     []string `json:"add"`
	Remove  []string `json:"remove"`
	Replace []string `json:"replace"`
}

type bulkValueChange struct {
	Mode  string `json:"mode"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

type bulkMetadataRequest struct {
	bulkBookSelection
	Tags             bulkListChange  `json:"tags"`
	Genres           bulkListChange  `json:"genres"`
	Authors          bulkListChange  `json:"authors"`
	Series           bulkValueChange `json:"series"`
	Publisher        bulkValueChange `json:"publisher"`
	Language         bulkValueChange `json:"language"`
	SyncFileMetadata *bool           `json:"syncEpubMetadata"`
}

type bulkMetadataResult struct {
	Updated                  int `json:"updated"`
	Skipped                  int `json:"skipped"`
	SyncQueued               int `json:"syncQueued"`
	PreservedLastAuthorCount int `json:"preservedLastAuthorCount"`
}

func (b *bulkMetadataRequest) validate() error {
	if err := b.bulkBookSelection.validate(); err != nil {
		return err
	}
	bad := func(message string) error { return httpapi.NewError(http.StatusBadRequest, message) }
	active := false
	for _, field := range []struct {
		name   string
		change *bulkListChange
	}{
		{"tags", &b.Tags}, {"genres", &b.Genres}, {"authors", &b.Authors},
	} {
		change := field.change
		switch change.Mode {
		case "", "keep":
			change.Mode = "keep"
		case "add_remove":
			change.Add, change.Remove = uniqByLower(change.Add), uniqByLower(change.Remove)
			if len(change.Add)+len(change.Remove) == 0 {
				change.Mode = "keep"
				continue
			}
			active = true
		case "replace":
			change.Replace = uniqByLower(change.Replace)
			if field.name == "authors" && len(change.Replace) == 0 {
				return bad("Enter at least one replacement author")
			}
			active = true
		default:
			return bad("Invalid mode for " + field.name)
		}
	}

	for _, field := range []struct {
		name   string
		change *bulkValueChange
		value  *string
	}{
		{"series", &b.Series, &b.Series.Name},
		{"publisher", &b.Publisher, &b.Publisher.Name},
		{"language", &b.Language, &b.Language.Value},
	} {
		switch field.change.Mode {
		case "", "keep":
			field.change.Mode = "keep"
		case "clear":
			active = true
		case "set":
			*field.value = strings.TrimSpace(*field.value)
			if *field.value == "" {
				return bad("Enter a value for " + field.name)
			}
			active = true
		default:
			return bad("Invalid mode for " + field.name)
		}
	}
	if !active {
		return bad("Choose at least one metadata change")
	}
	return nil
}

func (s *Service) handleBulkMetadata(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.ValidateCSRF(r); err != nil {
		httpapi.WriteError(w, err.Status, err.Message)
		return
	}
	var body bulkMetadataRequest
	if err := httpapi.DecodeJSON(r, &body, httpapi.DefaultMaxBodyBytes, false); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	if err := body.validate(); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}

	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	result, updatedIDs, err := s.applyBulkMetadata(ctx, userID, body)
	if err != nil {
		s.writeErr(w, "bulk metadata update failed", err)
		return
	}
	if body.SyncFileMetadata == nil || *body.SyncFileMetadata {
		for _, id := range updatedIDs {
			_, queued, err := s.EnqueueMetadataSync(ctx, id, userID)
			if err != nil {
				s.logger.WarnContext(ctx, "bulk metadata sync enqueue failed", "bookId", id, "error", err)
			} else if queued {
				result.SyncQueued++
			}
		}
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": result})
}

type catalogOrphan struct {
	kind entityKind
	id   string
}

// linkedEntityIDs lists every catalog entity that a book uses: its linked
// authors, tags, and genres, and its publisher and series.
func linkedEntityIDs(ctx context.Context, q library.Queryable, bookID string) ([]catalogOrphan, error) {
	var publisherID, seriesID sql.NullString
	if err := q.QueryRowContext(ctx, `SELECT publisher_id, series_id FROM books WHERE id = ?`, bookID).Scan(&publisherID, &seriesID); err != nil {
		return nil, err
	}
	var out []catalogOrphan
	for _, kind := range linkedKinds {
		cfg := entityConfigs[kind]
		ids, err := queryStringColumn(ctx, q, `SELECT `+cfg.column+` FROM `+cfg.link+` WHERE book_id = ?`, bookID)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			out = append(out, catalogOrphan{kind, id})
		}
	}
	if publisherID.Valid {
		out = append(out, catalogOrphan{entityPublishers, publisherID.String})
	}
	if seriesID.Valid {
		out = append(out, catalogOrphan{entitySeries, seriesID.String})
	}
	return out, nil
}

func (s *Service) applyBulkMetadata(ctx context.Context, userID string, body bulkMetadataRequest) (bulkMetadataResult, []string, error) {
	var result bulkMetadataResult
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return result, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := library.RequireCatalogEditor(ctx, tx, userID); err != nil {
		return result, nil, err
	}

	changes := map[entityKind]bulkListChange{
		entityAuthors: body.Authors, entityGenres: body.Genres, entityTags: body.Tags,
	}
	var updatedIDs []string
	now := time.Now().UTC().Unix()
	for _, bookID := range body.BookIDs {
		// Check visibility before applying changes to this book. Changing its
		// tags can also change its visibility to the requesting editor.
		var publisher, series, language sql.NullString
		var seriesIndex sql.NullFloat64
		err := tx.QueryRowContext(ctx, `
			SELECT b.publisher_id, b.series_id, b.language, b.series_index
			FROM books b
			JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
			WHERE b.id = ?
		`, userID, bookID).Scan(&publisher, &series, &language, &seriesIndex)
		if errors.Is(err, sql.ErrNoRows) {
			result.Skipped++
			continue
		}
		if err != nil {
			return result, nil, err
		}

		updated, err := updateBulkValues(ctx, tx, bookID, body, publisher, series, language, seriesIndex.Valid)
		if err != nil {
			return result, nil, err
		}
		for _, kind := range linkedKinds {
			change := changes[kind]
			if change.Mode == "keep" {
				continue
			}
			changed, preserved, err := updateBulkLinks(ctx, tx, bookID, kind, change)
			if err != nil {
				return result, nil, err
			}
			updated = updated || changed
			if preserved {
				result.PreservedLastAuthorCount++
			}
		}
		if updated {
			if _, err := tx.ExecContext(ctx, `UPDATE books SET updated_at = ? WHERE id = ?`, now, bookID); err != nil {
				return result, nil, err
			}
			updatedIDs = append(updatedIDs, bookID)
		}
	}

	if err := tx.Commit(); err != nil {
		return result, nil, err
	}
	result.Updated = len(updatedIDs)
	return result, updatedIDs, nil
}

func updateBulkValues(
	ctx context.Context, tx *sql.Tx, bookID string, body bulkMetadataRequest,
	publisher, series, language sql.NullString, hasSeriesIndex bool,
) (bool, error) {
	var sets []string
	var args []any
	var orphans []catalogOrphan
	for _, field := range []struct {
		column  string
		change  bulkValueChange
		current sql.NullString
		kind    entityKind
	}{
		{"publisher_id", body.Publisher, publisher, entityPublishers},
		{"series_id", body.Series, series, entitySeries},
		{"language", body.Language, language, ""},
	} {
		if field.change.Mode == "keep" {
			continue
		}
		var next sql.NullString
		if field.change.Mode == "set" {
			next = sql.NullString{String: field.change.Value, Valid: true}
			if field.kind != "" {
				id, err := findOrCreateEntityByName(ctx, tx, field.kind, field.change.Name)
				if err != nil {
					return false, err
				}
				next.String = id
			}
		}
		if next != field.current {
			sets = append(sets, field.column+" = ?")
			args = append(args, next)
			if field.kind != "" && field.current.Valid {
				orphans = append(orphans, catalogOrphan{field.kind, field.current.String})
			}
		}
	}
	if body.Series.Mode == "clear" && hasSeriesIndex {
		sets = append(sets, "series_index = NULL")
	}
	if len(sets) == 0 {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE books SET `+strings.Join(sets, ", ")+` WHERE id = ?`, append(args, bookID)...); err != nil {
		return false, err
	}
	for _, orphan := range orphans {
		if err := deleteEntityIfUnreferenced(ctx, tx, orphan.kind, orphan.id); err != nil {
			return false, err
		}
	}
	return true, nil
}

type bulkLinkedName struct {
	id       string
	name     string
	position int64
}

func loadBulkLinks(ctx context.Context, tx *sql.Tx, bookID string, kind entityKind) ([]bulkLinkedName, error) {
	cfg := entityConfigs[kind]
	position, order := "0", "e.name, e.id"
	if kind == entityAuthors {
		position, order = "COALESCE(rel.position, 0)", "rel.position, e.name, e.id"
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT e.id, e.name, `+position+`
		FROM `+cfg.link+` rel JOIN `+cfg.table+` e ON e.id = rel.`+cfg.column+`
		WHERE rel.book_id = ? ORDER BY `+order, bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var current []bulkLinkedName
	for rows.Next() {
		var item bulkLinkedName
		if err := rows.Scan(&item.id, &item.name, &item.position); err != nil {
			return nil, err
		}
		current = append(current, item)
	}
	return current, rows.Err()
}

func nextBulkLinks(current []bulkLinkedName, change bulkListChange, authors bool) ([]bulkLinkedName, bool) {
	byName := make(map[string]bulkLinkedName, len(current))
	var lastPosition int64
	for _, item := range current {
		key := strings.ToLower(item.name)
		if _, exists := byName[key]; !exists {
			byName[key] = item
		}
		lastPosition = max(lastPosition, item.position)
	}
	if change.Mode == "replace" {
		next := make([]bulkLinkedName, 0, len(change.Replace))
		for i, name := range change.Replace {
			item, exists := byName[strings.ToLower(name)]
			if !exists {
				item.name = name
			}
			item.position = int64(i + 1)
			next = append(next, item)
		}
		return next, false
	}

	next := slices.Clone(current)
	for _, name := range change.Add {
		if _, exists := byName[strings.ToLower(name)]; !exists {
			lastPosition++
			next = append(next, bulkLinkedName{name: name, position: lastPosition})
		}
	}
	remove := make(map[string]bool, len(change.Remove))
	for _, name := range change.Remove {
		remove[strings.ToLower(name)] = true
	}
	last := len(next) - 1
	kept := make([]bulkLinkedName, 0, len(next))
	preserved := false
	for i, item := range next {
		if remove[strings.ToLower(item.name)] {
			if !authors || i != last || len(kept) != 0 {
				continue
			}
			preserved = true
		}
		kept = append(kept, item)
	}
	return kept, preserved
}

func updateBulkLinks(ctx context.Context, tx *sql.Tx, bookID string, kind entityKind, change bulkListChange) (bool, bool, error) {
	cfg := entityConfigs[kind]
	current, err := loadBulkLinks(ctx, tx, bookID, kind)
	if err != nil {
		return false, false, err
	}
	authors := kind == entityAuthors
	next, preserved := nextBulkLinks(current, change, authors)
	if len(next) == len(current) && authors && slices.EqualFunc(current, next, func(a, b bulkLinkedName) bool {
		return a.id == b.id
	}) {
		return false, preserved, nil
	}

	currentIDs := make(map[string]bool, len(current))
	for _, item := range current {
		currentIDs[item.id] = true
	}
	kept := make(map[string]bool, len(next))
	changed := false
	for _, item := range next {
		if item.id == "" {
			var err error
			item.id, err = findOrCreateEntityByName(ctx, tx, kind, item.name)
			if err != nil {
				return false, false, err
			}
		}
		kept[item.id] = true
		if currentIDs[item.id] {
			if authors && change.Mode == "replace" {
				if _, err := tx.ExecContext(ctx, `UPDATE book_authors SET position = ? WHERE book_id = ? AND author_id = ?`, item.position, bookID, item.id); err != nil {
					return false, false, err
				}
				changed = true
			}
			continue
		}
		if authors {
			_, err = tx.ExecContext(ctx, `INSERT INTO book_authors (book_id, author_id, position) VALUES (?, ?, ?)`, bookID, item.id, item.position)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO `+cfg.link+` (book_id, `+cfg.column+`) VALUES (?, ?)`, bookID, item.id)
		}
		if err != nil {
			return false, false, err
		}
		changed = true
	}
	for _, item := range current {
		if kept[item.id] {
			continue
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+cfg.link+` WHERE book_id = ? AND `+cfg.column+` = ?`, bookID, item.id); err != nil {
			return false, false, err
		}
		if err := deleteEntityIfUnreferenced(ctx, tx, kind, item.id); err != nil {
			return false, false, err
		}
		changed = true
	}
	return changed, preserved, nil
}
