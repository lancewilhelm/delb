package books_test

import (
	"net/http"
	"testing"
	"time"
)

func TestManualProgressRecordsSaveTimeAndPreservesItWhenEditing(t *testing.T) {
	e := newReadingEnv(t)
	bookID := e.bookWithPages("Progress time", 100)
	path := "/api/books/" + bookID + "/progress-logs"
	type saved struct {
		Data struct {
			Log struct {
				ID         string `json:"id"`
				OccurredAt string `json:"occurredAt"`
				CreatedAt  string `json:"createdAt"`
				Percent    int    `json:"progressPercent"`
			} `json:"log"`
		} `json:"data"`
	}
	today := time.Now().Format("2006-01-02")
	var current saved
	e.do(http.MethodPost, path, map[string]any{"progressPercent": 40, "occurredAt": today}, &current)
	if log := current.Data.Log; log.OccurredAt != log.CreatedAt {
		t.Errorf("today's entry recorded at %s, saved at %s", log.OccurredAt, log.CreatedAt)
	}

	const historicalTime = "2025-04-01T21:00:00Z"
	const formattedHistoricalTime = "2025-04-01T21:00:00.000Z"
	var older, edited saved
	e.do(http.MethodPost, path, map[string]any{"progressPercent": 70, "occurredAt": historicalTime}, &older)
	e.do(http.MethodPut, path+"/"+older.Data.Log.ID, map[string]any{"progressPercent": 65}, &edited)
	if log := edited.Data.Log; log.OccurredAt != formattedHistoricalTime || log.Percent != 65 || log.CreatedAt != older.Data.Log.CreatedAt {
		t.Errorf("edit response = %+v, want 65 at %s with the original creation time", log, formattedHistoricalTime)
	}
}

func TestReadingProgressUsesNewestEligibleEntry(t *testing.T) {
	e := newReadingEnv(t)
	bookID := e.bookWithPages("Progress order", 100)
	path := "/api/books/" + bookID
	e.setStatus(bookID, map[string]any{"status": "reading"})
	e.do(http.MethodPut, path+"/reading-position", map[string]any{"location": "original", "progress": 70}, nil)
	e.do(http.MethodPut, path+"/progress-sync", map[string]any{"enabled": true}, nil)
	e.logProgress(bookID, "2026-03-08", 40)

	midnight := time.Date(2026, time.March, 8, 0, 0, 0, 0, time.Local)
	readerAt := time.Date(2026, time.March, 8, 11, 0, 0, 0, time.Local).Unix()
	manualAt := time.Date(2026, time.March, 8, 17, 0, 0, 0, time.Local).Unix()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := e.db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE user_book_progress_log SET occurred_at = ?, created_at = ? WHERE book_id = ?", midnight.Unix(), manualAt, bookID)
	exec("UPDATE user_book_reading_position SET updated_at = ? WHERE book_id = ?", readerAt, bookID)
	exec(`
		INSERT INTO user_book_progress_log (id, user_id, book_id, progress_percent, source, occurred_at, created_at)
		SELECT 'reader-checkpoint', user_id, book_id, 70, 'reader', ?, ? FROM user_book_reading_position WHERE book_id = ?
	`, readerAt, readerAt, bookID)

	check := func(name, source string, percent, historyFirst int) {
		t.Helper()
		var summary struct {
			Data struct {
				Latest struct {
					Percent int    `json:"progressPercent"`
					Source  string `json:"source"`
				} `json:"latest"`
				History []struct {
					Percent int `json:"progressPercent"`
				} `json:"history"`
			} `json:"data"`
		}
		e.do(http.MethodGet, path+"/progress", nil, &summary)
		if latest := summary.Data.Latest; latest.Percent != percent || latest.Source != source {
			t.Errorf("%s: latest = %+v, want %d from %s", name, latest, percent, source)
		}
		if history := summary.Data.History; len(history) != 2 || history[0].Percent != historyFirst {
			t.Errorf("%s: history = %+v, want two entries starting with %d", name, history, historyFirst)
		}
		var dashboard struct {
			Data struct {
				Shelf struct {
					Books []struct {
						Percent int `json:"progress"`
					} `json:"books"`
				} `json:"shelf"`
			} `json:"data"`
		}
		e.do(http.MethodGet, "/api/dashboard?shelf=reading", nil, &dashboard)
		if books := dashboard.Data.Shelf.Books; len(books) != 1 || books[0].Percent != percent {
			t.Errorf("%s: dashboard = %+v, want %d", name, books, percent)
		}
	}
	check("legacy manual after a higher reader entry", "manual", 40, 40)
	exec("UPDATE user_book_progress_log SET occurred_at = ?, created_at = ? WHERE id = 'reader-checkpoint'", manualAt, manualAt)
	exec("UPDATE user_book_reading_position SET updated_at = ? WHERE book_id = ?", manualAt, bookID)
	check("manual wins an exact tie", "manual", 40, 40)
	exec("UPDATE user_book_progress_log SET occurred_at = ? WHERE book_id = ? AND source = 'manual'", midnight.AddDate(0, 0, -1).Unix(), bookID)
	check("backdated manual stays in history", "reader", 70, 70)

	e.do(http.MethodPut, path+"/progress-sync", map[string]any{"enabled": false}, nil)
	e.do(http.MethodPut, path+"/reading-position", map[string]any{"location": "moved", "progress": 20}, nil)
	check("reader save with sync off", "reader", 70, 70)
}
