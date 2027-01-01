package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lancewilhelm/delb/internal/books"
	"github.com/lancewilhelm/delb/internal/db/sqlutil"
	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/storage"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

type healthStatus string

const (
	healthOK    healthStatus = "ok"
	healthWarn  healthStatus = "warn"
	healthError healthStatus = "error"
)

type healthCheckResult struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	Status   healthStatus     `json:"status"`
	Message  string           `json:"message"`
	HowToFix string           `json:"howToFix,omitempty"`
	Meta     map[string]any   `json:"meta,omitempty"`
	Sample   []map[string]any `json:"sample,omitempty"`
}

var healthCoverCandidates = []string{
	"cover.jpg",
	"cover.jpeg",
	"cover.png",
	"cover.webp",
	"cover.gif",
	"cover.svg",
	"cover.avif",
	"cover.tif",
	"cover.tiff",
	"cover.source.jpg",
	"cover.source.jpeg",
	"cover.source.png",
	"cover.source.webp",
	"source.jpg",
	"source.jpeg",
	"source.png",
	"source.webp",
}

func worstHealthStatus(a, b healthStatus) healthStatus {
	rank := map[healthStatus]int{healthOK: 0, healthWarn: 1, healthError: 2}
	if rank[a] >= rank[b] {
		return a
	}
	return b
}

func normalizeIntParam(raw json.RawMessage, fallback, minVal, maxVal int) int {
	v := fallback
	var num float64
	var s string
	switch trimmed := strings.TrimSpace(string(raw)); {
	case trimmed == "" || trimmed == "null":
	case json.Unmarshal(raw, &num) == nil:
		if !math.IsNaN(num) && !math.IsInf(num, 0) {
			v = int(math.Floor(num))
		}
	case json.Unmarshal(raw, &s) == nil:
		if s = strings.TrimSpace(s); s == "" {
			v = 0
		} else if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			v = int(math.Floor(f))
		}
	}
	return min(max(v, minVal), maxVal)
}

func dirnamePosix(posixPath string) string {
	rawParts := strings.Split(posixPath, "/")
	parts := make([]string, 0, len(rawParts))
	for _, p := range rawParts {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) <= 1 {
		return ""
	}
	return strings.Join(parts[:len(parts)-1], "/")
}

func existsFile(absPath string) bool {
	st, err := os.Stat(absPath)
	return err == nil && st.Mode().IsRegular()
}

// missingFromLibrary reports whether the library-relative path rel names no
// file. reason is "invalid-path" when rel does not resolve under the library.
// A blank rel is not missing.
func (s *Service) missingFromLibrary(rel string) (missing bool, reason string) {
	trimmed := strings.TrimSpace(rel)
	if trimmed == "" {
		return false, ""
	}
	abs, err := storage.ResolveUnderLibrary(s.libraryDir, trimmed)
	if err != nil {
		return true, "invalid-path"
	}
	return !existsFile(abs), ""
}

func isNotFound(err error) bool {
	var httpErr *httpapi.HTTPError
	return errors.As(err, &httpErr) && httpErr.Status == http.StatusNotFound
}

func withReason(sample map[string]any, reason string) map[string]any {
	if reason != "" {
		sample["reason"] = reason
	}
	return sample
}

func existsDir(absPath string) bool {
	st, err := os.Stat(absPath)
	return err == nil && st.IsDir()
}

