package books_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/lancewilhelm/delb/internal/books"
)

// seedDuplicateBooks inserts books directly, because these tests need thousands.
func (e *metadataTestEnv) seedDuplicateBooks(n int, row func(i int) (id, title, isbn string)) {
	e.t.Helper()
	tx, err := e.opened.DB.Begin()
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	for i := range n {
		id, title, isbn := row(i)
		if _, err := tx.Exec(`INSERT INTO books (id, title, created_at, updated_at) VALUES (?, ?, 1, 1)`, id, title); err != nil {
			e.t.Fatal(err)
		}
		if isbn == "" {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO book_identifiers (book_id, type, value) VALUES (?, 'isbn', ?)`, id, isbn); err != nil {
			e.t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		e.t.Fatal(err)
	}
}

func (e *metadataTestEnv) duplicates(title string, identifiers []books.IdentifierInput, limit int) []books.DuplicateCandidate {
	e.t.Helper()
	var userID string
	if err := e.opened.DB.QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&userID); err != nil {
		e.t.Fatal(err)
	}
	got, err := books.FindPossibleDuplicates(context.Background(), e.opened.DB, userID, title, "", identifiers, limit)
	if err != nil {
		e.t.Fatal(err)
	}
	return got
}

func TestDuplicateIdentifierFoundInLargeLibrary(t *testing.T) {
	env, _ := newScanEnv(t)
	// Every position must be reachable, whatever order SQLite reads rows in.
	env.seedDuplicateBooks(2500, func(i int) (string, string, string) {
		return fmt.Sprintf("book-%04d", i), fmt.Sprintf("Volume %d", i), fmt.Sprintf("978-0-00-%06d-X", i)
	})
	for _, i := range []int{0, 1250, 2499} {
		got := env.duplicates("", []books.IdentifierInput{{Type: "ISBN", Value: fmt.Sprintf("978000%06dx", i)}}, 8)
		if want := fmt.Sprintf("book-%04d", i); len(got) != 1 || got[0].Book.ID != want || got[0].MatchType != "identifier" {
			t.Fatalf("candidates for %s = %+v", want, got)
		}
	}
}

func TestDuplicateTitlesRankedAcrossWholeLibrary(t *testing.T) {
	env, _ := newScanEnv(t)
	// The matches sort after hundreds of titles that only share the seed word,
	// and the subtitled editions exceed one load batch.
	env.seedDuplicateBooks(300, func(i int) (string, string, string) {
		return fmt.Sprintf("a-%04d", i), fmt.Sprintf("Garden Almanac Number %d", i), ""
	})
	env.seedDuplicateBooks(600, func(i int) (string, string, string) {
		return fmt.Sprintf("m-%04d", i), fmt.Sprintf("Garden Lanterns: Edition %d", i), ""
	})
	env.seedDuplicateBooks(1, func(int) (string, string, string) { return "z-exact", "Garden Lanterns", "" })

	for range 3 {
		got := env.duplicates("garden lanterns", nil, 3)
		if len(got) != 3 || got[0].Book.ID != "z-exact" || got[1].Book.ID != "m-0000" || got[2].Book.ID != "m-0001" {
			t.Fatalf("candidates = %+v", got)
		}
	}
}
