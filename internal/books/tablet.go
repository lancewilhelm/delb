package books

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/lancewilhelm/delb/internal/db/sqlutil"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/library"
)

const tabletQueueLimit = 24

// tabletCorrectionWindow is how long the display can correct an entry.
const tabletCorrectionWindow = 30 * time.Minute

// TabletBook is a book on the Tablet Display with one reader's own data.
type TabletBook struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	Authors         []string `json:"authors"`
	PageCount       *int     `json:"pageCount"`
	HasCover        bool     `json:"hasCover"`
	CoverUpdatedAt  *string  `json:"coverUpdatedAt"`
	Status          string   `json:"status"`
	ProgressPercent *float64 `json:"progressPercent"`
	ProgressPage    *int     `json:"progressPage"`
	Rating          *int     `json:"rating"`
	TbrRank         *int     `json:"tbrRank"`
	CoverColor      string   `json:"coverColor"`
	CoverTextColor  string   `json:"coverTextColor"`
	// ProgressLogID names the history entry that an update saved. The display
	// sends it back to correct that entry instead of adding another one.
	ProgressLogID string `json:"progressLogId,omitempty"`
}

// TabletReader is one person on the Tablet Display.
type TabletReader struct {
	UserID        string       `json:"userId"`
	Name          string       `json:"name"`
	IsSelf        bool         `json:"isSelf"`
	CanUpdate     bool         `json:"canUpdate"`
	Reading       []TabletBook `json:"reading"`
	Queue         []TabletBook `json:"queue"`
	FinishedCount int          `json:"finishedCount"`
}

// TabletCoverItem is a cover for the screens that show many covers.
type TabletCoverItem struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Authors        []string `json:"authors"`
	HasCover       bool     `json:"hasCover"`
	CoverUpdatedAt *string  `json:"coverUpdatedAt"`
	CoverColor     string   `json:"coverColor"`
	Hue            float64  `json:"hue"`
	Saturation     float64  `json:"saturation"`
	Lightness      float64  `json:"lightness"`
	IsNeutral      bool     `json:"isNeutral"`
}

// The API spells this status with hyphens. The database uses underscores.
const tabletToBeRead = "to-be-read"

func tabletStatusFromDB(status string) string {
	if status == "to_be_read" {
		return tabletToBeRead
	}
	if !isValidBookStatus(status) {
		return ""
	}
	return status
}

// A reader opts in with the JSON value true. Missing settings, invalid JSON,
// and any other value mean no.
const (
	tabletSettingsSQL = `CASE WHEN json_valid(us.settings) THEN us.settings ELSE '{}' END`
	tabletSharesSQL   = `coalesce(json_type(` + tabletSettingsSQL + `, '$.tabletDisplay.shareReading') = 'true', 0)`
	tabletUpdatesSQL  = `coalesce(json_type(` + tabletSettingsSQL + `, '$.tabletDisplay.allowRemoteUpdates') = 'true', 0)`
)

