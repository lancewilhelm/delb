package mcp

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/db/sqlutil"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
)

type mcpLibraryAccess struct {
	Role                 string `json:"role"`
	CanEditCatalog       bool   `json:"canEditCatalog"`
	RestrictedByTagRules bool   `json:"restrictedByTagRules"`
	ConnectionCanWrite   bool   `json:"connectionCanWrite"`
	ConnectionCanEdit    bool   `json:"connectionCanEditMetadata"`
	ConnectionCanRead    bool   `json:"connectionCanReadText"`
}

const bookAuthorNamesQuery = `
	SELECT a.name
	FROM book_authors ba
	INNER JOIN authors a ON a.id = ba.author_id
	WHERE ba.book_id = ?
	ORDER BY ba.position ASC
`

func queryBookRelationNames(ctx context.Context, tx *sql.Tx, query, bookID string, extraArgs ...any) ([]string, error) {
	rows, err := tx.QueryContext(ctx, query, append([]any{bookID}, extraArgs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, nil
}

// libraryAccess reports the signed-in account's server role and whether tag
// visibility rules hide part of the library from it.
func (s *Service) libraryAccess(ctx context.Context, actor *Actor) (mcpLibraryAccess, error) {
	role, err := library.UserRole(ctx, s.db, actor.UserID)
	if err != nil {
		return mcpLibraryAccess{}, err
	}
	restricted, err := library.HasTagRules(ctx, s.db, actor.UserID)
	if err != nil {
		return mcpLibraryAccess{}, err
	}
	return mcpLibraryAccess{
		Role:                 role,
		CanEditCatalog:       library.CanEditCatalogRole(role),
		RestrictedByTagRules: restricted,
		ConnectionCanWrite:   actor.CanWrite,
		ConnectionCanEdit:    actor.CanEditMetadata,
		ConnectionCanRead:    actor.CanReadText,
	}, nil
}

type searchBooksInput struct {
	Query    string
	After    string
	Limit    int
	ShelfID  string
	Statuses []string
}

type searchBookItem struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Published  *string  `json:"published"`
	Status     *string  `json:"status"`
	StartedAt  *string  `json:"startedAt"`
	FinishedAt *string  `json:"finishedAt"`
	DnfAt      *string  `json:"dnfAt"`
	TbrRank    *int64   `json:"tbrRank"`
	Note       *string  `json:"note"`
	Authors    []string `json:"authors"`
}

type searchBooksResult struct {
	Items      []searchBookItem `json:"items"`
	NextCursor *string          `json:"nextCursor"`
}

func (s *Service) searchBooks(ctx context.Context, actor *Actor, input searchBooksInput) (*searchBooksResult, error) {
	where := []string{
		`EXISTS (SELECT 1 FROM visible_books vb WHERE vb.book_id = b.id AND vb.user_id = ?)`,
	}
	args := []any{actor.UserID, actor.UserID, actor.UserID}

	if len(input.Statuses) > 0 {
		var statusVals []string
		hasNone := false
		for _, st := range input.Statuses {
			if st == "none" {
				hasNone = true
			} else {
				statusVals = append(statusVals, st)
			}
		}
		var orParts []string
		if len(statusVals) > 0 {
			orParts = append(orParts, "ubs.status IN ("+sqlutil.Placeholders(len(statusVals))+")")
			for _, st := range statusVals {
				args = append(args, st)
			}
		}
		if hasNone {
			orParts = append(orParts, "ubs.status IS NULL")
		}
		if len(orParts) > 0 {
			where = append(where, "("+strings.Join(orParts, " OR ")+")")
		}
	}

	if input.After != "" {
		where = append(where, "b.id > ?")
		args = append(args, input.After)
	}
	if input.ShelfID != "" {
		where = append(where, `EXISTS (
			SELECT 1 FROM personal_shelf_books psb
			INNER JOIN personal_shelves ps ON ps.id = psb.shelf_id
			WHERE psb.book_id = b.id AND ps.id = ? AND ps.owner_id = ?
		)`)
		args = append(args, input.ShelfID, actor.UserID)
	}
	if input.Query != "" {
		term := "%" + books.EscapeLike(input.Query) + "%"
		where = append(where, `(
			b.title LIKE ? ESCAPE '\'
			OR EXISTS (
				SELECT 1 FROM book_authors ba
				INNER JOIN authors a ON a.id = ba.author_id
				WHERE ba.book_id = b.id AND a.name LIKE ? ESCAPE '\'
			)
			OR EXISTS (
				SELECT 1 FROM book_identifiers bi
				WHERE bi.book_id = b.id AND bi.value LIKE ? ESCAPE '\'
			)
		)`)
		args = append(args, term, term, term)
	}

	args = append(args, input.Limit+1)
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			b.id, b.title, b.published,
			ubs.status, ubs.started_at, ubs.finished_at, ubs.dnf_at, ubs.tbr_rank,
			ubr.text,
			(SELECT json_group_array(name) FROM (
				SELECT a.name AS name
				FROM book_authors ba
				INNER JOIN authors a ON a.id = ba.author_id
				WHERE ba.book_id = b.id
				ORDER BY ba.position ASC
			))
		FROM books b
		LEFT JOIN user_book_status ubs ON ubs.book_id = b.id AND ubs.user_id = ?
		LEFT JOIN user_book_rationale ubr ON ubr.book_id = b.id AND ubr.user_id = ?
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY b.id ASC
		LIMIT ?
	`, args...)
	if err != nil {
		return nil, err
	}
	var rawItems []searchBookItem
	for rows.Next() {
		var (
			id, title                    string
			pub, status, note            sql.NullString
			startedAt, finishedAt, dnfAt sql.NullInt64
			tbrRank                      sql.NullInt64
			authorsJSON                  string
			authors                      []string
		)
		if err := rows.Scan(&id, &title, &pub, &status, &startedAt, &finishedAt, &dnfAt, &tbrRank, &note, &authorsJSON); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if err := json.Unmarshal([]byte(authorsJSON), &authors); err != nil {
			_ = rows.Close()
			return nil, err
		}
		rawItems = append(rawItems, searchBookItem{
			ID:         id,
			Title:      title,
			Published:  sqlutil.NullStringPtr(pub),
			Status:     sqlutil.NullStringPtr(status),
			StartedAt:  formatNullUnixSecISO(startedAt),
			FinishedAt: formatNullUnixSecISO(finishedAt),
			DnfAt:      formatNullUnixSecISO(dnfAt),
			TbrRank:    sqlutil.NullInt64Ptr(tbrRank),
			Note:       sqlutil.NullStringPtr(note),
			Authors:    authors,
		})
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	page, nextCursor := trimPage(rawItems, input.Limit, func(it searchBookItem) string { return it.ID })
	return &searchBooksResult{
		Items:      page,
		NextCursor: nextCursor,
	}, nil
}

// trimPage cuts items fetched with LIMIT limit+1 down to limit. It returns a
// non-nil page and, when more items remain, the last kept item's ID as the
// next cursor.
func trimPage[T any](items []T, limit int, id func(T) string) ([]T, *string) {
	if items == nil {
		items = []T{}
	}
	if len(items) <= limit || limit < 1 {
		return items[:min(len(items), limit)], nil
	}
	last := id(items[limit-1])
	return items[:limit], &last
}

// detailLimits bounds the catalog fields that get_book returns. The description
// counts UTF-16 units; listItems applies to identifiers, tags, and genres.
type detailLimits struct {
	description int
	listItems   int
}

var (
	compactDetailLimits = detailLimits{description: 12_000, listItems: 100}
	// fullDetailLimits also caps what update_book_metadata accepts and replaces,
	// so an agent can edit every field that it can read in full.
	fullDetailLimits = detailLimits{description: 200_000, listItems: 1_000}
)

func truncateList[T any](items []T, limit int) ([]T, bool) {
	if len(items) <= limit {
		return items, false
	}
	return items[:limit], true
}

type mcpIdentifier struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type mcpBookDetail struct {
	ID                   string          `json:"id"`
	Title                string          `json:"title"`
	Description          *string         `json:"description"`
	Published            *string         `json:"published"`
	Language             *string         `json:"language"`
	Pages                *int64          `json:"pages"`
	HasPhysicalCopy      bool            `json:"hasPhysicalCopy"`
	HasAudiobookCopy     bool            `json:"hasAudiobookCopy"`
	Publisher            *string         `json:"publisher"`
	Series               *string         `json:"series"`
	SeriesIndex          *float64        `json:"seriesIndex"`
	Status               *string         `json:"status"`
	StartedAt            *string         `json:"startedAt"`
	FinishedAt           *string         `json:"finishedAt"`
	DnfAt                *string         `json:"dnfAt"`
	TbrRank              *int64          `json:"tbrRank"`
	Note                 *string         `json:"note"`
	MetadataVersion      string          `json:"metadataVersion"`
	Authors              []string        `json:"authors"`
	DescriptionTruncated bool            `json:"descriptionTruncated"`
	Identifiers          []mcpIdentifier `json:"identifiers"`
	IdentifiersTruncated bool            `json:"identifiersTruncated"`
	Tags                 []string        `json:"tags"`
	TagsTruncated        bool            `json:"tagsTruncated"`
	Genres               []string        `json:"genres"`
	GenresTruncated      bool            `json:"genresTruncated"`
}

func truncateUTF16(s string, maxUnits int) (string, bool) {
	u16 := utf16.Encode([]rune(s))
	if len(u16) <= maxUnits {
		return s, false
	}
	return string(utf16.Decode(u16[:maxUnits])), true
}

func (s *Service) getBook(ctx context.Context, actor *Actor, bookID string, full bool) (*mcpBookDetail, error) {
	limits := compactDetailLimits
	if full {
		limits = fullDetailLimits
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var (
		id, title                    string
		desc, pub, lang              sql.NullString
		pages                        sql.NullInt64
		hasPhys, hasAudio            int64
		pubName, serName             sql.NullString
		serIdx                       sql.NullFloat64
		status, note                 sql.NullString
		startedAt, finishedAt, dnfAt sql.NullInt64
		tbrRank                      sql.NullInt64
	)
	err = tx.QueryRowContext(ctx, `
		SELECT
			b.id, b.title, b.description, b.published, b.language, b.pages,
			b.has_physical_copy, b.has_audiobook_copy,
			p.name, s.name, b.series_index,
			ubs.status, ubs.started_at, ubs.finished_at, ubs.dnf_at, ubs.tbr_rank,
			ubr.text
		FROM books b
		LEFT JOIN publishers p ON p.id = b.publisher_id
		LEFT JOIN series s ON s.id = b.series_id
		LEFT JOIN user_book_status ubs ON ubs.book_id = b.id AND ubs.user_id = ?
		LEFT JOIN user_book_rationale ubr ON ubr.book_id = b.id AND ubr.user_id = ?
		WHERE b.id = ?
		  AND EXISTS (SELECT 1 FROM visible_books vb WHERE vb.book_id = b.id AND vb.user_id = ?)
		LIMIT 1
	`, actor.UserID, actor.UserID, bookID, actor.UserID).Scan(
		&id, &title, &desc, &pub, &lang, &pages,
		&hasPhys, &hasAudio,
		&pubName, &serName, &serIdx,
		&status, &startedAt, &finishedAt, &dnfAt, &tbrRank,
		&note,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpapi.NewError(http.StatusNotFound, "Book not found.")
	}
	if err != nil {
		return nil, err
	}

	authorNames, err := queryBookRelationNames(ctx, tx, bookAuthorNamesQuery, bookID)
	if err != nil {
		return nil, err
	}

	iRows, err := tx.QueryContext(ctx, `
		SELECT type, value FROM book_identifiers WHERE book_id = ? LIMIT ?
	`, bookID, limits.listItems+1)
	if err != nil {
		return nil, err
	}
	idents := make([]mcpIdentifier, 0)
	for iRows.Next() {
		var it mcpIdentifier
		if err := iRows.Scan(&it.Type, &it.Value); err != nil {
			_ = iRows.Close()
			return nil, err
		}
		idents = append(idents, it)
	}
	_ = iRows.Close()

	tagNames, err := queryBookRelationNames(ctx, tx, `
		SELECT t.name
		FROM book_tags bt
		INNER JOIN tags t ON t.id = bt.tag_id
		WHERE bt.book_id = ?
		LIMIT ?
	`, bookID, limits.listItems+1)
	if err != nil {
		return nil, err
	}

	genreNames, err := queryBookRelationNames(ctx, tx, `
		SELECT g.name
		FROM book_genres bg
		INNER JOIN genres g ON g.id = bg.genre_id
		WHERE bg.book_id = ?
		ORDER BY g.name ASC
		LIMIT ?
	`, bookID, limits.listItems+1)
	if err != nil {
		return nil, err
	}

	metaVer, err := books.ComputeMetadataVersion(ctx, tx, bookID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	var descPtr *string
	descTrunc := false
	if desc.Valid {
		truncated, wasTrunc := truncateUTF16(desc.String, limits.description)
		descPtr = &truncated
		descTrunc = wasTrunc
	}
	idents, identsTrunc := truncateList(idents, limits.listItems)
	tagNames, tagsTrunc := truncateList(tagNames, limits.listItems)
	genreNames, genresTrunc := truncateList(genreNames, limits.listItems)

	return &mcpBookDetail{
		ID:                   id,
		Title:                title,
		Description:          descPtr,
		Published:            sqlutil.NullStringPtr(pub),
		Language:             sqlutil.NullStringPtr(lang),
		Pages:                sqlutil.NullInt64Ptr(pages),
		HasPhysicalCopy:      hasPhys != 0,
		HasAudiobookCopy:     hasAudio != 0,
		Publisher:            sqlutil.NullStringPtr(pubName),
		Series:               sqlutil.NullStringPtr(serName),
		SeriesIndex:          sqlutil.NullFloat64Ptr(serIdx),
		Status:               sqlutil.NullStringPtr(status),
		StartedAt:            formatNullUnixSecISO(startedAt),
		FinishedAt:           formatNullUnixSecISO(finishedAt),
		DnfAt:                formatNullUnixSecISO(dnfAt),
		TbrRank:              sqlutil.NullInt64Ptr(tbrRank),
		Note:                 sqlutil.NullStringPtr(note),
		MetadataVersion:      metaVer,
		Authors:              authorNames,
		DescriptionTruncated: descTrunc,
		Identifiers:          idents,
		IdentifiersTruncated: identsTrunc,
		Tags:                 tagNames,
		TagsTruncated:        tagsTrunc,
		Genres:               genreNames,
		GenresTruncated:      genresTrunc,
	}, nil
}

type setStatusResult struct {
	BookID     string  `json:"bookId"`
	Status     *string `json:"status"`
	StartedAt  *string `json:"startedAt"`
	FinishedAt *string `json:"finishedAt"`
	DnfAt      *string `json:"dnfAt"`
	TbrRank    *int    `json:"tbrRank"`
}

func (s *Service) setStatus(ctx context.Context, actor *Actor, bookID string, change books.StatusChange) (*setStatusResult, error) {
	res, err := books.TransitionBookStatuses(
		ctx, s.db, actor.UserID, []string{bookID}, change, time.Now(),
		func(tx *sql.Tx) error {
			return authorizeWrite(ctx, tx, actor, "personal")
		},
	)
	if err != nil {
		return nil, err
	}
	if len(res.Rows) == 0 {
		return nil, httpapi.NewError(http.StatusNotFound, "Book not found.")
	}
	row := res.Rows[0]
	return &setStatusResult{
		BookID:     row.BookID,
		Status:     row.Status,
		StartedAt:  formatUnixSecPtrISO(row.StartedAt),
		FinishedAt: formatUnixSecPtrISO(row.FinishedAt),
		DnfAt:      formatUnixSecPtrISO(row.DnfAt),
		TbrRank:    row.TbrRank,
	}, nil
}

type tbrAuthorRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type tbrItem struct {
	ID      string         `json:"id"`
	Title   string         `json:"title"`
	Rank    int64          `json:"rank"`
	Note    string         `json:"note"`
	Authors []tbrAuthorRef `json:"authors"`
}

type listTbrResult struct {
	Items      []tbrItem `json:"items"`
	NextCursor *string   `json:"nextCursor"`
	Count      int       `json:"count"`
}

// tbrQueueWhere selects the actor's visible, ranked To be read books. It takes
// the user ID twice and expects ubs to join user_book_status to b.
const tbrQueueWhere = `
	WHERE ubs.user_id = ?
	  AND ubs.status = 'to_be_read'
	  AND ubs.tbr_rank IS NOT NULL
	  AND EXISTS (SELECT 1 FROM visible_books vb WHERE vb.book_id = b.id AND vb.user_id = ?)`

func (s *Service) listMyTbr(ctx context.Context, actor *Actor, after string, limit int) (*listTbrResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var hasCursor bool
	var cursorRank int64
	var cursorID string
	if after != "" {
		var rank sql.NullInt64
		err := tx.QueryRowContext(ctx, `
			SELECT b.id, ubs.tbr_rank
			FROM books b
			INNER JOIN user_book_status ubs ON ubs.book_id = b.id
			`+tbrQueueWhere+`
			  AND b.id = ?
			LIMIT 1
		`, actor.UserID, actor.UserID, after).Scan(&cursorID, &rank)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !rank.Valid) {
			return nil, httpapi.NewError(http.StatusBadRequest, "TBR cursor is no longer available. Start again.")
		}
		if err != nil {
			return nil, err
		}
		hasCursor = true
		cursorRank = rank.Int64
	}

	var totalCount int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM books b
		INNER JOIN user_book_status ubs ON ubs.book_id = b.id
		`+tbrQueueWhere+`
	`, actor.UserID, actor.UserID).Scan(&totalCount); err != nil {
		return nil, err
	}

	args := []any{actor.UserID, actor.UserID, actor.UserID}
	cursorClause := ""
	if hasCursor {
		cursorClause = ` AND (ubs.tbr_rank > ? OR (ubs.tbr_rank = ? AND b.id > ?))`
		args = append(args, cursorRank, cursorRank, cursorID)
	}
	args = append(args, limit+1)

	rows, err := tx.QueryContext(ctx, `
		SELECT b.id, b.title, ubs.tbr_rank, ubr.text,
			(SELECT json_group_array(json_object('id', id, 'name', name)) FROM (
				SELECT a.id AS id, a.name AS name
				FROM book_authors ba
				INNER JOIN authors a ON a.id = ba.author_id
				WHERE ba.book_id = b.id
				ORDER BY ba.position ASC, a.id ASC
			))
		FROM books b
		INNER JOIN user_book_status ubs ON ubs.book_id = b.id
		LEFT JOIN user_book_rationale ubr ON ubr.book_id = b.id AND ubr.user_id = ?
		`+tbrQueueWhere+cursorClause+`
		ORDER BY ubs.tbr_rank ASC, b.id ASC
		LIMIT ?
	`, args...)
	if err != nil {
		return nil, err
	}
	var all []tbrItem
	for rows.Next() {
		var (
			id, title   string
			rank        int64
			note        sql.NullString
			authorsJSON string
			authors     []tbrAuthorRef
		)
		if err := rows.Scan(&id, &title, &rank, &note, &authorsJSON); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if err := json.Unmarshal([]byte(authorsJSON), &authors); err != nil {
			_ = rows.Close()
			return nil, err
		}
		all = append(all, tbrItem{
			ID:      id,
			Title:   title,
			Rank:    rank,
			Note:    note.String,
			Authors: authors,
		})
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	page, nextCursor := trimPage(all, limit, func(it tbrItem) string { return it.ID })
	return &listTbrResult{
		Items:      page,
		NextCursor: nextCursor,
		Count:      totalCount,
	}, nil
}

func (s *Service) setTbrNote(ctx context.Context, actor *Actor, bookID, note string) (map[string]any, error) {
	saved, err := books.WriteRationale(
		ctx, s.db, actor.UserID, bookID, strings.TrimSpace(note),
		func(tx *sql.Tx) error {
			return authorizeWrite(ctx, tx, actor, "personal")
		},
	)
	if err != nil {
		return nil, err
	}
	return map[string]any{"bookId": bookID, "note": saved}, nil
}

func (s *Service) editMetadata(ctx context.Context, actor *Actor, bookID, expectedVersion string, body map[string]json.RawMessage) (map[string]any, error) {
	storageWarning, err := s.books.UpdateBookMetadata(
		ctx, actor.UserID, bookID, body, expectedVersion,
		func(tx *sql.Tx) error {
			if err := authorizeWrite(ctx, tx, actor, "metadata"); err != nil {
				return err
			}
			if _, hasDesc := body["description"]; hasDesc {
				var curDesc sql.NullString
				if err := tx.QueryRowContext(ctx, `SELECT description FROM books WHERE id = ? LIMIT 1`, bookID).Scan(&curDesc); err != nil && !errors.Is(err, sql.ErrNoRows) {
					return err
				}
				if curDesc.Valid && utf16Len(curDesc.String) > fullDetailLimits.description {
					return httpapi.NewError(http.StatusBadRequest, "Description exceeds the MCP read limit. Edit it in Delb instead.")
				}
			}
			for _, field := range []struct {
				key        string
				countQuery string
			}{
				{"tags", `SELECT COUNT(*) FROM book_tags WHERE book_id = ?`},
				{"genres", `SELECT COUNT(*) FROM book_genres WHERE book_id = ?`},
				{"identifiers", `SELECT COUNT(*) FROM book_identifiers WHERE book_id = ?`},
			} {
				if _, changed := body[field.key]; !changed {
					continue
				}
				var count int
				if err := tx.QueryRowContext(ctx, field.countQuery, bookID).Scan(&count); err != nil {
					return err
				}
				if count > fullDetailLimits.listItems {
					return httpapi.NewError(http.StatusBadRequest, "This book has more "+field.key+" than MCP can show. Edit "+field.key+" in Delb instead.")
				}
			}
			return nil
		},
	)
	if err != nil {
		return nil, err
	}
	bookDetail, err := s.getBook(ctx, actor, bookID, false)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"book":           bookDetail,
		"storageWarning": storageWarning,
	}, nil
}

