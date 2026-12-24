package books

import (
	"errors"
	"fmt"
	"math"
	"unicode/utf8"

	"github.com/lancewilhelm/delb/internal/pdftext"
)

// pdfSectionPages is the length of a section in a PDF without an outline.
const pdfSectionPages = 20

type pdfText struct {
	pages  []string
	labels []string
	starts []int // The first page of each section, counted from 0.
}

func (s *Service) openPDFText(file string) (*pdfText, error) {
	doc, err := s.pdfs.Read(file)
	if errors.Is(err, pdftext.ErrUnreadable) || (err == nil && !doc.HasText()) {
		return nil, errNoReadableText
	}
	if err != nil {
		return nil, err
	}
	return newPDFText(doc), nil
}

// newPDFText divides a PDF where its outline does. Entries on the same page
// share a section, which has the name of the first one.
func newPDFText(doc *pdftext.Document) *pdfText {
	t := &pdfText{pages: doc.Pages}
	names := make(map[int]string, len(doc.Outline))
	for _, entry := range doc.Outline {
		if _, taken := names[entry.Page-1]; !taken {
			names[entry.Page-1] = entry.Title
		}
	}
	for page := range t.pages {
		name, starts := names[page]
		switch {
		case starts:
		case len(names) > 0:
			// The cover and title pages come before the first entry.
			if page > 0 {
				continue
			}
			name = "Front matter"
		case page%pdfSectionPages == 0:
			name = fmt.Sprintf("Pages %d to %d", page+1, min(page+pdfSectionPages, len(t.pages)))
		default:
			continue
		}
		t.starts = append(t.starts, page)
		t.labels = append(t.labels, name)
	}
	return t
}

func (t *pdfText) outline() []BookTextSection {
	out := make([]BookTextSection, len(t.starts))
	for i, page := range t.starts {
		out[i] = BookTextSection{
			Section:      i + 1,
			Label:        t.labels[i],
			StartPercent: float64(page*1000/len(t.pages)) / 10,
			Page:         page + 1,
		}
	}
	return out
}

func (t *pdfText) end(index int) int {
	if index+1 < len(t.starts) {
		return t.starts[index+1]
	}
	return len(t.pages)
}

func (t *pdfText) sectionText(index int) ([]rune, error) {
	var out []rune
	for page := t.starts[index]; page < t.end(index); page++ {
		out = append(out, []rune(t.pages[page])...)
		// A sentence can run on to the next page.
		out = append(out, '\n')
	}
	return out, nil
}

// place counts the page on screen as read: the PDF reader saves that page
// divided by the number of pages.
func (t *pdfText) place(fraction float64) (index, offset int, err error) {
	page := min(len(t.pages), max(1, int(math.Round(fraction*float64(len(t.pages))))))
	for i, start := range t.starts {
		if start < page {
			index = i
		}
	}
	for i := t.starts[index]; i < page; i++ {
		offset += utf8.RuneCountInString(t.pages[i]) + 1
	}
	return index, offset, nil
}

func (t *pdfText) pageOf(index, offset int) int {
	page := t.starts[index]
	for ; page < t.end(index)-1; page++ {
		length := utf8.RuneCountInString(t.pages[page]) + 1
		if offset < length {
			break
		}
		offset -= length
	}
	return page + 1
}
