package books

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/lancewilhelm/delb/internal/db/sqlutil"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
	"github.com/lancewilhelm/delb/internal/storage"
)

type entityKind string

const (
	entityAuthors    entityKind = "authors"
	entityPublishers entityKind = "publishers"
	entitySeries     entityKind = "series"
	entityTags       entityKind = "tags"
	entityGenres     entityKind = "genres"
)

// entityConfig describes one catalog entity and how it links to books:
// through a join table, or through a column on books when link is empty.
type entityConfig struct {
	table    string // entity table and URL segment
	singular string // used in messages and as the entity-books response key
	label    string // used in "not found" messages
	link     string // join table between books and the entity, or ""
	column   string // entity id column in link, or on books
	order    string // preview order in entity lists
	term     bool   // tags and genres: admin search uses instr and shows 8 results
}

const titlePreviewOrder = "v.title, v.book_id"

var entityConfigs = map[entityKind]entityConfig{
	entityAuthors:    {"authors", "author", "Author", "book_authors", "author_id", titlePreviewOrder, false},
	entityPublishers: {"publishers", "publisher", "Publisher", "", "publisher_id", titlePreviewOrder, false},
	entitySeries:     {"series", "series", "Series", "", "series_id", "COALESCE(v.series_index, 999999), " + titlePreviewOrder, false},
	entityTags:       {"tags", "tag", "Tag", "book_tags", "tag_id", titlePreviewOrder, true},
	entityGenres:     {"genres", "genre", "Genre", "book_genres", "genre_id", titlePreviewOrder, true},
}

// linkedKinds are the entities with a join table, in the order that bulk
// edits and book deletes visit them.
var linkedKinds = [...]entityKind{entityAuthors, entityGenres, entityTags}

// withKind adapts a handler that serves every entity kind to one route.
func withKind(kind entityKind, h func(http.ResponseWriter, *http.Request, entityKind)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { h(w, r, kind) }
}

// bookJoin joins books b to the entity's link table under the alias ba, bt,
// or bg, and returns the column that holds the entity id. Publishers and
// series need no join because books holds their id.
func (c entityConfig) bookJoin() (alias, join, ref string) {
	if c.link == "" {
		return "", "", "b." + c.column
	}
	alias = "b" + c.singular[:1]
	return alias, "INNER JOIN " + c.link + " " + alias + " ON " + alias + ".book_id = b.id", alias + "." + c.column
}

// visibleEntitySQL is true for an entity row that has a book the user (the
// one placeholder) can see.
func visibleEntitySQL(kind entityKind) string {
	c := entityConfigs[kind]
	alias, _, ref := c.bookJoin()
	from := "books b"
	if alias != "" {
		from = c.link + " " + alias + " INNER JOIN books b ON b.id = " + alias + ".book_id"
	}
	return `EXISTS (SELECT 1 FROM ` + from + ` INNER JOIN visible_books vb ON vb.book_id = b.id WHERE ` + ref + ` = ` + c.table + `.id AND vb.user_id = ?)`
}

var intStrRe = regexp.MustCompile(`^-?\d+$`)

func boundedIntStrict(raw string, fallback, minVal, maxVal int) int {
	if !intStrRe.MatchString(raw) {
		return fallback
	}
	return clampIntQuery(raw, minVal, maxVal, fallback)
}

// GET /api/authors, /api/publishers, /api/series, /api/tags, /api/genres
func (s *Service) handleListEntities(w http.ResponseWriter, r *http.Request, kind entityKind) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	q := r.URL.Query()
	query := entityListQuery{
		Search:       strings.TrimSpace(q.Get("search")),
		Limit:        boundedIntStrict(q.Get("limit"), 50, 1, 100),
		Offset:       boundedIntStrict(q.Get("offset"), 0, 0, 1000000000),
		PreviewLimit: boundedIntStrict(q.Get("previewLimit"), 8, -1, math.MaxInt32),
		ArtPreviews:  q.Get("artPreviews") == "1",
	}
	if query.ArtPreviews {
		// One tile uses at most the Wall's 5×5 grid of previews.
		query.PreviewLimit = boundedIntStrict(q.Get("previewLimit"), 25, 0, 25)
	}
	out, hasMore, err := s.listEntities(r.Context(), userID, kind, query)
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/"+string(kind)+" failed", "Failed to load "+string(kind), err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			string(kind): out,
			"hasMore":    hasMore,
		},
	})
}

// entityListQuery selects a page of an entity list. PreviewLimit -1 means
// every book. Without ArtPreviews, previews are only books with covers.
type entityListQuery struct {
	Search                      string
	Limit, Offset, PreviewLimit int
	ArtPreviews                 bool
}

type entityPreview struct {
	ID                string   `json:"id"`
	Title             string   `json:"title"`
	CoverImagePath    *string  `json:"coverImagePath"`
	CoverThumbnailURL string   `json:"coverThumbnailUrl"`
	SeriesIndex       *float64 `json:"seriesIndex"`
	UpdatedAt         string   `json:"updatedAt,omitempty"`
	Pages             *int64   `json:"pages,omitempty"`
	SpineRevision     *string  `json:"spineRevision,omitempty"`
	ShelfWidth        *int64   `json:"shelfWidth,omitempty"`
	ShelfHeight       *int64   `json:"shelfHeight,omitempty"`
}

