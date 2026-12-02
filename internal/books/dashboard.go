package books

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lancewilhelm/delb/internal/db/sqlutil"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
)

// dashboardBook is one book on a dashboard shelf, list preview, or cover wall.
type dashboardBook struct {
	ID               string  `json:"id"`
	Title            string  `json:"title"`
	CoverImagePath   *string `json:"coverImagePath"`
	HasPhysicalCopy  bool    `json:"hasPhysicalCopy"`
	HasAudiobookCopy bool    `json:"hasAudiobookCopy"`
	UpdatedAt        string  `json:"updatedAt"`
	// AddedAt is when the book entry was created; Recently added is in this order.
	AddedAt      string   `json:"addedAt"`
	Progress     *float64 `json:"progress"`
	FinishedDate *string  `json:"finishedDate"`
	// SpineRevision is set when the book has spine artwork (GET /api/books/{id}/spine?v=).
	SpineRevision *string `json:"spineRevision"`
	// Pages and the stored bookshelf size let Shelf art size each spine the
	// way the bookshelf does. ShelfWidth is set only when someone set the
	// width by hand; otherwise the width follows the current page count.
	// ShelfHeight is the stored height, or null if the book has none.
	Pages       *int64 `json:"pages"`
	ShelfWidth  *int64 `json:"shelfWidth"`
	ShelfHeight *int64 `json:"shelfHeight"`
	// Authors are the book's author names in credit order.
	Authors []string `json:"authorNames"`
	// ProgressAt is when the reader's latest progress was recorded, if any.
	ProgressAt *string `json:"progressAt"`
	// HasFile is true when the book has an ebook file that the reader can open.
	HasFile bool `json:"hasFile"`
}

// dashboardFacts describes the visible library as a whole.
type dashboardFacts struct {
	Authors        int            `json:"authors"`
	Series         int            `json:"series"`
	Genres         int            `json:"genres"`
	PhysicalCopies int            `json:"physicalCopies"`
	Formats        map[string]int `json:"formats"`
}

// dashboardYear summarizes the reader's finished books in the current
// calendar year, in the server's timezone.
type dashboardYear struct {
	Year     int   `json:"year"`
	Finished int   `json:"finished"`
	Pages    int64 `json:"pages"`
}

// authorSeparator joins author names in one SQL column. Names never contain it.
const authorSeparator = "\x1f"

// Dashboard overview limits. The All books wall needs enough distinct covers
// to fill its 9×5 grid; list previews feed the card-art styles, and the Wall
// tile's 5×5 grid uses the most. Piles get their own random samples: by
// default up to 24 books on the All books card and 10 on a tile, or the
// reader's pile size (up to dashboardMaxPile) for both.
const (
	dashboardRecentLimit   = 45
	dashboardPreviewLimit  = 25
	dashboardLibraryPile   = 24
	dashboardListPileLimit = 10
	dashboardMaxPile       = 250
)

// dashboardRecentOrder is the newest-first order of the All books cover wall.
const dashboardRecentOrder = `b.created_at DESC, b.id ASC`

// dashboardStatusLists defines each overview list: its status filter and order.
var dashboardStatusLists = []struct {
	key     string
	filter  string
	orderBy string
}{
	{"reading", `ubs.status = 'reading'`, `pos.updated_at DESC, ubs.updated_at DESC, b.id ASC`},
	{"to_be_read", `ubs.status = 'to_be_read'`, `(ubs.tbr_rank IS NULL) ASC, ubs.tbr_rank ASC, b.id ASC`},
	{"finished", `ubs.status = 'finished'`, `(ubs.finished_at IS NULL) ASC, ubs.finished_at DESC, ubs.updated_at DESC, b.id ASC`},
	{"dnf", `ubs.status = 'dnf'`, `ubs.updated_at DESC, b.id ASC`},
	{"none", `ubs.status IS NULL`, `b.created_at DESC, b.id ASC`},
}

// dashboardVisibility returns the SQL clause limiting books to the ones that
// the reader's tag visibility rules allow.
func dashboardVisibility(userID string) (string, []any) {
	return library.VisibleBookFilter("b"), []any{userID}
}

