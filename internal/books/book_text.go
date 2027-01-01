package books

import (
	"context"
	"errors"
	"iter"
	"math"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lancewilhelm/delb/internal/httpapi"
	"github.com/lancewilhelm/delb/internal/pdftext"
	"github.com/lancewilhelm/delb/internal/storage"
	"golang.org/x/text/unicode/norm"
)

const (
	// MaxSectionTextLength is the most characters that one read returns.
	MaxSectionTextLength = 20000
	textSnippetContext   = 120
)

var errNoReadableText = httpapi.NewError(http.StatusBadRequest,
	"This book has no EPUB or PDF file whose text can be read. A scanned PDF has no text.")

// BookTextSection is one part of a book, numbered from 1 in reading order.
type BookTextSection struct {
	Section int    `json:"section"`
	Label   string `json:"label"`
	// StartPercent is where the section starts in the whole book.
	StartPercent float64 `json:"startPercent"`
	// Reference marks notes, an index, and other parts that are not read through.
	Reference bool `json:"reference,omitempty"`
	// Page is where the section starts in a PDF.
	Page int `json:"page,omitempty"`
}

// BookTextPosition is about where the reader is. Offset counts characters
// from the start of the section, as in ReadBookSection.
type BookTextPosition struct {
	ProgressPercent float64 `json:"progressPercent"`
	Section         int     `json:"section"`
	Offset          int     `json:"offset"`
}

// BookTextOutline lists the sections of a book and the reader's place in it.
type BookTextOutline struct {
	BookID         string            `json:"bookId"`
	Title          string            `json:"title"`
	Sections       []BookTextSection `json:"sections"`
	ReaderPosition *BookTextPosition `json:"readerPosition"`
	// Incomplete is true when Delb could not read the text of every page.
	Incomplete bool `json:"incomplete,omitempty"`
}

// BookSectionText is a run of text from one section.
type BookSectionText struct {
	BookID     string `json:"bookId"`
	Section    int    `json:"section"`
	Label      string `json:"label"`
	Offset     int    `json:"offset"`
	Text       string `json:"text"`
	NextOffset *int   `json:"nextOffset"`
	// PastReaderPosition is true when the text goes beyond the reader's place.
	PastReaderPosition bool `json:"pastReaderPosition"`
}

// BookTextMatch is one place where a search phrase appears.
type BookTextMatch struct {
	Section int    `json:"section"`
	Label   string `json:"label"`
	Offset  int    `json:"offset"`
	Snippet string `json:"snippet"`
	// Page is the page of a PDF that holds the match.
	Page int `json:"page,omitempty"`
}

// BookTextSearch holds the matches of a search in reading order.
type BookTextSearch struct {
	BookID  string          `json:"bookId"`
	Matches []BookTextMatch `json:"matches"`
	// More is true when the search stopped at its limit. NextSection and
	// NextOffset are then the place of the next match.
	More        bool `json:"more"`
	NextSection *int `json:"nextSection"`
	NextOffset  *int `json:"nextOffset"`
	// Incomplete is true when Delb could not read the text of every page, so
	// the book can hold matches that no search finds.
	Incomplete bool `json:"incomplete,omitempty"`
}

// BookTextQuery says what SearchBookText looks for, and where.
type BookTextQuery struct {
	Query string
	Limit int
	// StartSection and StartOffset continue a search from its NextSection and
	// NextOffset. The zero values start at the beginning of the book.
	StartSection int
	StartOffset  int
	// UntilReaderPosition stops the search at the reader's place.
	UntilReaderPosition bool
}

// textFile is a book file whose text can be read.
type textFile interface {
	// outline lists the sections, without the reader's place.
	outline() []BookTextSection
	// sectionText returns the text of the section at index.
	sectionText(index int) ([]rune, error)
	// place turns a fraction of the book into a section index and an offset.
	place(fraction float64) (index, offset int, err error)
	// pageOf returns the page of an offset, or 0 when the file has no pages.
	pageOf(index, offset int) int
}

type bookText struct {
	textFile
	title    string
	sections []BookTextSection
	progress *float64
	// readable is the share of the book, from its start, that textFile covers.
	// It is below 1 for a PDF that was too long to read in full.
	readable   float64
	incomplete bool
}