// entitySummary is one author, publisher, series, tag, or genre with the
// number of its books that the reader can see.
type entitySummary struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	BookCount int             `json:"bookCount"`
	Books     []entityPreview `json:"books"`
}

// listEntities lists the entities that have at least one book the reader
// can see, in name order, and counts only those books. It mirrors
// server/utils/books/entity-list.ts + entity-list-query.ts.
func (s *Service) listEntities(ctx context.Context, userID string, kind entityKind, query entityListQuery) ([]entitySummary, bool, error) {
	cfg := entityConfigs[kind]
	_, join, ref := cfg.bookJoin()
	limit, artPreviews, previewLimit := query.Limit, query.ArtPreviews, query.PreviewLimit
	sqlQuery := `
		WITH visible AS (
			SELECT DISTINCT e.id, e.name, b.id AS book_id, b.title,
				b.cover_image_path, b.updated_at, b.series_index, b.pages
			FROM books b ` + join + ` JOIN ` + cfg.table + ` e ON e.id = ` + ref + `
			JOIN visible_books vb ON vb.book_id = b.id
			WHERE vb.user_id = ?
			  AND e.name GLOB ?
		), summaries AS (
			SELECT id, name, count(*) AS book_count FROM visible
			GROUP BY id, name ORDER BY name, id LIMIT ? OFFSET ?
		), ranked AS (
			SELECT v.*, row_number() OVER (PARTITION BY v.id ORDER BY ` + cfg.order + `) AS position
			FROM visible v JOIN (SELECT id FROM summaries ORDER BY name, id LIMIT ?) s ON s.id = v.id
			WHERE ? OR (v.cover_image_path IS NOT NULL AND trim(v.cover_image_path) != '')
		)
		SELECT s.id, s.name, s.book_count, r.book_id,
			r.title, r.cover_image_path, r.updated_at, r.series_index,
			CASE WHEN ? THEN r.pages END, sp.revision,
			CASE WHEN dim.manual_width = 1 THEN dim.width END, dim.height
		FROM summaries s LEFT JOIN ranked r ON r.id = s.id AND (? = -1 OR r.position <= ?)
		LEFT JOIN book_spines sp ON sp.book_id = r.book_id AND ?
		LEFT JOIN book_shelf_dimensions dim ON dim.book_id = r.book_id AND ?
		ORDER BY s.name, s.id, r.position
	`

	out := make([]entitySummary, 0)
	err := queryEach(ctx, s.db, sqlQuery, []any{
		userID, TitleFilterGlob(query.Search),
		limit + 1, query.Offset, limit, artPreviews,
		artPreviews, previewLimit, previewLimit, artPreviews, artPreviews,
	}, func(rows rowScanner) error {
		var (
			id, name    string
			bookCount   int
			bookID      sql.NullString
			title       sql.NullString
			cover       sql.NullString
			updatedAt   sql.NullInt64
			seriesIndex sql.NullFloat64
			pages       sql.NullInt64
			spine       sql.NullString
			shelfWidth  sql.NullInt64
			shelfHeight sql.NullInt64
		)
		if err := rows.Scan(&id, &name, &bookCount, &bookID, &title, &cover, &updatedAt, &seriesIndex, &pages, &spine, &shelfWidth, &shelfHeight); err != nil {
			return err
		}
		if len(out) == 0 || out[len(out)-1].ID != id {
			out = append(out, entitySummary{
				ID:        id,
				Name:      name,
				BookCount: bookCount,
				Books:     make([]entityPreview, 0),
			})
		}
		if !bookID.Valid || bookID.String == "" {
			return nil
		}
		preview := entityPreview{
			ID:            bookID.String,
			Title:         title.String,
			SeriesIndex:   sqlutil.NullFloat64Ptr(seriesIndex),
			Pages:         sqlutil.NullInt64Ptr(pages),
			SpineRevision: sqlutil.NullStringPtr(spine),
			ShelfWidth:    sqlutil.NullInt64Ptr(shelfWidth),
			ShelfHeight:   sqlutil.NullInt64Ptr(shelfHeight),
		}
		var msPtr *int64
		if updatedAt.Valid {
			ms := updatedAt.Int64 * 1000
			msPtr = &ms
			if artPreviews {
				preview.UpdatedAt = formatUnixSecISO(updatedAt.Int64)
			}
		}
		if cover.Valid && strings.TrimSpace(cover.String) != "" {
			preview.CoverImagePath = &cover.String
			preview.CoverThumbnailURL = storage.BuildBookCoverURL(bookID.String, msPtr, "thumb")
		}
		ent := &out[len(out)-1]
		ent.Books = append(ent.Books, preview)
		return nil
	})
	if err != nil {
		return nil, false, err
	}

	hasMore := len(out) > limit
	if hasMore {
		out = out[:limit]
	}
	return out, hasMore, nil
}

