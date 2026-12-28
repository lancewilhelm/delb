package books

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/lancewilhelm/delb/internal/db/sqlutil"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

// user_book_status holds the reading that a reader is on, or the last one.
// user_book_reads holds the finished readings before it.

const (
	// pastFinishSource marks the 100% progress entry of a past read, so that
	// the next finish gets an entry of its own.
	pastFinishSource = "status-finished-before"
	// restartSource marks the 0% progress entry that starts a book again.
	restartSource = "status-started"
)

// finishedReadsSQL is every time that a reader finished a book on a known date:
// the current status and the past reads.
const finishedReadsSQL = `(
	SELECT user_id, book_id, started_at, finished_at FROM user_book_status
	WHERE status = 'finished' AND finished_at IS NOT NULL
	UNION ALL
	SELECT user_id, book_id, started_at, finished_at FROM user_book_reads
	WHERE finished_at IS NOT NULL
)`

// keepFinishedRead moves a finished reading to the past reads when the reader
// starts or queues the book again, and reports whether it did. A book that was
// finished today is a correction instead: its finish entry is removed.
func keepFinishedRead(ctx context.Context, tx *sql.Tx, userID, bookID string, startedAt, finishedAt sql.NullInt64, nowSec int64) (bool, error) {
	if finishedAt.Valid && calendarDateLocal(finishedAt.Int64) == calendarDateLocal(nowSec) {
		_, err := tx.ExecContext(ctx, `
			DELETE FROM user_book_progress_log
			WHERE user_id = ? AND book_id = ? AND source = 'status-finished'
		`, userID, bookID)
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO user_book_reads (id, user_id, book_id, started_at, finished_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, uuid.NewString(), userID, bookID, startedAt, finishedAt, nowSec); err != nil {
		return false, err
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE user_book_progress_log SET source = ?
		WHERE user_id = ? AND book_id = ? AND source = 'status-finished'
	`, pastFinishSource, userID, bookID)
	return true, err
}

// restartProgress adds a 0% entry when a reader starts a book whose progress
// is still at the end. It is dated at the start if that is after the last
// entry, and now otherwise.
func restartProgress(ctx context.Context, tx *sql.Tx, userID, bookID string, startedAt *int64, nowSec int64) error {
	last, err := queryProgressHistory(ctx, tx, userID, bookID, 1)
	if err != nil || len(last) == 0 || last[0].progressPercent < 100 {
		return err
	}
	at := nowSec
	if startedAt != nil && *startedAt > last[0].eventAtSec {
		at = *startedAt
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO user_book_progress_log (
			id, user_id, book_id, progress_percent, page_number, location, source, occurred_at, created_at
		) VALUES (?, ?, ?, 0, NULL, NULL, ?, ?, ?)
	`, uuid.NewString(), userID, bookID, restartSource, at, nowSec)
	return err
}

// moveRestart keeps the latest 0% entry on the start date, unless that would
// put it before the end of a past read.
func moveRestart(ctx context.Context, tx *sql.Tx, userID, bookID string, startedAt int64) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE user_book_progress_log SET occurred_at = ?
		WHERE id = (
			SELECT id FROM user_book_progress_log
			WHERE user_id = ? AND book_id = ? AND source = ?
			ORDER BY occurred_at DESC, created_at DESC LIMIT 1
		) AND ? > (
			SELECT coalesce(max(finished_at), 0) FROM user_book_reads WHERE user_id = ? AND book_id = ?
		)
	`, startedAt, userID, bookID, restartSource, startedAt, userID, bookID)
	return err
}

// PastReadDTO is one earlier time that a reader finished a book. The dates are
// local calendar days, and either can be unknown.
type PastReadDTO struct {
	ID           string  `json:"id"`
	StartedDate  *string `json:"startedDate"`
	FinishedDate *string `json:"finishedDate"`
}

func pastReadDTO(id string, startedAt, finishedAt *int64) PastReadDTO {
	date := func(sec *int64) *string {
		if sec == nil {
			return nil
		}
		d := calendarDateLocal(*sec)
		return &d
	}
	return PastReadDTO{ID: id, StartedDate: date(startedAt), FinishedDate: date(finishedAt)}
}

// GET /api/books/{id}/reads lists the reader's past reads, newest first.
func (s *Service) handleListPastReads(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	bookID := r.PathValue("id")
	if !s.requireVisibleBook(w, r, userID, bookID, "GET /api/books/{id}/reads") {
		return
	}
	reads, err := queryList(r.Context(), s.db, `
		SELECT id, started_at, finished_at FROM user_book_reads
		WHERE user_id = ? AND book_id = ?
		ORDER BY coalesce(finished_at, started_at) IS NULL, coalesce(finished_at, started_at) DESC, created_at DESC, id
	`, []any{userID, bookID}, func(rows rowScanner) (PastReadDTO, error) {
		var id string
		var startedAt, finishedAt sql.NullInt64
		err := rows.Scan(&id, &startedAt, &finishedAt)
		return pastReadDTO(id, sqlutil.NullInt64Ptr(startedAt), sqlutil.NullInt64Ptr(finishedAt)), err
	})
	if err != nil {
		s.writeErr(w, "GET /api/books/{id}/reads failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": reads})
}

var errPastReadNotFound = httpapi.NewError(http.StatusNotFound, "Past read not found")

// POST /api/books/{id}/reads and PUT /api/books/{id}/reads/{readId}
func (s *Service) handleSavePastRead(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	bookID := r.PathValue("id")
	var body struct {
		StartedAt  json.RawMessage `json:"startedAt"`
		FinishedAt json.RawMessage `json:"finishedAt"`
	}
	if err := httpapi.DecodeJSON(r, &body, httpapi.DefaultMaxBodyBytes, true); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	startedAt, badStart := parseFlexibleDateJSON(body.StartedAt)
	finishedAt, badFinish := parseFlexibleDateJSON(body.FinishedAt)
	if badStart || badFinish {
		httpapi.WriteError(w, http.StatusBadRequest, "Enter dates as YYYY-MM-DD.")
		return
	}
	if startedAt != nil && finishedAt != nil && *finishedAt < *startedAt {
		httpapi.WriteError(w, http.StatusBadRequest, "The finish date must be on or after the start date.")
		return
	}
	if !s.requireVisibleBook(w, r, userID, bookID, "save past read") {
		return
	}
	id := r.PathValue("readId")
	var err error
	if id == "" {
		id = uuid.NewString()
		_, err = s.db.ExecContext(r.Context(), `
			INSERT INTO user_book_reads (id, user_id, book_id, started_at, finished_at, created_at)
			VALUES (?, ?, ?, ?, ?, ?)
		`, id, userID, bookID, startedAt, finishedAt, time.Now().Unix())
	} else {
		err = s.changePastRead(r.Context(), userID, bookID, id, func(tx *sql.Tx, logID string) error {
			if _, err := tx.ExecContext(r.Context(), `UPDATE user_book_reads SET started_at = ?, finished_at = ? WHERE id = ?`, startedAt, finishedAt, id); err != nil {
				return err
			}
			if finishedAt == nil {
				return deleteProgressLog(r.Context(), tx, logID)
			}
			_, err := tx.ExecContext(r.Context(), `UPDATE user_book_progress_log SET occurred_at = ? WHERE id = ?`, finishedAt, logID)
			return err
		})
	}
	if err != nil {
		s.writeErr(w, "save past read failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": pastReadDTO(id, startedAt, finishedAt)})
}

// DELETE /api/books/{id}/reads/{readId}
func (s *Service) handleDeletePastRead(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	bookID, id := r.PathValue("id"), r.PathValue("readId")
	if !s.requireVisibleBook(w, r, userID, bookID, "DELETE /api/books/{id}/reads/{readId}") {
		return
	}
	if err := s.changePastRead(r.Context(), userID, bookID, id, func(tx *sql.Tx, logID string) error {
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM user_book_reads WHERE id = ?`, id); err != nil {
			return err
		}
		return deleteProgressLog(r.Context(), tx, logID)
	}); err != nil {
		s.writeErr(w, "DELETE /api/books/{id}/reads/{readId} failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
}

func deleteProgressLog(ctx context.Context, tx *sql.Tx, logID string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM user_book_progress_log WHERE id = ?`, logID)
	return err
}

// changePastRead checks that the past read is the reader's own, and passes
// change the ID of the finish entry that belongs to it, or "".
func (s *Service) changePastRead(ctx context.Context, userID, bookID, id string, change func(tx *sql.Tx, logID string) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var logID string
	err = tx.QueryRowContext(ctx, `
		SELECT coalesce((
			SELECT log.id FROM user_book_progress_log log
			WHERE log.user_id = r.user_id AND log.book_id = r.book_id
				AND log.source = ? AND log.occurred_at = r.finished_at
			LIMIT 1
		), '')
		FROM user_book_reads r WHERE r.id = ? AND r.user_id = ? AND r.book_id = ?
	`, pastFinishSource, id, userID, bookID).Scan(&logID)
	if errors.Is(err, sql.ErrNoRows) {
		return errPastReadNotFound
	}
	if err != nil {
		return err
	}
	if err := change(tx, logID); err != nil {
		return err
	}
	return tx.Commit()
}
