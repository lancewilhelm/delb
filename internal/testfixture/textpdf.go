package testfixture

import (
	"fmt"
	"strings"
)

// OutlineItem is a contents entry of TextPDF. Pages count from 1.
type OutlineItem struct {
	Title string
	Page  int
}

// TextPDF returns a PDF with one page for each string, printed line by line.
// An empty string makes a page without text, as in a scan.
func TextPDF(outline []OutlineItem, pages ...string) []byte {
	// ClassicPDF numbers its own objects 1 to 5; the ones here start at 6.
	const first = 6
	var objects []string
	add := func(body string) int {
		objects = append(objects, body)
		return first + len(objects) - 1
	}
	font := add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	tree := add("")
	var kids []string
	for _, text := range pages {
		stream := "BT /F1 12 Tf 72 720 Td 14 TL"
		for line := range strings.Lines(text) {
			line = strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`).Replace(strings.TrimSpace(line))
			stream += fmt.Sprintf(" (%s) Tj T*", line)
		}
		stream += " ET"
		content := add(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))
		page := add(fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>", tree, font, content))
		kids = append(kids, fmt.Sprintf("%d 0 R", page))
	}
	objects[tree-first] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages))

	catalog := fmt.Sprintf("/Pages %d 0 R", tree)
	if len(outline) > 0 {
		root := add("")
		start := first + len(objects)
		for i, item := range outline {
			links := ""
			if i > 0 {
				links += fmt.Sprintf(" /Prev %d 0 R", start+i-1)
			}
			if i < len(outline)-1 {
				links += fmt.Sprintf(" /Next %d 0 R", start+i+1)
			}
			add(fmt.Sprintf("<< /Title (%s) /Parent %d 0 R /Dest [%s /Fit]%s >>", item.Title, root, kids[item.Page-1], links))
		}
		objects[root-first] = fmt.Sprintf("<< /Type /Outlines /First %d 0 R /Last %d 0 R /Count %d >>", start, start+len(outline)-1, len(outline))
		catalog += fmt.Sprintf(" /Outlines %d 0 R", root)
	}
	return classicPDF("", catalog, "", objects...)
}