func scoreName(name, lowerNeedle string) float64 {
	lower := strings.ToLower(name)
	starts := 100.0
	if strings.HasPrefix(lower, lowerNeedle) {
		starts = 0.0
	}
	idx := strings.Index(lower, lowerNeedle)
	idxVal := 10000.0
	if idx >= 0 {
		idxVal = float64(idx)
	}
	nameLen := len(name)
	if nameLen > 10000 {
		nameLen = 10000
	}
	return starts + idxVal + float64(nameLen)/10000.0
}

func rankNamedRefs(rows []namedRef, rawNeedle string, take int) []namedRef {
	seen := make(map[string]struct{}, len(rows))
	unique := make([]namedRef, 0, len(rows))
	for _, r := range rows {
		if _, ok := seen[r.ID]; ok {
			continue
		}
		seen[r.ID] = struct{}{}
		unique = append(unique, r)
	}
	lowerNeedle := strings.ToLower(rawNeedle)
	type scored struct {
		ref   namedRef
		score float64
	}
	list := make([]scored, len(unique))
	for i, r := range unique {
		list[i] = scored{ref: r, score: scoreName(r.Name, lowerNeedle)}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score < list[j].score
		}
		if len(list[i].ref.Name) != len(list[j].ref.Name) {
			return len(list[i].ref.Name) < len(list[j].ref.Name)
		}
		return list[i].ref.Name < list[j].ref.Name
	})
	if len(list) > take {
		list = list[:take]
	}
	out := make([]namedRef, len(list))
	for i, s := range list {
		out[i] = s.ref
	}
	return out
}

// GET /api/{authors,publishers,series,tags,genres}/search
func (s *Service) handleAdminEntitySearch(w http.ResponseWriter, r *http.Request, kind entityKind) {
	// Nitro returns 401 if unauthenticated OR not admin/owner.
	swu, err := s.auth.Authenticate(w, r)
	if err != nil {
		s.writeErr(w, "entity search auth failed", err)
		return
	}
	if swu == nil || (swu.User.Role != "admin" && swu.User.Role != "owner") {
		httpapi.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	raw := strings.TrimSpace(r.URL.Query().Get("q"))
	if raw == "" {
		httpapi.WriteJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data":    map[string]any{"results": []any{}},
		})
		return
	}
	cfg := entityConfigs[kind]
	defaultLimit := 5
	if cfg.term {
		defaultLimit = 8
	}
	take := clampIntQuery(r.URL.Query().Get("limit"), 1, 20, defaultLimit)
	results, err := s.searchEntities(r.Context(), swu.User.ID, kind, raw, take, cfg.term)
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/"+cfg.table+"/search failed", "Failed to search "+cfg.table, err)
		return
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    map[string]any{"results": results},
	})
}

// searchEntities returns up to take entities of kind that the user can see
// and whose names start with or contain raw, best match first. byTerm matches
// with instr instead of LIKE.
func (s *Service) searchEntities(ctx context.Context, userID string, kind entityKind, raw string, take int, byTerm bool) ([]namedRef, error) {
	containsLimit := max(take*5, 25)
	needle := EscapeLike(raw)
	searches := []struct {
		where string
		arg   string
		limit int
	}{
		{`name LIKE ? ESCAPE '\'`, needle + "%", take},
		{`name LIKE ? ESCAPE '\'`, "%" + needle + "%", containsLimit},
	}
	if byTerm {
		searches[0].where, searches[0].arg = "instr(lower(name), lower(?)) = 1", raw
		searches[1].where, searches[1].arg = "instr(lower(name), lower(?)) > 0", raw
	}
	vis := visibleEntitySQL(kind)
	merged := make([]namedRef, 0, take+containsLimit)
	for _, search := range searches {
		query := `SELECT id, name FROM ` + entityConfigs[kind].table + ` WHERE ` + search.where + ` AND ` + vis + ` LIMIT ?`
		if err := queryEach(ctx, s.db, query, []any{search.arg, userID, search.limit}, func(rows rowScanner) error {
			ref, err := scanNamedRef(rows)
			merged = append(merged, ref)
			return err
		}); err != nil {
			return nil, err
		}
	}
	return rankNamedRefs(merged, raw, take), nil
}

// searchShelves returns up to take of userID's own shelves whose names contain
// raw, best match first. Shelves are personal, so nobody else's ever match.
func (s *Service) searchShelves(ctx context.Context, userID, raw string, take int) ([]namedRef, error) {
	shelves, err := queryList(ctx, s.db, `
		SELECT id, name FROM personal_shelves
		WHERE owner_id = ? AND name LIKE ? ESCAPE '\'
	`, []any{userID, "%" + EscapeLike(raw) + "%"}, scanNamedRef)
	if err != nil {
		return nil, err
	}
	return rankNamedRefs(shelves, raw, take), nil
}

