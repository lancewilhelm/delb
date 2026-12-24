package books

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/httpapi"
)

type epubText struct {
	file    string
	pub     *epub.Publication
	labels  []string
	starts  []float64 // Book fraction where each section starts.
	weights []float64 // Share of the book in each section.
}

func openEpubText(file string) (*epubText, error) {
	pub, err := epub.OpenPublication(file)
	var epubErr *epub.Error
	if errors.As(err, &epubErr) || (err == nil && pub.Encrypted) {
		return nil, errNoReadableText
	}
	if err != nil {
		return nil, err
	}
	text := &epubText{file: file, pub: pub, labels: sectionLabels(pub)}
	text.measure()
	return text, nil
}

// measure weighs sections by size, as the reader does for its percentages.
func (t *epubText) measure() {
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

func (t *epubText) outline() []BookTextSection {
	out := []BookTextSection{}
	for i, section := range t.pub.Sections {
		out = append(out, BookTextSection{
			Section:      i + 1,
			Label:        t.labels[i],
			StartPercent: float64(int(t.starts[i]*1000)) / 10,
			Reference:    section.Reference || !section.Linear,
		})
	}
	return out
}

func (t *epubText) sectionText(index int) ([]rune, error) {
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

func (t *epubText) place(fraction float64) (index, offset int, err error) {
	for i := range t.starts {
		if t.weights[i] > 0 && t.starts[i] <= fraction {
			index = i
		}
	}
	text, err := t.sectionText(index)
	if err != nil {
		return 0, 0, err
	}
	within := 0.0
	if t.weights[index] > 0 {
		within = min(1, (fraction-t.starts[index])/t.weights[index])
	}
	return index, int(within * float64(len(text))), nil
}

func (t *epubText) pageOf(int, int) int { return 0 }
