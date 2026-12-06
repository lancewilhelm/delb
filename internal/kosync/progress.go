package kosync

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/ereader"
)

func (s *Server) saveProgress(ctx context.Context, principal ereader.Principal, update progressRecord) (int64, error) {
	userID := principal.UserID
	match, refreshed, err := s.matchDocument(ctx, userID, update.Document)
	if err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	now := time.Now().Unix()
	var active bool
	err = tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM reader_connections rc JOIN users u ON u.id = rc.user_id
			WHERE rc.id = ? AND rc.user_id = ?
			  AND (coalesce(u.banned, 0) = 0 OR u.ban_expires <= ?)
		)
	`, principal.ConnectionID, userID, now).Scan(&active)
	if err != nil {
		return 0, err
	}
	if !active {
		return 0, errRevoked
	}
	if err := cacheHashes(ctx, tx, refreshed); err != nil {
		return 0, err
	}
	bookID, err := visibleMatchedBook(ctx, tx, userID, match)
	if err != nil {
		return 0, err
	}
	// Keep the last book association if the file no longer matches. A
	// hidden book must not turn into an accessible external entry on PUT.
	result, err := tx.ExecContext(ctx, `
		INSERT INTO kosync_progress (user_id, document, book_id, progress, percentage, device, device_id, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(user_id, document) DO UPDATE SET
			book_id = coalesce(excluded.book_id, kosync_progress.book_id),
			progress = excluded.progress, percentage = excluded.percentage,
			device = excluded.device, device_id = excluded.device_id, updated_at = excluded.updated_at
		WHERE kosync_progress.book_id IS NULL OR EXISTS (
			SELECT 1 FROM visible_books v
			WHERE v.user_id = kosync_progress.user_id AND v.book_id = kosync_progress.book_id
		)
	`, userID, update.Document, bookID, update.Progress, update.Percentage, update.Device, update.DeviceID, now)
	if err != nil {
		return 0, err
	}
	written, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if bookID.Valid && written > 0 {
		if err := books.RecordKOSyncProgress(ctx, tx, userID, bookID.String, update.Percentage, now); err != nil {
			return 0, err
		}
	}
	return now, tx.Commit()
}

func (s *Server) readProgress(ctx context.Context, userID, document string) (*progressRecord, error) {
	match, refreshed, err := s.matchDocument(ctx, userID, document)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if err := cacheHashes(ctx, tx, refreshed); err != nil {
		return nil, err
	}
	var record progressRecord
	var visible bool
	err = tx.QueryRowContext(ctx, `
		SELECT document, progress, percentage, device, device_id, updated_at,
			book_id IS NULL OR EXISTS (
				SELECT 1 FROM visible_books v WHERE v.user_id = p.user_id AND v.book_id = p.book_id
			)
		FROM kosync_progress p WHERE user_id = ? AND document = ?
	`, userID, document).Scan(&record.Document, &record.Progress, &record.Percentage,
		&record.Device, &record.DeviceID, &record.Timestamp, &visible)
	var stored *progressRecord
	switch {
	case err == nil:
		if !visible {
			return nil, tx.Commit()
		}
		stored = &record
	case !errors.Is(err, sql.ErrNoRows):
		return nil, err
	}

	bookID, err := visibleMatchedBook(ctx, tx, userID, match)
	if err != nil {
		return nil, err
	}
	if bookID.Valid {
		latest, err := books.LatestLoggedProgress(ctx, tx, userID, bookID.String)
		if err != nil {
			return nil, err
		}
		if latest != nil && (stored == nil || latest.Timestamp > stored.Timestamp) {
			stored = &progressRecord{
				Document: document, Percentage: latest.Percent / 100, Timestamp: latest.Timestamp,
				Device: "Delb", DeviceID: "delb-web",
			}
		}
	}
	return stored, tx.Commit()
}
