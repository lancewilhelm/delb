package books_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

type readingYearDTO struct {
	Year, FirstYear, Finished, Pages, Streak int
	TypicalDays                              *int
	Books                                    []struct{ ID, Title, FinishedDate string }
	Days                                     []struct {
		Date  string
		Pages *int
	}
}

func (e *readingEnv) readingYear(year int) readingYearDTO {
	e.t.Helper()
	var out struct{ Data readingYearDTO }
	e.do(http.MethodGet, fmt.Sprintf("/api/dashboard/year?year=%d", year), nil, &out)
	return out.Data
}

func TestReadingYearCountsFinishesAndDays(t *testing.T) {
	e := newReadingEnv(t)
	first, second := e.bookWithPages("First", 200), e.bookWithPages("Second", 100)
	e.logProgress(first, "2023-12-31", 10)
	e.logProgress(first, "2024-01-01", 30)
	e.logProgress(first, "2024-01-02", 30)
	e.setStatus(first, map[string]any{"status": "finished", "startedAt": "2023-12-31", "finishedAt": "2024-01-10"})
	e.setStatus(second, map[string]any{"status": "finished", "startedAt": "2024-02-01", "finishedAt": "2024-02-03"})
	e.do(http.MethodPost, "/api/books/"+second+"/reads", map[string]any{"startedAt": "2024-03-01", "finishedAt": "2024-03-20"}, nil)
	e.do(http.MethodPost, "/api/books/"+second+"/reads", map[string]any{"finishedAt": "2019-05-05"}, nil)

	year := e.readingYear(2024)
	if year.Finished != 3 || year.Pages != 400 || year.FirstYear != 2019 || year.Streak != 2 {
		t.Fatalf("year = %+v", year)
	}
	// Spans of 11, 3, and 20 days.
	if year.TypicalDays == nil || *year.TypicalDays != 11 {
		t.Fatalf("typical days = %v, want 11", year.TypicalDays)
	}
	titles := ""
	for _, book := range year.Books {
		titles += book.Title + " " + book.FinishedDate + "; "
	}
	if titles != "First 2024-01-10; Second 2024-02-03; Second 2024-03-20; " {
		t.Fatalf("books = %s", titles)
	}
	got := ""
	for _, day := range year.Days {
		pages := "?"
		if day.Pages != nil {
			pages = fmt.Sprint(*day.Pages)
		}
		got += day.Date[5:] + "=" + pages + " "
	}
	// The second book has only a finish date, so its amount is unknown.
	if got != "01-01=40 01-02=? 01-10=140 02-03=? " {
		t.Fatalf("days = %s", got)
	}

	if other := e.newReader("Other", "other@example.invalid").readingYear(2024); other.Finished != 0 || len(other.Days) != 0 || other.FirstYear != time.Now().Year() {
		t.Fatalf("another reader's year = %+v", other)
	}
	for _, bad := range []string{"soon", "0", fmt.Sprint(time.Now().Year() + 1)} {
		if code := e.statusCode(http.MethodGet, "/api/dashboard/year?year="+bad); code != http.StatusBadRequest {
			t.Errorf("year %s = %d, want 400", bad, code)
		}
	}
}

func TestReadingInDelbCountsAsADay(t *testing.T) {
	e := newReadingEnv(t)
	id := e.bookWithPages("Read Here", 300)
	place := func(location string, progress float64) {
		e.do(http.MethodPut, "/api/books/"+id+"/reading-position", map[string]any{"location": location, "progress": progress}, nil)
	}
	now := time.Now()
	year := func() readingYearDTO { return e.readingYear(now.Year()) }

	// Opening a book, or saving the same place again, is not reading.
	place("page-1", 1)
	place("page-1", 1)
	if got := year(); len(got.Days) != 0 || got.Streak != 0 {
		t.Fatalf("after opening = %+v", got)
	}
	place("page-10", 4)
	place("page-20", 11)
	got := year()
	if len(got.Days) != 1 || got.Days[0].Pages == nil || *got.Days[0].Pages != 30 || got.Streak != 1 {
		t.Fatalf("after reading = %+v", got)
	}

	// Yesterday keeps the run going, and so does a day that has just begun.
	yesterday := now.AddDate(0, 0, -1).Format(time.DateOnly)
	if _, err := e.db.Exec(`INSERT INTO user_reading_days (user_id, book_id, day) SELECT user_id, book_id, ? FROM user_reading_days`, yesterday); err != nil {
		t.Fatal(err)
	}
	if got := year(); got.Streak != 2 {
		t.Fatalf("streak = %d, want 2", got.Streak)
	}
	if _, err := e.db.Exec(`DELETE FROM user_reading_days WHERE day <> ?`, yesterday); err != nil {
		t.Fatal(err)
	}
	if got := year(); got.Streak != 1 {
		t.Fatalf("streak before reading today = %d, want 1", got.Streak)
	}

	// The days follow a book merge, and clearing progress removes them.
	place("page-30", 12)
	other := e.book("Kept Entry")
	e.do(http.MethodPost, "/api/books/merge", map[string]any{"primaryBookId": other, "secondaryBookIds": []string{id}}, nil)
	if got := year(); got.Streak != 2 {
		t.Fatalf("streak after a book merge = %d, want 2", got.Streak)
	}
	e.do(http.MethodDelete, "/api/books/"+other+"/progress", nil, nil)
	if got := year(); got.Streak != 0 {
		t.Fatalf("streak after clearing progress = %d, want 0", got.Streak)
	}
}