func (s *Service) dashboardPreviewVisibility(ctx context.Context, userID string) (string, []any, error) {
	clause, args := dashboardVisibility(userID)
	hidden, err := library.DashboardHiddenBookIDs(ctx, s.db, userID)
	if err != nil || len(hidden) == 0 {
		return clause, args, err
	}
	ids, err := json.Marshal(hidden)
	return clause + ` AND b.id NOT IN (SELECT value FROM json_each(?))`, append(args, string(ids)), err
}

func (s *Service) dashboardCounts(ctx context.Context, userID, visClause string, visArgs []any) (map[string]int, error) {
	var cTotal, cNone, cTbr, cReading, cFinished, cDnf int
	args := append([]any{userID}, visArgs...)
	if err := s.db.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COUNT(CASE WHEN ubs.status IS NULL THEN 1 END),
			COUNT(CASE WHEN ubs.status = 'to_be_read' THEN 1 END),
			COUNT(CASE WHEN ubs.status = 'reading' THEN 1 END),
			COUNT(CASE WHEN ubs.status = 'finished' THEN 1 END),
			COUNT(CASE WHEN ubs.status = 'dnf' THEN 1 END)
		FROM books b
		LEFT JOIN user_book_status ubs ON ubs.book_id = b.id AND ubs.user_id = ?
		WHERE `+visClause, args...).Scan(&cTotal, &cNone, &cTbr, &cReading, &cFinished, &cDnf); err != nil {
		return nil, err
	}
	return map[string]int{
		"total":      cTotal,
		"none":       cNone,
		"to_be_read": cTbr,
		"reading":    cReading,
		"finished":   cFinished,
		"dnf":        cDnf,
	}, nil
}

// dashboardLibraryFacts counts the authors, series, genres, physical copies,
// and file formats across the books that the reader can see.
func (s *Service) dashboardLibraryFacts(ctx context.Context, visClause string, visArgs []any) (dashboardFacts, error) {
	facts := dashboardFacts{Formats: map[string]int{}}
	args := append(append(append(append([]any{}, visArgs...), visArgs...), visArgs...), visArgs...)
	if err := s.db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(DISTINCT ba.author_id) FROM book_authors ba JOIN books b ON b.id = ba.book_id WHERE `+visClause+`),
			(SELECT COUNT(DISTINCT b.series_id) FROM books b WHERE b.series_id IS NOT NULL AND `+visClause+`),
			(SELECT COUNT(DISTINCT bg.genre_id) FROM book_genres bg JOIN books b ON b.id = bg.book_id WHERE `+visClause+`),
			(SELECT COUNT(*) FROM books b WHERE b.has_physical_copy = 1 AND `+visClause+`)
	`, args...).Scan(&facts.Authors, &facts.Series, &facts.Genres, &facts.PhysicalCopies); err != nil {
		return facts, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT lower(bf.format), COUNT(DISTINCT bf.book_id)
		FROM book_files bf JOIN books b ON b.id = bf.book_id
		WHERE `+visClause+`
		GROUP BY lower(bf.format)
	`, visArgs...)
	if err != nil {
		return facts, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var format string
		var count int
		if err := rows.Scan(&format, &count); err != nil {
			return facts, err
		}
		facts.Formats[format] = count
	}
	return facts, rows.Err()
}

// dashboardYearInReading counts the visible books that the reader finished in
// the current calendar year and their total pages.
func (s *Service) dashboardYearInReading(ctx context.Context, userID, visClause string, visArgs []any, now time.Time) (dashboardYear, error) {
	local := now.In(time.Local)
	start := time.Date(local.Year(), time.January, 1, 0, 0, 0, 0, time.Local)
	end := start.AddDate(1, 0, 0)
	year := dashboardYear{Year: local.Year()}
	args := append([]any{userID, start.Unix(), end.Unix()}, visArgs...)
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(b.pages), 0)
		FROM books b
		JOIN user_book_status ubs ON ubs.book_id = b.id AND ubs.user_id = ?
		WHERE ubs.status = 'finished' AND ubs.finished_at >= ? AND ubs.finished_at < ?
			AND `+visClause, args...).Scan(&year.Finished, &year.Pages)
	return year, err
}

