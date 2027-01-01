package pdf

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/testfixture"
)

func flate(raw []byte) []byte {
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	_, _ = w.Write(raw)
	_ = w.Close()
	return buf.Bytes()
}

func streamObject(entries string, content []byte) string {
	return fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", entries, len(content), content)
}

func streamPDF(hybrid bool, signature bool) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.5\n")
	root := "<< /Type /Catalog /Pages 2 0 R /PageMode /UseNone >>"
	info := "<< /Title (Stale stream title) >>"
	embedded := []string{root, info}
	if signature {
		embedded = append(embedded, "<< /Byte#52ange [0 1 2 3] >>")
	}
	header, content := "", ""
	for i, id := range []int{1, 4, 7}[:len(embedded)] {
		header += fmt.Sprintf("%d %d ", id, len(content))
		content += embedded[i] + " "
	}
	objects := map[int]string{
		2: "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		3: "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] >>",
		5: streamObject(fmt.Sprintf("/Type /ObjStm /N %d /First %d /Filter /FlateDecode", len(embedded), len(header)), flate([]byte(header+content))),
	}
	offsets := make(map[int]int)
	for _, id := range []int{2, 3, 5} {
		offsets[id] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", id, objects[id])
	}
	offsets[6] = buf.Len()
	var encoded, previous []byte
	for id := 0; id <= 7; id++ {
		entry := []byte{0, 0, 0, 0, 0, 0, 0}
		switch {
		case id == 0:
			entry[5], entry[6] = 255, 255
		case id == 1 || id == 4 || (id == 7 && signature):
			entry[0], entry[4] = 2, 5
			switch id {
			case 4:
				entry[6] = 1
			case 7:
				entry[6] = 2
			}
		case offsets[id] != 0:
			entry[0] = 1
			binary.BigEndian.PutUint32(entry[1:], uint32(offsets[id]))
		}
		encoded = append(encoded, 2) // PNG Up predictor.
		for k, b := range entry {
			if previous != nil {
				b -= previous[k]
			}
			encoded = append(encoded, b)
		}
		previous = entry
	}
	fmt.Fprintf(&buf, "6 0 obj\n%s\nendobj\n", streamObject(
		"/Type /XRef /Size 8 /Root 1 0 R /Info 4 0 R /W [1 4 2] /Filter /FlateDecode /DecodeParms << /Predictor 12 /Columns 7 >>",
		flate(encoded),
	))
	start := offsets[6]
	if hybrid {
		start = buf.Len()
		fmt.Fprint(&buf, "xref\n0 8\n0000000000 65535 f \n")
		for i := 1; i <= 7; i++ {
			if off, ok := offsets[i]; ok {
				fmt.Fprintf(&buf, "%010d 00000 n \n", off)
			} else {
				fmt.Fprint(&buf, "0000000000 00000 f \n")
			}
		}
		fmt.Fprintf(&buf, "trailer\n<< /Size 8 /Root 1 0 R /Info 4 0 R /XRefStm %d >>\n", offsets[6])
	}
	fmt.Fprintf(&buf, "startxref\n%d\n%%%%EOF\n", start)
	return buf.Bytes()
}

var modified = time.Date(2026, 12, 6, 12, 30, 31, 0, time.UTC)

