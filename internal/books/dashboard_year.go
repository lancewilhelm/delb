package books

import (
	"context"
	"database/sql"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lancewilhelm/delb/internal/db/sqlutil"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

// yearBook is one finish on the Year shelf. A book that was finished twice in
// the year has two.
type yearBook struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Authors        []string `json:"authorNames"`
	CoverImagePath *string  `json:"coverImagePath"`
	UpdatedAt      string   `json:"updatedAt"`
	SpineRevision  *string  `json:"spineRevision"`
	Pages          *int64   `json:"pages"`
	ShelfWidth     *int64   `json:"shelfWidth"`
	ShelfHeight    *int64   `json:"shelfHeight"`
	FinishedDate   string   `json:"finishedDate"`
	startedDate    string
}

// yearDay is one day on which the reader read. Pages is null when no amount is
// known.
type yearDay struct {
	Date  string `json:"date"`
	Pages *int64 `json:"pages"`
}

// readingYear is the reader's year for the dashboard's Year view.
type readingYear struct {
	Year int `json:"year"`
	// FirstYear is the earliest year with a finish or a reading day.
	FirstYear int    `json:"firstYear"`
	Today     string `json:"today"`
	Finished  int    `json:"finished"`
	Pages     int64  `json:"pages"`
	// Streak is the run of days up to today, or to yesterday before the reader
	// reads today. For an earlier year it is the longest run in that year.
	Streak int `json:"streak"`
	// TypicalDays is the median time from start to finish, or null when fewer
	// than three finishes have both dates.
	TypicalDays *int       `json:"typicalDays"`
	Books       []yearBook `json:"books"`
	Days        []yearDay  `json:"days"`
}