// authorizeTabletReader returns a 403 error unless the signed-in user may see
// readerID's reading data on the Tablet Display or, with update set, change it.
func authorizeTabletReader(ctx context.Context, q library.Queryable, sessionUserID, readerID string, update bool) error {
	if readerID == sessionUserID {
		return nil
	}
	condition := tabletSharesSQL
	message := "This reader does not share their reading on tablet displays"
	if update {
		condition += ` AND ` + tabletUpdatesSQL
		message = "This reader does not allow updates from tablet displays"
	}
	var allowed bool
	if err := q.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM users u
			INNER JOIN user_settings us ON us.user_id = u.id
			WHERE u.id = ? AND `+condition+`
		)
	`, readerID).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return httpapi.NewError(http.StatusForbidden, message)
	}
	return nil
}

// tabletVisibleJoins keeps only the books that both the signed-in user and the
// reader can see. Its arguments are the session user ID and the reader ID.
const tabletVisibleJoins = `
	INNER JOIN visible_books vs ON vs.book_id = b.id AND vs.user_id = ?
	INNER JOIN visible_books vr ON vr.book_id = b.id AND vr.user_id = ?`

const tabletHasCoverSQL = `(trim(coalesce(b.cover_image_path, '')) <> '')`

type tabletBookRow struct {
	id        string
	title     string
	pages     sql.NullInt64
	coverPath string
	updatedAt int64
	status    string
	tbrRank   sql.NullInt64
	rating    sql.NullInt64
}

// coverUpdatedAt is the version of the cover, or nil without a cover. Every
// cover change also updates the book.
func (r tabletBookRow) coverUpdatedAt() *string {
	if r.coverPath == "" {
		return nil
	}
	v := formatUnixSecISO(r.updatedAt)
	return &v
}

// queryTabletRows loads books b visible to both accounts with the reader's
// status (ubs) and rating (br). tail holds the WHERE, ORDER BY, and LIMIT.
func queryTabletRows(ctx context.Context, q library.Queryable, sessionUserID, readerID, tail string, args ...any) ([]tabletBookRow, error) {
	return queryList(ctx, q, `
		SELECT b.id, b.title, b.pages, trim(coalesce(b.cover_image_path, '')), b.updated_at,
			coalesce(ubs.status, ''), ubs.tbr_rank, br.rating
		FROM books b`+tabletVisibleJoins+`
		LEFT JOIN user_book_status ubs ON ubs.book_id = b.id AND ubs.user_id = vr.user_id
		LEFT JOIN book_ratings br ON br.book_id = b.id AND br.user_id = vr.user_id
		`+tail, append([]any{sessionUserID, readerID}, args...), func(rows rowScanner) (tabletBookRow, error) {
		var r tabletBookRow
		err := rows.Scan(&r.id, &r.title, &r.pages, &r.coverPath, &r.updatedAt, &r.status, &r.tbrRank, &r.rating)
		return r, err
	})
}

func tabletRowIDs(rows []tabletBookRow) []any {
	ids := make([]any, len(rows))
	for i, r := range rows {
		ids[i] = r.id
	}
	return ids
}

func (s *Service) loadTabletAuthors(ctx context.Context, rows []tabletBookRow) (map[string][]string, error) {
	authors := make(map[string][]string, len(rows))
	for _, r := range rows {
		authors[r.id] = []string{}
	}
	if len(rows) == 0 {
		return authors, nil
	}
	refs, err := loadBookNamedRefs(ctx, s.db, `
		SELECT ba.book_id, a.id, a.name
		FROM book_authors ba INNER JOIN authors a ON a.id = ba.author_id
		WHERE ba.book_id IN (`+sqlutil.Placeholders(len(rows))+`) AND a.name <> ''
		ORDER BY ba.book_id, COALESCE(ba.position, 10000), ba.rowid
	`, tabletRowIDs(rows))
	if err != nil {
		return nil, err
	}
	for id, names := range refs {
		for _, name := range names {
			authors[id] = append(authors[id], name.Name)
		}
	}
	return authors, nil
}

// loadTabletProgress returns the reader's latest progress per book. It follows
// the rule of the book page: a synced reader position counts when it is newer
// than the latest history entry.
func (s *Service) loadTabletProgress(ctx context.Context, readerID string, rows []tabletBookRow) (map[string]*latestProgressSummary, error) {
	latest := make(map[string]*latestProgressSummary, len(rows))
	if len(rows) == 0 {
		return latest, nil
	}
	ids := tabletRowIDs(rows)
	ph := sqlutil.Placeholders(len(ids))

	logs := make(map[string]*progressLogRow)
	if err := queryEach(ctx, s.db, `
		SELECT book_id, progress_percent, page_number, source, occurred_at, event_at
		FROM (
			SELECT book_id, progress_percent, page_number, source, occurred_at, `+progressEventTimeSQL+` AS event_at,
				row_number() OVER (PARTITION BY book_id ORDER BY `+progressHistoryOrderSQL+`) AS place
			FROM user_book_progress_log
			WHERE user_id = ? AND book_id IN (`+ph+`)
		)
		WHERE place = 1
	`, append([]any{readerID}, ids...), func(r rowScanner) error {
		var bookID string
		var log progressLogRow
		var page sql.NullInt64
		if err := r.Scan(&bookID, &log.progressPercent, &page, &log.source, &log.occurredAtSec, &log.eventAtSec); err != nil {
			return err
		}
		log.pageNumber = sqlutil.NullInt64Ptr(page)
		logs[bookID] = &log
		return nil
	}); err != nil {
		return nil, err
	}

	for _, r := range rows {
		latest[r.id] = computeLatestReadingProgress(logs[r.id], nil, nil, false)
	}
	err := queryEach(ctx, s.db, `
		SELECT pos.book_id, pos.progress, pos.updated_at
		FROM user_book_reading_position pos
		INNER JOIN user_book_preferences pref ON pref.book_id = pos.book_id AND pref.user_id = pos.user_id
		WHERE pos.user_id = ? AND pref.progress_sync_enabled <> 0 AND pos.progress IS NOT NULL
			AND pos.book_id IN (`+ph+`)
	`, append([]any{readerID}, ids...), func(r rowScanner) error {
		var bookID string
		var progress float64
		var updatedAt int64
		if err := r.Scan(&bookID, &progress, &updatedAt); err != nil {
			return err
		}
		latest[bookID] = computeLatestReadingProgress(logs[bookID], &progress, &updatedAt, true)
		return nil
	})
	return latest, err
}

// loadTabletQueueRanks numbers the books in the reader's queue that the
// signed-in user can also see. Gaps in the stored ranks would reveal that the
// queue holds hidden books.
func (s *Service) loadTabletQueueRanks(ctx context.Context, sessionUserID, readerID string) (map[string]int, error) {
	ids, err := queryList(ctx, s.db, `
		SELECT b.id FROM books b`+tabletVisibleJoins+`
		INNER JOIN user_book_status ubs ON ubs.book_id = b.id AND ubs.user_id = vr.user_id
		WHERE ubs.status = 'to_be_read' AND ubs.tbr_rank IS NOT NULL
		ORDER BY ubs.tbr_rank, ubs.updated_at DESC, b.id
	`, []any{sessionUserID, readerID}, scanString)
	if err != nil {
		return nil, err
	}
	ranks := make(map[string]int, len(ids))
	for i, id := range ids {
		ranks[id] = i + 1
	}
	return ranks, nil
}

func (s *Service) tabletBooks(ctx context.Context, sessionUserID, readerID string, rows []tabletBookRow) ([]TabletBook, error) {
	authors, err := s.loadTabletAuthors(ctx, rows)
	if err != nil {
		return nil, err
	}
	progress, err := s.loadTabletProgress(ctx, readerID, rows)
	if err != nil {
		return nil, err
	}
	var sharedRanks map[string]int
	if readerID != sessionUserID {
		if sharedRanks, err = s.loadTabletQueueRanks(ctx, sessionUserID, readerID); err != nil {
			return nil, err
		}
	}
	intPtr := func(v sql.NullInt64) *int {
		if !v.Valid {
			return nil
		}
		n := int(v.Int64)
		return &n
	}

	colors := s.tabletCoverColors(ctx, rows)
	out := make([]TabletBook, len(rows))
	for i, r := range rows {
		book := TabletBook{
			ID:             r.id,
			Title:          r.title,
			Authors:        authors[r.id],
			PageCount:      intPtr(r.pages),
			HasCover:       r.coverPath != "",
			CoverUpdatedAt: r.coverUpdatedAt(),
			Status:         tabletStatusFromDB(r.status),
			Rating:         intPtr(r.rating),
			CoverColor:     colors[i].Hex,
			CoverTextColor: colors[i].TextHex,
		}
		if book.Status == tabletToBeRead {
			if readerID == sessionUserID {
				book.TbrRank = intPtr(r.tbrRank)
			} else {
				book.TbrRank = lookupPtr(sharedRanks, r.id)
			}
		}
		if latest := progress[r.id]; latest != nil {
			percent := latest.ProgressPercent
			book.ProgressPercent = &percent
			if latest.PageNumber != nil {
				page := int(*latest.PageNumber)
				book.ProgressPage = &page
			} else if r.pages.Valid && r.pages.Int64 > 0 {
				page := int(math.Round(percent / 100 * float64(r.pages.Int64)))
				book.ProgressPage = &page
			}
		}
		out[i] = book
	}
	return out, nil
}

// tabletReaders lists the signed-in user first, and then every reader who
// shares their reading, by name.
func (s *Service) tabletReaders(ctx context.Context, sessionUserID string) ([]TabletReader, error) {
	return queryList(ctx, s.db, `
		SELECT u.id, u.name, u.id = ?, u.id = ? OR `+tabletUpdatesSQL+`
		FROM users u
		LEFT JOIN user_settings us ON us.user_id = u.id
		WHERE u.id = ? OR `+tabletSharesSQL+`
		ORDER BY u.id = ? DESC, u.name COLLATE NOCASE, u.name, u.id
	`, []any{sessionUserID, sessionUserID, sessionUserID, sessionUserID}, func(rows rowScanner) (TabletReader, error) {
		var r TabletReader
		err := rows.Scan(&r.UserID, &r.Name, &r.IsSelf, &r.CanUpdate)
		return r, err
	})
}

func (s *Service) fillTabletReader(ctx context.Context, sessionUserID string, reader *TabletReader) error {
	for _, list := range []struct {
		books *[]TabletBook
		tail  string
		args  []any
	}{
		{&reader.Reading, `WHERE ubs.status = 'reading' ORDER BY ubs.updated_at DESC, b.id`, nil},
		{&reader.Queue, `WHERE ubs.status = 'to_be_read'
			ORDER BY ubs.tbr_rank IS NULL, ubs.tbr_rank, ubs.updated_at DESC, b.id LIMIT ?`, []any{tabletQueueLimit}},
	} {
		rows, err := queryTabletRows(ctx, s.db, sessionUserID, reader.UserID, list.tail, list.args...)
		if err != nil {
			return err
		}
		if *list.books, err = s.tabletBooks(ctx, sessionUserID, reader.UserID, rows); err != nil {
			return err
		}
	}
	return s.db.QueryRowContext(ctx, `
		SELECT count(*) FROM books b`+tabletVisibleJoins+`
		INNER JOIN user_book_status ubs ON ubs.book_id = b.id AND ubs.user_id = vr.user_id
		WHERE ubs.status = 'finished'
	`, sessionUserID, reader.UserID).Scan(&reader.FinishedCount)
}

func writeTabletData(w http.ResponseWriter, data any) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie")
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": data})
}

// GET /api/tablet/state
func (s *Service) handleGetTabletState(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	readers, err := s.tabletReaders(ctx, userID)
	if err != nil {
		s.writeErr(w, "GET /api/tablet/state readers failed", err)
		return
	}
	for i := range readers {
		if err := s.fillTabletReader(ctx, userID, &readers[i]); err != nil {
			s.writeErr(w, "GET /api/tablet/state books failed", err)
			return
		}
	}
	writeTabletData(w, map[string]any{"selfUserId": userID, "readers": readers})
}

// GET /api/tablet/covers
func (s *Service) handleListTabletCovers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	q := r.URL.Query()
	limit := clampIntQuery(q.Get("limit"), 1, 200, 120)
	offset := clampIntQuery(q.Get("offset"), 0, math.MaxInt32, 0)

	var total int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM visible_books WHERE user_id = ?`, userID).Scan(&total)
	if err != nil {
		s.writeErr(w, "GET /api/tablet/covers count failed", err)
		return
	}
	// A screen that shows a part of a large library should not always show the
	// same part. The default order stays stable for paging.
	order := `b.sort_title, b.id`
	if q.Get("order") == "random" {
		order = `random()`
	}
	rows, err := queryTabletRows(ctx, s.db, userID, userID,
		`ORDER BY `+tabletHasCoverSQL+` DESC, `+order+` LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		s.writeErr(w, "GET /api/tablet/covers query failed", err)
		return
	}
	authors, err := s.loadTabletAuthors(ctx, rows)
	if err != nil {
		s.writeErr(w, "GET /api/tablet/covers authors failed", err)
		return
	}
	colors := s.tabletCoverColors(ctx, rows)
	items := make([]TabletCoverItem, len(rows))
	for i, row := range rows {
		c := colors[i]
		items[i] = TabletCoverItem{
			ID:             row.id,
			Title:          row.title,
			Authors:        authors[row.id],
			HasCover:       row.coverPath != "",
			CoverUpdatedAt: row.coverUpdatedAt(),
			CoverColor:     c.Hex,
			Hue:            c.Hue,
			Saturation:     c.Saturation,
			Lightness:      c.Lightness,
			IsNeutral:      c.IsNeutral,
		}
	}
	writeTabletData(w, map[string]any{"items": items, "total": total})
}

// GET /api/tablet/books
func (s *Service) handleListTabletBooks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	q := r.URL.Query()
	limit := clampIntQuery(q.Get("limit"), 1, 200, 60)
	offset := clampIntQuery(q.Get("offset"), 0, math.MaxInt32, 0)
	readerID := strings.TrimSpace(q.Get("readerId"))
	if readerID == "" {
		readerID = userID
	}
	if err := authorizeTabletReader(ctx, s.db, userID, readerID, false); err != nil {
		s.writeErr(w, "GET /api/tablet/books authorization failed", err)
		return
	}

	where := ""
	var args []any
	if search := strings.TrimSpace(q.Get("q")); search != "" {
		where = ` WHERE (b.title GLOB ? OR EXISTS (
			SELECT 1 FROM book_authors ba INNER JOIN authors a ON a.id = ba.author_id
			WHERE ba.book_id = b.id AND a.name GLOB ?
		))`
		glob := TitleFilterGlob(search)
		args = []any{glob, glob}
	}
	if bookID := strings.TrimSpace(q.Get("bookId")); bookID != "" {
		where, args = ` WHERE b.id = ?`, []any{bookID}
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM books b`+tabletVisibleJoins+where,
		append([]any{userID, readerID}, args...)...).Scan(&total); err != nil {
		s.writeErr(w, "GET /api/tablet/books count failed", err)
		return
	}
	rows, err := queryTabletRows(ctx, s.db, userID, readerID,
		where+` ORDER BY b.sort_title, b.id LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		s.writeErr(w, "GET /api/tablet/books query failed", err)
		return
	}
	items, err := s.tabletBooks(ctx, userID, readerID, rows)
	if err != nil {
		s.writeErr(w, "GET /api/tablet/books details failed", err)
		return
	}
	writeTabletData(w, map[string]any{"items": items, "total": total})
}

// tabletUpdate holds the changes that a request asks for. Absent fields leave
// the reader's data as it is.
type tabletUpdate struct {
	setStatus bool
	status    *string
	percent   *float64
	page      *int64
	// progressLogID is the entry that this progress corrects, or empty.
	progressLogID string
	setRating     bool
	rating        *int
}

func parseTabletUpdate(body map[string]json.RawMessage) (tabletUpdate, error) {
	invalid := func(message string) (tabletUpdate, error) {
		return tabletUpdate{}, httpapi.NewError(http.StatusBadRequest, message)
	}
	var u tabletUpdate
	// An empty status clears it, because that is how a book without a status is
	// returned. Clearing deletes dates, so null means no change.
	if raw, ok := body["status"]; ok {
		var status *string
		if json.Unmarshal(raw, &status) != nil {
			return invalid("Invalid status (must be a string).")
		}
		if status != nil {
			u.setStatus = true
			if *status == tabletToBeRead {
				*status = "to_be_read"
			}
			if *status != "" {
				if !isValidBookStatus(*status) {
					return invalid("Invalid status. Expected one of: to-be-read, reading, finished, dnf")
				}
				u.status = status
			}
		}
	}

	var ok bool
	if u.percent, ok = parseOptionalNumber(body["progressPercent"]); !ok {
		return invalid("Invalid progressPercent value.")
	}
	page, ok := parseOptionalNumber(body["progressPage"])
	if !ok || (page != nil && (math.Trunc(*page) != *page || *page < 0 || *page > math.MaxInt32)) {
		return invalid("Invalid progressPage value.")
	}
	if page != nil {
		n := int64(*page)
		u.page = &n
	}

	if raw, exists := body["progressLogId"]; exists {
		var id *string
		if json.Unmarshal(raw, &id) != nil {
			return invalid("Invalid progressLogId (must be a string).")
		}
		if id != nil {
			u.progressLogID = *id
		}
	}

	if raw, exists := body["rating"]; exists {
		rating, ok := parseOptionalNumber(raw)
		if !ok || (rating != nil && (math.Trunc(*rating) != *rating || *rating < 0 || *rating > 10)) {
			return invalid("Invalid rating (must be an integer 1..10 half-stars, or null to clear).")
		}
		u.setRating = true
		if rating != nil && *rating != 0 {
			n := int(*rating)
			u.rating = &n
		}
	}
	return u, nil
}

// updateTabletBook checks access and applies every change in one transaction,
// so that a reader who turns off updates is never changed afterwards and a
// refused field leaves the others unsaved.
func (s *Service) updateTabletBook(ctx context.Context, sessionUserID, readerID, bookID string, u tabletUpdate) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	if err := authorizeTabletReader(ctx, tx, sessionUserID, readerID, true); err != nil {
		return "", err
	}
	for _, id := range []string{sessionUserID, readerID} {
		if err := library.AssertBookVisible(ctx, tx, id, bookID); err != nil {
			return "", err
		}
	}
	var logID string
	if u.setStatus {
		change := StatusChange{StatusSet: true, Status: u.status}
		if _, err := applyBookStatusChanges(ctx, tx, readerID, []string{bookID}, change, time.Now().Unix()); err != nil {
			return "", err
		}
	}
	// Progress comes after the status, because starting a book again adds a 0%
	// entry to its history.
	if u.percent != nil || u.page != nil {
		correct, err := tabletCorrection(ctx, tx, readerID, bookID, u)
		if err != nil {
			return "", err
		}
		saved, err := saveManualProgressTx(ctx, tx, readerID, bookID, correct, u.percent, u.page, nil)
		if err != nil {
			return "", err
		}
		logID = saved.ID
	}
	if u.setRating {
		if err := writeBookRating(ctx, tx, readerID, bookID, u.rating); err != nil {
			return "", err
		}
	}
	return logID, tx.Commit()
}

// tabletCorrection returns the history entry that an update replaces, or an
// empty ID to add a new one. Only a recent manual entry that is still the
// newest for the book counts, so progress saved elsewhere is never rewritten.
func tabletCorrection(ctx context.Context, tx *sql.Tx, readerID, bookID string, u tabletUpdate) (string, error) {
	if u.progressLogID == "" || u.setStatus {
		return "", nil
	}
	var id, source string
	var createdAt int64
	err := tx.QueryRowContext(ctx, `
		SELECT id, source, created_at FROM user_book_progress_log
		WHERE user_id = ? AND book_id = ?
		ORDER BY occurred_at DESC, created_at DESC, rowid DESC
		LIMIT 1
	`, readerID, bookID).Scan(&id, &source, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if id != u.progressLogID || source != "manual" || time.Since(time.Unix(createdAt, 0)) > tabletCorrectionWindow {
		return "", nil
	}
	return id, nil
}

// PUT /api/tablet/readers/{userId}/books/{bookId}
func (s *Service) handleUpdateTabletBook(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.ValidateCSRF(r); err != nil {
		httpapi.WriteError(w, err.Status, err.Message)
		return
	}
	ctx := r.Context()
	userID := httpapi.SessionFromContext(ctx).User.ID
	readerID, bookID := r.PathValue("userId"), r.PathValue("bookId")

	var body map[string]json.RawMessage
	if err := httpapi.DecodeJSON(r, &body, httpapi.DefaultMaxBodyBytes, true); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}
	var progressLogID string
	update, err := parseTabletUpdate(body)
	if err == nil {
		progressLogID, err = s.updateTabletBook(ctx, userID, readerID, bookID, update)
	}
	if err != nil {
		s.writeErrWithFallback(w, "PUT /api/tablet/readers/{userId}/books/{bookId} failed", "Failed to update the book", err)
		return
	}

	rows, err := queryTabletRows(ctx, s.db, userID, readerID, `WHERE b.id = ?`, bookID)
	if err != nil {
		s.writeErr(w, "PUT /api/tablet/readers/{userId}/books/{bookId} read failed", err)
		return
	}
	if len(rows) == 0 {
		httpapi.WriteError(w, http.StatusNotFound, "Book not found")
		return
	}
	items, err := s.tabletBooks(ctx, userID, readerID, rows)
	if err != nil {
		s.writeErr(w, "PUT /api/tablet/readers/{userId}/books/{bookId} details failed", err)
		return
	}
	items[0].ProgressLogID = progressLogID
	writeTabletData(w, items[0])
}