func (s *Service) setShelf(ctx context.Context, actor *Actor, shelfID, bookID string, present bool) (map[string]any, error) {
	action := "remove"
	if present {
		action = "add"
	}
	_, err := s.bookshelf.ChangeShelfBooks(
		ctx, actor.UserID, shelfID, []string{bookID}, action,
		func(tx *sql.Tx) error {
			return authorizeWrite(ctx, tx, actor, "personal")
		},
	)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"shelfId": shelfID,
		"bookId":  bookID,
		"present": present,
	}, nil
}

func (s *Service) logReadingProgress(ctx context.Context, actor *Actor, bookID string, progressPercent *float64, pageNumber *int64, when *books.ManualProgressTime) (*books.ManualProgressLog, error) {
	return books.RecordManualProgress(
		ctx, s.db, actor.UserID, bookID, progressPercent, pageNumber, when,
		func(tx *sql.Tx) error {
			return authorizeWrite(ctx, tx, actor, "personal")
		},
	)
}

func formatNullUnixSecISO(v sql.NullInt64) *string {
	if !v.Valid {
		return nil
	}
	s := time.Unix(v.Int64, 0).UTC().Format(iso8601Millis)
	return &s
}

func formatUnixSecPtrISO(v *int64) *string {
	if v == nil {
		return nil
	}
	s := time.Unix(*v, 0).UTC().Format(iso8601Millis)
	return &s
}