// POST /api/settings/admin/health
func (s *Service) handleAdminHealth(w http.ResponseWriter, r *http.Request) {
	swu := httpapi.SessionFromContext(r.Context())

	var body struct {
		Mode                json.RawMessage `json:"mode"`
		SampleLimit         json.RawMessage `json:"sampleLimit"`
		MaxFilesToStat      json.RawMessage `json:"maxFilesToStat"`
		MaxDirsToStat       json.RawMessage `json:"maxDirsToStat"`
		MaxBooksForFuzzy    json.RawMessage `json:"maxBooksForFuzzy"`
		MaxFuzzyComparisons json.RawMessage `json:"maxFuzzyComparisons"`
		Cursor              healthCursor    `json:"cursor"`
	}
	if err := httpapi.DecodeJSON(r, &body, httpapi.DefaultMaxBodyBytes, true); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}

	if !body.Cursor.valid() {
		httpapi.WriteError(w, http.StatusBadRequest, "Invalid health check cursor")
		return
	}

	mode := "quick"
	var modeStr string
	if len(body.Mode) > 0 && json.Unmarshal(body.Mode, &modeStr) == nil {
		if strings.EqualFold(strings.TrimSpace(modeStr), "deep") {
			mode = "deep"
		}
	}

	sampleLimit := normalizeIntParam(body.SampleLimit, 20, 0, 100)
	limits := deepHealthLimits{
		sample:           sampleLimit,
		files:            normalizeIntParam(body.MaxFilesToStat, 5000, 0, 50_000),
		dirs:             normalizeIntParam(body.MaxDirsToStat, 5000, 0, 50_000),
		fuzzyBooks:       normalizeIntParam(body.MaxBooksForFuzzy, 3000, 0, 20_000),
		fuzzyComparisons: normalizeIntParam(body.MaxFuzzyComparisons, 150_000, 0, 2_000_000),
	}

	startTime := time.Now().UTC()
	startedAt := startTime.Format(iso8601Millis)
	s.logger.InfoContext(r.Context(), "starting library health check", "mode", mode)
	ctx := r.Context()
	results := make([]healthCheckResult, 0, 11)

	// 2) Empty titles
	{
		var emptyCount int
		if err := s.db.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM books WHERE TRIM(title) = ''
		`).Scan(&emptyCount); err != nil {
			s.writeErr(w, "POST /api/settings/admin/health empty-title count failed", err)
			return
		}
		sample := make([]map[string]any, 0)
		if sampleLimit > 0 && emptyCount > 0 {
			rows, err := s.db.QueryContext(ctx, `
				SELECT id FROM books WHERE TRIM(title) = '' LIMIT ?
			`, sampleLimit)
			if err != nil {
				s.writeErr(w, "POST /api/settings/admin/health empty-title sample failed", err)
				return
			}
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					_ = rows.Close()
					s.writeErr(w, "POST /api/settings/admin/health empty-title scan failed", err)
					return
				}
				sample = append(sample, map[string]any{"id": id})
			}
			_ = rows.Close()
		}
		check := healthCheckResult{
			ID:      "books.empty-title",
			Name:    "Empty book titles",
			Status:  healthOK,
			Message: "No books with empty titles found",
			Meta:    map[string]any{"emptyCount": emptyCount},
			Sample:  sample,
		}
		if emptyCount > 0 {
			check.Status = healthError
			check.Message = fmt.Sprintf("%d book(s) have an empty title", emptyCount)
			check.HowToFix = "Edit the book title (or delete the record if it is junk)."
		}
		results = append(results, check)
	}

	// 3) Duplicate identifiers across books
	{
		rows, err := s.db.QueryContext(ctx, `
			SELECT type, value, json_group_array(DISTINCT book_id ORDER BY book_id)
			FROM book_identifiers
			GROUP BY type, value
			HAVING COUNT(DISTINCT book_id) > 1
			ORDER BY type, value
		`)
		if err != nil {
			s.writeErr(w, "POST /api/settings/admin/health identifiers.duplicates failed", err)
			return
		}
		var duplicateGroupCount int
		sample := make([]map[string]any, 0)
		for rows.Next() {
			duplicateGroupCount++
			if len(sample) == sampleLimit {
				continue
			}
			var typ, value, idsJSON string
			if err := rows.Scan(&typ, &value, &idsJSON); err != nil {
				_ = rows.Close()
				s.writeErr(w, "POST /api/settings/admin/health identifiers scan failed", err)
				return
			}
			var ids []string
			if err := json.Unmarshal([]byte(idsJSON), &ids); err != nil {
				_ = rows.Close()
				s.writeErr(w, "POST /api/settings/admin/health identifiers decode failed", err)
				return
			}
			sample = append(sample, map[string]any{
				"type": typ, "value": value, "bookCount": len(ids), "bookIds": ids,
			})
		}
		_ = rows.Close()
		if err := rows.Err(); err != nil {
			s.writeErr(w, "POST /api/settings/admin/health identifiers iteration failed", err)
			return
		}
		check := healthCheckResult{
			ID:      "identifiers.duplicates",
			Name:    "Duplicate identifiers (type/value)",
			Status:  healthOK,
			Message: "No duplicate identifiers found",
			Meta:    map[string]any{"duplicateGroupCount": duplicateGroupCount},
			Sample:  sample,
		}
		if duplicateGroupCount > 0 {
			check.Status = healthWarn
			check.Message = fmt.Sprintf("%d identifier value(s) are used by multiple books", duplicateGroupCount)
			check.HowToFix = "Review each group. Merge duplicates of the same book or correct an inaccurate identifier."
		}
		results = append(results, check)
	}

	conversionCheck, err := s.checkConversionCandidates(ctx, swu.User.ID, sampleLimit)
	if err != nil {
		s.writeErr(w, "POST /api/settings/admin/health conversion candidates failed", err)
		return
	}
	results = append(results, conversionCheck)

	// nextCursor stays nil, and encodes as null, when nothing is left to check.
	var nextCursor healthCursor
	if mode == "deep" {
		deepChecks, reached, err := s.runDeepHealthChecks(ctx, body.Cursor, limits)
		if err != nil {
			s.writeErr(w, "POST /api/settings/admin/health deep checks failed", err)
			return
		}
		results = append(results, deepChecks...)
		if reached.incomplete() {
			nextCursor = reached
		}
	}

	finishedAt := time.Now().UTC().Format(iso8601Millis)
	overall := healthOK
	for _, r := range results {
		overall = worstHealthStatus(overall, r.Status)
	}

	s.logger.InfoContext(r.Context(), "completed library health check",
		"mode", mode,
		"overall", string(overall),
		"checks", len(results),
		"durationMs", time.Since(startTime).Milliseconds(),
	)

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"mode":       mode,
			"startedAt":  startedAt,
			"finishedAt": finishedAt,
			"overall":    overall,
			"results":    results,
			"incomplete": nextCursor != nil,
			"nextCursor": nextCursor,
		},
	})
}

// healthCheckCursor records how far one deep check has read. Positions are keys
// rather than row offsets, so a row deleted between passes cannot make the next
// pass skip another row.
type healthCheckCursor struct {
	// After is the last book ID, file ID, or folder inspected.
	After   string `json:"after,omitempty"`
	Checked int    `json:"checked"`
	// Found and Unreadable count findings from every pass so far.
	Found      int  `json:"found"`
	Unreadable int  `json:"unreadable,omitempty"`
	Done       bool `json:"done"`
	// PendingBook and PendingPeer are set when the comparison limit stopped the
	// fuzzy scan partway through a book. PendingPeer is the last book compared
	// with PendingBook.
	PendingBook string `json:"pendingBook,omitempty"`
	PendingPeer string `json:"pendingPeer,omitempty"`
}

// healthCursor maps a deep check ID to its position.
type healthCursor map[string]healthCheckCursor

func (c healthCursor) valid() bool {
	for _, cur := range c {
		if cur.Checked < 0 || cur.Found < 0 || cur.Unreadable < 0 {
			return false
		}
	}
	return true
}

func (c healthCursor) incomplete() bool {
	for _, cur := range c {
		if !cur.Done {
			return true
		}
	}
	return false
}

type deepHealthLimits struct {
	sample, files, dirs, fuzzyBooks, fuzzyComparisons int
}

// finishDeepCheck marks cur done when nothing remains and adds the progress to
// the check. unit and none complete the sentence "Checked 5 of 9 <unit>; <none>
// so far."
func finishDeepCheck(check *healthCheckResult, cur *healthCheckCursor, remaining int, unit, none string) {
	cur.Done = remaining == 0
	total := cur.Checked + remaining
	check.Meta["checked"] = cur.Checked
	check.Meta["total"] = total
	check.Meta["incomplete"] = !cur.Done
	if cur.Done {
		return
	}
	progress := message.NewPrinter(language.English).Sprintf("Checked %d of %d %s", cur.Checked, total, unit)
	if check.Status == healthOK {
		check.Status = healthWarn
		check.Message = fmt.Sprintf("%s; %s so far. Continue scan to check the rest.", progress, none)
	} else {
		check.Message = fmt.Sprintf("%s so far. %s. Continue scan to check the rest.", check.Message, progress)
	}
}

// runDeepHealthChecks resumes each check from cursor and returns the position
// that each one reached. Counts are cumulative; samples cover this pass only.
func (s *Service) runDeepHealthChecks(ctx context.Context, cursor healthCursor, limits deepHealthLimits) ([]healthCheckResult, healthCursor, error) {
	checks := []struct {
		id  string
		run func(context.Context, *healthCheckCursor, deepHealthLimits) (healthCheckResult, error)
	}{
		{"duplicates.fuzzy-title-author", s.checkFuzzyDuplicates},
		{"book-files.missing-on-disk", s.checkBookFilesOnDisk},
		{"covers.cover-image-path-missing-on-disk", s.checkCoversOnDisk},
		{"covers.missing-thumb-when-cover-exists", s.checkThumbnails},
		// Keep this check ID for clients that use it to show the sync action.
		{"epub.metadata-out-of-sync", s.checkBookFileMetadataSync},
	}
	out := make([]healthCheckResult, 0, len(checks))
	next := make(healthCursor, len(checks))
	for _, c := range checks {
		if c.id == "epub.metadata-out-of-sync" && s.books == nil {
			continue
		}
		cur := cursor[c.id]
		check, err := c.run(ctx, &cur, limits)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", c.id, err)
		}
		check.ID = c.id
		out = append(out, check)
		next[c.id] = cur
	}
	return out, next, nil
}

// checkFuzzyDuplicates compares each book with the books before it in ID order,
// so a resumed pass still compares new books with those from earlier passes.
func (s *Service) checkFuzzyDuplicates(ctx context.Context, cur *healthCheckCursor, limits deepHealthLimits) (healthCheckResult, error) {
	type sig struct {
		id              string
		title           string
		coverImagePath  *string
		createdAt       string
		createdByUserID *string
		authorNames     []string
		titleTokens     []string
		authorTokens    []string
	}
	fail := func(err error) (healthCheckResult, error) { return healthCheckResult{}, err }

	var bookRows []sig
	if !cur.Done && limits.fuzzyBooks > 0 {
		rows, err := s.db.QueryContext(ctx, `
			SELECT id, title, cover_image_path, created_at, created_by_user_id
			FROM books
			WHERE id <= ?1 OR id IN (SELECT id FROM books WHERE id > ?1 ORDER BY id LIMIT ?2)
			ORDER BY id
		`, cur.After, limits.fuzzyBooks)
		if err != nil {
			return fail(err)
		}
		defer rows.Close()
		for rows.Next() {
			var (
				b          sig
				cover      sql.NullString
				createdSec int64
				createdBy  sql.NullString
			)
			if err := rows.Scan(&b.id, &b.title, &cover, &createdSec, &createdBy); err != nil {
				return fail(err)
			}
			b.coverImagePath = sqlutil.NullStringPtr(cover)
			b.createdAt = time.Unix(createdSec, 0).UTC().Format(iso8601Millis)
			b.createdByUserID = sqlutil.NullStringPtr(createdBy)
			bookRows = append(bookRows, b)
		}
		if err := rows.Err(); err != nil {
			return fail(err)
		}
	}

	authorNamesByBookID := make(map[string][]string, len(bookRows))
	for chunk := range slices.Chunk(bookRows, 400) {
		args := make([]any, 0, len(chunk))
		for _, b := range chunk {
			args = append(args, b.id)
		}
		aRows, err := s.db.QueryContext(ctx, `
			SELECT ba.book_id, a.name
			FROM book_authors ba
			INNER JOIN authors a ON a.id = ba.author_id
			WHERE ba.book_id IN (`+sqlutil.Placeholders(len(args))+`)
			ORDER BY COALESCE(ba.position, 999) ASC, a.name ASC
		`, args...)
		if err != nil {
			return fail(err)
		}
		for aRows.Next() {
			var bid, name string
			if err := aRows.Scan(&bid, &name); err != nil {
				_ = aRows.Close()
				return fail(err)
			}
			authorNamesByBookID[bid] = append(authorNamesByBookID[bid], name)
		}
		_ = aRows.Close()
		if err := aRows.Err(); err != nil {
			return fail(err)
		}
	}

	comparisons := 0
	samplePairs := make([]map[string]any, 0)
	sampleIDSet := make(map[string]struct{})
	pairSide := func(b sig) map[string]any {
		return map[string]any{
			"id":             b.id,
			"title":          b.title,
			"authorNames":    b.authorNames,
			"coverImagePath": b.coverImagePath,
			"createdAt":      b.createdAt,
			"ownerUserId":    b.createdByUserID,
		}
	}

	bySeed := make(map[string][]sig)
scan:
	for _, b := range bookRows {
		b.authorNames = authorNamesByBookID[b.id]
		if b.authorNames == nil {
			b.authorNames = []string{}
		}
		b.titleTokens = books.FuzzyTokens(b.title)
		b.authorTokens = books.FuzzyTokens(strings.Join(b.authorNames, " "))
		seed := books.FuzzySeedToken(b.titleTokens)

		if b.id > cur.After {
			if seed != "" {
				for _, a := range bySeed[seed] {
					if b.id == cur.PendingBook && a.id <= cur.PendingPeer {
						continue
					}
					if comparisons >= limits.fuzzyComparisons {
						break scan
					}
					comparisons++
					cur.PendingBook, cur.PendingPeer = b.id, a.id
					score := books.FuzzyTitleAuthorScore(a.titleTokens, a.authorTokens, b.titleTokens, b.authorTokens)
					if score < books.FuzzyDuplicateThreshold {
						continue
					}
					cur.Found++
					if len(samplePairs) < limits.sample {
						sampleIDSet[a.id] = struct{}{}
						sampleIDSet[b.id] = struct{}{}
						samplePairs = append(samplePairs, map[string]any{
							"score":   score,
							"bookIds": []string{a.id, b.id},
							"a":       pairSide(a),
							"b":       pairSide(b),
						})
					}
				}
			}
			cur.After = b.id
			cur.Checked++
			cur.PendingBook, cur.PendingPeer = "", ""
		}
		if seed != "" {
			bySeed[seed] = append(bySeed[seed], b)
		}
	}

	if len(sampleIDSet) > 0 {
		args := make([]any, 0, len(sampleIDSet))
		for id := range sampleIDSet {
			args = append(args, id)
		}
		ownerByBookID := make(map[string]map[string]any)
		oRows, err := s.db.QueryContext(ctx, `
			SELECT b.id, b.created_by_user_id, u.name, u.email
			FROM books b
			LEFT JOIN users u ON u.id = b.created_by_user_id
			WHERE b.id IN (`+sqlutil.Placeholders(len(args))+`)
		`, args...)
		if err != nil {
			return fail(err)
		}
		defer oRows.Close()
		for oRows.Next() {
			var bid string
			var uid, uname, uemail sql.NullString
			if err := oRows.Scan(&bid, &uid, &uname, &uemail); err != nil {
				return fail(err)
			}
			ownerByBookID[bid] = map[string]any{
				"userId": sqlutil.NullStringPtr(uid),
				"name":   sqlutil.NullStringPtr(uname),
				"email":  sqlutil.NullStringPtr(uemail),
			}
		}
		if err := oRows.Err(); err != nil {
			return fail(err)
		}

		for _, p := range samplePairs {
			for _, side := range []string{"a", "b"} {
				m := p[side].(map[string]any)
				// A book with no owner row gets a nil map, which encodes as null.
				m["owner"] = ownerByBookID[m["id"].(string)]
			}
		}
	}

	remaining, err := s.countRemaining(ctx, cur, `SELECT COUNT(*) FROM books WHERE id > ?`)
	if err != nil {
		return fail(err)
	}
	check := healthCheckResult{
		Name:    "Possible duplicates (fuzzy title/author)",
		Status:  healthOK,
		Message: "No fuzzy title/author duplicates found",
		Meta: map[string]any{
			"scannedBooks":        cur.Checked,
			"totalBooks":          cur.Checked + remaining,
			"comparisons":         comparisons,
			"threshold":           books.FuzzyDuplicateThreshold,
			"maxBooksForFuzzy":    limits.fuzzyBooks,
			"maxFuzzyComparisons": limits.fuzzyComparisons,
		},
		Sample: samplePairs,
	}
	if cur.Found > 0 {
		check.Status = healthWarn
		check.Message = fmt.Sprintf("%d possible duplicate pair(s) found by fuzzy match", cur.Found)
		check.HowToFix = "Compare each pair before merging. Keep separate entries for editions you want to track independently."
	}
	finishDeepCheck(&check, cur, remaining, "books", "no fuzzy duplicates found")
	return check, nil
}

// countRemaining runs a count of the rows after cur. A check that an earlier
// pass finished has none.
func (s *Service) countRemaining(ctx context.Context, cur *healthCheckCursor, query string) (int, error) {
	if cur.Done {
		return 0, nil
	}
	var n int
	err := s.db.QueryRowContext(ctx, query, cur.After).Scan(&n)
	return n, err
}

// scanMissingPaths checks the library paths that from selects. from is a FROM
// and WHERE clause that the keyset condition on id extends.
func (s *Service) scanMissingPaths(
	ctx context.Context,
	cur *healthCheckCursor,
	columns, from string,
	limits deepHealthLimits,
	describe func(id, bookID, rel string) map[string]any,
) (sample []map[string]any, remaining int, err error) {
	sample = make([]map[string]any, 0)
	if cur.Done {
		return sample, 0, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+columns+` `+from+` AND id > ? ORDER BY id LIMIT ?`, cur.After, limits.files)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, bookID, rel string
		if err := rows.Scan(&id, &bookID, &rel); err != nil {
			return nil, 0, err
		}
		cur.After = id
		cur.Checked++
		if gone, reason := s.missingFromLibrary(rel); gone {
			cur.Found++
			if len(sample) < limits.sample {
				sample = append(sample, withReason(describe(id, bookID, rel), reason))
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	remaining, err = s.countRemaining(ctx, cur, `SELECT COUNT(*) `+from+` AND id > ?`)
	return sample, remaining, err
}

func (s *Service) checkBookFilesOnDisk(ctx context.Context, cur *healthCheckCursor, limits deepHealthLimits) (healthCheckResult, error) {
	sample, remaining, err := s.scanMissingPaths(ctx, cur,
		`id, book_id, relative_path`, `FROM book_files WHERE TRUE`, limits,
		func(id, bookID, rel string) map[string]any {
			return map[string]any{"id": id, "bookId": bookID, "relativePath": rel}
		})
	if err != nil {
		return healthCheckResult{}, err
	}
	check := healthCheckResult{
		Name:    "Book files missing on disk",
		Status:  healthOK,
		Message: "All checked book file pointers exist on disk",
		Meta:    map[string]any{"missing": cur.Found, "maxFilesToStat": limits.files},
		Sample:  sample,
	}
	if cur.Found > 0 {
		check.Status = healthError
		check.Message = fmt.Sprintf("%d book file pointer(s) do not exist on disk", cur.Found)
		check.HowToFix = "Restore missing files under library/, update the stored relative path, or remove the broken book_files row."
	}
	finishDeepCheck(&check, cur, remaining, "book files", "no missing files found")
	return check, nil
}

func (s *Service) checkCoversOnDisk(ctx context.Context, cur *healthCheckCursor, limits deepHealthLimits) (healthCheckResult, error) {
	sample, remaining, err := s.scanMissingPaths(ctx, cur,
		`id, id, cover_image_path`,
		`FROM books WHERE cover_image_path IS NOT NULL AND TRIM(cover_image_path) <> ''`, limits,
		func(_, bookID, rel string) map[string]any {
			return map[string]any{"bookId": bookID, "coverImagePath": rel}
		})
	if err != nil {
		return healthCheckResult{}, err
	}
	check := healthCheckResult{
		Name:    "Cover image path missing on disk",
		Status:  healthOK,
		Message: "All checked cover_image_path files exist on disk",
		Meta:    map[string]any{"missing": cur.Found, "maxFilesToStat": limits.files},
		Sample:  sample,
	}
	if cur.Found > 0 {
		check.Status = healthWarn
		check.Message = fmt.Sprintf("%d book(s) have cover_image_path set but the file is missing", cur.Found)
		check.HowToFix = "Regenerate the thumbnail/cover file for the book, or clear cover_image_path if no cover should be shown."
	}
	finishDeepCheck(&check, cur, remaining, "cover paths", "no missing covers found")
	return check, nil
}

// referencedBookDirs returns every folder that a book file or cover path names,
// in sorted order.
func (s *Service) referencedBookDirs(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT relative_path FROM book_files
		UNION
		SELECT cover_image_path FROM books WHERE cover_image_path IS NOT NULL
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	dirSet := make(map[string]struct{})
	for rows.Next() {
		var rel string
		if err := rows.Scan(&rel); err != nil {
			return nil, err
		}
		if d := dirnamePosix(strings.TrimSpace(rel)); d != "" {
			dirSet[d] = struct{}{}
		}
	}
	return slices.Sorted(maps.Keys(dirSet)), rows.Err()
}

// coverWithoutThumb reports whether the library folder holds a cover but no
// thumb.webp.
func (s *Service) coverWithoutThumb(dirRelPosix string) bool {
	probeAbs, err := storage.ResolveUnderLibrary(s.libraryDir, dirRelPosix+"/x")
	if err != nil {
		return false
	}
	dirAbs := filepath.Dir(probeAbs)
	if !existsDir(dirAbs) || existsFile(filepath.Join(dirAbs, "thumb.webp")) {
		return false
	}
	return slices.ContainsFunc(healthCoverCandidates, func(name string) bool {
		return existsFile(filepath.Join(dirAbs, name))
	})
}

func (s *Service) checkThumbnails(ctx context.Context, cur *healthCheckCursor, limits deepHealthLimits) (healthCheckResult, error) {
	sample := make([]map[string]any, 0)
	remaining := 0
	if !cur.Done {
		dirs, err := s.referencedBookDirs(ctx)
		if err != nil {
			return healthCheckResult{}, err
		}
		start, found := slices.BinarySearch(dirs, cur.After)
		if found {
			start++
		}
		dirs = dirs[start:]
		batch := dirs[:min(len(dirs), limits.dirs)]
		remaining = len(dirs) - len(batch)
		for _, dir := range batch {
			cur.After = dir
			cur.Checked++
			if !s.coverWithoutThumb(dir) {
				continue
			}
			cur.Found++
			if len(sample) < limits.sample {
				sample = append(sample, map[string]any{
					"dir": "library/" + strings.TrimPrefix(strings.TrimPrefix(dir, "library/"), "library\\"),
				})
			}
		}
	}

	check := healthCheckResult{
		Name:    "Missing thumb.webp when a cover exists",
		Status:  healthOK,
		Message: "No missing thumbnails found in referenced book folders",
		// Only cover folders without a thumbnail are counted, so coverDirs and
		// missingThumb report the same number.
		Meta: map[string]any{
			"checkedDirs":   cur.Checked,
			"coverDirs":     cur.Found,
			"missingThumb":  cur.Found,
			"maxDirsToStat": limits.dirs,
		},
		Sample: sample,
	}
	if cur.Found > 0 {
		check.Status = healthWarn
		check.Message = fmt.Sprintf("%d book folder(s) have a cover but no thumb.webp", cur.Found)
		check.HowToFix = "Regenerate the thumbnail (thumb.webp) for each affected folder."
	}
	finishDeepCheck(&check, cur, remaining, "book folders", "no missing thumbnails found")
	return check, nil
}

func (s *Service) checkBookFileMetadataSync(ctx context.Context, cur *healthCheckCursor, limits deepHealthLimits) (healthCheckResult, error) {
	type bookRow struct {
		id    string
		title string
	}
	var booksToScan []bookRow
	if !cur.Done && limits.files > 0 {
		rows, err := s.db.QueryContext(ctx, `
			SELECT DISTINCT b.id, b.title
			FROM books b
			INNER JOIN book_files bf ON bf.book_id = b.id
			WHERE lower(trim(bf.format)) IN `+books.MetadataSyncFormatsSQL+`
				AND b.id > ?
			ORDER BY b.id ASC
			LIMIT ?
		`, cur.After, limits.files)
		if err != nil {
			return healthCheckResult{}, err
		}
		for rows.Next() {
			var r bookRow
			if err := rows.Scan(&r.id, &r.title); err != nil {
				_ = rows.Close()
				return healthCheckResult{}, err
			}
			booksToScan = append(booksToScan, r)
		}
		if err := rows.Close(); err != nil {
			return healthCheckResult{}, err
		}
		if err := rows.Err(); err != nil {
			return healthCheckResult{}, err
		}
	}

	sample := make([]map[string]any, 0)

	for _, b := range booksToScan {
		cur.After = b.id
		cur.Checked++
		status, err := s.books.InspectBookMetadataSync(ctx, b.id)
		if isNotFound(err) {
			continue
		}
		if err != nil {
			return healthCheckResult{}, err
		}

		fieldSet := make(map[string]struct{})
		fields := make([]string, 0)
		hasOutOfSync := false
		hasUnreadable := false

		for _, f := range status.Files {
			switch f.Status {
			case books.FileMetadataStatusOutOfSync:
				hasOutOfSync = true
				for _, d := range f.Diffs {
					if _, seen := fieldSet[d.Field]; !seen {
						fieldSet[d.Field] = struct{}{}
						fields = append(fields, d.Field)
					}
				}
			case books.FileMetadataStatusUnreadable:
				hasUnreadable = true
			}
		}

		if hasOutOfSync {
			cur.Found++
			if len(sample) < limits.sample {
				sample = append(sample, map[string]any{
					"bookId": b.id,
					"title":  b.title,
					"fields": fields,
				})
			}
		}
		if hasUnreadable {
			cur.Unreadable++
			if !hasOutOfSync && len(sample) < limits.sample {
				sample = append(sample, map[string]any{
					"bookId":     b.id,
					"title":      b.title,
					"fields":     []string{},
					"unreadable": true,
				})
			}
		}
	}

	remaining, err := s.countRemaining(ctx, cur, `
		SELECT COUNT(DISTINCT b.id)
		FROM books b
		INNER JOIN book_files bf ON bf.book_id = b.id
		WHERE lower(trim(bf.format)) IN `+books.MetadataSyncFormatsSQL+` AND b.id > ?
	`)
	if err != nil {
		return healthCheckResult{}, err
	}

	outOfSync, unreadable := cur.Found, cur.Unreadable
	check := healthCheckResult{
		Name:    "Book files out of sync with catalog metadata",
		Status:  healthOK,
		Message: "All checked book files match catalog metadata",
		Meta: map[string]any{
			"scanned":    cur.Checked,
			"outOfSync":  outOfSync,
			"unreadable": unreadable,
		},
		Sample: sample,
	}
	if outOfSync > 0 || unreadable > 0 {
		check.Status = healthWarn
		switch {
		case outOfSync > 0 && unreadable > 0:
			check.Message = fmt.Sprintf("%d book(s) have file metadata out of sync with the catalog and %d have unreadable book files", outOfSync, unreadable)
		case outOfSync > 0:
			check.Message = fmt.Sprintf("%d book(s) have file metadata out of sync with the catalog", outOfSync)
		default:
			check.Message = fmt.Sprintf("%d book(s) have unreadable book files", unreadable)
		}
		check.HowToFix = "Use Sync out-of-sync book files to queue background metadata updates, or open an affected book, select Edit, and check Files and copies."
	}
	finishDeepCheck(&check, cur, remaining, "books with supported files", "no metadata mismatches found")
	return check, nil
}

// POST /api/settings/admin/metadata-sync
func (s *Service) handleAdminMetadataSync(w http.ResponseWriter, r *http.Request) {
	swu := httpapi.SessionFromContext(r.Context())
	if err := s.auth.ValidateCSRF(r); err != nil {
		httpapi.WriteError(w, err.Status, err.Message)
		return
	}
	if s.books == nil {
		httpapi.WriteError(w, http.StatusInternalServerError, "Books service is not configured")
		return
	}

	var body struct {
		BookIDs []string `json:"bookIds"`
	}
	if err := httpapi.DecodeJSON(r, &body, httpapi.DefaultMaxBodyBytes, true); err != nil {
		httpapi.WriteHTTPError(w, err)
		return
	}

	ctx := r.Context()
	var targetBookIDs []string
	if len(body.BookIDs) > 0 {
		seen := make(map[string]struct{}, len(body.BookIDs))
		for _, id := range body.BookIDs {
			trimmed := strings.TrimSpace(id)
			if trimmed == "" {
				continue
			}
			if _, dup := seen[trimmed]; dup {
				continue
			}
			seen[trimmed] = struct{}{}
			targetBookIDs = append(targetBookIDs, trimmed)
		}
	} else {
		rows, err := s.db.QueryContext(ctx, `
			SELECT DISTINCT book_id
			FROM book_files
			WHERE lower(trim(format)) IN `+books.MetadataSyncFormatsSQL+`
			ORDER BY book_id ASC
		`)
		if err != nil {
			s.writeErr(w, "POST /api/settings/admin/metadata-sync query failed", err)
			return
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				s.writeErr(w, "POST /api/settings/admin/metadata-sync scan failed", err)
				return
			}
			targetBookIDs = append(targetBookIDs, id)
		}
		if err := rows.Close(); err != nil {
			s.writeErr(w, "POST /api/settings/admin/metadata-sync close failed", err)
			return
		}
		if err := rows.Err(); err != nil {
			s.writeErr(w, "POST /api/settings/admin/metadata-sync rows failed", err)
			return
		}
	}

	scanned := 0
	outOfSync := 0
	queued := 0
	inSync := 0
	unreadable := 0

	for _, bookID := range targetBookIDs {
		status, err := s.books.InspectBookMetadataSync(ctx, bookID)
		if isNotFound(err) {
			continue
		}
		if err != nil {
			s.writeErr(w, "POST /api/settings/admin/metadata-sync inspect failed", err)
			return
		}

		hasSupportedFile := false
		hasOutOfSync := false
		hasUnreadable := false
		for _, f := range status.Files {
			if f.Status == books.FileMetadataStatusUnsupportedFormat {
				continue
			}
			hasSupportedFile = true
			switch f.Status {
			case books.FileMetadataStatusOutOfSync:
				hasOutOfSync = true
			case books.FileMetadataStatusUnreadable:
				hasUnreadable = true
			}
		}
		if !hasSupportedFile {
			continue
		}
		scanned++

		if hasOutOfSync {
			outOfSync++
			_, wasQueued, err := s.books.EnqueueMetadataSync(ctx, bookID, swu.User.ID)
			if err != nil {
				s.writeErr(w, "POST /api/settings/admin/metadata-sync enqueue failed", err)
				return
			}
			if wasQueued {
				queued++
			}
		} else if hasUnreadable {
			unreadable++
		} else {
			inSync++
		}
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"scanned":    scanned,
			"outOfSync":  outOfSync,
			"queued":     queued,
			"inSync":     inSync,
			"unreadable": unreadable,
		},
	})
}