func TestMetadataRoundTrip(t *testing.T) {
	xmp := `<x:xmpmeta xmlns:x="adobe:ns:meta/"><r:RDF xmlns:r="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><r:Description xmlns:d="http://purl.org/dc/elements/1.1/" xmlns:u="urn:synthetic" d:publisher="Other press" u:custom="keep me"><d:identifier>urn:synthetic:original</d:identifier></r:Description></r:RDF></x:xmpmeta>`
	classic := testfixture.ClassicPDF(
		`/Title (Stale \(literal\) \164itle) /Author (Last, First) /Subject <4f6c64> /Keywords (one; two) /Creator (Tool) /CreationDate (D:20101231) /Producer (Other Tool)`,
		"/Metadata 6 0 R /Lang (en) /Extra#20Entry (keep this)", "",
		streamObject("/Type /Metadata /Subtype /XML /Filter [/FlateDecode]", flate([]byte(xmp))),
	)
	idx := 2.75
	catalog := epub.CatalogMetadata{
		Title: "日本語と 🐚", Authors: []string{"Čapek, Karel", "মাধবী"},
		Description: "<p>Résumé &amp; 文書.</p>", Publisher: "Éditions Polaires",
		Published: "2026-04-10", Language: "fr-CA", Subjects: []string{"Sci-fi, fantasy", "読書"},
		SeriesName: "Tropic of Ω", SeriesIndex: &idx, ISBN: "978-0-14-312774-1",
	}
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"classic", classic, "Stale (literal) title"},
		{"xref stream", streamPDF(false, false), "Stale stream title"},
		{"hybrid", streamPDF(true, false), "Stale stream title"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, err := InspectMetadata(tc.data)
			if err != nil || before.Title != tc.want {
				t.Fatalf("initial inspection = %+v, %v", before, err)
			}
			if tc.name == "classic" && (before.Publisher != "Other press" || before.Description != "Old" ||
				!reflect.DeepEqual(before.Authors, []string{"Last, First"})) {
				t.Fatalf("initial Info and XMP inspection = %+v", before)
			}
			original := bytes.Clone(tc.data)
			synced, err := SetMetadata(tc.data, catalog, modified)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(original, tc.data) || !bytes.HasPrefix(synced, original) || len(synced) <= len(original) {
				t.Fatal("sync changed original bytes or did not append a revision")
			}
			assertMetadataMatch(t, synced, catalog)
			d, err := readMetadata(synced)
			if err != nil {
				t.Fatal(err)
			}
			if got := d.info.dict["Title"].text; !strings.HasPrefix(got, "\xfe\xff") || decodeText(got) != catalog.Title {
				t.Fatalf("Info title is not UTF-16BE: %x", got)
			}
			if got := d.pdfText(d.info.dict["ModDate"]); got != "D:20261206123031Z" {
				t.Fatalf("ModDate = %q", got)
			}
			if !d.root.dict["PageMode"].isName("UseNone") || d.root.dict["Pages"].ref.id != 2 {
				t.Fatal("catalog entries were lost")
			}
			if tc.name == "classic" {
				if !bytes.Contains(synced[len(original):], []byte("日本語と")) ||
					d.xmp.text("urn:synthetic", "custom") != "keep me" ||
					!bytes.Contains(synced[len(original):], []byte("urn:synthetic:original")) ||
					d.pdfText(d.root.dict["Extra Entry"]) != "keep this" ||
					d.pdfText(d.info.dict["Creator"]) != "Tool" ||
					d.pdfText(d.info.dict["Producer"]) != "Other Tool" ||
					d.pdfText(d.info.dict["CreationDate"]) != "D:20101231" ||
					string(d.trailer["ID"].raw) != "[<01> <01>]" {
					t.Fatal("unrelated Info, catalog, XMP or trailer values were lost")
				}
			}
			if got := d.xrefStream; got != (tc.name != "classic") {
				t.Fatalf("new revision xref stream = %v", got)
			}
			edited := catalog
			edited.Title = "Second revision"
			edited.SeriesName, edited.SeriesIndex, edited.ISBN, edited.Subjects = "", nil, "", nil
			second, err := SetMetadata(synced, edited, modified)
			if err != nil || !bytes.HasPrefix(second, synced) || len(second) <= len(synced) {
				t.Fatalf("second edit failed to append: %v", err)
			}
			assertMetadataMatch(t, second, edited)
			again, err := SetMetadata(second, edited, modified)
			if err != nil || !bytes.Equal(again, second) {
				t.Fatalf("retry appended an already synced revision: %v", err)
			}
		})
	}
}

func assertMetadataMatch(t *testing.T, data []byte, catalog epub.CatalogMetadata) {
	t.Helper()
	diffs, err := DiffMetadata(data, catalog)
	if err != nil || len(diffs) != 0 {
		t.Fatalf("round-trip diffs = %+v, err = %v", diffs, err)
	}
	meta, err := InspectMetadata(data)
	if err != nil {
		t.Fatal(err)
	}
	if diffs := epub.DiffMetadata(catalog, meta); len(diffs) != 0 {
		t.Fatalf("round-trip metadata = %+v, diffs = %+v", meta, diffs)
	}
}

func TestProtectedAndInvalidPDFs(t *testing.T) {
	classic := testfixture.ClassicPDF("", "", "")
	for _, tc := range []struct {
		name string
		data []byte
		err  error
	}{
		{"encrypted", testfixture.ClassicPDF("", "", "/Encrypt 6 0 R", "<< /Filter /Standard >>"), ErrEncrypted},
		{"signature", testfixture.ClassicPDF("", "", "", "<< /Type /Sig /ByteRange [0 1 2 3] >>"), ErrSigned},
		{"permissions", testfixture.ClassicPDF("", "/Perms 6 0 R", "", "<< /DocMDP 7 0 R >>", "<< /Contents <0011> >>"), ErrSigned},
		{"compressed signature", streamPDF(false, true), ErrSigned},
		{"truncated", classic[:len(classic)-7], errSyntax},
		{"broken object", bytes.Replace(classic, []byte("4 0 obj"), []byte("9 0 obj"), 1), errSyntax},
		{"invalid stream length", bytes.Replace(classic, []byte("/Length 14"), []byte("/Length 90"), 1), errSyntax},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := bytes.Clone(tc.data)
			updated, err := SetMetadata(tc.data, epub.CatalogMetadata{Title: "Updated"}, modified)
			if !errors.Is(err, tc.err) || updated != nil || !bytes.Equal(tc.data, copy) {
				t.Fatalf("SetMetadata returned %d bytes, error = %v", len(updated), err)
			}
			if _, err := InspectMetadata(tc.data); !errors.Is(err, tc.err) {
				t.Fatalf("InspectMetadata error = %v, want %v", err, tc.err)
			}
		})
	}
}

