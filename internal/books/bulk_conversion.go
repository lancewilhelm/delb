package books

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
)

type BulkConversionResult struct {
	Queued                int `json:"queued"`
	SkippedAlreadyHasEPUB int `json:"skippedAlreadyHasEpub"`
	SkippedNoSource       int `json:"skippedNoSource"`
	SkippedAlreadyPending int `json:"skippedAlreadyPending"`
	SkippedNotVisible     int `json:"skippedNotVisible,omitempty"`
	Total                 int `json:"total"`
}

const hasEPUBSQL = `EXISTS (
	SELECT 1 FROM book_files WHERE book_id = b.id AND lower(format) = 'epub'
)`

const convertibleFileSQL = `FROM book_files
	WHERE book_id = b.id AND lower(trim(format)) IN ('azw3', 'mobi')`

const conversionCandidatesSQL = `
	FROM books b
	WHERE NOT ` + hasEPUBSQL + `
	AND EXISTS (SELECT 1 ` + convertibleFileSQL + `)
	AND `

type ConversionCandidate struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// InspectConversionCandidates counts visible books without an EPUB and returns a limited sample.
func InspectConversionCandidates(ctx context.Context, db *sql.DB, userID string, sampleLimit int) (int, []ConversionCandidate, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT b.id, b.title, COUNT(*) OVER ()
	`+conversionCandidatesSQL+library.VisibleBookFilter("b")+`
		ORDER BY b.title, b.id LIMIT ?
	`, userID, max(1, sampleLimit))
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = rows.Close() }()

	var count int
	var sample []ConversionCandidate
	for rows.Next() {
		var candidate ConversionCandidate
		if err := rows.Scan(&candidate.ID, &candidate.Title, &count); err != nil {
			return 0, nil, err
		}
		if sampleLimit > 0 {
			sample = append(sample, candidate)
		}
	}
	return count, sample, rows.Err()
}

func (s *Service) handleBulkConvertEPUB(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.ValidateCSRF(r); err != nil {
		httpapi.WriteError(w, err.Status, err.Message)
		return
	}
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	if err := library.RequireCatalogEditor(ctx, s.db, userID); err != nil {
		s.writeErr(w, "bulk EPUB conversion authorization failed", err)
		return
	}
	var selection bulkBookSelection
	if err := httpapi.DecodeJSON(r, &selection, httpapi.DefaultMaxBodyBytes, false); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	if err := selection.validate(); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}

	result, err := s.queueBulkEPUBConversion(ctx, userID, selection.BookIDs)
	if err != nil {
		s.writeErr(w, "bulk EPUB conversion enqueue failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": result})
}

// QueueEPUBBackfill queues eligible books across the library for an administrator.
func (s *Service) QueueEPUBBackfill(ctx context.Context, userID string) (BulkConversionResult, error) {
	return s.queueBulkEPUBConversion(ctx, userID, nil)
}

// A nil selection means an administrator requested a library-wide backfill.
func (s *Service) queueBulkEPUBConversion(ctx context.Context, userID string, bookIDs []string) (BulkConversionResult, error) {
	var result BulkConversionResult
	s.fileTaskEnqueueMu.Lock()
	defer s.fileTaskEnqueueMu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback() }()

	if bookIDs == nil {
		if err := library.RequireAdmin(ctx, tx, userID); err != nil {
			return result, err
		}
		bookIDs, err = conversionCandidateIDs(ctx, tx, userID)
		if err != nil {
			return result, err
		}
	} else if err := library.RequireCatalogEditor(ctx, tx, userID); err != nil {
		return result, err
	}

	result.Total = len(bookIDs)
	for _, bookID := range bookIDs {
		var hasEPUB bool
		var sourceID sql.NullString
		err := tx.QueryRowContext(ctx, `
			SELECT `+hasEPUBSQL+`, (
				SELECT id `+convertibleFileSQL+`
				ORDER BY lower(trim(format)), created_at, id LIMIT 1
			)
			FROM books b WHERE b.id = ? AND `+library.VisibleBookFilter("b"), bookID, userID).Scan(&hasEPUB, &sourceID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			result.SkippedNotVisible++
		case err != nil:
			return result, err
		case hasEPUB:
			result.SkippedAlreadyHasEPUB++
		case !sourceID.Valid:
			result.SkippedNoSource++
		default:
			pending, err := conversionPending(ctx, tx, bookID)
			if err != nil {
				return result, err
			}
			if pending {
				result.SkippedAlreadyPending++
				continue
			}
			if _, _, err := insertEPUBConversion(ctx, tx, userID, bookID, sourceID.String, false); err != nil {
				return result, err
			}
			result.Queued++
		}
	}

	if err := tx.Commit(); err != nil {
		return result, err
	}
	if result.Queued > 0 {
		s.notifyFileTasks()
	}
	return result, nil
}

func conversionCandidateIDs(ctx context.Context, tx *sql.Tx, userID string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT b.id`+conversionCandidatesSQL+library.VisibleBookFilter("b")+` ORDER BY b.id`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var bookIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		bookIDs = append(bookIDs, id)
	}
	return bookIDs, rows.Err()
}
