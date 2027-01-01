package bookshelf

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lancewilhelm/delb/internal/db/sqlutil"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
)

// shelfBookRow holds the book columns that both bookshelf catalogs read. Its
// JSON form is the book entry that both bookshelf responses send.
type shelfBookRow struct {
	ID            string  `json:"id"`
	Title         string  `json:"title"`
	Pages         *int    `json:"pages"`
	SpineRevision *string `json:"spineRevision"`
	// CoverVersion is the cache key of the book's cover, or null without one.
	CoverVersion *int64   `json:"coverVersion"`
	AuthorNames  []string `json:"authorNames"`
	// TitleSort, AuthorSort, Series, SeriesIndex, Published, and Genre let the editor gather and
	// order books. They are not part of the catalog token, because a change to
	// them does not affect a saved arrangement.
	TitleSort   string           `json:"titleSort"`
	AuthorSort  *string          `json:"authorSort"`
	Series      *shelfBookSeries `json:"series"`
	SeriesIndex *float64         `json:"seriesIndex"`
	Published   *string          `json:"published"`
	Genre       *string          `json:"genre"`
	Dimensions  *BookDimensions  `json:"-"`
}

type shelfBookSeries struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// shelfBookColumns selects, from books b and book_shelf_dimensions bsd, the
// columns that scanShelfBook reads.
const shelfBookColumns = `
	b.id,
	b.title,
	b.pages,
	(SELECT revision FROM book_spines INDEXED BY book_spines_book_revision_idx WHERE book_id = b.id),
	CASE WHEN TRIM(COALESCE(b.cover_image_path, '')) != '' THEN b.updated_at END,
	COALESCE(
		(SELECT json_group_array(name) FROM (
			SELECT a.name AS name
			FROM book_authors ba
			JOIN authors a ON a.id = ba.author_id
			WHERE ba.book_id = b.id
			ORDER BY COALESCE(ba.position, 10000), a.id
		)),
		'[]'
	),
	b.sort_title,
	(
		SELECT COALESCE(NULLIF(a.sort_name, ''), a.name)
		FROM book_authors ba
		JOIN authors a ON a.id = ba.author_id
		WHERE ba.book_id = b.id
		ORDER BY COALESCE(ba.position, 10000), a.id
		LIMIT 1
	),
	b.series_id,
	(SELECT name FROM series WHERE id = b.series_id),
	b.series_index,
	b.published,
	(
		SELECT g.name
		FROM book_genres bg
		JOIN genres g ON g.id = bg.genre_id
		WHERE bg.book_id = b.id
		ORDER BY g.name COLLATE NOCASE, g.id
		LIMIT 1
	),
	bsd.width,
	bsd.height,
	bsd.manual_width,
	bsd.manual_height,
	bsd.source_pages`

// scanShelfBook scans the shelfBookColumns of the current row, followed by extra.
func scanShelfBook(rows *sql.Rows, extra ...any) (shelfBookRow, error) {
	var (
		r           shelfBookRow
		pages       sql.NullInt64
		spineRev    sql.NullString
		coverVer    sql.NullInt64
		authorJSON  string
		authorSort  sql.NullString
		seriesID    sql.NullString
		seriesName  sql.NullString
		seriesIndex sql.NullFloat64
		published   sql.NullString
		genre       sql.NullString
		dimW        sql.NullInt64
		dimH        sql.NullInt64
		dimManualW  sql.NullInt64
		dimManualH  sql.NullInt64
		dimSrcPages sql.NullInt64
	)
	targets := append([]any{
		&r.ID, &r.Title, &pages, &spineRev, &coverVer, &authorJSON,
		&r.TitleSort, &authorSort, &seriesID, &seriesName, &seriesIndex, &published, &genre,
		&dimW, &dimH, &dimManualW, &dimManualH, &dimSrcPages,
	}, extra...)
	if err := rows.Scan(targets...); err != nil {
		return r, err
	}
	if pages.Valid {
		v := int(pages.Int64)
		r.Pages = &v
	}
	r.SpineRevision = sqlutil.NullStringPtr(spineRev)
	if coverVer.Valid {
		r.CoverVersion = &coverVer.Int64
	}
	r.AuthorSort = sqlutil.NullStringPtr(authorSort)
	r.Published = sqlutil.NullStringPtr(published)
	r.Genre = sqlutil.NullStringPtr(genre)
	if seriesID.Valid && seriesName.Valid {
		r.Series = &shelfBookSeries{ID: seriesID.String, Name: seriesName.String}
		if seriesIndex.Valid {
			r.SeriesIndex = &seriesIndex.Float64
		}
	}
	if err := json.Unmarshal([]byte(authorJSON), &r.AuthorNames); err != nil || r.AuthorNames == nil {
		r.AuthorNames = []string{}
	}
	r.Dimensions = dimensionsFromColumns(dimW, dimH, dimManualW, dimManualH, dimSrcPages)
	return r, nil
}

