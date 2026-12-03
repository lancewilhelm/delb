package storage

import (
	"context"
	"database/sql"
	"sort"
)

// CanonicalBookDirForCover returns the canonical path for a book with no
// existing file or cover. Cover upload historically ignores row-close errors.
func CanonicalBookDirForCover(ctx context.Context, db *sql.DB, bookID, title string) (string, error) {
	authors, err := canonicalBookAuthors(ctx, db, bookID, true)
	if err != nil {
		return "", err
	}
	return CanonicalBookDir(authors, title, bookID), nil
}

func canonicalBookAuthors(ctx context.Context, db *sql.DB, bookID string, ignoreCloseError bool) ([]string, error) {
	type authorLink struct {
		name     string
		position sql.NullInt64
	}
	aRows, err := db.QueryContext(ctx, `
		SELECT a.name, ba.position
		FROM book_authors ba
		INNER JOIN authors a ON a.id = ba.author_id
		WHERE ba.book_id = ?
	`, bookID)
	if err != nil {
		return nil, err
	}
	var links []authorLink
	for aRows.Next() {
		var l authorLink
		if err := aRows.Scan(&l.name, &l.position); err != nil {
			_ = aRows.Close()
			return nil, err
		}
		links = append(links, l)
	}
	if err := aRows.Close(); err != nil && !ignoreCloseError {
		return nil, err
	}
	sort.Slice(links, func(i, j int) bool {
		ap := int64(10000)
		if links[i].position.Valid {
			ap = links[i].position.Int64
		}
		bp := int64(10000)
		if links[j].position.Valid {
			bp = links[j].position.Int64
		}
		if ap != bp {
			return ap < bp
		}
		return links[i].name < links[j].name
	})
	orderedAuthors := make([]string, 0, len(links))
	for _, l := range links {
		if l.name != "" {
			orderedAuthors = append(orderedAuthors, l.name)
		}
	}
	return orderedAuthors, nil
}
