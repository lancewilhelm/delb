package storage

import (
	"context"
	"database/sql"
)

// RecordOperation writes the recovery marker in the same transaction as the book change.
func RecordOperation(ctx context.Context, tx *sql.Tx, operationID, bookID, kind string, createdAt int64) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO storage_operations (id, book_id, kind, created_at)
		VALUES (?, ?, ?, ?)
	`, operationID, bookID, kind, createdAt)
	return err
}
