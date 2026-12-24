package testfixture

import (
	"bytes"
	"fmt"
)

// ClassicPDF returns a one-page PDF with optional Info and catalog entries.
// Extra objects start at object 6.
func ClassicPDF(info, catalog, trailer string, extra ...string) []byte {
	return classicPDF(info, "/Pages 2 0 R "+catalog, trailer, extra...)
}

func classicPDF(info, catalog, trailer string, extra ...string) []byte {
	objects := []string{
		"<< /Type /Catalog /PageMode /UseNone " + catalog + " >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Contents 4 0 R >>",
		"<< /Length 14 >>\nstream\n0 0 50 50 re f\nendstream",
		"<< " + info + " >>",
	}
	objects = append(objects, extra...)
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, obj := range objects {
		offsets[i] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	start := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R /Info 5 0 R /ID [<01> <01>] %s >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, trailer, start)
	return buf.Bytes()
}