// GET /api/{authors,publishers,tags,genres}/{id}/books
func (s *Service) handleListEntityBooks(w http.ResponseWriter, r *http.Request, kind entityKind) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	cfg := entityConfigs[kind]
	visKind := cfg.singular
	entityID := r.PathValue("id")
	if entityID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing "+visKind+" id")
		return
	}

	q := r.URL.Query()
	limit := clampIntQuery(q.Get("limit"), 1, 200, 48)
	sortKey := NormalizeSortKey(q.Get("sort"))
	sortDir := NormalizeSortDir(q.Get("sortDir"), sortKey)
	ordering := BuildBookSort(sortKey, sortDir, DecodeCursor(q.Get("cursor")))

	var entity namedRef
	err := s.db.QueryRowContext(r.Context(), `
		SELECT id, name FROM `+cfg.table+` WHERE id = ? AND `+visibleEntitySQL(kind)+` LIMIT 1
	`, entityID, userID).Scan(&entity.ID, &entity.Name)
	if errors.Is(err, sql.ErrNoRows) {
		httpapi.WriteError(w, http.StatusNotFound, cfg.label+" not found")
		return
	}
	if err != nil {
		s.writeErrWithFallback(w, "entity books lookup failed", "Failed to fetch "+visKind+" books", err)
		return
	}

	_, joinSQL, ref := cfg.bookJoin()

	var args []any
	if sortKey == SortDateFinished {
		joinSQL += FinishedJoinSQL
		args = append(args, userID)
	}
	where := []string{ref + " = ?", library.VisibleBookFilter("b")}
	page, nextCursor, err := s.queryBookPage(r.Context(), userID, sortKey, ordering, limit, false, joinSQL, where, append(args, entityID, userID))
	if err != nil {
		s.writeErrWithFallback(w, "entity books query failed", "Failed to fetch "+visKind+" books", err)
		return
	}
	enriched, err := enrichBookViewPage(r.Context(), s.db, page, userID)
	if err != nil {
		s.writeErrWithFallback(w, "entity books enrich failed", "Failed to fetch "+visKind+" books", err)
		return
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			visKind:      entity,
			"books":      enriched,
			"nextCursor": nextCursor,
		},
	})
}

// seriesBookJSON adds the reader's own latest progress to a listed book. Only
// a book that they are reading has one.
type seriesBookJSON struct {
	enrichedBookListItemJSON
	ProgressPercent *float64 `json:"progressPercent"`
}

