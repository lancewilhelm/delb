package books

import (
	"context"
	"database/sql"
	"math"

	"github.com/google/uuid"
)

// LoggedProgress is the most recent entry in the reader's progress history.
type LoggedProgress struct {
	Percent   float64
	Timestamp int64
}

// LatestLoggedProgress uses the same ordering as the web progress history.
// The caller must check the book's visibility in the same transaction.
func LatestLoggedProgress(ctx context.Context, tx *sql.Tx, userID, bookID string) (*LoggedProgress, error) {
	history, err := queryProgressHistory(ctx, tx, userID, bookID, 1)
	if err != nil || len(history) == 0 {
		return nil, err
	}
	return &LoggedProgress{Percent: history[0].progressPercent, Timestamp: history[0].eventAtSec}, nil
}

// RecordKOSyncProgress projects a KOReader update into a visible book's
// reading history. The caller must verify visibility in the same transaction.
func RecordKOSyncProgress(ctx context.Context, tx *sql.Tx, userID, bookID string, fraction float64, now int64) error {
	percent := math.Round(fraction*1000) / 10
	latest, err := LatestLoggedProgress(ctx, tx, userID, bookID)
	if err != nil {
		return err
	}
	if latest == nil || latest.Percent != percent {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO user_book_progress_log (
				id, user_id, book_id, progress_percent, source, occurred_at, created_at
			) VALUES (?, ?, ?, ?, 'kosync', ?, ?)
		`, uuid.NewString(), userID, bookID, percent, now, now); err != nil {
			return err
		}
	}
	if fraction == 0 {
		return nil
	}

	var startsReading bool
	err = tx.QueryRowContext(ctx, `
		SELECT NOT EXISTS (
			SELECT 1 FROM user_book_status
			WHERE user_id = ? AND book_id = ? AND status <> 'to_be_read'
		)
	`, userID, bookID).Scan(&startsReading)
	if err != nil || !startsReading {
		return err
	}

	status := "reading"
	_, err = applyBookStatusChanges(ctx, tx, userID, []string{bookID}, StatusChange{StatusSet: true, Status: &status}, now)
	return err
}