// openBookText opens the EPUB or PDF of a book that the user can see.
func (s *Service) openBookText(ctx context.Context, userID, bookID string) (*bookText, error) {
	// ReadReadingProgress also checks that the book is visible to the user.
	reading, err := ReadReadingProgress(ctx, s.db, userID, bookID, 1)
	if err != nil {
		return nil, err
	}
	text, err := s.openTextFile(ctx, userID, bookID)
	if err != nil {
		return nil, err
	}
	text.sections = text.outline()
	if text.readable < 1 {
		for i := range text.sections {
			at := &text.sections[i].StartPercent
			*at = math.Floor(*at*text.readable*10) / 10
		}
	}

	// The place in the book is the later of the saved position and the log.
	if at := reading.ReaderPosition; at != nil {
		text.progress = at.Progress
	}
	if latest := reading.Latest; latest != nil &&
		(text.progress == nil || latest.OccurredAt > reading.ReaderPosition.UpdatedAt) {
		text.progress = &latest.ProgressPercent
	}
	return text, nil
}

// openTextFile opens the first readable file. An EPUB has better text than a
// PDF, so it goes first.
func (s *Service) openTextFile(ctx context.Context, userID, bookID string) (*bookText, error) {
	type candidate struct{ title, format, rel string }
	var files []candidate
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.title, lower(trim(f.format)), f.relative_path FROM book_files f
		INNER JOIN books b ON b.id = f.book_id
		INNER JOIN visible_books vb ON vb.book_id = f.book_id AND vb.user_id = ?
		WHERE f.book_id = ? AND lower(trim(f.format)) IN ('epub', 'pdf')
		ORDER BY lower(trim(f.format)), f.created_at, f.id
	`, userID, bookID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var file candidate
		if err := rows.Scan(&file.title, &file.format, &file.rel); err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, file := range files {
		abs, err := storage.ResolveUnderLibrary(s.libraryDir, file.rel)
		if err != nil {
			return nil, err
		}
		text := &bookText{title: file.title, readable: 1}
		if file.format == "epub" {
			var opened *epubText
			if opened, err = openEpubText(abs); err == nil {
				text.title, text.textFile = opened.pub.Title, opened
			}
		} else if text.textFile, err = s.openPDFText(abs); err == nil {
			var doc *pdftext.Document // The reader still has it in memory.
			if doc, err = s.pdfs.Read(abs); err == nil {
				text.readable = float64(len(doc.Pages)) / float64(doc.TotalPages)
				text.incomplete = doc.Truncated || doc.FailedPages > 0
			}
		}
		if errors.Is(err, errNoReadableText) {
			continue
		}
		return text, err
	}
	return nil, errNoReadableText
}

// position turns the reader's percentage into a section and an offset. It
// returns nil when the reader has not started the book.
func (t *bookText) position() (*BookTextPosition, error) {
	if t.progress == nil || len(t.sections) == 0 {
		return nil, nil
	}
	index, offset, err := t.place(min(1, max(0, *t.progress/100/t.readable)))
	if err != nil {
		return nil, err
	}
	return &BookTextPosition{ProgressPercent: *t.progress, Section: index + 1, Offset: offset}, nil
}

// ListBookSections lists the parts of a book and the reader's place.
func (s *Service) ListBookSections(ctx context.Context, userID, bookID string) (*BookTextOutline, error) {
	text, err := s.openBookText(ctx, userID, bookID)
	if err != nil {
		return nil, err
	}
	out := &BookTextOutline{BookID: bookID, Title: text.title, Sections: text.sections, Incomplete: text.incomplete}
	out.ReaderPosition, err = text.position()
	return out, err
}

// ReadBookSection returns up to MaxSectionTextLength characters of a section.
// With untilReaderPosition, it stops at the reader's place in the book.
func (s *Service) ReadBookSection(ctx context.Context, userID, bookID string, section, offset int, untilReaderPosition bool) (*BookSectionText, error) {
	text, err := s.openBookText(ctx, userID, bookID)
	if err != nil {
		return nil, err
	}
	if section < 1 || section > len(text.sections) {
		return nil, httpapi.NewError(http.StatusBadRequest, "The book has no such section.")
	}
	runes, err := text.sectionText(section - 1)
	if err != nil {
		return nil, err
	}
	at, err := text.position()
	if err != nil {
		return nil, err
	}
	reached := readUpTo(at, section, len(runes))
	limit := len(runes)
	if untilReaderPosition {
		limit = reached
	}
	start := min(max(0, offset), limit)
	end := min(start+MaxSectionTextLength, limit)
	out := &BookSectionText{
		BookID: bookID, Section: section, Label: text.sections[section-1].Label,
		Offset: start, Text: string(runes[start:end]), PastReaderPosition: end > reached,
	}
	if end < limit {
		out.NextOffset = &end
	}
	return out, nil
}

// readUpTo is how much of a section comes before the reader's place.
func readUpTo(at *BookTextPosition, section, length int) int {
	switch {
	case at == nil || section > at.Section:
		return 0
	case section < at.Section:
		return length
	default:
		return min(at.Offset, length)
	}
}

// SearchBookText finds a phrase in a book, ignoring case and accents.
func (s *Service) SearchBookText(ctx context.Context, userID, bookID string, q BookTextQuery) (*BookTextSearch, error) {
	needle, _ := foldText([]rune(strings.Join(strings.Fields(q.Query), " ")))
	if len(needle) == 0 {
		return nil, httpapi.NewError(http.StatusBadRequest, "Enter a word or phrase to find.")
	}
	text, err := s.openBookText(ctx, userID, bookID)
	if err != nil {
		return nil, err
	}
	first := max(1, q.StartSection)
	if first > max(1, len(text.sections)) {
		return nil, httpapi.NewError(http.StatusBadRequest, "The book has no such section.")
	}
	var at *BookTextPosition
	if q.UntilReaderPosition {
		if at, err = text.position(); err != nil {
			return nil, err
		}
	}
	out := &BookTextSearch{BookID: bookID, Matches: []BookTextMatch{}, Incomplete: text.incomplete}
	for i := first - 1; i < len(text.sections); i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if q.UntilReaderPosition && (at == nil || i+1 > at.Section) {
			break
		}
		runes, err := text.sectionText(i)
		if err != nil {
			continue // One broken section does not hide the others.
		}
		if q.UntilReaderPosition {
			runes = runes[:readUpTo(at, i+1, len(runes))]
		}
		offset := 0
		if i == first-1 {
			offset = q.StartOffset
		}
		for start, end := range phraseMatches(runes, needle, offset) {
			if len(out.Matches) == q.Limit {
				section := i + 1
				out.More, out.NextSection, out.NextOffset = true, &section, &start
				return out, nil
			}
			out.Matches = append(out.Matches, BookTextMatch{
				Section: i + 1, Label: text.sections[i].Label, Offset: start, Snippet: snippet(runes, start, end),
				Page: text.pageOf(i, start),
			})
		}
	}
	return out, nil
}

// phraseMatches yields the start and end of each place in text, from offset
// on, where the folded needle appears.
//
// Folding can turn one character into several, such as "…" into "...". Each
// match starts after the last character of the match before it, so no two
// share an offset, and a search that continues from the offset of a match finds
// that match and the same ones after it.
func phraseMatches(text, needle []rune, offset int) iter.Seq2[int, int] {
	return func(yield func(start, end int) bool) {
		folded, origin := foldText(text)
		haystack, phrase := string(folded), string(needle)
		at, atByte := 0, 0 // The same place in folded and in haystack.
		for {
			for at < len(folded) && origin[at] < offset {
				atByte += utf8.RuneLen(folded[at])
				at++
			}
			found := strings.Index(haystack[atByte:], phrase)
			if found < 0 {
				return
			}
			at += utf8.RuneCountInString(haystack[atByte : atByte+found])
			atByte += found
			start, end := origin[at], origin[at+len(needle)-1]+1
			if !yield(start, end) {
				return
			}
			offset = end
		}
	}
}

func snippet(text []rune, start, end int) string {
	from, to := max(0, start-textSnippetContext), min(len(text), end+textSnippetContext)
	out := strings.ReplaceAll(string(text[from:to]), "\n", " ")
	if from > 0 {
		out = "…" + out
	}
	if to < len(text) {
		out += "…"
	}
	return out
}

// foldText drops case and accents and turns line breaks into spaces. origin
// maps each folded character to its place in text.
func foldText(text []rune) (folded []rune, origin []int) {
	for i, r := range text {
		if unicode.IsSpace(r) {
			r = ' '
		}
		for _, d := range norm.NFKD.String(string(r)) {
			switch {
			case unicode.Is(unicode.Mn, d), d == '\u00ad':
				continue
			case d == '‘', d == '’':
				d = '\''
			case d == '“', d == '”':
				d = '"'
			}
			folded = append(folded, unicode.ToLower(d))
			origin = append(origin, i)
		}
	}
	return folded, origin
}