// GET /api/series/{id}/books returns every book of the series that the reader
// can see, in series order. It is not paged: the page and the reader both look
// for missing numbers, and a partial list would report false ones.
func (s *Service) handleListSeriesBooks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	seriesID := r.PathValue("id")
	if seriesID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing series id")
		return
	}

	var seriesMeta namedRef
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name FROM series WHERE id = ? AND `+visibleEntitySQL(entitySeries)+` LIMIT 1
	`, seriesID, userID).Scan(&seriesMeta.ID, &seriesMeta.Name)
	if errors.Is(err, sql.ErrNoRows) {
		httpapi.WriteError(w, http.StatusNotFound, "Series not found")
		return
	}
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/series/{id}/books lookup failed", "Failed to fetch series books", err)
		return
	}

	books, err := s.listSeriesBooks(ctx, userID, seriesID)
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/series/{id}/books failed", "Failed to fetch series books", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    map[string]any{"series": seriesMeta, "books": books},
	})
}

func (s *Service) listSeriesBooks(ctx context.Context, userID, seriesID string) ([]seriesBookJSON, error) {
	rows, err := queryList(ctx, s.db, `
		SELECT `+bookSelectColumns+`
		FROM books b
		WHERE b.series_id = ? AND `+library.VisibleBookFilter("b")+`
		ORDER BY b.series_index IS NULL, b.series_index, b.title, b.id
	`, []any{seriesID, userID}, scanBookRow)
	if err != nil {
		return nil, err
	}
	enriched, err := enrichBookViewPage(ctx, s.db, rows, userID)
	if err != nil {
		return nil, err
	}
	books := make([]seriesBookJSON, len(enriched))
	for i, book := range enriched {
		books[i].enrichedBookListItemJSON = book
		if book.Status == nil || *book.Status != "reading" {
			continue
		}
		state, err := loadReadingProgress(ctx, s.db, userID, book.ID, 1)
		if err != nil {
			return nil, err
		}
		if state.latest != nil {
			books[i].ProgressPercent = &state.latest.ProgressPercent
		}
	}
	return books, nil
}

// DELETE /api/tags/{id}, /api/genres/{id}
func (s *Service) handleDeleteCatalogTerm(w http.ResponseWriter, r *http.Request, kind entityKind) {
	user := httpapi.SessionFromContext(r.Context()).User
	if user.Role != "admin" && user.Role != "owner" {
		httpapi.WriteError(w, http.StatusForbidden, "Forbidden")
		return
	}
	sourceID := r.PathValue("id")
	if sourceID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Missing "+entityConfigs[kind].singular+" id")
		return
	}
	if _, err := mutateCatalogTerm(r.Context(), s.db, user.ID, kind, "delete", sourceID, ""); err != nil {
		s.writeErr(w, "DELETE /api/"+string(kind)+"/{id} failed", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true})
}

// maxEntityNameLength is the longest name, in UTF-16 code units, that an
// administrator can give an author, series, publisher, tag, or genre.
const maxEntityNameLength = 500

// PATCH /api/{authors,publishers,series,tags,genres}/{id}
func (s *Service) handleRenameEntity(w http.ResponseWriter, r *http.Request, kind entityKind) {
	user := httpapi.SessionFromContext(r.Context()).User
	if !library.IsAdminRole(user.Role) {
		httpapi.WriteError(w, http.StatusForbidden, "Forbidden")
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := httpapi.DecodeJSON(r, &body, httpapi.DefaultMaxBodyBytes, true); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	name := normalizeSpaces(body.Name)
	if name == "" || utf16Len(name) > maxEntityNameLength {
		httpapi.WriteError(w, http.StatusBadRequest, "Enter a name of up to 500 characters")
		return
	}
	id := r.PathValue("id")
	bookIDs, err := renameEntity(r.Context(), s.db, user.ID, kind, id, name)
	if err != nil {
		s.writeErr(w, "PATCH /api/"+string(kind)+"/{id} failed", err)
		return
	}
	s.syncBookFiles(r.Context(), user.ID, bookIDs)
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    namedRef{ID: id, Name: name},
	})
}

// renameEntity returns the books that have the entity.
func renameEntity(ctx context.Context, db *sql.DB, userID string, kind entityKind, id, name string) ([]string, error) {
	cfg := entityConfigs[kind]
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := requireVisibleEntity(ctx, tx, userID, kind, id); err != nil {
		return nil, err
	}
	// Names that differ only in case are the same name to a reader.
	rows, err := queryStringColumn(ctx, tx, `SELECT name FROM `+cfg.table+` WHERE lower(name) = lower(?) AND id <> ? LIMIT 1`, name, id)
	if err != nil {
		return nil, err
	}
	if len(rows) > 0 {
		return nil, httpapi.NewError(http.StatusConflict, "“"+rows[0]+"” already exists. Use Merge "+cfg.singular+" to combine them.")
	}
	now := time.Now().UTC().Unix()
	set, args := "name = ?, updated_at = ?", []any{name, now}
	if kind == entityAuthors {
		set += ", sort_name = ?"
		args = append(args, MakeAuthorSortKey(name))
	}
	if _, err := tx.ExecContext(ctx, `UPDATE `+cfg.table+` SET `+set+` WHERE id = ?`, append(args, id)...); err != nil {
		return nil, err
	}
	bookIDs, err := touchEntityBooks(ctx, tx, cfg, id, now)
	if err != nil {
		return nil, err
	}
	return bookIDs, tx.Commit()
}

func requireVisibleEntity(ctx context.Context, tx *sql.Tx, userID string, kind entityKind, id string) error {
	cfg := entityConfigs[kind]
	var existing string
	err := tx.QueryRowContext(ctx, `SELECT id FROM `+cfg.table+` WHERE id = ? AND `+visibleEntitySQL(kind)+` LIMIT 1`, id, userID).Scan(&existing)
	if errors.Is(err, sql.ErrNoRows) {
		return httpapi.NewError(http.StatusNotFound, cfg.label+" not found")
	}
	return err
}

// touchEntityBooks marks every book that has the entity as updated, and
// returns their ids.
func touchEntityBooks(ctx context.Context, tx *sql.Tx, cfg entityConfig, id string, now int64) ([]string, error) {
	in := `id IN (SELECT book_id FROM ` + cfg.link + ` WHERE ` + cfg.column + ` = ?)`
	if cfg.link == "" {
		in = cfg.column + ` = ?`
	}
	return queryStringColumn(ctx, tx, `UPDATE books SET updated_at = ? WHERE `+in+` RETURNING id`, now, id)
}

// syncBookFiles queues the update that writes catalog metadata into the files
// of each book. The catalog change is already saved, so a failure only logs.
func (s *Service) syncBookFiles(ctx context.Context, userID string, bookIDs []string) {
	ctx = context.WithoutCancel(ctx)
	for _, id := range bookIDs {
		if _, _, err := s.EnqueueMetadataSync(ctx, id, userID); err != nil {
			s.logger.WarnContext(ctx, "catalog change: failed to enqueue file metadata sync", "bookId", id, "error", err)
		}
	}
}

// POST /api/{authors,publishers,series,tags,genres}/{id}/merge
func (s *Service) handleMergeCatalogTerm(w http.ResponseWriter, r *http.Request, kind entityKind) {
	user := httpapi.SessionFromContext(r.Context()).User
	if user.Role != "admin" && user.Role != "owner" {
		httpapi.WriteError(w, http.StatusForbidden, "Forbidden")
		return
	}
	sourceID := r.PathValue("id")

	var body map[string]json.RawMessage
	if err := httpapi.DecodeJSON(r, &body, httpapi.DefaultMaxBodyBytes, true); err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, "Source and destination are required")
		return
	}
	var targetID string
	if body != nil {
		if rawTarget, ok := body["targetId"]; ok && strings.TrimSpace(string(rawTarget)) != "null" {
			var t string
			if json.Unmarshal(rawTarget, &t) == nil {
				targetID = strings.TrimSpace(t)
			}
		}
	}
	if sourceID == "" || targetID == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Source and destination are required")
		return
	}
	bookIDs, err := mutateCatalogTerm(r.Context(), s.db, user.ID, kind, "merge", sourceID, targetID)
	if err != nil {
		s.writeErr(w, "POST /api/"+string(kind)+"/{id}/merge failed", err)
		return
	}
	s.syncBookFiles(r.Context(), user.ID, bookIDs)
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    map[string]string{"targetId": targetID},
	})
}

// mutateCatalogTerm deletes an entity, or merges it into another one. A merge
// returns the books that it changed.
func mutateCatalogTerm(ctx context.Context, db *sql.DB, userID string, kind entityKind, op, sourceID, targetID string) ([]string, error) {
	cfg := entityConfigs[kind]
	if op == "merge" && sourceID == targetID {
		return nil, httpapi.NewError(http.StatusBadRequest, "Choose a different destination "+cfg.singular)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	checkIDs := []string{sourceID}
	if op == "merge" {
		checkIDs = append(checkIDs, targetID)
	}
	for _, id := range checkIDs {
		if err := requireVisibleEntity(ctx, tx, userID, kind, id); err != nil {
			return nil, err
		}
	}

	if kind == entityTags {
		if err := moveTagRules(ctx, tx, op, sourceID, targetID); err != nil {
			return nil, err
		}
	}
	var bookIDs []string
	if op == "merge" {
		bookIDs, err = touchEntityBooks(ctx, tx, cfg, sourceID, time.Now().UTC().Unix())
		if err != nil {
			return nil, err
		}
		if err := moveEntityBooks(ctx, tx, kind, sourceID, targetID); err != nil {
			return nil, err
		}
		if err := moveSavedFilters(ctx, tx, sourceID, targetID); err != nil {
			return nil, err
		}
		if err := moveDismissedNames(ctx, tx, kind, sourceID, targetID); err != nil {
			return nil, err
		}
	}
	if cfg.link != "" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+cfg.link+` WHERE `+cfg.column+` = ?`, sourceID); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+cfg.table+` WHERE id = ?`, sourceID); err != nil {
		return nil, err
	}
	return bookIDs, tx.Commit()
}

// moveEntityBooks gives every book of the source entity to the target. A book
// keeps its series number, and an author keeps the earlier place in the credit
// order when the book already has both authors.
func moveEntityBooks(ctx context.Context, tx *sql.Tx, kind entityKind, sourceID, targetID string) error {
	cfg := entityConfigs[kind]
	var err error
	switch {
	case cfg.link == "":
		_, err = tx.ExecContext(ctx, `UPDATE books SET `+cfg.column+` = ? WHERE `+cfg.column+` = ?`, targetID, sourceID)
	case kind == entityAuthors:
		_, err = tx.ExecContext(ctx, `
			INSERT INTO book_authors (book_id, author_id, position)
			SELECT book_id, ?, position FROM book_authors WHERE author_id = ?
			ON CONFLICT(book_id, author_id) DO UPDATE SET
				position = min(coalesce(position, excluded.position), coalesce(excluded.position, position))
		`, targetID, sourceID)
	default:
		_, err = tx.ExecContext(ctx, `
			INSERT INTO `+cfg.link+` (book_id, `+cfg.column+`)
			SELECT book_id, ? FROM `+cfg.link+` WHERE `+cfg.column+` = ?
			ON CONFLICT(book_id, `+cfg.column+`) DO NOTHING
		`, targetID, sourceID)
	}
	return err
}

// moveTagRules keeps tag visibility rules intact when a tag goes away. A merge
// moves the rules to the destination tag, and a block rule wins if a user had
// both modes. A delete is refused while any rule uses the tag.
func moveTagRules(ctx context.Context, tx *sql.Tx, op, sourceID, targetID string) error {
	if op != "merge" {
		var used int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM user_tag_rules WHERE tag_id = ? LIMIT 1`, sourceID).Scan(&used)
		if err == nil {
			return httpapi.NewError(http.StatusConflict, "Tag visibility rules use this tag. Remove it from those rules first.")
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return nil
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO user_tag_rules (user_id, tag_id, mode, created_at)
		SELECT user_id, ?, mode, created_at FROM user_tag_rules WHERE tag_id = ?
		ON CONFLICT(user_id, tag_id) DO UPDATE SET
			mode = CASE WHEN user_tag_rules.mode = 'block' OR excluded.mode = 'block' THEN 'block' ELSE 'allow' END
	`, targetID, sourceID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM user_tag_rules WHERE tag_id = ?`, sourceID)
	return err
}

