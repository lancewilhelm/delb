package storage

import (
	"context"
	"database/sql"
	"errors"
)

// RecordOperation writes the recovery marker in the same transaction as the book change.
func RecordOperation(ctx context.Context, tx *sql.Tx, operationID, bookID, kind string, createdAt int64) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO storage_operations (id, book_id, kind, created_at)
		VALUES (?, ?, ?, ?)
	`, operationID, bookID, kind, createdAt)
	return err
}

// operationDecision matches storage_operations rows by id and the given filter.
// The filter is SQL text written in this package; pass values as args.
func operationDecision(db *sql.DB, filter string, args ...any) OperationDecision {
	withID := func(id string) []any { return append([]any{id}, args...) }
	return OperationDecision{
		IsCommitted: func(ctx context.Context, id string) (bool, error) {
			var existing string
			err := db.QueryRowContext(ctx, `
				SELECT id FROM storage_operations WHERE id = ? AND `+filter+` LIMIT 1
			`, withID(id)...).Scan(&existing)
			if errors.Is(err, sql.ErrNoRows) {
				return false, nil
			}
			return err == nil, err
		},
		Remove: func(ctx context.Context, id string) error {
			_, err := db.ExecContext(ctx, `
				DELETE FROM storage_operations WHERE id = ? AND `+filter+`
			`, withID(id)...)
			return err
		},
	}
}