// readLibraryCatalog returns the books for the shared library bookshelf, oldest
// first, and how many books there are in total. It returns at most
// BookshelfMaxBooks of them. When userID is empty it covers every book;
// otherwise it covers only the books that userID can see.
func readLibraryCatalog(ctx context.Context, q library.Queryable, userID string) ([]shelfBookRow, int, error) {
	filter := ""
	args := []any{}
	if userID != "" {
		filter = "WHERE " + library.VisibleBookFilter("b")
		args = append(args, userID)
	}
	rows, err := q.QueryContext(ctx, `
		SELECT `+shelfBookColumns+`
		FROM books b
		LEFT JOIN book_shelf_dimensions bsd ON bsd.book_id = b.id
		`+filter+`
		ORDER BY b.created_at ASC, b.id ASC
		LIMIT ?
	`, append(slices.Clone(args), BookshelfMaxBooks+1)...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]shelfBookRow, 0)
	for rows.Next() {
		r, err := scanShelfBook(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(out) <= BookshelfMaxBooks {
		return out, len(out), nil
	}
	var total int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM books b `+filter, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	return out[:BookshelfMaxBooks], total, nil
}

func computeLibraryCatalogToken(catalog []shelfBookRow) string {
	type entry struct {
		ID         string          `json:"id"`
		Pages      *int            `json:"pages"`
		Dimensions *BookDimensions `json:"dimensions"`
	}
	items := make([]entry, len(catalog))
	for i, c := range catalog {
		items[i] = entry{
			ID:         c.ID,
			Pages:      c.Pages,
			Dimensions: c.Dimensions,
		}
	}
	encoded, _ := json.Marshal(items)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func upsertBookShelfDimensions(ctx context.Context, q library.Queryable, books []ShelfBook) error {
	for batch := range slices.Chunk(books, 100) {
		values := make([]string, len(batch))
		args := make([]any, 0, len(batch)*6)
		for j, b := range batch {
			values[j] = "(?, ?, ?, ?, ?, ?)"
			mw := 0
			if b.ManualWidth {
				mw = 1
			}
			mh := 0
			if b.ManualHeight {
				mh = 1
			}
			// database/sql binds a nil pointer as NULL.
			args = append(args, b.ID, b.Width, b.Height, mw, mh, b.SourcePages)
		}
		_, err := q.ExecContext(ctx, `
			INSERT INTO book_shelf_dimensions (book_id, width, height, manual_width, manual_height, source_pages)
			VALUES `+strings.Join(values, ",")+`
			ON CONFLICT(book_id) DO UPDATE SET
				width = excluded.width,
				height = excluded.height,
				manual_width = excluded.manual_width,
				manual_height = excluded.manual_height,
				source_pages = excluded.source_pages
		`, args...)
		if err != nil {
			return err
		}
	}
	return nil
}

// libraryBookshelfEditable reports whether userID can rearrange the shared
// library bookshelf. Editors with tag visibility rules cannot, because they
// do not see every book that the layout places.
func libraryBookshelfEditable(ctx context.Context, q library.Queryable, userID string) (bool, error) {
	canEdit, err := library.CanEditCatalog(ctx, q, userID)
	if err != nil || !canEdit {
		return false, err
	}
	restricted, err := library.HasTagRules(ctx, q, userID)
	if err != nil {
		return false, err
	}
	return !restricted, nil
}

type libraryArrangementRow struct {
	revision int
	raw      string
	exists   bool
}

func readLibraryArrangement(ctx context.Context, tx *sql.Tx) (libraryArrangementRow, error) {
	var row libraryArrangementRow
	err := tx.QueryRowContext(ctx, `
		SELECT revision, layout FROM bookshelf_layouts WHERE scope_kind = 'library' AND scope_id = ? LIMIT 1
	`, library.LibraryScopeID).Scan(&row.revision, &row.raw)
	switch {
	case err == nil:
		row.exists = true
	case errors.Is(err, sql.ErrNoRows):
		return libraryArrangementRow{}, nil
	}
	return row, err
}

func (s *Service) handleGetLibraryBookshelf(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID

	tx, err := s.db.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		s.writeErr(w, "GET /api/library/bookshelf begin tx failed", err)
		return
	}
	defer func() { _ = tx.Rollback() }()

	canEdit, err := libraryBookshelfEditable(r.Context(), tx, userID)
	if err != nil {
		s.writeErr(w, "GET /api/library/bookshelf auth failed", err)
		return
	}

	catalog, totalBooks, err := readLibraryCatalog(r.Context(), tx, userID)
	if err != nil {
		s.writeErr(w, "GET /api/library/bookshelf catalog failed", err)
		return
	}

	stored, err := readLibraryArrangement(r.Context(), tx)
	if err != nil {
		s.writeErr(w, "GET /api/library/bookshelf query failed", err)
		return
	}

	var layout *Bookshelf
	if stored.exists {
		layout = ParseBookshelfJSON([]byte(stored.raw))
	} else {
		layout = EmptyBookshelf()
	}
	if layout == nil {
		httpapi.WriteError(w, http.StatusInternalServerError, "The saved bookshelf could not be read.")
		return
	}

	dimByID := make(map[string]*BookDimensions, len(catalog))
	visible := make(map[string]struct{}, len(catalog))
	catalogBooks := make([]ShelfCatalogBook, len(catalog))
	for i, c := range catalog {
		dimByID[c.ID] = c.Dimensions
		visible[c.ID] = struct{}{}
		catalogBooks[i] = ShelfCatalogBook{
			ID:         c.ID,
			Pages:      c.Pages,
			Dimensions: c.Dimensions,
		}
	}

	placements := make([]BookLayoutEntry, 0)
	for bi := range layout.Bookcases {
		bc := &layout.Bookcases[bi]
		for si := range bc.Shelves {
			sh := &bc.Shelves[si]
			for ii := range sh.Items {
				it := &sh.Items[ii]
				for order := range it.Books {
					bk := &it.Books[order]
					oldW := bk.Width
					oldH := bk.Height
					if storedDim := dimByID[bk.ID]; storedDim != nil {
						bk.Width = storedDim.Width
						bk.Height = storedDim.Height
						bk.ManualWidth = storedDim.ManualWidth
						bk.ManualHeight = storedDim.ManualHeight
						bk.SourcePages = NormalizedPages(storedDim.SourcePages)
					}
					if _, ok := visible[bk.ID]; ok {
						bx := it.X + offsetX(*bk)
						placements = append(placements, BookLayoutEntry{
							Book: cloneShelfBook(*bk),
							Placement: &BookPlacementAnchor{
								CaseID:     bc.ID,
								ShelfID:    sh.ID,
								StackID:    bc.ID + "/" + sh.ID + "/" + strconv.Itoa(ii),
								X:          it.X,
								BookX:      &bx,
								Horizontal: it.Horizontal,
								Order:      order,
								Width:      &oldW,
								Height:     &oldH,
							},
						})
					}
				}
			}
		}
	}

	var repairedArr *Bookshelf
	var repairedAdj []string
	if ParseBookshelfStruct(layout) == nil {
		geomRaw, _ := json.Marshal(BookshelfGeometry(layout))
		repairedArr, repairedAdj, err = ComposeBookshelfLayout(geomRaw, placements, library.LibraryScopeID)
		if err != nil {
			httpapi.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	baseLayout := layout
	if repairedArr != nil {
		baseLayout = repairedArr
	}
	reconciled, needsAdjustment, _ := ReconcileBookshelf(baseLayout, catalogBooks)
	if ParseBookshelfStruct(reconciled) == nil {
		httpapi.WriteError(w, http.StatusBadRequest, "This library exceeds the supported bookshelf arrangement size.")
		return
	}

	if err := tx.Commit(); err != nil {
		s.writeErr(w, "GET /api/library/bookshelf commit failed", err)
		return
	}

	adjSet := make(map[string]struct{}, len(repairedAdj)+len(needsAdjustment))
	adjustments := make([]string, 0, len(repairedAdj)+len(needsAdjustment))
	for _, ids := range [][]string{repairedAdj, needsAdjustment} {
		for _, id := range ids {
			if _, ok := adjSet[id]; !ok {
				adjSet[id] = struct{}{}
				adjustments = append(adjustments, id)
			}
		}
	}

	w.Header().Set("Cache-Control", "private, no-store")
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"revision":       stored.revision,
		"token":          computeLibraryCatalogToken(catalog),
		"arrangement":    reconciled,
		"adjustments":    adjustments,
		"books":          catalog,
		"canEdit":        canEdit,
		"truncated":      totalBooks > len(catalog),
		"totalBookCount": totalBooks,
	})
}

// PUT /api/library/bookshelf
func (s *Service) handlePutLibraryBookshelf(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID

	raw, err := httpapi.ReadBodyBounded(r, maxBookshelfBodyBytes)
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	save, err := parseBookshelfSaveRequest(raw, "Invalid bookshelf request", "Invalid bookshelf arrangement.")
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	arrangement := save.arrangement

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.writeErr(w, "PUT /api/library/bookshelf begin tx failed", err)
		return
	}
	defer func() { _ = tx.Rollback() }()

	canEdit, err := libraryBookshelfEditable(r.Context(), tx, userID)
	if err != nil {
		s.writeErr(w, "PUT /api/library/bookshelf auth failed", err)
		return
	}
	if !canEdit {
		httpapi.WriteError(w, http.StatusForbidden, "Editor or administrator access without tag visibility rules is required.")
		return
	}

	catalog, _, err := readLibraryCatalog(r.Context(), tx, "")
	if err != nil {
		s.writeErr(w, "PUT /api/library/bookshelf catalog failed", err)
		return
	}

	stored, err := readLibraryArrangement(r.Context(), tx)
	if err != nil {
		s.writeErr(w, "PUT /api/library/bookshelf stored query failed", err)
		return
	}

	if stored.revision != save.revision || computeLibraryCatalogToken(catalog) != save.token {
		httpapi.WriteError(w, http.StatusConflict, "This bookshelf or its books changed. Reload to review the latest version.")
		return
	}

	if stored.exists && RawHasVersion2([]byte(stored.raw)) && !RawHasVersion2(save.rawArrangement) {
		httpapi.WriteError(w, http.StatusConflict, "This bookshelf needs a newer version of Delb. Reload before saving.")
		return
	}

	if err := validatePictureAssets(r.Context(), tx, PictureScope{Kind: "library", ID: library.LibraryScopeID}, arrangement); err != nil {
		s.writeErr(w, "PUT /api/library/bookshelf pictures failed", err)
		return
	}

	placed := placedBooks(arrangement)
	currentIDs := make(map[string]*BookDimensions, len(catalog))
	for _, c := range catalog {
		currentIDs[c.ID] = c.Dimensions
	}
	if len(placed) != len(currentIDs) {
		httpapi.WriteError(w, http.StatusConflict, "The library books changed. Reload to review the latest version.")
		return
	}
	for _, bk := range placed {
		if _, ok := currentIDs[bk.ID]; !ok {
			httpapi.WriteError(w, http.StatusConflict, "The library books changed. Reload to review the latest version.")
			return
		}
	}

	var changedDims []ShelfBook
	for _, bk := range placed {
		cur := currentIDs[bk.ID]
		if cur == nil ||
			cur.Width != bk.Width ||
			cur.Height != bk.Height ||
			cur.ManualWidth != bk.ManualWidth ||
			cur.ManualHeight != bk.ManualHeight ||
			!equalIntPtr(cur.SourcePages, bk.SourcePages) {
			changedDims = append(changedDims, bk)
		}
	}
	if err := upsertBookShelfDimensions(r.Context(), tx, changedDims); err != nil {
		s.writeErr(w, "PUT /api/library/bookshelf dimensions failed", err)
		return
	}

	nextRev := save.revision + 1
	encoded, err := json.Marshal(arrangement)
	if err != nil {
		s.writeErr(w, "PUT /api/library/bookshelf marshal failed", err)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO bookshelf_layouts (scope_kind, scope_id, revision, layout, updated_at)
		VALUES ('library', ?, ?, ?, ?)
		ON CONFLICT(scope_kind, scope_id) DO UPDATE SET
			revision = excluded.revision,
			layout = excluded.layout,
			updated_at = excluded.updated_at
	`, library.LibraryScopeID, nextRev, string(encoded), time.Now().UTC().UnixMilli()); err != nil {
		s.writeErr(w, "PUT /api/library/bookshelf upsert failed", err)
		return
	}

	updatedCatalog, _, err := readLibraryCatalog(r.Context(), tx, "")
	if err != nil {
		s.writeErr(w, "PUT /api/library/bookshelf reload failed", err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.writeErr(w, "PUT /api/library/bookshelf commit failed", err)
		return
	}

	w.Header().Set("Cache-Control", "private, no-store")
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"revision": nextRev,
		"token":    computeLibraryCatalogToken(updatedCatalog),
	})
}

func dimensionsFromColumns(width, height, manualWidth, manualHeight, sourcePages sql.NullInt64) *BookDimensions {
	if !width.Valid || !height.Valid || !manualWidth.Valid || !manualHeight.Valid {
		return nil
	}
	dimensions := &BookDimensions{
		Width:        int(width.Int64),
		Height:       int(height.Int64),
		ManualWidth:  manualWidth.Int64 != 0,
		ManualHeight: manualHeight.Int64 != 0,
	}
	if sourcePages.Valid {
		pages := int(sourcePages.Int64)
		dimensions.SourcePages = &pages
	}
	return dimensions
}
