package books

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode"

	"github.com/lancewilhelm/delb/internal/httpapi"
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
	// More is true when the search stopped at its limit.
	More bool `json:"more"`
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
		text := &bookText{title: file.title}
		if file.format == "epub" {
			var opened *epubText
			if opened, err = openEpubText(abs); err == nil {
				text.title, text.textFile = opened.pub.Title, opened
			}
		} else {
			text.textFile, err = s.openPDFText(abs)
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
	index, offset, err := t.place(min(1, max(0, *t.progress/100)))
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
	out := &BookTextOutline{BookID: bookID, Title: text.title, Sections: text.sections}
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

// SearchBookText finds a phrase in a book, ignoring case and accents. With
// untilReaderPosition, it does not look past the reader's place.
func (s *Service) SearchBookText(ctx context.Context, userID, bookID, query string, limit int, untilReaderPosition bool) (*BookTextSearch, error) {
	needle, _ := foldText([]rune(strings.Join(strings.Fields(query), " ")))
	if len(needle) == 0 {
		return nil, httpapi.NewError(http.StatusBadRequest, "Enter a word or phrase to find.")
	}
	text, err := s.openBookText(ctx, userID, bookID)
	if err != nil {
		return nil, err
	}
	var at *BookTextPosition
	if untilReaderPosition {
		if at, err = text.position(); err != nil {
			return nil, err
		}
	}
	out := &BookTextSearch{BookID: bookID, Matches: []BookTextMatch{}}
	for i := range text.sections {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if untilReaderPosition && (at == nil || i+1 > at.Section) {
			break
		}
		runes, err := text.sectionText(i)
		if err != nil {
			continue // One broken section does not hide the others.
		}
		if untilReaderPosition {
			runes = runes[:readUpTo(at, i+1, len(runes))]
		}
		folded, origin := foldText(runes)
		haystack := string(folded)
		from, runeAt := 0, 0
		for {
			found := strings.Index(haystack[from:], string(needle))
			if found < 0 {
				break
			}
			if len(out.Matches) == limit {
				out.More = true
				return out, nil
			}
			runeAt += len([]rune(haystack[from : from+found]))
			start := origin[runeAt]
			end := origin[runeAt+len(needle)-1] + 1
			out.Matches = append(out.Matches, BookTextMatch{
				Section: i + 1, Label: text.sections[i].Label, Offset: start, Snippet: snippet(runes, start, end),
				Page: text.pageOf(i, start),
			})
			from += found + len(string(needle))
			runeAt += len(needle)
		}
	}
	return out, nil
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
