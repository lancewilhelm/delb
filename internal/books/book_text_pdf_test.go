package books

import (
	"testing"

	"github.com/lancewilhelm/delb/internal/pdftext"
)

func TestPDFTextWithoutOutline(t *testing.T) {
	pages := make([]string, 45)
	for i := range pages {
		pages[i] = "é page"
	}
	text := newPDFText(&pdftext.Document{Pages: pages})
	outline := text.outline()
	if len(outline) != 3 || outline[1].Label != "Pages 21 to 40" || outline[2].Label != "Pages 41 to 45" {
		t.Fatalf("outline = %+v", outline)
	}
	for _, page := range []int{1, 20, 21, 45} {
		index, offset, err := text.place(float64(page) / 45)
		// The place is the end of the page on screen.
		if err != nil || text.pageOf(index, offset-1) != page {
			t.Errorf("page %d: section %d, offset %d is on page %d", page, index+1, offset, text.pageOf(index, offset-1))
		}
	}
	last, _ := text.sectionText(2)
	if index, offset, _ := text.place(1); index != 2 || offset != len(last) {
		t.Errorf("the end = %d, %d of %d", index, offset, len(last))
	}
}
