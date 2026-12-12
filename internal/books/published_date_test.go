package books_test

import (
	"testing"
	"time"

	"github.com/lancewilhelm/delb/internal/books"
)

// TestParsePublishedDateFormatsAndRanges pins the accepted layouts, the
// range checks on each date part, and the UTC conversion of instants.
func TestParsePublishedDateFormatsAndRanges(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want string // RFC3339 in UTC, or "" for nil
	}{
		{"0000", "0000-01-01T00:00:00Z"},
		{"1999/7", "1999-07-01T00:00:00Z"},
		{"1999.07.04", "1999-07-04T00:00:00Z"},
		{"1999-13", ""},
		{"1999-0", ""},
		{"1999-12-32", ""},
		{"1999-12-0", ""},
		{"2001-02-03T04:05:06+02:00", "2001-02-03T02:05:06Z"},
		{"2001-02-03T04:05:06.5Z", "2001-02-03T04:05:06Z"},
		{"2001-02-03T04:05:06", "2001-02-03T04:05:06Z"},
		{"2001-02-03 04:05:06", "2001-02-03T04:05:06Z"},
		{"2001-02-30T04:05:06Z", ""},
		{"02/03/2001", "2001-02-03T00:00:00Z"},
		{"Feb 3, 2001", ""},
		{"Feb 3, 2001.", ""},
		{"  1987  ", "1987-01-01T00:00:00Z"},
		{"soon", ""},
	} {
		got := books.ParsePublishedDate(tc.raw)
		var gotText string
		if got != nil {
			if got.Location() != time.UTC {
				t.Fatalf("ParsePublishedDate(%q) location = %v, want UTC", tc.raw, got.Location())
			}
			gotText = got.Format(time.RFC3339)
		}
		if gotText != tc.want {
			t.Fatalf("ParsePublishedDate(%q) = %q, want %q", tc.raw, gotText, tc.want)
		}
	}
}
