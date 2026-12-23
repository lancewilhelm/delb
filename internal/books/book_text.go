package books

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode"

	"github.com/lancewilhelm/delb/internal/epub"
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
	"This book has no EPUB file whose text can be read.")

// BookTextSection is one part of a book, numbered from 1 in reading order.
type BookTextSection struct {
	Section int    `json:"section"`
	Label   string `json:"label"`
	// StartPercent is where the section starts in the whole book.
	StartPercent float64 `json:"startPercent"`
	// Reference marks notes, an index, and other parts that are not read through.
	Reference bool `json:"reference,omitempty"`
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
}

// BookTextSearch holds the matches of a search in reading order.
type BookTextSearch struct {
	BookID  string          `json:"bookId"`
	Matches []BookTextMatch `json:"matches"`
	// More is true when the search stopped at its limit.
	More bool `json:"more"`
}

type bookText struct {
	file     string
	pub      *epub.Publication
	labels   []string
	starts   []float64 // Book fraction where each section starts.
	weights  []float64 // Share of the book in each section.
	progress *float64
}

// openBookText opens the EPUB of a book that the user can see.
func (s *Service) openBookText(ctx context.Context, userID, bookID string) (*bookText, error) {
	// ReadReadingProgress also checks that the book is visible to the user.
	reading, err := ReadReadingProgress(ctx, s.db, userID, bookID, 1)
	if err != nil {
		return nil, err
	}
	var rel string
	err = s.db.QueryRowContext(ctx, `
		SELECT f.relative_path FROM book_files f
		INNER JOIN visible_books vb ON vb.book_id = f.book_id AND vb.user_id = ?
		WHERE f.book_id = ? AND lower(trim(f.format)) = 'epub'
		ORDER BY f.created_at, f.id LIMIT 1
	`, userID, bookID).Scan(&rel)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNoReadableText
	}
	if err != nil {
		return nil, err
	}
	text := &bookText{}
	if text.file, err = storage.ResolveUnderLibrary(s.libraryDir, rel); err != nil {
		return nil, err
	}
	text.pub, err = epub.OpenPublication(text.file)
	var epubErr *epub.Error
	if errors.As(err, &epubErr) || (err == nil && text.pub.Encrypted) {
		return nil, errNoReadableText
	}
	if err != nil {
		return nil, err
	}
	text.labels = sectionLabels(text.pub)
	text.measure()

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

// measure weighs sections by size, as the reader does for its percentages.
func (t *bookText) measure() {
	hasLinear := false
	for _, section := range t.pub.Sections {
		hasLinear = hasLinear || section.Linear
	}
	total := 0.0
	for _, section := range t.pub.Sections {
		weight := 0.0
		if section.Linear || !hasLinear {
			weight = float64(max(1, section.Size))
		}
		t.starts = append(t.starts, total)
		t.weights = append(t.weights, weight)
		total += weight
	}
	for i := range t.starts {
		t.starts[i] /= max(1, total)
		t.weights[i] /= max(1, total)
	}
}

// sectionLabels names each section after the first contents entry in it, or
// after the section before when the contents do not list it.
func sectionLabels(pub *epub.Publication) []string {
	labels := make([]string, len(pub.Sections))
	var visit func(entries []epub.TOCEntry)
	visit = func(entries []epub.TOCEntry) {
		for _, entry := range entries {
			if entry.Section >= 0 && entry.Section < len(labels) && labels[entry.Section] == "" {
				labels[entry.Section] = entry.Label
			}
			visit(entry.Children)
		}
	}
	visit(pub.TOC)
	for i := 1; i < len(labels); i++ {
		if labels[i] == "" {
			labels[i] = labels[i-1]
		}
	}
	return labels
}

func (t *bookText) sectionText(index int) ([]rune, error) {
	data, err := t.pub.ReadResource(t.file, t.pub.Sections[index].Path)
	if errors.Is(err, epub.ErrResourceNotFound) || errors.Is(err, epub.ErrResourceTooLarge) {
		return nil, httpapi.NewError(http.StatusBadRequest, "This section could not be read.")
	}
	if err != nil {
		return nil, err
	}
	text, err := epub.DocumentText(data)
	if err != nil {
		return nil, fmt.Errorf("read section text: %w", err)
	}
	return []rune(text), nil
}

// position turns the reader's percentage into a section and an offset. It
// returns nil when the reader has not started the book.
func (t *bookText) position() (*BookTextPosition, error) {
	if t.progress == nil || len(t.pub.Sections) == 0 {
		return nil, nil
	}
	fraction := min(1, max(0, *t.progress/100))
	at := 0
	for i := range t.starts {
		if t.weights[i] > 0 && t.starts[i] <= fraction {
			at = i
		}
	}
	text, err := t.sectionText(at)
	if err != nil {
		return nil, err
	}
	within := 0.0
	if t.weights[at] > 0 {
		within = min(1, (fraction-t.starts[at])/t.weights[at])
	}
	return &BookTextPosition{
		ProgressPercent: *t.progress,
		Section:         at + 1,
		Offset:          int(within * float64(len(text))),
	}, nil
}

// ListBookSections lists the parts of a book's EPUB and the reader's place.
func (s *Service) ListBookSections(ctx context.Context, userID, bookID string) (*BookTextOutline, error) {
	text, err := s.openBookText(ctx, userID, bookID)
	if err != nil {
		return nil, err
	}
	out := &BookTextOutline{BookID: bookID, Title: text.pub.Title, Sections: []BookTextSection{}}
	for i, section := range text.pub.Sections {
		out.Sections = append(out.Sections, BookTextSection{
			Section:      i + 1,
			Label:        text.labels[i],
			StartPercent: float64(int(text.starts[i]*1000)) / 10,
			Reference:    section.Reference || !section.Linear,
		})
	}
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
	if section < 1 || section > len(text.pub.Sections) {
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
		BookID: bookID, Section: section, Label: text.labels[section-1],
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
	for i := range text.pub.Sections {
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
				Section: i + 1, Label: text.labels[i], Offset: start, Snippet: snippet(runes, start, end),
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