func TestMetadataDiffIncludesStaleInfoAndXMPKeywords(t *testing.T) {
	xmp := `<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:pdf="http://ns.adobe.com/pdf/1.3/" pdf:Keywords="Stale tag"><dc:title><rdf:Alt><rdf:li xml:lang="fr">Autre titre</rdf:li><rdf:li xml:lang="x-default">Catalog</rdf:li></rdf:Alt></dc:title><dc:subject><rdf:Bag><rdf:li>Fresh tag</rdf:li></rdf:Bag></dc:subject></rdf:Description></rdf:RDF>`
	data := testfixture.ClassicPDF("/Title (Stale title)", "/Metadata 6 0 R", "",
		streamObject("/Type /Metadata /Subtype /XML", []byte(xmp)))
	catalog := epub.CatalogMetadata{Title: "Catalog", Subjects: []string{"Fresh tag"}}
	diffs, err := DiffMetadata(data, catalog)
	expected := []epub.MetadataFieldDiff{
		{Field: "title", Catalog: "Catalog", Embedded: "Stale title"},
		{Field: "subjects", Catalog: "Fresh tag", Embedded: "Stale tag"},
	}
	if err != nil || !reflect.DeepEqual(diffs, expected) {
		t.Fatalf("diffs = %+v, error = %v", diffs, err)
	}
}

func TestMetadataUnfilledSignatureFieldIsWritable(t *testing.T) {
	data := testfixture.ClassicPDF("", "/AcroForm 6 0 R", "", "<< /Fields [7 0 R] >>", "<< /FT /Sig /T (Sign here) >>")
	if _, err := SetMetadata(data, epub.CatalogMetadata{Title: "Writable"}, modified); err != nil {
		t.Fatal(err)
	}
}

func TestMetadataKeepsLocalizedAlternatives(t *testing.T) {
	xmp := `<r:RDF xmlns:r="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><r:Description xmlns:d="http://purl.org/dc/elements/1.1/">` +
		`<d:title><r:Alt><r:li xml:lang="fr">Ancien titre</r:li><r:li xml:lang="x-default">Old title</r:li><r:li xml:lang="en-US">US title</r:li><r:li xml:lang="FR">Doublon</r:li><r:li>Unmarked</r:li></r:Alt></d:title>` +
		`<d:description><r:Alt><r:li xml:lang="x-default">Old text</r:li><r:li xml:lang="de">Alter &amp; Text</r:li></r:Alt></d:description>` +
		`</r:Description></r:RDF>`
	data := testfixture.ClassicPDF("", "/Metadata 6 0 R", "", streamObject("/Type /Metadata /Subtype /XML", []byte(xmp)))

	entries := func(data []byte, tag string) []localizedText {
		t.Helper()
		d, err := readMetadata(data)
		if err != nil {
			t.Fatal(err)
		}
		var out []localizedText
		for _, desc := range d.xmp.descriptions() {
			if el := child(desc, nsDC, tag); el != nil {
				for _, li := range child(el, nsRDF, "Alt").ChildElements() {
					out = append(out, localizedText{li.SelectAttrValue("xml:lang", ""), li.Text()})
				}
			}
		}
		return out
	}
	for _, tc := range []struct{ title, description string }{
		{"New title", "New text"}, {"Newer title", "Newer text"}, {"Newest title", ""},
	} {
		catalog := epub.CatalogMetadata{Title: tc.title, Description: tc.description}
		var err error
		if data, err = SetMetadata(data, catalog, modified); err != nil {
			t.Fatal(err)
		}
		assertMetadataMatch(t, data, catalog)
		want := []localizedText{{"x-default", tc.title}, {"fr", "Ancien titre"}, {"en-US", "US title"}}
		if got := entries(data, "title"); !reflect.DeepEqual(got, want) {
			t.Fatalf("title alternatives = %v, want %v", got, want)
		}
		want = []localizedText{{"x-default", tc.description}, {"de", "Alter & Text"}}
		if tc.description == "" {
			want = nil // Clearing the description also clears its translations.
		}
		if got := entries(data, "description"); !reflect.DeepEqual(got, want) {
			t.Fatalf("description alternatives = %v, want %v", got, want)
		}
	}
}