// dashboardSampleFilter limits a query to a random sample of up to limit
// visible books that match filterSQL. Picking IDs first keeps the per-book
// progress lookups off the books that are not chosen.
func dashboardSampleFilter(userID, visClause string, visArgs []any, filterSQL string, limit int) (string, []any) {
	args := append([]any{userID}, visArgs...)
	args = append(args, limit)
	return `b.id IN (
		SELECT b.id FROM books b
		LEFT JOIN user_book_status ubs ON ubs.book_id = b.id AND ubs.user_id = ?
		WHERE ` + visClause + ` AND ` + filterSQL + `
		ORDER BY RANDOM()
		LIMIT ?
	)`, args
}

// queryDashboardBooks lists visible books matching filterSQL (with its
// placeholder values in filterArgs) in orderSQL order, with the reader's
// latest progress and finish date.
func (s *Service) queryDashboardBooks(
	ctx context.Context,
	userID, visClause string,
	visArgs []any,
	filterSQL string,
	filterArgs []any,
	orderSQL string,
	limit int,
	offset int64,
) ([]dashboardBook, error) {
	args := []any{userID, userID, userID, userID}
	args = append(args, visArgs...)
	args = append(args, filterArgs...)
	args = append(args, limit, offset)

	rows, err := s.db.QueryContext(ctx, `
		SELECT
			b.id, b.title, b.cover_image_path, b.has_physical_copy, b.has_audiobook_copy, b.updated_at, b.created_at,
			pos.progress, pos.updated_at, coalesce(pref.progress_sync_enabled, 0) <> 0,
			pl.progress_percent, pl.page_number, pl.source, pl.occurred_at,
			delb_progress_event_time(pl.source, pl.occurred_at, pl.created_at),
			ubs.finished_at,
			(SELECT revision FROM book_spines WHERE book_id = b.id),
			b.pages, CASE WHEN bsd.manual_width = 1 THEN bsd.width END, bsd.height,
			(SELECT group_concat(name, char(31)) FROM (
				SELECT a.name FROM book_authors ba JOIN authors a ON a.id = ba.author_id
				WHERE ba.book_id = b.id
				ORDER BY ba.position IS NULL, ba.position, a.sort_name
			)),
			EXISTS (SELECT 1 FROM book_files bf WHERE bf.book_id = b.id)
		FROM books b
		LEFT JOIN user_book_status ubs ON ubs.book_id = b.id AND ubs.user_id = ?
		LEFT JOIN user_book_reading_position pos ON pos.book_id = b.id AND pos.user_id = ?
		LEFT JOIN user_book_preferences pref ON pref.book_id = pos.book_id AND pref.user_id = pos.user_id
		LEFT JOIN book_shelf_dimensions bsd ON bsd.book_id = b.id
		LEFT JOIN user_book_progress_log pl ON pl.user_id = ? AND pl.id = (
			SELECT id FROM user_book_progress_log
			WHERE user_id = ? AND book_id = b.id
			ORDER BY `+progressHistoryOrderSQL+`
			LIMIT 1
		)
		WHERE `+visClause+` AND `+filterSQL+`
		ORDER BY `+orderSQL+`
		LIMIT ? OFFSET ?
	`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	found := make([]dashboardBook, 0, limit)
	for rows.Next() {
		var (
			id          string
			title       string
			cover       sql.NullString
			hasPhys     int64
			hasAudio    int64
			updatedAt   int64
			createdAt   int64
			posProg     sql.NullFloat64
			posUpd      sql.NullInt64
			syncEnabled bool
			logProg     sql.NullFloat64
			logPage     sql.NullInt64
			logSource   sql.NullString
			logOccurred sql.NullInt64
			logEvent    sql.NullInt64
			finishedAt  sql.NullInt64
			spineRev    sql.NullString
			pages       sql.NullInt64
			shelfWidth  sql.NullInt64
			shelfHeight sql.NullInt64
			authors     sql.NullString
			hasFile     int64
		)
		if err := rows.Scan(
			&id, &title, &cover, &hasPhys, &hasAudio, &updatedAt, &createdAt,
			&posProg, &posUpd, &syncEnabled,
			&logProg, &logPage, &logSource, &logOccurred, &logEvent,
			&finishedAt, &spineRev,
			&pages, &shelfWidth, &shelfHeight,
			&authors, &hasFile,
		); err != nil {
			return nil, err
		}
		var logRow *progressLogRow
		if logProg.Valid && logSource.Valid && logOccurred.Valid && logEvent.Valid {
			logRow = &progressLogRow{
				progressPercent: logProg.Float64,
				pageNumber:      sqlutil.NullInt64Ptr(logPage),
				source:          logSource.String,
				occurredAtSec:   logOccurred.Int64,
				eventAtSec:      logEvent.Int64,
			}
		}
		latest := computeLatestReadingProgress(logRow, sqlutil.NullFloat64Ptr(posProg), sqlutil.NullInt64Ptr(posUpd), syncEnabled)
		var progOut *float64
		var progAt *string
		if latest != nil {
			p := latest.ProgressPercent
			progOut = &p
			at := formatUnixSecISO(latest.OccurredAtSec)
			progAt = &at
		}
		authorNames := []string{}
		if authors.Valid && authors.String != "" {
			authorNames = strings.Split(authors.String, authorSeparator)
		}
		var finDate *string
		if finishedAt.Valid {
			fd := calendarDateLocal(finishedAt.Int64)
			finDate = &fd
		}
		found = append(found, dashboardBook{
			ID:               id,
			Title:            title,
			CoverImagePath:   sqlutil.NullStringPtr(cover),
			HasPhysicalCopy:  hasPhys != 0,
			HasAudiobookCopy: hasAudio != 0,
			UpdatedAt:        formatUnixSecISO(updatedAt),
			AddedAt:          formatUnixSecISO(createdAt),
			Progress:         progOut,
			FinishedDate:     finDate,
			SpineRevision:    sqlutil.NullStringPtr(spineRev),
			Pages:            sqlutil.NullInt64Ptr(pages),
			ShelfWidth:       sqlutil.NullInt64Ptr(shelfWidth),
			ShelfHeight:      sqlutil.NullInt64Ptr(shelfHeight),
			Authors:          authorNames,
			ProgressAt:       progAt,
			HasFile:          hasFile != 0,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return found, nil
}

// GET /api/dashboard/overview?pile=
//
// One request for the whole dashboard: counts, collection facts, the reader's
// year in reading, the most recently added books
// for the All books cover wall, a short preview of every status list, and a
// random sample of each for Pile art. `pile` sets the size of every sample.
func (s *Service) handleGetDashboardOverview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")

	swu, err := s.auth.Authenticate(w, r)
	if err != nil {
		s.writeErr(w, "GET /api/dashboard/overview auth failed", err)
		return
	}
	if swu == nil {
		httpapi.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	libraryPile, listPile := dashboardLibraryPile, dashboardListPileLimit
	if raw := r.URL.Query().Get("pile"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > dashboardMaxPile {
			httpapi.WriteError(w, http.StatusBadRequest, "Invalid pile size")
			return
		}
		libraryPile, listPile = n, n
	}
	userID := swu.User.ID
	visClause, visArgs := dashboardVisibility(userID)
	ctx := r.Context()
	const failMsg = "Failed to load dashboard"

	counts, err := s.dashboardCounts(ctx, userID, visClause, visArgs)
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/dashboard/overview counts failed", failMsg, err)
		return
	}
	facts, err := s.dashboardLibraryFacts(ctx, visClause, visArgs)
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/dashboard/overview facts failed", failMsg, err)
		return
	}
	year, err := s.dashboardYearInReading(ctx, userID, visClause, visArgs, time.Now())
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/dashboard/overview year failed", failMsg, err)
		return
	}
	previewClause, previewArgs, err := s.dashboardPreviewVisibility(ctx, userID)
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/dashboard/overview preferences failed", failMsg, err)
		return
	}
	previewCounts := counts
	if previewClause != visClause {
		previewCounts, err = s.dashboardCounts(ctx, userID, previewClause, previewArgs)
		if err != nil {
			s.writeErrWithFallback(w, "GET /api/dashboard/overview preview counts failed", failMsg, err)
			return
		}
	}
	recent, err := s.queryDashboardBooks(ctx, userID, previewClause, previewArgs, `1 = 1`, nil, dashboardRecentOrder, dashboardRecentLimit, 0)
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/dashboard/overview recent failed", failMsg, err)
		return
	}
	// sample returns a random selection of the books matching filter, in random order.
	sample := func(filter string, limit int) ([]dashboardBook, error) {
		sampleSQL, sampleArgs := dashboardSampleFilter(userID, previewClause, previewArgs, filter, limit)
		return s.queryDashboardBooks(ctx, userID, previewClause, previewArgs, sampleSQL, sampleArgs, `RANDOM()`, limit, 0)
	}
	piles := make(map[string][]dashboardBook, len(dashboardStatusLists)+1)
	piles["all"] = []dashboardBook{}
	if previewCounts["total"] > 0 {
		if piles["all"], err = sample(`1 = 1`, libraryPile); err != nil {
			s.writeErrWithFallback(w, "GET /api/dashboard/overview pile failed", failMsg, err)
			return
		}
	}
	lists := make(map[string][]dashboardBook, len(dashboardStatusLists))
	for _, list := range dashboardStatusLists {
		books, pile := []dashboardBook{}, []dashboardBook{}
		if previewCounts[list.key] > 0 {
			books, err = s.queryDashboardBooks(ctx, userID, previewClause, previewArgs, list.filter, nil, list.orderBy, dashboardPreviewLimit, 0)
			if err == nil {
				pile, err = sample(list.filter, listPile)
			}
			if err != nil {
				s.writeErrWithFallback(w, "GET /api/dashboard/overview "+list.key+" failed", failMsg, err)
				return
			}
		}
		lists[list.key] = books
		piles[list.key] = pile
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"counts":        counts,
			"previewCounts": previewCounts,
			"facts":         facts,
			"year":          year,
			"recent":        recent,
			"lists":         lists,
			"piles":         piles,
		},
	})
}