var (
	isbnPrefixRe    = regexp.MustCompile(`(?i)^\s*isbn(?:-?1[03])?\s*[:#]?\s*`)
	startsISBNRe    = regexp.MustCompile(`(?i)^\s*isbn`)
	isbnLikeCharsRe = regexp.MustCompile(`^[0-9Xx\-\s]{10,}$`)
	isbn13DigitsRe  = regexp.MustCompile(`^[0-9]{13}$`)
	isbn10DigitsRe  = regexp.MustCompile(`^[0-9X]{10}$`)
)

func normalizeSearchIdentCandidate(input string) string {
	stripped := strings.TrimSpace(isbnPrefixRe.ReplaceAllString(input, ""))
	return strings.ToUpper(nonAlnumRe.ReplaceAllString(stripped, ""))
}

// GET /api/search
func (s *Service) handleGlobalSearch(w http.ResponseWriter, r *http.Request) {
	userID := httpapi.SessionFromContext(r.Context()).User.ID
	q := r.URL.Query()
	raw := strings.TrimSpace(q.Get("q"))
	perBucketLimit := clampIntQuery(q.Get("limit"), 1, 50, 8)

	if raw == "" {
		httpapi.WriteJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"data": map[string]any{
				"q":              raw,
				"perBucketLimit": perBucketLimit,
				"buckets": map[string]any{
					"books":      []any{},
					"authors":    []any{},
					"series":     []any{},
					"publishers": []any{},
					"genres":     []any{},
					"tags":       []any{},
					"shelves":    []any{},
				},
			},
		})
		return
	}

	needle := EscapeLike(raw)
	prefix := needle + "%"
	contains := "%" + needle + "%"
	lowerNeedle := strings.ToLower(raw)

	normIdent := normalizeSearchIdentCandidate(raw)
	isProbIdent := startsISBNRe.MatchString(raw) ||
		isbnLikeCharsRe.MatchString(raw) ||
		isbn13DigitsRe.MatchString(normIdent) ||
		isbn10DigitsRe.MatchString(normIdent)

	// ---- Books bucket
	booksBucket := make([]map[string]any, 0)
	{
		type searchBookRow struct {
			id         string
			title      string
			published  sql.NullString
			createdAt  int64
			updatedAt  int64
			cover      sql.NullString
			matchKind  string
			matchedVal string
		}

		colArgs := []any{userID}

		var merged []searchBookRow
		appendBookQuery := func(query string, extraArgs []any, matchKind string, hasMatchedVal bool) error {
			args := append(append([]any(nil), colArgs...), extraArgs...)
			return queryEach(r.Context(), s.db, query, args, func(rows rowScanner) error {
				var r searchBookRow
				r.matchKind = matchKind
				if hasMatchedVal {
					var mv sql.NullString
					if err := rows.Scan(&r.id, &r.title, &r.published, &r.createdAt, &r.updatedAt, &r.cover, &mv); err != nil {
						return err
					}
					r.matchedVal = mv.String
				} else {
					if err := rows.Scan(&r.id, &r.title, &r.published, &r.createdAt, &r.updatedAt, &r.cover); err != nil {
						return err
					}
				}
				merged = append(merged, r)
				return nil
			})
		}

		limPrefix := max(perBucketLimit*8, 80)
		limContains := max(perBucketLimit*12, 120)

		const titleQuery = `
			SELECT b.id, b.title, b.published, b.created_at, b.updated_at, b.cover_image_path
			FROM books b
			INNER JOIN visible_books vb ON vb.book_id = b.id
			WHERE vb.user_id = ? AND b.title LIKE ? ESCAPE '\'
			LIMIT ?
		`
		if err := appendBookQuery(titleQuery, []any{prefix, limPrefix}, "titlePrefix", false); err != nil {
			s.writeErrWithFallback(w, "GET /api/search title prefix failed", "Failed to search", err)
			return
		}
		if err := appendBookQuery(titleQuery, []any{contains, limContains}, "titleContains", false); err != nil {
			s.writeErrWithFallback(w, "GET /api/search title contains failed", "Failed to search", err)
			return
		}
		if err := appendBookQuery(`
			SELECT b.id, b.title, b.published, b.created_at, b.updated_at, b.cover_image_path
			FROM books b
			INNER JOIN visible_books vb ON vb.book_id = b.id
			INNER JOIN book_authors ba ON ba.book_id = b.id
			INNER JOIN authors a ON a.id = ba.author_id
			WHERE vb.user_id = ? AND a.name LIKE ? ESCAPE '\'
			LIMIT ?
		`, []any{contains, limContains}, "author", false); err != nil {
			s.writeErrWithFallback(w, "GET /api/search author match failed", "Failed to search", err)
			return
		}
		if isProbIdent && len(normIdent) >= 4 {
			limIdent := max(perBucketLimit*20, 200)
			if err := appendBookQuery(`
				SELECT b.id, b.title, b.published, b.created_at, b.updated_at, b.cover_image_path, bi.value
				FROM books b
				INNER JOIN visible_books vb ON vb.book_id = b.id
				INNER JOIN book_identifiers bi ON bi.book_id = b.id
				WHERE vb.user_id = ? AND UPPER(bi.value) LIKE ? ESCAPE '\'
				LIMIT ?
			`, []any{"%" + EscapeLike(normIdent) + "%", limIdent}, "identifier", true); err != nil {
				s.writeErrWithFallback(w, "GET /api/search ident match failed", "Failed to search", err)
				return
			}
		}

		matchPriority := func(r searchBookRow) int {
			switch r.matchKind {
			case "identifier":
				ident := normalizeSearchIdentCandidate(r.matchedVal)
				if ident != "" && ident == normIdent {
					return 0
				}
				if ident != "" && normIdent != "" && strings.HasPrefix(ident, normIdent) {
					return 1
				}
				return 2
			case "titlePrefix":
				return 10
			case "titleContains":
				return 20
			case "author":
				return 30
			default:
				return 50
			}
		}

		bestByID := make(map[string]searchBookRow)
		for _, row := range merged {
			prev, exists := bestByID[row.id]
			if !exists || matchPriority(row) < matchPriority(prev) {
				bestByID[row.id] = row
			}
		}

		type scoredBook struct {
			row     searchBookRow
			score   float64
			recency int64
		}
		scoredList := make([]scoredBook, 0, len(bestByID))
		for _, row := range bestByID {
			pri := float64(matchPriority(row))
			sc := pri*1000.0 + scoreName(row.title, lowerNeedle)
			scoredList = append(scoredList, scoredBook{row: row, score: sc, recency: row.createdAt})
		}
		sort.Slice(scoredList, func(i, j int) bool {
			if scoredList[i].score != scoredList[j].score {
				return scoredList[i].score < scoredList[j].score
			}
			if scoredList[i].recency != scoredList[j].recency {
				return scoredList[i].recency > scoredList[j].recency
			}
			return scoredList[i].row.title < scoredList[j].row.title
		})
		if len(scoredList) > perBucketLimit {
			scoredList = scoredList[:perBucketLimit]
		}

		if len(scoredList) > 0 {
			bIDs := make([]any, len(scoredList))
			for i, sb := range scoredList {
				bIDs[i] = sb.row.id
			}
			bPh := sqlutil.Placeholders(len(bIDs))

			type aPos struct {
				name string
				pos  sql.NullInt64
			}
			authorsByBook := make(map[string][]aPos)
			if err := queryEach(r.Context(), s.db, `
				SELECT ba.book_id, a.name, ba.position
				FROM book_authors ba
				INNER JOIN authors a ON a.id = ba.author_id
				WHERE ba.book_id IN (`+bPh+`)
			`, bIDs, func(rows rowScanner) error {
				var bid string
				var ap aPos
				if err := rows.Scan(&bid, &ap.name, &ap.pos); err != nil {
					return err
				}
				authorsByBook[bid] = append(authorsByBook[bid], ap)
				return nil
			}); err != nil {
				s.writeErrWithFallback(w, "GET /api/search book authors failed", "Failed to search", err)
				return
			}

			identsByBook := make(map[string][]IdentifierInput)
			if err := queryEach(r.Context(), s.db, `
				SELECT book_id, type, value FROM book_identifiers WHERE book_id IN (`+bPh+`)
			`, bIDs, func(rows rowScanner) error {
				var bid string
				var ident IdentifierInput
				if err := rows.Scan(&bid, &ident.Type, &ident.Value); err != nil {
					return err
				}
				identsByBook[bid] = append(identsByBook[bid], ident)
				return nil
			}); err != nil {
				s.writeErrWithFallback(w, "GET /api/search book idents failed", "Failed to search", err)
				return
			}

			for _, sb := range scoredList {
				b := sb.row
				aList := append([]aPos(nil), authorsByBook[b.id]...)
				sort.Slice(aList, func(i, j int) bool {
					ap, bp := nullInt64Or(aList[i].pos, 9999), nullInt64Or(aList[j].pos, 9999)
					if ap != bp {
						return ap < bp
					}
					return aList[i].name < aList[j].name
				})
				var aNames []string
				for _, a := range aList {
					if a.name != "" {
						aNames = append(aNames, a.name)
					}
				}
				var subtitle *string
				if len(aNames) > 0 {
					sub := strings.Join(aNames, ", ")
					subtitle = &sub
				}

				isbnIdents := make([]IdentifierInput, 0)
				for _, ident := range identsByBook[b.id] {
					if strings.Contains(strings.ToLower(ident.Type), "isbn") {
						isbnIdents = append(isbnIdents, ident)
					}
				}
				sort.Slice(isbnIdents, func(i, j int) bool {
					at := strings.ToLower(isbnIdents[i].Type)
					bt := strings.ToLower(isbnIdents[j].Type)
					if at != bt {
						return at < bt
					}
					return isbnIdents[i].Value < isbnIdents[j].Value
				})
				if len(isbnIdents) > 4 {
					isbnIdents = isbnIdents[:4]
				}

				var coverThumbURL *string
				if b.cover.Valid && b.cover.String != "" {
					ms := b.updatedAt * 1000
					u := storage.BuildBookCoverURL(b.id, &ms, "thumb")
					coverThumbURL = &u
				}

				booksBucket = append(booksBucket, map[string]any{
					"id":                b.id,
					"title":             b.title,
					"subtitle":          subtitle,
					"identifiers":       isbnIdents,
					"published":         sqlutil.NullStringPtr(b.published),
					"coverImagePath":    sqlutil.NullStringPtr(b.cover),
					"updatedAt":         formatUnixSecISO(b.updatedAt),
					"coverThumbnailUrl": coverThumbURL,
				})
			}
		}
	}

	// ---- Entity buckets
	buckets := map[string]any{"books": booksBucket}
	for _, kind := range []entityKind{entityAuthors, entitySeries, entityPublishers, entityGenres, entityTags} {
		bucket, err := s.searchEntities(r.Context(), userID, kind, raw, perBucketLimit, false)
		if err != nil {
			s.writeErrWithFallback(w, "GET /api/search "+string(kind)+" failed", "Failed to search", err)
			return
		}
		buckets[string(kind)] = bucket
	}
	shelves, err := s.searchShelves(r.Context(), userID, raw, perBucketLimit)
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/search shelves failed", "Failed to search", err)
		return
	}
	buckets["shelves"] = shelves

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"q":              raw,
			"perBucketLimit": perBucketLimit,
			"buckets":        buckets,
		},
	})
}