// recordReadingDay notes that the reader moved through a book today, so that
// reading in Delb counts as a day even when progress sync is off.
func recordReadingDay(ctx context.Context, tx *sql.Tx, userID, bookID string, now int64, from sql.NullFloat64, to *float64) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO user_reading_days (user_id, book_id, day, from_progress, to_progress)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(user_id, book_id, day) DO UPDATE SET
			to_progress = coalesce(excluded.to_progress, to_progress)
	`, userID, bookID, calendarDateLocal(now), from, to)
	return err
}

type bookDay struct{ book, day string }

// readingDays returns every day on which the reader read a visible book, with
// the pages when they are known. Saved places in the reader and progress
// entries can describe the same reading, so the larger amount counts.
func readingDays(ctx context.Context, db *sql.DB, userID string) (map[string]*int64, error) {
	percent := map[bookDay]float64{}
	pages := map[string]int64{}

	var book string
	var last float64
	var known bool
	if err := queryEach(ctx, db, `
		SELECT l.book_id, coalesce(b.pages, 0), l.source, l.progress_percent,
			delb_progress_event_time(l.source, l.occurred_at, l.created_at) AS event_at
		FROM user_book_progress_log l
		JOIN books b ON b.id = l.book_id
		JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = l.user_id
		WHERE l.user_id = ?
		ORDER BY l.book_id, event_at, l.occurred_at, l.created_at, l.rowid
	`, []any{userID}, func(rows rowScanner) error {
		var id, source string
		var pageCount, at int64
		var progress float64
		if err := rows.Scan(&id, &pageCount, &source, &progress, &at); err != nil {
			return err
		}
		if id != book {
			book, last, known = id, 0, false
			pages[id] = pageCount
		}
		if source == restartSource {
			last, known = 0, true
			return nil
		}
		// A finish date alone does not say that the whole book was read that day.
		gained := math.Max(0, progress-last)
		if !known && (source == "status-finished" || source == pastFinishSource) {
			gained = 0
		}
		percent[bookDay{id, calendarDateLocal(at)}] += gained
		last, known = progress, true
		return nil
	}); err != nil {
		return nil, err
	}

	if err := queryEach(ctx, db, `
		SELECT d.book_id, coalesce(b.pages, 0), d.day, max(0, coalesce(d.to_progress - d.from_progress, 0))
		FROM user_reading_days d
		JOIN books b ON b.id = d.book_id
		JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = d.user_id
		WHERE d.user_id = ?
	`, []any{userID}, func(rows rowScanner) error {
		var key bookDay
		var pageCount int64
		var gained float64
		if err := rows.Scan(&key.book, &pageCount, &key.day, &gained); err != nil {
			return err
		}
		pages[key.book] = pageCount
		percent[key] = math.Max(percent[key], gained)
		return nil
	}); err != nil {
		return nil, err
	}

	days := map[string]*int64{}
	for key, gained := range percent {
		if _, ok := days[key.day]; !ok {
			days[key.day] = nil
		}
		read := int64(math.Round(gained / 100 * float64(pages[key.book])))
		if read <= 0 {
			continue
		}
		if days[key.day] != nil {
			read += *days[key.day]
		}
		days[key.day] = &read
	}
	return days, nil
}

func dayBefore(day string) string {
	date, _ := parseLocalYMD(day)
	return date.AddDate(0, 0, -1).Format(time.DateOnly)
}

// currentStreak counts the days in a row up to today. A day that has only just
// begun does not end the run.
func currentStreak(days map[string]*int64, today string) int {
	day := today
	if _, read := days[day]; !read {
		day = dayBefore(day)
	}
	run := 0
	for {
		if _, read := days[day]; !read {
			return run
		}
		run++
		day = dayBefore(day)
	}
}

// longestStreak expects the days of one year in order.
func longestStreak(days []yearDay) int {
	longest, run := 0, 0
	for i, day := range days {
		if i == 0 || dayBefore(day.Date) != days[i-1].Date {
			run = 0
		}
		run++
		longest = max(longest, run)
	}
	return longest
}

func (s *Service) loadReadingYear(ctx context.Context, userID string, year int, now time.Time) (readingYear, error) {
	local := now.In(time.Local)
	out := readingYear{Year: year, FirstYear: local.Year(), Today: local.Format(time.DateOnly), Days: []yearDay{}}

	days, err := readingDays(ctx, s.db, userID)
	if err != nil {
		return out, err
	}
	prefix := time.Date(year, time.January, 1, 0, 0, 0, 0, time.Local).Format("2006-")
	for day, pages := range days {
		if strings.HasPrefix(day, prefix) {
			out.Days = append(out.Days, yearDay{Date: day, Pages: pages})
		}
		if n, err := strconv.Atoi(day[:4]); err == nil {
			out.FirstYear = min(out.FirstYear, n)
		}
	}
	slices.SortFunc(out.Days, func(a, b yearDay) int { return strings.Compare(a.Date, b.Date) })
	if year == local.Year() {
		out.Streak = currentStreak(days, out.Today)
	} else {
		out.Streak = longestStreak(out.Days)
	}

	var firstFinish sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `
		SELECT min(reads.finished_at) FROM `+finishedReadsSQL+` reads
		JOIN visible_books vb ON vb.book_id = reads.book_id AND vb.user_id = reads.user_id
		WHERE reads.user_id = ?
	`, userID).Scan(&firstFinish); err != nil {
		return out, err
	}
	if firstFinish.Valid {
		out.FirstYear = min(out.FirstYear, time.Unix(firstFinish.Int64, 0).In(time.Local).Year())
	}

	start := time.Date(year, time.January, 1, 0, 0, 0, 0, time.Local)
	out.Books, err = queryList(ctx, s.db, `
		SELECT b.id, b.title, b.cover_image_path, b.updated_at,
			(SELECT revision FROM book_spines WHERE book_id = b.id),
			b.pages, CASE WHEN dim.manual_width = 1 THEN dim.width END, dim.height,
			coalesce((SELECT group_concat(name, char(31)) FROM (
				SELECT a.name FROM book_authors ba JOIN authors a ON a.id = ba.author_id
				WHERE ba.book_id = b.id
				ORDER BY ba.position IS NULL, ba.position, a.sort_name
			)), ''),
			reads.started_at, reads.finished_at
		FROM `+finishedReadsSQL+` reads
		JOIN books b ON b.id = reads.book_id
		JOIN visible_books vb ON vb.book_id = b.id AND vb.user_id = reads.user_id
		LEFT JOIN book_shelf_dimensions dim ON dim.book_id = b.id
		WHERE reads.user_id = ? AND reads.finished_at >= ? AND reads.finished_at < ?
		ORDER BY reads.finished_at, b.id
	`, []any{userID, start.Unix(), start.AddDate(1, 0, 0).Unix()}, scanYearBook)
	if err != nil {
		return out, err
	}

	spans := []int{}
	for _, book := range out.Books {
		if book.Pages != nil {
			out.Pages += *book.Pages
		}
		if span := inclusiveDaySpan(book.startedDate, book.FinishedDate); span > 0 {
			spans = append(spans, span)
		}
	}
	out.Finished = len(out.Books)
	if len(spans) >= 3 {
		slices.Sort(spans)
		middle := len(spans) / 2
		typical := spans[middle]
		if len(spans)%2 == 0 {
			typical = int(math.Round(float64(spans[middle-1]+spans[middle]) / 2))
		}
		out.TypicalDays = &typical
	}
	return out, nil
}

func scanYearBook(rows rowScanner) (yearBook, error) {
	var book yearBook
	var cover, spine sql.NullString
	var pages, width, height, startedAt sql.NullInt64
	var authors string
	var updatedAt, finishedAt int64
	err := rows.Scan(&book.ID, &book.Title, &cover, &updatedAt, &spine, &pages, &width, &height, &authors, &startedAt, &finishedAt)
	book.CoverImagePath = sqlutil.NullStringPtr(cover)
	book.SpineRevision = sqlutil.NullStringPtr(spine)
	book.Pages = sqlutil.NullInt64Ptr(pages)
	book.ShelfWidth = sqlutil.NullInt64Ptr(width)
	book.ShelfHeight = sqlutil.NullInt64Ptr(height)
	book.UpdatedAt = formatUnixSecISO(updatedAt)
	book.FinishedDate = calendarDateLocal(finishedAt)
	if startedAt.Valid {
		book.startedDate = calendarDateLocal(startedAt.Int64)
	}
	book.Authors = []string{}
	if authors != "" {
		book.Authors = strings.Split(authors, authorSeparator)
	}
	return book, err
}

// GET /api/dashboard/year?year=
func (s *Service) handleGetDashboardYear(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	now := time.Now()
	year := now.In(time.Local).Year()
	if raw := r.URL.Query().Get("year"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > year {
			httpapi.WriteError(w, http.StatusBadRequest, "Invalid year")
			return
		}
		year = n
	}
	data, err := s.loadReadingYear(r.Context(), httpapi.SessionFromContext(r.Context()).User.ID, year, now)
	if err != nil {
		s.writeErrWithFallback(w, "GET /api/dashboard/year failed", "Failed to load your year", err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "data": data})
}
