package books_test

import (
	"net/http"
	"testing"
	"time"
)

type pastReadBody struct {
	ID           string  `json:"id"`
	StartedDate  *string `json:"startedDate"`
	FinishedDate *string `json:"finishedDate"`
}

func (e *readingEnv) pastReads(bookID string) []pastReadBody {
	e.t.Helper()
	var out struct {
		Data []pastReadBody `json:"data"`
	}
	e.do(http.MethodGet, "/api/books/"+bookID+"/reads", nil, &out)
	return out.Data
}

func (e *readingEnv) progressSources(bookID string) map[string]int {
	e.t.Helper()
	rows, err := e.db.Query(`SELECT source, count(*) FROM user_book_progress_log WHERE book_id = ? GROUP BY source`, bookID)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]int{}
	for rows.Next() {
		var source string
		var n int
		if err := rows.Scan(&source, &n); err != nil {
			e.t.Fatal(err)
		}
		out[source] = n
	}
	return out
}

func (e *readingEnv) yearFinished() (finished, pages int) {
	e.t.Helper()
	var out struct {
		Data struct {
			Year struct{ Finished, Pages int } `json:"year"`
		} `json:"data"`
	}
	e.do(http.MethodGet, "/api/dashboard/overview", nil, &out)
	return out.Data.Year.Finished, out.Data.Year.Pages
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func TestStartingAFinishedBookAgainKeepsThePastRead(t *testing.T) {
	e := newReadingEnv(t)
	id := e.bookWithPages("Read Twice", 200)
	today := time.Now().Format(time.DateOnly)
	e.setStatus(id, map[string]any{"status": "finished", "startedAt": "2024-01-02", "finishedAt": "2024-02-03"})

	st := e.setStatus(id, map[string]any{"status": "reading"})
	if deref(st.FinishedAt) != "" || deref(st.StartedAt) == "" || deref(st.StartedAt)[:4] == "2024" {
		t.Fatalf("second reading = %+v, want a new start date", st)
	}
	reads := e.pastReads(id)
	if len(reads) != 1 || deref(reads[0].StartedDate) != "2024-01-02" || deref(reads[0].FinishedDate) != "2024-02-03" {
		t.Fatalf("past reads = %+v", reads)
	}

	// The book starts again at 0%, and its chart leaves out the first read.
	summary := e.finishSummary(id)
	if summary.Progress.CheckpointCount != 0 {
		t.Fatalf("chart of the second reading = %+v, want no checkpoints yet", summary.Progress)
	}
	if got := e.progressSources(id); got["status-finished-before"] != 1 || got["status-started"] != 1 || got["status-finished"] != 0 {
		t.Fatalf("progress entries = %v", got)
	}
	var latest struct {
		Data struct {
			Latest struct {
				ProgressPercent float64 `json:"progressPercent"`
			} `json:"latest"`
		} `json:"data"`
	}
	e.do(http.MethodGet, "/api/books/"+id+"/progress", nil, &latest)
	if latest.Data.Latest.ProgressPercent != 0 {
		t.Fatalf("latest progress = %v, want 0", latest.Data.Latest.ProgressPercent)
	}

	// The second finish has its own entry, and both count in their years.
	e.setStatus(id, map[string]any{"status": "finished"})
	if got := e.progressSources(id); got["status-finished-before"] != 1 || got["status-finished"] != 1 {
		t.Fatalf("progress entries after the second finish = %v", got)
	}
	if n, pages := e.yearFinished(); n != 1 || pages != 200 {
		t.Fatalf("year = %d books, %d pages, want 1 and 200", n, pages)
	}
	e.do(http.MethodPost, "/api/books/"+id+"/reads", map[string]any{"startedAt": nil, "finishedAt": time.Now().Format("2006") + "-01-01"}, nil)
	if n, pages := e.yearFinished(); n != 2 || pages != 400 {
		t.Fatalf("year with a reread = %d books, %d pages, want 2 and 400", n, pages)
	}
	if got := e.finishSummary(id); got.YearFinishOrdinal == nil || *got.YearFinishOrdinal != 2 || deref(got.FinishedDate) != today {
		t.Fatalf("ordinal = %+v, want the second finish of the year", got)
	}
}

func TestStatusCorrectionsMakeNoPastRead(t *testing.T) {
	e := newReadingEnv(t)
	for _, next := range []any{"reading", "to_be_read", "dnf", nil} {
		id := e.book("Corrected")
		e.setStatus(id, map[string]any{"status": "reading", "startedAt": "2024-01-02"})
		e.logProgress(id, "2024-01-05", 40)
		e.setStatus(id, map[string]any{"status": "finished"})
		st := e.setStatus(id, map[string]any{"status": next})
		if got := e.pastReads(id); len(got) != 0 {
			t.Errorf("finished today, then %v: past reads = %+v", next, got)
		}
		if next == "reading" {
			if deref(st.StartedAt) == "" || deref(st.StartedAt)[:4] != "2024" {
				t.Errorf("a correction changed the start date: %+v", st)
			}
			if got := e.progressSources(id); len(got) != 1 || got["manual"] != 1 {
				t.Errorf("a correction left progress entries: %v", got)
			}
		}
	}

	// Queueing a book that was finished before today keeps the read.
	id := e.book("Queued Again")
	e.setStatus(id, map[string]any{"status": "finished", "finishedAt": "2024-02-03"})
	e.setStatus(id, map[string]any{"status": "to_be_read"})
	if got := e.pastReads(id); len(got) != 1 {
		t.Fatalf("past reads after queueing = %+v", got)
	}
	e.setStatus(id, map[string]any{"status": "reading"})
	if got := e.progressSources(id); got["status-started"] != 1 || len(e.pastReads(id)) != 1 {
		t.Fatalf("start after queueing: %v", got)
	}
}

func TestMovingTheStartDateMovesTheRestart(t *testing.T) {
	e := newReadingEnv(t)
	id := e.book("Late Entry")
	e.setStatus(id, map[string]any{"status": "finished", "finishedAt": "2024-02-03"})
	e.setStatus(id, map[string]any{"status": "reading"})
	restart := func() string {
		var date string
		if err := e.db.QueryRow(`SELECT date(occurred_at, 'unixepoch', 'localtime') FROM user_book_progress_log WHERE source = 'status-started'`).Scan(&date); err != nil {
			t.Fatal(err)
		}
		return date
	}
	e.setStatus(id, map[string]any{"startedAt": "2025-03-04"})
	if got := restart(); got != "2025-03-04" {
		t.Fatalf("restart = %s, want the start date", got)
	}
	e.setStatus(id, map[string]any{"startedAt": "2024-01-01"})
	if got := restart(); got != "2025-03-04" {
		t.Fatalf("restart = %s, want it to stay after the past read", got)
	}
}

func TestPastReadsAreEditableAndPrivate(t *testing.T) {
	e := newReadingEnv(t)
	id := e.book("Edited")
	e.setStatus(id, map[string]any{"status": "finished", "finishedAt": "2024-02-03"})
	e.setStatus(id, map[string]any{"status": "reading"})
	path := "/api/books/" + id + "/reads"
	read := path + "/" + e.pastReads(id)[0].ID

	for _, body := range []map[string]any{
		{"startedAt": "2024-05-01", "finishedAt": "2024-04-01"}, {"finishedAt": "soon"},
	} {
		if code := e.jsonStatus(http.MethodPut, read, body); code != http.StatusBadRequest {
			t.Errorf("save %v = %d, want 400", body, code)
		}
	}
	e.do(http.MethodPut, read, map[string]any{"startedAt": "2023-12-01", "finishedAt": "2023-12-24"}, nil)
	var logged string
	if err := e.db.QueryRow(`SELECT date(occurred_at, 'unixepoch', 'localtime') FROM user_book_progress_log WHERE source = 'status-finished-before'`).Scan(&logged); err != nil || logged != "2023-12-24" {
		t.Fatalf("finish entry = %q %v, want it to follow the edit", logged, err)
	}

	reader := e.newReader("Other Reader", "other@example.invalid")
	if got := reader.pastReads(id); len(got) != 0 {
		t.Fatalf("another reader sees %+v", got)
	}
	if code := reader.jsonStatus(http.MethodDelete, read, nil); code != http.StatusNotFound {
		t.Errorf("another reader's delete = %d, want 404", code)
	}
	if code := reader.jsonStatus(http.MethodPut, read, map[string]any{}); code != http.StatusNotFound {
		t.Errorf("another reader's edit = %d, want 404", code)
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if code := e.jsonStatus(method, "/api/books/missing/reads", map[string]any{}); code != http.StatusNotFound {
			t.Errorf("%s on a missing book = %d, want 404", method, code)
		}
	}

	e.do(http.MethodDelete, read, nil, nil)
	if got := e.progressSources(id); len(e.pastReads(id)) != 0 || got["status-finished-before"] != 0 {
		t.Fatalf("after delete: %v", got)
	}

	// Merging book entries moves past reads.
	other := e.book("Kept Entry")
	e.do(http.MethodPost, path, map[string]any{"finishedAt": "2020-01-01"}, nil)
	e.do(http.MethodPost, "/api/books/merge", map[string]any{"primaryBookId": other, "secondaryBookIds": []string{id}}, nil)
	if got := e.pastReads(other); len(got) != 1 || deref(got[0].FinishedDate) != "2020-01-01" {
		t.Fatalf("past reads after a book merge = %+v", got)
	}
}
