package bookshelf

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/google/uuid"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
)

const (
	maxShelfBooksBodyBytes int64 = 8 * 1024 * 1024
	maxShelfNameLen              = 120
)

type personalShelfRow struct {
	ID        string
	OwnerID   string
	Name      string
	HasLayout bool
	Revision  int
	Geometry  string
	CreatedAt int64
}

type personalShelfVisibleRow struct {
	ID            string
	Title         string
	Pages         *int
	SpineRevision *string
	AuthorNames   []string
	Dimensions    *BookDimensions
	Placement     sql.NullString
	// Role is "editor" when the reader can change shared spine dimensions
	// and "viewer" otherwise.
	Role string
}

type personalShelfBookDTO struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Pages         *int     `json:"pages"`
	SpineRevision *string  `json:"spineRevision"`
	AuthorNames   []string `json:"authorNames"`
	CanResize     bool     `json:"canResize"`
}

type personalShelfSnapshot struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Revision    int                    `json:"revision"`
	Token       string                 `json:"token"`
	Arrangement *Bookshelf             `json:"arrangement"`
	Adjustments []string               `json:"adjustments"`
	CanEdit     bool                   `json:"canEdit"`
	Books       []personalShelfBookDTO `json:"books"`
}

func ownedPersonalShelf(ctx context.Context, q library.Queryable, userID, shelfID string) (*personalShelfRow, error) {
	var (
		row      personalShelfRow
		revNull  sql.NullInt64
		geomNull sql.NullString
	)
	err := q.QueryRowContext(ctx, `
		SELECT ps.id, ps.owner_id, ps.name, bl.revision, bl.layout, ps.created_at
		FROM personal_shelves ps
		LEFT JOIN bookshelf_layouts bl ON bl.scope_kind = 'personal' AND bl.scope_id = ps.id
		WHERE ps.id = ? AND ps.owner_id = ?
		LIMIT 1
	`, shelfID, userID).Scan(&row.ID, &row.OwnerID, &row.Name, &revNull, &geomNull, &row.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpapi.NewError(http.StatusNotFound, "Shelf not found")
	}
	if err != nil {
		return nil, err
	}
	if revNull.Valid && geomNull.Valid {
		row.HasLayout = true
		row.Revision = int(revNull.Int64)
		row.Geometry = geomNull.String
	} else {
		geomBytes, merr := json.Marshal(BookshelfGeometry(EmptyBookshelf()))
		if merr != nil {
			return nil, merr
		}
		row.HasLayout = false
		row.Revision = 0
		row.Geometry = string(geomBytes)
	}
	return &row, nil
}

