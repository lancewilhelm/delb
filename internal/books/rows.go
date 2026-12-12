package books

import (
	"context"

	"github.com/lancewilhelm/delb/internal/library"
)

// rowScanner is the Scan method that *sql.Row and *sql.Rows share.
type rowScanner interface{ Scan(dest ...any) error }

// queryEach runs query and calls scan once for each result row.
func queryEach(ctx context.Context, q library.Queryable, query string, args []any, scan func(rowScanner) error) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// queryList runs query and returns the value that scan reads from each result
// row. It returns an empty, non-nil slice when no row matches.
func queryList[T any](ctx context.Context, q library.Queryable, query string, args []any, scan func(rowScanner) (T, error)) ([]T, error) {
	out := make([]T, 0)
	if err := queryEach(ctx, q, query, args, func(rows rowScanner) error {
		v, err := scan(rows)
		out = append(out, v)
		return err
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// scanString reads a row that holds one string column.
func scanString(rows rowScanner) (string, error) {
	var s string
	err := rows.Scan(&s)
	return s, err
}