// GET /api/dashboard/recent?offset=&spines=
//
// Pages through the All books cover wall's books (newest first) after the
// overview's first page, so a drifting wall can keep showing new covers.
// `spines=1` lists only books with spine artwork, for the Shelf art.
func (s *Service) handleGetDashboardRecent(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")

	swu, err := s.auth.Authenticate(w, r)
	if err != nil {
		s.writeErr(w, "GET /api/dashboard/recent auth failed", err)
		return
	}
	if swu == nil {
		httpapi.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	q := r.URL.Query()
	rawOffset := q.Get("offset")
	if rawOffset == "" {
		rawOffset = "0"
	}
	offset, err := strconv.ParseInt(rawOffset, 10, 64)
	if !nonNegIntStrRe.MatchString(rawOffset) || err != nil || offset > 9007199254740991 {
		httpapi.WriteError(w, http.StatusBadRequest, "Invalid offset")
		return
	}
	filter := `1 = 1`
	switch q.Get("spines") {
	case "", "0":
	case "1":
		filter = `EXISTS (SELECT 1 FROM book_spines WHERE book_id = b.id)`
	default:
		httpapi.WriteError(w, http.StatusBadRequest, "Invalid spines filter")
		return
	}
	userID := swu.User.ID
	visClause, visArgs, err := s.dashboardPreviewVisibility(r.Context(), userID)
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/dashboard/recent preferences failed", "Failed to load covers", err)
		return
	}
	found, err := s.queryDashboardBooks(r.Context(), userID, visClause, visArgs, filter, nil, dashboardRecentOrder, dashboardRecentLimit+1, offset)
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/dashboard/recent failed", "Failed to load covers", err)
		return
	}
	var nextOffset *int64
	if len(found) > dashboardRecentLimit {
		found = found[:dashboardRecentLimit]
		next := offset + dashboardRecentLimit
		nextOffset = &next
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"books":      found,
			"nextOffset": nextOffset,
		},
	})
}