func visiblePersonalShelfBooks(ctx context.Context, q library.Queryable, userID, shelfID string) ([]personalShelfVisibleRow, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT
			b.id,
			b.title,
			b.pages,
			(SELECT revision FROM book_spines INDEXED BY book_spines_book_revision_idx WHERE book_id = b.id),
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
			bsd.width,
			bsd.height,
			bsd.manual_width,
			bsd.manual_height,
			bsd.source_pages,
			psb.placement,
			(SELECT CASE WHEN u.role IN ('owner', 'admin', 'editor') THEN 'editor' ELSE 'viewer' END
			 FROM users u WHERE u.id = vb.user_id)
		FROM personal_shelf_books psb
		INNER JOIN books b ON b.id = psb.book_id
		INNER JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
		LEFT JOIN book_shelf_dimensions bsd ON bsd.book_id = b.id
		WHERE psb.shelf_id = ?
		ORDER BY psb.added_at ASC, psb.book_id ASC
		LIMIT ?
	`, userID, shelfID, BookshelfMaxBooks+1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]personalShelfVisibleRow, 0)
	for rows.Next() {
		var (
			r           personalShelfVisibleRow
			pages       sql.NullInt64
			spineRev    sql.NullString
			authorJSON  string
			dimW        sql.NullInt64
			dimH        sql.NullInt64
			dimManualW  sql.NullInt64
			dimManualH  sql.NullInt64
			dimSrcPages sql.NullInt64
		)
		if err := rows.Scan(
			&r.ID, &r.Title, &pages, &spineRev, &authorJSON,
			&dimW, &dimH, &dimManualW, &dimManualH, &dimSrcPages,
			&r.Placement, &r.Role,
		); err != nil {
			return nil, err
		}
		if pages.Valid {
			v := int(pages.Int64)
			r.Pages = &v
		}
		if spineRev.Valid {
			v := spineRev.String
			r.SpineRevision = &v
		}
		var names []string
		if err := json.Unmarshal([]byte(authorJSON), &names); err != nil || names == nil {
			names = []string{}
		}
		r.AuthorNames = names
		if dimW.Valid && dimH.Valid && dimManualW.Valid && dimManualH.Valid {
			d := &BookDimensions{
				Width:        int(dimW.Int64),
				Height:       int(dimH.Int64),
				ManualWidth:  dimManualW.Int64 != 0,
				ManualHeight: dimManualH.Int64 != 0,
			}
			if dimSrcPages.Valid {
				v := int(dimSrcPages.Int64)
				d.SourcePages = &v
			}
			r.Dimensions = d
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func resolvedShelfBookDimensions(row personalShelfVisibleRow) ShelfBook {
	if row.Dimensions != nil {
		return ShelfBook{
			ID:           row.ID,
			Width:        row.Dimensions.Width,
			Height:       row.Dimensions.Height,
			ManualWidth:  row.Dimensions.ManualWidth,
			ManualHeight: row.Dimensions.ManualHeight,
			SourcePages:  NormalizedPages(row.Dimensions.SourcePages),
		}
	}
	pages := NormalizedPages(row.Pages)
	return ShelfBook{
		ID:           row.ID,
		Width:        EstimatedWidth(pages),
		Height:       StableHeight(row.ID),
		ManualWidth:  false,
		ManualHeight: false,
		SourcePages:  pages,
	}
}

func (s *Service) personalShelfToken(shelfID string, rows []personalShelfVisibleRow) string {
	entries := make([][]any, len(rows))
	for i, r := range rows {
		entries[i] = []any{r.ID, r.Role, r.Pages, r.Dimensions}
	}
	payload, _ := json.Marshal([]any{shelfID, entries})
	mac := hmac.New(sha256.New, []byte(s.tokenSecret))
	_, _ = mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Service) personalShelfSnapshot(ctx context.Context, q library.Queryable, userID, shelfID string) (*personalShelfSnapshot, error) {
	shelf, err := ownedPersonalShelf(ctx, q, userID, shelfID)
	if err != nil {
		return nil, err
	}
	rows, err := visiblePersonalShelfBooks(ctx, q, userID, shelfID)
	if err != nil {
		return nil, err
	}
	if len(rows) > BookshelfMaxBooks {
		return nil, httpapi.NewError(http.StatusBadRequest, "This Shelf has too many books.")
	}

	members := make([]BookLayoutEntry, len(rows))
	for i, r := range rows {
		var pl *BookPlacementAnchor
		if r.Placement.Valid {
			pl = ParsePlacement([]byte(r.Placement.String))
		}
		members[i] = BookLayoutEntry{
			Book:      resolvedShelfBookDimensions(r),
			Placement: pl,
		}
	}

	arrangement, adjustments, err := ComposeBookshelfLayout([]byte(shelf.Geometry), members, shelf.ID)
	if err != nil {
		return nil, err
	}

	booksDTO := make([]personalShelfBookDTO, len(rows))
	for i, r := range rows {
		booksDTO[i] = personalShelfBookDTO{
			ID:            r.ID,
			Title:         r.Title,
			Pages:         r.Pages,
			SpineRevision: r.SpineRevision,
			AuthorNames:   r.AuthorNames,
			CanResize:     r.Role == "owner" || r.Role == "editor",
		}
	}

	return &personalShelfSnapshot{
		ID:          shelf.ID,
		Name:        shelf.Name,
		Revision:    shelf.Revision,
		Token:       s.personalShelfToken(shelfID, rows),
		Arrangement: arrangement,
		Adjustments: adjustments,
		CanEdit:     true,
		Books:       booksDTO,
	}, nil
}

func persistVisiblePlacements(ctx context.Context, q library.Queryable, shelfID string, layout *Bookshelf, rows []personalShelfVisibleRow) error {
	previous := make(map[string]*BookPlacementAnchor, len(rows))
	visibleIDs := make(map[string]struct{}, len(rows))
	for _, r := range rows {
		visibleIDs[r.ID] = struct{}{}
		if r.Placement.Valid {
			previous[r.ID] = ParsePlacement([]byte(r.Placement.String))
		}
	}

	type placementWrite struct {
		bookID    string
		placement string
	}
	var writes []placementWrite
	dormantFalse := false

	for _, bc := range layout.Bookcases {
		for _, sh := range bc.Shelves {
			for _, it := range sh.Items {
				anchors := make([]*BookPlacementAnchor, len(it.Books))
				for i, bk := range it.Books {
					anchors[i] = previous[bk.ID]
				}
				first := anchors[0]
				preserveStack := first != nil
				if preserveStack {
					for idx, p := range anchors {
						ox := 0
						if it.Books[idx].OffsetX != nil {
							ox = *it.Books[idx].OffsetX
						}
						if p == nil ||
							p.StackID != first.StackID ||
							p.CaseID != bc.ID ||
							p.ShelfID != sh.ID ||
							placementBookX(p) != it.X+ox ||
							p.Horizontal != it.Horizontal ||
							(idx > 0 && p.Order <= anchors[idx-1].Order) {
							preserveStack = false
							break
						}
					}
				}
				stackID := uuid.NewString()
				if preserveStack {
					stackID = first.StackID
				}
				for order, bk := range it.Books {
					ox := 0
					if bk.OffsetX != nil {
						ox = *bk.OffsetX
					}
					bx := it.X + ox
					ord := order
					if preserveStack {
						ord = anchors[order].Order
					}
					w := bk.Width
					h := bk.Height
					anchor := BookPlacementAnchor{
						CaseID:     bc.ID,
						ShelfID:    sh.ID,
						StackID:    stackID,
						X:          it.X,
						BookX:      &bx,
						Horizontal: it.Horizontal,
						Order:      ord,
						Width:      &w,
						Height:     &h,
						Dormant:    &dormantFalse,
					}
					encoded, err := json.Marshal(anchor)
					if err != nil {
						return err
					}
					writes = append(writes, placementWrite{
						bookID:    bk.ID,
						placement: string(encoded),
					})
				}
			}
		}
	}

	nowMs := time.Now().UTC().UnixMilli()
	for i := 0; i < len(writes); i += 100 {
		end := i + 100
		if end > len(writes) {
			end = len(writes)
		}
		batch := writes[i:end]
		values := make([]string, len(batch))
		args := make([]any, 0, len(batch)*4)
		for j, w := range batch {
			values[j] = "(?, ?, ?, ?)"
			args = append(args, shelfID, w.bookID, w.placement, nowMs)
		}
		if _, err := q.ExecContext(ctx, `
			INSERT INTO personal_shelf_books (shelf_id, book_id, placement, added_at)
			VALUES `+strings.Join(values, ",")+`
			ON CONFLICT(shelf_id, book_id) DO UPDATE SET placement = excluded.placement
		`, args...); err != nil {
			return err
		}
	}

	// Mark hidden (non-visible) members of this shelf as dormant so returning books
	// do not displace unchanged books.
	allRows, err := q.QueryContext(ctx, `
		SELECT book_id, placement FROM personal_shelf_books WHERE shelf_id = ?
	`, shelfID)
	if err != nil {
		return err
	}
	type dormantUpdate struct {
		bookID    string
		placement string
	}
	var dormantUpdates []dormantUpdate
	dormantTrue := true
	for allRows.Next() {
		var (
			bookID string
			plRaw  sql.NullString
		)
		if err := allRows.Scan(&bookID, &plRaw); err != nil {
			_ = allRows.Close()
			return err
		}
		if _, isVis := visibleIDs[bookID]; isVis {
			continue
		}
		if !plRaw.Valid {
			continue
		}
		pl := ParsePlacement([]byte(plRaw.String))
		if pl != nil && (pl.Dormant == nil || !*pl.Dormant) {
			pl.Dormant = &dormantTrue
			enc, err := json.Marshal(pl)
			if err != nil {
				_ = allRows.Close()
				return err
			}
			dormantUpdates = append(dormantUpdates, dormantUpdate{bookID: bookID, placement: string(enc)})
		}
	}
	if err := allRows.Close(); err != nil {
		return err
	}
	if err := allRows.Err(); err != nil {
		return err
	}

	for _, upd := range dormantUpdates {
		if _, err := q.ExecContext(ctx, `
			UPDATE personal_shelf_books SET placement = ? WHERE shelf_id = ? AND book_id = ?
		`, upd.placement, shelfID, upd.bookID); err != nil {
			return err
		}
	}
	return nil
}

func validateShelfName(raw string) (string, error) {
	clean := strings.TrimSpace(raw)
	if clean == "" || len(utf16.Encode([]rune(clean))) > maxShelfNameLen {
		return "", httpapi.NewError(http.StatusBadRequest, "Enter a Shelf name of up to 120 characters.")
	}
	return clean, nil
}

// ShelfPreviewDTO is a compact preview entry for a personal shelf listing.
type ShelfPreviewDTO struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// SpineRevision is set when the book has spine artwork.
	SpineRevision *string `json:"spineRevision"`
	// Pages and the stored bookshelf size let the dashboard's Shelf art size
	// each spine as the bookshelf does. ShelfWidth is set only for a width set
	// by hand; otherwise the width follows the current page count.
	Pages       *int `json:"pages"`
	ShelfWidth  *int `json:"shelfWidth"`
	ShelfHeight *int `json:"shelfHeight"`
}

func shelfPreview(row personalShelfVisibleRow) ShelfPreviewDTO {
	preview := ShelfPreviewDTO{ID: row.ID, Title: row.Title, SpineRevision: row.SpineRevision, Pages: row.Pages}
	if row.Dimensions != nil {
		height := row.Dimensions.Height
		preview.ShelfHeight = &height
		if row.Dimensions.ManualWidth {
			width := row.Dimensions.Width
			preview.ShelfWidth = &width
		}
	}
	return preview
}

// ShelfSummaryDTO mirrors server/utils/shelves/model.ts listShelves items.
type ShelfSummaryDTO struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Count    int               `json:"count"`
	Previews []ShelfPreviewDTO `json:"previews"`
	// PreviewCount counts the books eligible for dashboard art when requested.
	PreviewCount *int `json:"previewCount,omitempty"`
	// Pile is a random sample of the shelf's books for the dashboard's Pile
	// card art. It is present only when the request asks for one.
	Pile []ShelfPreviewDTO `json:"pile,omitempty"`
}

// Shelf preview counts: the Shelves page shows 4; the dashboard's card art can
// ask for up to 25 (the Wall tile's 5×5 grid). The random pile sample follows
// the reader's pile size, up to 250.
const (
	defaultShelfPreviews = 4
	maxShelfPreviews     = 25
	maxShelfPile         = 250
)

// ListShelves returns all personal shelves owned by userID with visible counts and previews.
func (s *Service) ListShelves(ctx context.Context, userID string) ([]ShelfSummaryDTO, error) {
	return s.listShelvesWithPreviews(ctx, userID, defaultShelfPreviews, 0, false)
}

// listShelvesWithPreviews is ListShelves with up to previewLimit preview books
// per shelf and, when pileLimit is positive, a random sample of up to
// pileLimit books per shelf.
func (s *Service) listShelvesWithPreviews(ctx context.Context, userID string, previewLimit, pileLimit int, dashboard bool) ([]ShelfSummaryDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	hidden := map[string]bool{}
	if dashboard {
		ids, err := library.DashboardHiddenBookIDs(ctx, tx, userID)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			hidden[id] = true
		}
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT id, name FROM personal_shelves WHERE owner_id = ? ORDER BY created_at ASC, id ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	type shelfBasic struct {
		id   string
		name string
	}
	var basics []shelfBasic
	for rows.Next() {
		var b shelfBasic
		if err := rows.Scan(&b.id, &b.name); err != nil {
			_ = rows.Close()
			return nil, err
		}
		basics = append(basics, b)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]ShelfSummaryDTO, 0, len(basics))
	for _, b := range basics {
		vis, err := visiblePersonalShelfBooks(ctx, tx, userID, b.id)
		if err != nil {
			return nil, err
		}
		count := len(vis)
		if len(hidden) > 0 {
			vis = slices.DeleteFunc(vis, func(book personalShelfVisibleRow) bool {
				return hidden[book.ID]
			})
		}
		var previewCount *int
		if dashboard {
			shown := len(vis)
			previewCount = &shown
		}
		limit := len(vis)
		if limit > previewLimit {
			limit = previewLimit
		}
		previews := make([]ShelfPreviewDTO, limit)
		for i := 0; i < limit; i++ {
			previews[i] = shelfPreview(vis[i])
		}
		var pile []ShelfPreviewDTO
		if pileLimit > 0 {
			pile = make([]ShelfPreviewDTO, 0, min(pileLimit, len(vis)))
			for _, i := range rand.Perm(len(vis))[:min(pileLimit, len(vis))] {
				pile = append(pile, shelfPreview(vis[i]))
			}
		}
		out = append(out, ShelfSummaryDTO{
			ID:           b.id,
			Name:         b.name,
			Count:        count,
			PreviewCount: previewCount,
			Previews:     previews,
			Pile:         pile,
		})
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

// GET /api/shelves
func (s *Service) handleListShelves(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID

	previews := defaultShelfPreviews
	if raw := r.URL.Query().Get("previews"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxShelfPreviews {
			httpapi.WriteError(w, http.StatusBadRequest, "Invalid previews count")
			return
		}
		previews = n
	}
	pile := 0
	if raw := r.URL.Query().Get("pile"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxShelfPile {
			httpapi.WriteError(w, http.StatusBadRequest, "Invalid pile count")
			return
		}
		pile = n
	}
	out, err := s.listShelvesWithPreviews(r.Context(), userID, previews, pile, r.URL.Query().Get("dashboard") == "1")
	if err != nil {
		s.writeErr(w, "GET /api/shelves failed", err)
		return
	}

	w.Header().Set("Cache-Control", "private, no-store")
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"shelves": out,
		},
	})
}

// POST /api/shelves
func (s *Service) handleCreateShelf(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID

	var body struct {
		Name json.RawMessage `json:"name"`
	}
	if err := httpapi.DecodeJSON(r, &body, httpapi.DefaultMaxBodyBytes, true); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	var nameRaw string
	if len(body.Name) == 0 || string(body.Name) == "null" || json.Unmarshal(body.Name, &nameRaw) != nil {
		httpapi.WriteError(w, http.StatusBadRequest, "Shelf name required")
		return
	}
	clean, err := validateShelfName(nameRaw)
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}

	id := uuid.NewString()
	nowMs := time.Now().UTC().UnixMilli()
	if _, err := s.db.ExecContext(r.Context(), `
		INSERT INTO personal_shelves (id, owner_id, name, created_at)
		VALUES (?, ?, ?, ?)
	`, id, userID, clean, nowMs); err != nil {
		s.writeErr(w, "POST /api/shelves insert failed", err)
		return
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"id":   id,
			"name": clean,
		},
	})
}

// GET /api/shelves/{id}
func (s *Service) handleGetShelf(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	shelfID := r.PathValue("id")
	if shelfID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Shelf required")
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.writeErr(w, "GET /api/shelves/{id} begin tx failed", err)
		return
	}
	defer func() { _ = tx.Rollback() }()

	snap, err := s.personalShelfSnapshot(r.Context(), tx, userID, shelfID)
	if err != nil {
		s.writeErr(w, "GET /api/shelves/{id} snapshot failed", err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.writeErr(w, "GET /api/shelves/{id} commit failed", err)
		return
	}

	w.Header().Set("Cache-Control", "private, no-store")
	httpapi.WriteJSON(w, http.StatusOK, snap)
}

// PATCH /api/shelves/{id}
func (s *Service) handlePatchShelf(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	shelfID := r.PathValue("id")

	var body struct {
		Name json.RawMessage `json:"name"`
	}
	if err := httpapi.DecodeJSON(r, &body, httpapi.DefaultMaxBodyBytes, true); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	var nameRaw string
	if shelfID == "" || len(body.Name) == 0 || string(body.Name) == "null" || json.Unmarshal(body.Name, &nameRaw) != nil {
		httpapi.WriteError(w, http.StatusBadRequest, "Shelf name required")
		return
	}
	clean, err := validateShelfName(nameRaw)
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.writeErr(w, "PATCH /api/shelves/{id} begin tx failed", err)
		return
	}
	defer func() { _ = tx.Rollback() }()

	shelf, err := ownedPersonalShelf(r.Context(), tx, userID, shelfID)
	if err != nil {
		s.writeErr(w, "PATCH /api/shelves/{id} auth failed", err)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE personal_shelves SET name = ? WHERE id = ?
	`, clean, shelfID); err != nil {
		s.writeErr(w, "PATCH /api/shelves/{id} update failed", err)
		return
	}
	if shelf.HasLayout {
		if _, err := tx.ExecContext(r.Context(), `
			UPDATE bookshelf_layouts SET revision = ?, updated_at = ? WHERE scope_kind = 'personal' AND scope_id = ?
		`, shelf.Revision+1, time.Now().UTC().UnixMilli(), shelfID); err != nil {
			s.writeErr(w, "PATCH /api/shelves/{id} update layout rev failed", err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		s.writeErr(w, "PATCH /api/shelves/{id} commit failed", err)
		return
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
}

// DELETE /api/shelves/{id}
func (s *Service) handleDeleteShelf(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	shelfID := r.PathValue("id")
	if shelfID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Shelf required")
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.writeErr(w, "DELETE /api/shelves/{id} begin tx failed", err)
		return
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := ownedPersonalShelf(r.Context(), tx, userID, shelfID); err != nil {
		s.writeErr(w, "DELETE /api/shelves/{id} auth failed", err)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM personal_shelf_books WHERE shelf_id = ?`, shelfID); err != nil {
		s.writeErr(w, "DELETE /api/shelves/{id} delete books failed", err)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM bookshelf_layouts WHERE scope_kind = 'personal' AND scope_id = ?`, shelfID); err != nil {
		s.writeErr(w, "DELETE /api/shelves/{id} delete layout failed", err)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM shelf_picture_assets WHERE scope_kind = 'personal' AND scope_id = ?`, shelfID); err != nil {
		s.writeErr(w, "DELETE /api/shelves/{id} delete pictures failed", err)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM personal_shelves WHERE id = ?`, shelfID); err != nil {
		s.writeErr(w, "DELETE /api/shelves/{id} delete shelf failed", err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.writeErr(w, "DELETE /api/shelves/{id} commit failed", err)
		return
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
}

// PUT /api/shelves/{id}
func (s *Service) handlePutShelf(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	shelfID := r.PathValue("id")

	raw, err := httpapi.ReadBodyBounded(r, maxBookshelfBodyBytes)
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	var fields map[string]json.RawMessage
	if shelfID == "" || len(strings.TrimSpace(string(raw))) == 0 || json.Unmarshal(raw, &fields) != nil || fields == nil {
		httpapi.WriteError(w, http.StatusBadRequest, "Invalid Shelf arrangement")
		return
	}

	revRaw, hasRev := fields["revision"]
	tokenRaw, hasToken := fields["token"]
	arrRaw, hasArr := fields["arrangement"]
	rev, revOK := parseSafeNonNegInt(revRaw)
	var token string
	tokenOK := hasToken && json.Unmarshal(tokenRaw, &token) == nil
	if !hasRev || !revOK || !tokenOK || !hasArr {
		httpapi.WriteError(w, http.StatusBadRequest, "Invalid Shelf arrangement")
		return
	}

	layout := ParseBookshelfJSON(arrRaw)
	if layout == nil {
		httpapi.WriteError(w, http.StatusBadRequest, "Invalid Shelf arrangement.")
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.writeErr(w, "PUT /api/shelves/{id} begin tx failed", err)
		return
	}
	defer func() { _ = tx.Rollback() }()

	shelf, err := ownedPersonalShelf(r.Context(), tx, userID, shelfID)
	if err != nil {
		s.writeErr(w, "PUT /api/shelves/{id} auth failed", err)
		return
	}
	rows, err := visiblePersonalShelfBooks(r.Context(), tx, userID, shelfID)
	if err != nil {
		s.writeErr(w, "PUT /api/shelves/{id} visible failed", err)
		return
	}
	if rev != shelf.Revision || token != s.personalShelfToken(shelfID, rows) {
		httpapi.WriteError(w, http.StatusConflict, "This Shelf or its books changed. Reload to continue.")
		return
	}

	if RawHasVersion2([]byte(shelf.Geometry)) && !RawHasVersion2(arrRaw) {
		httpapi.WriteError(w, http.StatusConflict, "This Shelf needs a newer version of Delb. Reload before saving.")
		return
	}

	if err := validatePictureAssets(r.Context(), tx, PictureScope{Kind: "personal", ID: shelfID}, layout); err != nil {
		s.writeErr(w, "PUT /api/shelves/{id} pictures failed", err)
		return
	}

	var placed []ShelfBook
	for _, bc := range layout.Bookcases {
		for _, sh := range bc.Shelves {
			for _, it := range sh.Items {
				placed = append(placed, it.Books...)
			}
		}
	}

	rowMap := make(map[string]personalShelfVisibleRow, len(rows))
	for _, row := range rows {
		rowMap[row.ID] = row
	}
	if len(placed) != len(rows) {
		httpapi.WriteError(w, http.StatusConflict, "This Shelf or its books changed. Reload to continue.")
		return
	}
	for _, bk := range placed {
		if _, ok := rowMap[bk.ID]; !ok {
			httpapi.WriteError(w, http.StatusConflict, "This Shelf or its books changed. Reload to continue.")
			return
		}
	}

	var updates []ShelfBook
	for _, bk := range placed {
		row := rowMap[bk.ID]
		old := resolvedShelfBookDimensions(row)
		if bk.Width != old.Width ||
			bk.Height != old.Height ||
			bk.ManualWidth != old.ManualWidth ||
			bk.ManualHeight != old.ManualHeight ||
			!equalIntPtr(bk.SourcePages, old.SourcePages) {
			if row.Role != "owner" && row.Role != "editor" {
				httpapi.WriteError(w, http.StatusForbidden, "You cannot resize this book.")
				return
			}
			if !equalIntPtr(bk.SourcePages, old.SourcePages) {
				httpapi.WriteError(w, http.StatusConflict, "This Shelf or its books changed. Reload to continue.")
				return
			}
			updates = append(updates, bk)
		}
	}

	if err := upsertBookShelfDimensions(r.Context(), tx, updates); err != nil {
		s.writeErr(w, "PUT /api/shelves/{id} dimensions failed", err)
		return
	}
	if err := persistVisiblePlacements(r.Context(), tx, shelfID, layout, rows); err != nil {
		s.writeErr(w, "PUT /api/shelves/{id} placements failed", err)
		return
	}

	geomBytes, err := json.Marshal(BookshelfGeometry(layout))
	if err != nil {
		s.writeErr(w, "PUT /api/shelves/{id} marshal geometry failed", err)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO bookshelf_layouts (scope_kind, scope_id, revision, layout, updated_at)
		VALUES ('personal', ?, ?, ?, ?)
		ON CONFLICT(scope_kind, scope_id) DO UPDATE SET
			revision = excluded.revision,
			layout = excluded.layout,
			updated_at = excluded.updated_at
	`, shelfID, shelf.Revision+1, string(geomBytes), time.Now().UTC().UnixMilli()); err != nil {
		s.writeErr(w, "PUT /api/shelves/{id} update shelf failed", err)
		return
	}

	updated, err := s.personalShelfSnapshot(r.Context(), tx, userID, shelfID)
	if err != nil {
		s.writeErr(w, "PUT /api/shelves/{id} reload snapshot failed", err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.writeErr(w, "PUT /api/shelves/{id} commit failed", err)
		return
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"revision": updated.Revision,
		"token":    updated.Token,
	})
}

// ChangeShelfBooks mirrors server/utils/shelves/model.ts changeShelfBooks.
func (s *Service) ChangeShelfBooks(
	ctx context.Context,
	userID, shelfID string,
	bookIDs []string,
	action string,
	authorize func(tx *sql.Tx) error,
) (*personalShelfSnapshot, error) {
	if action != "add" && action != "remove" {
		return nil, httpapi.NewError(http.StatusBadRequest, "Choose valid books.")
	}
	seen := make(map[string]struct{}, len(bookIDs))
	unique := make([]string, 0, len(bookIDs))
	for _, id := range bookIDs {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 || len(unique) > BookshelfMaxBooks {
		return nil, httpapi.NewError(http.StatusBadRequest, "Choose valid books.")
	}
	for _, id := range unique {
		if id == "" || len(id) > 128 {
			return nil, httpapi.NewError(http.StatusBadRequest, "Choose valid books.")
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if authorize != nil {
		if err := authorize(tx); err != nil {
			return nil, err
		}
	}
	shelf, err := ownedPersonalShelf(ctx, tx, userID, shelfID)
	if err != nil {
		return nil, err
	}

	authorized := make(map[string]struct{}, len(unique))
	for i := 0; i < len(unique); i += 400 {
		end := i + 400
		if end > len(unique) {
			end = len(unique)
		}
		chunk := unique[i:end]
		args := make([]any, 0, len(chunk)+1)
		args = append(args, userID)
		for _, id := range chunk {
			args = append(args, id)
		}
		rows, err := tx.QueryContext(ctx, `
			SELECT b.id
			FROM books b
			INNER JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
			WHERE b.id IN (`+makePlaceholders(len(chunk))+`)
		`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var bid string
			if err := rows.Scan(&bid); err != nil {
				_ = rows.Close()
				return nil, err
			}
			authorized[bid] = struct{}{}
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	if len(authorized) != len(unique) {
		return nil, httpapi.NewError(http.StatusNotFound, "One or more books are unavailable.")
	}

	if action == "add" {
		var existingCount int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM personal_shelf_books WHERE shelf_id = ?
		`, shelfID).Scan(&existingCount); err != nil {
			return nil, err
		}
		prevRows, err := tx.QueryContext(ctx, `
			SELECT book_id FROM personal_shelf_books WHERE shelf_id = ?
		`, shelfID)
		if err != nil {
			return nil, err
		}
		prevSet := make(map[string]struct{})
		for prevRows.Next() {
			var bid string
			if err := prevRows.Scan(&bid); err != nil {
				_ = prevRows.Close()
				return nil, err
			}
			prevSet[bid] = struct{}{}
		}
		if err := prevRows.Close(); err != nil {
			return nil, err
		}
		if err := prevRows.Err(); err != nil {
			return nil, err
		}

		additions := make([]string, 0, len(unique))
		for _, id := range unique {
			if _, exists := prevSet[id]; !exists {
				additions = append(additions, id)
			}
		}
		if existingCount+len(additions) > BookshelfMaxBooks {
			return nil, httpapi.NewError(http.StatusBadRequest, "This Shelf has too many books.")
		}
		nowMs := time.Now().UTC().UnixMilli()
		for i := 0; i < len(additions); i += 100 {
			end := i + 100
			if end > len(additions) {
				end = len(additions)
			}
			batch := additions[i:end]
			values := make([]string, len(batch))
			args := make([]any, 0, len(batch)*3)
			for j, bid := range batch {
				values[j] = "(?, ?, NULL, ?)"
				args = append(args, shelfID, bid, nowMs)
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO personal_shelf_books (shelf_id, book_id, placement, added_at)
				VALUES `+strings.Join(values, ",")+`
				ON CONFLICT DO NOTHING
			`, args...); err != nil {
				return nil, err
			}
		}
	} else {
		for i := 0; i < len(unique); i += 400 {
			end := i + 400
			if end > len(unique) {
				end = len(unique)
			}
			chunk := unique[i:end]
			args := make([]any, 0, len(chunk)+1)
			args = append(args, shelfID)
			for _, id := range chunk {
				args = append(args, id)
			}
			if _, err := tx.ExecContext(ctx, `
				DELETE FROM personal_shelf_books
				WHERE shelf_id = ? AND book_id IN (`+makePlaceholders(len(chunk))+`)
			`, args...); err != nil {
				return nil, err
			}
		}
	}

	if shelf.HasLayout {
		composed, err := s.personalShelfSnapshot(ctx, tx, userID, shelfID)
		if err != nil {
			return nil, err
		}
		visRows, err := visiblePersonalShelfBooks(ctx, tx, userID, shelfID)
		if err != nil {
			return nil, err
		}
		if err := persistVisiblePlacements(ctx, tx, shelfID, composed.Arrangement, visRows); err != nil {
			return nil, err
		}

		geomBytes, err := json.Marshal(BookshelfGeometry(composed.Arrangement))
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE bookshelf_layouts SET layout = ?, revision = ?, updated_at = ?
			WHERE scope_kind = 'personal' AND scope_id = ?
		`, string(geomBytes), shelf.Revision+1, time.Now().UTC().UnixMilli(), shelfID); err != nil {
			return nil, err
		}
	}

	finalSnap, err := s.personalShelfSnapshot(ctx, tx, userID, shelfID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return finalSnap, nil
}

// POST /api/shelves/{id}/books
func (s *Service) handlePostShelfBooks(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	shelfID := r.PathValue("id")

	raw, err := httpapi.ReadBodyBounded(r, maxShelfBooksBodyBytes)
	if err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	var fields map[string]json.RawMessage
	if shelfID == "" || len(strings.TrimSpace(string(raw))) == 0 || json.Unmarshal(raw, &fields) != nil || fields == nil {
		httpapi.WriteError(w, http.StatusBadRequest, "Choose valid books")
		return
	}

	var (
		rawBookIDs []any
		action     string
	)
	if json.Unmarshal(fields["bookIds"], &rawBookIDs) != nil ||
		json.Unmarshal(fields["action"], &action) != nil ||
		(action != "add" && action != "remove") {
		httpapi.WriteError(w, http.StatusBadRequest, "Choose valid books")
		return
	}

	bookIDs := make([]string, 0, len(rawBookIDs))
	for _, elem := range rawBookIDs {
		id, ok := elem.(string)
		if !ok {
			httpapi.WriteError(w, http.StatusBadRequest, "Choose valid books")
			return
		}
		bookIDs = append(bookIDs, id)
	}

	finalSnap, err := s.ChangeShelfBooks(r.Context(), userID, shelfID, bookIDs, action, nil)
	if err != nil {
		s.writeErr(w, "POST /api/shelves/{id}/books failed", err)
		return
	}

	httpapi.WriteJSON(w, http.StatusOK, finalSnap)
}

// GET /api/books/{id}/shelves
func (s *Service) handleGetBookShelves(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	bookID := r.PathValue("id")
	if bookID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing book.")
		return
	}

	var found string
	err := s.db.QueryRowContext(r.Context(), `
		SELECT b.id
		FROM books b
		INNER JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = ?
		WHERE b.id = ?
		LIMIT 1
	`, userID, bookID).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		httpapi.WriteError(w, http.StatusNotFound, "Book not found")
		return
	}
	if err != nil {
		s.writeErr(w, "GET /api/books/{id}/shelves book lookup failed", err)
		return
	}

	rows, err := s.db.QueryContext(r.Context(), `
		SELECT ps.id, ps.name, psb.book_id
		FROM personal_shelves ps
		LEFT JOIN personal_shelf_books psb ON psb.shelf_id = ps.id AND psb.book_id = ?
		WHERE ps.owner_id = ?
		ORDER BY ps.created_at ASC, ps.id ASC
	`, bookID, userID)
	if err != nil {
		s.writeErr(w, "GET /api/books/{id}/shelves query failed", err)
		return
	}
	defer func() { _ = rows.Close() }()

	type membershipDTO struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		ContainsBook bool   `json:"containsBook"`
	}
	out := make([]membershipDTO, 0)
	for rows.Next() {
		var (
			id     string
			name   string
			member sql.NullString
		)
		if err := rows.Scan(&id, &name, &member); err != nil {
			s.writeErr(w, "GET /api/books/{id}/shelves scan failed", err)
			return
		}
		out = append(out, membershipDTO{
			ID:           id,
			Name:         name,
			ContainsBook: member.Valid,
		})
	}
	if err := rows.Err(); err != nil {
		s.writeErr(w, "GET /api/books/{id}/shelves rows err", err)
		return
	}

	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie")
	httpapi.WriteJSON(w, http.StatusOK, out)
}

func makePlaceholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimRight(strings.Repeat("?,", n), ",")
}

// EnsureNamedShelf returns the ID of the user's personal shelf with this name,
// comparing names without regard to case, and creates the shelf when none exists.
func (s *Service) EnsureNamedShelf(ctx context.Context, userID, name string) (string, bool, error) {
	clean, err := validateShelfName(name)
	if err != nil {
		return "", false, err
	}
	var id string
	err = s.db.QueryRowContext(ctx, `
		SELECT id FROM personal_shelves
		WHERE owner_id = ? AND LOWER(name) = LOWER(?)
		ORDER BY created_at ASC LIMIT 1
	`, userID, clean).Scan(&id)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", false, err
	}
	id = uuid.NewString()
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO personal_shelves (id, owner_id, name, created_at)
		VALUES (?, ?, ?, ?)
	`, id, userID, clean, time.Now().UTC().UnixMilli()); err != nil {
		return "", false, err
	}
	return id, true, nil
}
