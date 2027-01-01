package epub

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func float64Ptr(v float64) *float64 { return &v }

func TestMetadataRoundTripEPUB2AndEPUB3(t *testing.T) {
	fixedTime := time.Date(2026, 6, 15, 12, 30, 0, 0, time.UTC)

	for _, ver := range []string{"2.0", "3.0"} {
		t.Run("epub-"+ver, func(t *testing.T) {
			raw := makeMinimalEPUB(t, ver, true, false)
			origCover, err := InspectCover(raw, nil)
			if err != nil || origCover == nil {
				t.Fatalf("orig InspectCover: %v", err)
			}

			catalog := CatalogMetadata{
				Title:       "The Analytical Engine: Revised",
				Authors:     []string{"Ada Lovelace", "Charles Babbage"},
				Description: "<p>A <em>groundbreaking</em> treatise on &amp; computing.</p><p>Second paragraph.</p>",
				Publisher:   "Royal Society Press",
				Published:   "1843-10-01",
				Language:    "en-GB",
				Subjects:    []string{"Mathematics", "Computing", "mathematics"},
				SeriesName:  "Victorian Computation",
				SeriesIndex: float64Ptr(2.5),
				ISBN:        "978-0-14-312774-1",
			}

			res, err := SetMetadata(raw, catalog, MetadataMutationOptions{
				Limits:         &UploadArchiveLimits,
				RepairMimetype: true,
				Modified:       fixedTime,
			})
			if err != nil {
				t.Fatalf("SetMetadata: %v", err)
			}

			inspected, err := InspectMetadata(res.Data, &UploadArchiveLimits)
			if err != nil {
				t.Fatalf("InspectMetadata: %v", err)
			}

			diffs := DiffMetadata(catalog, inspected)
			if len(diffs) != 0 {
				t.Fatalf("expected 0 diffs after SetMetadata, got %+v (inspected=%+v)", diffs, inspected)
			}

			if inspected.Title != catalog.Title {
				t.Fatalf("title = %q, want %q", inspected.Title, catalog.Title)
			}
			if len(inspected.Authors) != 2 || inspected.Authors[0] != "Ada Lovelace" || inspected.Authors[1] != "Charles Babbage" {
				t.Fatalf("authors = %+v", inspected.Authors)
			}
			if inspected.Description != "A groundbreaking treatise on & computing. Second paragraph." {
				t.Fatalf("description = %q", inspected.Description)
			}
			if inspected.SeriesName != "Victorian Computation" || inspected.SeriesIndex == nil || *inspected.SeriesIndex != 2.5 {
				t.Fatalf("series = %q / %v", inspected.SeriesName, inspected.SeriesIndex)
			}

			// Cover and spine content must be preserved verbatim.
			afterCover, err := InspectCover(res.Data, &UploadArchiveLimits)
			if err != nil || afterCover == nil || !bytes.Equal(afterCover.ImageData, origCover.ImageData) {
				t.Fatalf("cover was not preserved after SetMetadata: %v", err)
			}
			files, err := ReadArchive(res.Data, &UploadArchiveLimits)
			if err != nil {
				t.Fatalf("ReadArchive: %v", err)
			}
			if !strings.Contains(string(files["OEBPS/ch1.xhtml"]), "<p>Hello</p>") {
				t.Fatalf("spine content altered: %s", string(files["OEBPS/ch1.xhtml"]))
			}

			// Clearing series and ISBN must preserve package unique-identifier and yield 0 diffs.
			cleared := catalog
			cleared.SeriesName = ""
			cleared.SeriesIndex = nil
			cleared.ISBN = ""
			cleared.Description = ""
			cleared.Language = "" // empty catalog language preserves existing EPUB language

			res2, err := SetMetadata(res.Data, cleared, MetadataMutationOptions{
				Limits:   &UploadArchiveLimits,
				Modified: fixedTime,
			})
			if err != nil {
				t.Fatalf("SetMetadata cleared: %v", err)
			}
			inspected2, err := InspectMetadata(res2.Data, &UploadArchiveLimits)
			if err != nil {
				t.Fatalf("InspectMetadata cleared: %v", err)
			}
			if inspected2.Language != "en-GB" {
				t.Fatalf("empty catalog language should preserve existing language, got %q", inspected2.Language)
			}
			if diffs2 := DiffMetadata(cleared, inspected2); len(diffs2) != 0 {
				t.Fatalf("expected 0 diffs after clearing fields, got %+v", diffs2)
			}

			// Verify unique-identifier still resolves to an existing dc:identifier element.
			doc2, err := readEpub(res2.Data, &UploadArchiveLimits, false)
			if err != nil {
				t.Fatalf("readEpub cleared: %v", err)
			}
			uid := doc2.packageElem.SelectAttrValue("unique-identifier", "")
			foundUID := false
			for _, el := range findAllByLocalName(doc2.metadataElem, "identifier") {
				if el.SelectAttrValue("id", "") == uid && strings.TrimSpace(el.Text()) != "" {
					foundUID = true
				}
			}
			if !foundUID {
				t.Fatalf("unique-identifier %q missing after clearing ISBN", uid)
			}
		})
	}
}

func TestDiffMetadataNormalization(t *testing.T) {
	catalog := CatalogMetadata{
		Title:       "Dune",
		Authors:     []string{"Frank Herbert"},
		Description: "<p>Set on the desert planet <b>Arrakis</b> &amp; beyond.</p>",
		Publisher:   "Chilton",
		Published:   "1965",
		Language:    "", // blank catalog language should not trigger diff
		Subjects:    []string{"Science Fiction", "Classic"},
		SeriesName:  "Dune Chronicles",
		SeriesIndex: float64Ptr(1.0),
		ISBN:        "978-0-441-17271-9",
	}
	embedded := CatalogMetadata{
		Title:       "Dune",
		Authors:     []string{"Frank Herbert"},
		Description: "Set on the desert planet Arrakis & beyond.",
		Publisher:   "Chilton",
		Published:   "1965",
		Language:    "EN",
		Subjects:    []string{"classic", "SCIENCE FICTION"},
		SeriesName:  "Dune Chronicles",
		SeriesIndex: float64Ptr(1),
		ISBN:        "urn:isbn:9780441172719",
	}

	if diffs := DiffMetadata(catalog, embedded); len(diffs) != 0 {
		t.Fatalf("expected 0 diffs with normalized equivalents, got %+v", diffs)
	}

	// Language case-insensitive match when non-empty
	catalog.Language = "en"
	if diffs := DiffMetadata(catalog, embedded); len(diffs) != 0 {
		t.Fatalf("expected case-insensitive language match, got %+v", diffs)
	}

	// Real mismatch reports exact field names
	catalog.Title = "Dune Messiah"
	catalog.SeriesIndex = float64Ptr(2)
	diffs := DiffMetadata(catalog, embedded)
	if len(diffs) != 2 || diffs[0].Field != "title" || diffs[1].Field != "series" {
		t.Fatalf("unexpected diffs: %+v", diffs)
	}
}

func TestDiffMetadataReportsEveryFieldInOrder(t *testing.T) {
	catalog := CatalogMetadata{
		Title:       "  ",
		Authors:     []string{" Ann Author ", "", "Ben Writer"},
		Description: "<p>Catalog &amp; blurb</p>",
		Publisher:   " Catalog Press ",
		Published:   " 2001 ",
		Language:    " en ",
		Subjects:    []string{" Fantasy ", "Adventure"},
		SeriesName:  " Saga ",
		SeriesIndex: float64Ptr(2.5),
		ISBN:        "978-0-00-000000-2",
	}
	embedded := CatalogMetadata{
		Title:       " Old Title ",
		Authors:     []string{"Ben Writer", "Ann Author"},
		Description: "Embedded blurb",
		Publisher:   "Embedded House",
		Published:   "1999",
		Language:    "fr",
		Subjects:    []string{"Mystery"},
		SeriesName:  "Saga",
		ISBN:        "urn:isbn:9780000000019",
	}

	got := DiffMetadata(catalog, embedded)
	want := []MetadataFieldDiff{
		{Field: "title", Catalog: "Untitled", Embedded: "Old Title"},
		{Field: "authors", Catalog: "Ann Author, Ben Writer", Embedded: "Ben Writer, Ann Author"},
		{Field: "description", Catalog: "Catalog & blurb", Embedded: "Embedded blurb"},
		{Field: "publisher", Catalog: "Catalog Press", Embedded: "Embedded House"},
		{Field: "published", Catalog: "2001", Embedded: "1999"},
		{Field: "language", Catalog: "en", Embedded: "fr"},
		{Field: "subjects", Catalog: "Fantasy, Adventure", Embedded: "Mystery"},
		{Field: "series", Catalog: "Saga #2.5", Embedded: "Saga"},
		{Field: "isbn", Catalog: "9780000000002", Embedded: "9780000000019"},
	}
	if !reflect.DeepEqual(got, want) {
		gotJSON, _ := json.MarshalIndent(got, "", "  ")
		t.Fatalf("unexpected diffs:\n%s", gotJSON)
	}

	same := DiffMetadata(embedded, embedded)
	if same == nil || len(same) != 0 {
		t.Fatalf("expected an empty non-nil slice for equal metadata, got %#v", same)
	}
}

func TestSetMetadataRejectsSignedAndEncryptedOPF(t *testing.T) {
	signed := makeMinimalEPUB(t, "3.0", false, true)
	_, err := SetMetadata(signed, CatalogMetadata{Title: "New"}, MetadataMutationOptions{})
	var epubErr *Error
	if !errors.As(err, &epubErr) || epubErr.Code != ErrSignedEpub {
		t.Fatalf("expected SIGNED_EPUB error, got %v", err)
	}

	// Build an EPUB whose OPF is listed in META-INF/encryption.xml.
	files, err := ReadArchive(makeMinimalEPUB(t, "3.0", false, false), nil)
	if err != nil {
		t.Fatal(err)
	}
	files["META-INF/encryption.xml"] = []byte(`<?xml version="1.0" encoding="UTF-8"?>
<encryption xmlns="urn:oasis:names:tc:opendocument:xmlns:container" xmlns:enc="http://www.w3.org/2001/04/xmlenc#">
  <enc:EncryptedData>
    <enc:CipherData><enc:CipherReference URI="OEBPS/content.opf"/></enc:CipherData>
  </enc:EncryptedData>
</encryption>`)
	encBytes, err := WriteArchive(files)
	if err != nil {
		t.Fatal(err)
	}
	_, err = SetMetadata(encBytes, CatalogMetadata{Title: "New"}, MetadataMutationOptions{})
	if !errors.As(err, &epubErr) || epubErr.Code != ErrInvalidEpub {
		t.Fatalf("expected INVALID_EPUB error for encrypted OPF, got %v", err)
	}
}

func TestSetMetadataPreservesDistinctUniqueIdentifierAndCleansRefines(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	mw, _ := zw.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	_, _ = mw.Write([]byte("application/epub+zip"))
	cw, _ := zw.Create("META-INF/container.xml")
	_, _ = cw.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`))
	opf, _ := zw.Create("OEBPS/content.opf")
	_, _ = opf.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="pub-id">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="pub-id">urn:uuid:11111111-2222-3333-4444-555555555555</dc:identifier>
    <dc:title id="t1">Old Title</dc:title>
    <meta refines="#t1" property="title-type">main</meta>
    <dc:creator id="c1">Old Author</dc:creator>
    <meta refines="#c1" property="role" scheme="marc:relators">aut</meta>
    <dc:language>en</dc:language>
    <dc:rights>CC-BY</dc:rights>
    <meta property="dcterms:modified">2020-01-01T00:00:00Z</meta>
  </metadata>
  <manifest><item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/></manifest>
  <spine><itemref idref="ch1"/></spine>
</package>`))
	ch, _ := zw.Create("OEBPS/ch1.xhtml")
	_, _ = ch.Write([]byte(`<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Ch1</title></head><body><p>Body</p></body></html>`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	res, err := SetMetadata(buf.Bytes(), CatalogMetadata{
		Title:   "New Title",
		Authors: []string{"New Author"},
		ISBN:    "9780143127741",
	}, MetadataMutationOptions{Modified: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("SetMetadata: %v", err)
	}

	doc, err := readEpub(res.Data, nil, false)
	if err != nil {
		t.Fatalf("readEpub: %v", err)
	}
	// Distinct unique-identifier must remain untouched alongside the new ISBN.
	var foundUUID, foundISBN bool
	for _, el := range findAllByLocalName(doc.metadataElem, "identifier") {
		if el.SelectAttrValue("id", "") == "pub-id" && el.Text() == "urn:uuid:11111111-2222-3333-4444-555555555555" {
			foundUUID = true
		}
		if el.Text() == "urn:isbn:9780143127741" {
			foundISBN = true
		}
	}
	if !foundUUID || !foundISBN {
		t.Fatalf("expected both distinct unique-identifier and ISBN, foundUUID=%v foundISBN=%v", foundUUID, foundISBN)
	}
	if firstTextByLocalName(doc.metadataElem, "rights") != "CC-BY" {
		t.Fatalf("unrelated dc:rights was lost")
	}
	for _, m := range findAllByLocalName(doc.metadataElem, "meta") {
		ref := m.SelectAttrValue("refines", "")
		if ref == "#c1" {
			t.Fatalf("stale refines meta was not pruned: %s", ref)
		}
	}
	// The title is updated in place, so its refinement still has a target.
	assertRefinements(t, doc, "t1", "New Title", map[string]string{"title-type": "main"})
}

func findWorkingJava() string {
	candidates := []string{
		filepath.Join("..", "..", "review", "book-conversion", ".cache", "jre", "Contents", "Home", "bin", "java"),
		filepath.Join("..", "..", "review", "book-conversion", ".cache", "jre", "bin", "java"),
	}
	if p, err := exec.LookPath("java"); err == nil {
		candidates = append(candidates, p)
	}
	for _, cand := range candidates {
		if _, err := os.Stat(cand); err != nil {
			continue
		}
		if err := exec.Command(cand, "-version").Run(); err == nil {
			return cand
		}
	}
	return ""
}

func makeValidEPUB3(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	mw, _ := zw.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	_, _ = mw.Write([]byte("application/epub+zip"))

	cw, _ := zw.Create("META-INF/container.xml")
	_, _ = cw.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`))

	opf, _ := zw.Create("OEBPS/content.opf")
	_, _ = opf.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="uid">urn:uuid:00000000-1111-4222-8333-444444444444</dc:identifier>
    <dc:title>Original Title</dc:title>
    <dc:creator id="c1">Original Author</dc:creator>
    <meta refines="#c1" property="role" scheme="marc:relators">aut</meta>
    <dc:language>en</dc:language>
    <meta property="dcterms:modified">2025-01-01T00:00:00Z</meta>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="ch1"/>
  </spine>
</package>`))

	nav, _ := zw.Create("OEBPS/nav.xhtml")
	_, _ = nav.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" xml:lang="en" lang="en">
  <head><title>Table of Contents</title></head>
  <body>
    <nav epub:type="toc" id="toc">
      <h1>Contents</h1>
      <ol><li><a href="ch1.xhtml">Chapter 1</a></li></ol>
    </nav>
  </body>
</html>`))

	ch, _ := zw.Create("OEBPS/ch1.xhtml")
	_, _ = ch.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xml:lang="en" lang="en">
  <head><title>Chapter 1</title></head>
  <body><h1>Chapter 1</h1><p>Hello world.</p></body>
</html>`))

	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

type epubcheckReport struct {
	Checker struct {
		NFatal   int `json:"nFatal"`
		NError   int `json:"nError"`
		NWarning int `json:"nWarning"`
	} `json:"checker"`
	Messages []struct {
		ID       string `json:"ID"`
		Severity string `json:"severity"`
		Message  string `json:"message"`
	} `json:"messages"`
}

func runEPUBCheck(t *testing.T, javaBin, jarPath string, epubBytes []byte) epubcheckReport {
	t.Helper()
	tmpDir := t.TempDir()
	outEPUB := filepath.Join(tmpDir, "book.epub")
	reportJSON := filepath.Join(tmpDir, "epubcheck.json")
	if err := os.WriteFile(outEPUB, epubBytes, 0o644); err != nil {
		t.Fatalf("write temp epub: %v", err)
	}
	cmd := exec.Command(javaBin, "-jar", jarPath, outEPUB, "--json", reportJSON)
	out, cmdErr := cmd.CombinedOutput()
	reportBytes, readErr := os.ReadFile(reportJSON)
	if readErr != nil {
		t.Fatalf("epubcheck failed without report (err=%v): %s", cmdErr, string(out))
	}
	var report epubcheckReport
	if err := json.Unmarshal(reportBytes, &report); err != nil {
		t.Fatalf("parse epubcheck json: %v", err)
	}
	return report
}

func TestSetMetadataPassesEPUBCheckIfAvailable(t *testing.T) {
	jarPath := filepath.Join("..", "..", "review", "book-conversion", ".cache", "epubcheck-5.4.0", "epubcheck.jar")
	if _, err := os.Stat(jarPath); err != nil {
		t.Skip("epubcheck.jar not cached")
	}
	javaBin := findWorkingJava()
	if javaBin == "" {
		t.Skip("working java runtime not available")
	}

	updatedMeta := CatalogMetadata{
		Title:       "Alice's Adventures in Wonderland (Delb Edition)",
		Authors:     []string{"Lewis Carroll", "John Tenniel"},
		Description: "<p>Alice falls down a rabbit hole into a fantastical world.</p>",
		Publisher:   "Macmillan & Co.",
		Published:   "1865-11-26",
		Language:    "en",
		Subjects:    []string{"Fantasy", "Classics"},
		SeriesName:  "Alice Books",
		SeriesIndex: float64Ptr(1),
		ISBN:        "9780141439761",
	}

	// 1. Clean synthetic EPUB 3 must pass EPUBCheck 5.4.0 with 0 fatal, 0 errors, 0 warnings.
	synthRes, err := SetMetadata(makeValidEPUB3(t), updatedMeta, MetadataMutationOptions{
		RepairMimetype: true,
		Modified:       time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("SetMetadata(synthetic EPUB 3): %v", err)
	}
	synthReport := runEPUBCheck(t, javaBin, jarPath, synthRes.Data)
	if synthReport.Checker.NFatal != 0 || synthReport.Checker.NError != 0 || synthReport.Checker.NWarning != 0 {
		t.Fatalf("epubcheck on rewritten synthetic EPUB 3 reported fatal=%d error=%d warning=%d: %+v",
			synthReport.Checker.NFatal, synthReport.Checker.NError, synthReport.Checker.NWarning, synthReport.Messages)
	}

	// 2. Real-world alice-reference.epub must introduce 0 new errors or warnings.
	alicePath := filepath.Join("..", "..", "review", "book-conversion", ".cache", "fixtures", "alice-reference.epub")
	aliceBytes, err := os.ReadFile(alicePath)
	if err != nil {
		return
	}
	beforeAlice := runEPUBCheck(t, javaBin, jarPath, aliceBytes)
	aliceRes, err := SetMetadata(aliceBytes, updatedMeta, MetadataMutationOptions{
		RepairMimetype: true,
		Modified:       time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("SetMetadata(alice): %v", err)
	}
	inspected, err := InspectMetadata(aliceRes.Data, nil)
	if err != nil {
		t.Fatalf("InspectMetadata(alice): %v", err)
	}
	if diffs := DiffMetadata(updatedMeta, inspected); len(diffs) != 0 {
		t.Fatalf("expected 0 diffs on alice-reference.epub, got %+v", diffs)
	}
	afterAlice := runEPUBCheck(t, javaBin, jarPath, aliceRes.Data)
	if afterAlice.Checker.NFatal > beforeAlice.Checker.NFatal ||
		afterAlice.Checker.NError > beforeAlice.Checker.NError ||
		afterAlice.Checker.NWarning > beforeAlice.Checker.NWarning {
		t.Fatalf("SetMetadata introduced epubcheck regressions on alice-reference.epub: before=%+v after=%+v messages=%+v",
			beforeAlice.Checker, afterAlice.Checker, afterAlice.Messages)
	}
}

// A second write replaces the series that the first one added, under the same
// ID, and its number must survive the cleanup of the old one.
func TestSetMetadataKeepsTheSeriesNumberOnEveryWrite(t *testing.T) {
	data := makeValidEPUB3(t)
	for _, author := range []string{"First Spelling", "Second Spelling", "Third Spelling"} {
		meta := CatalogMetadata{
			Title: "Synthetic Tide", Authors: []string{author}, Language: "en",
			SeriesName: "Example Cycle", SeriesIndex: float64Ptr(3),
		}
		res, err := SetMetadata(data, meta, MetadataMutationOptions{})
		if err != nil {
			t.Fatal(err)
		}
		data = res.Data
		got, err := InspectMetadata(data, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got.SeriesName != "Example Cycle" || got.SeriesIndex == nil || *got.SeriesIndex != 3 {
			t.Fatalf("%s: series = %q %v, want Example Cycle 3", author, got.SeriesName, got.SeriesIndex)
		}
	}
}

// epubWithMetadata puts metadata entries into an otherwise valid package.
func epubWithMetadata(t *testing.T, version, entries string) []byte {
	t.Helper()
	files, err := ReadArchive(makeValidEPUB3(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	files["OEBPS/content.opf"] = []byte(`<package xmlns="http://www.idpf.org/2007/opf" version="` + version + `" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">
    <dc:identifier id="uid">urn:uuid:00000000-1111-4222-8333-444444444444</dc:identifier>
    ` + entries + `
  </metadata>
  <manifest><item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/></manifest>
  <spine><itemref idref="ch1"/></spine>
</package>`)
	data, err := WriteArchive(files)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// writeMetadata writes meta, checks that Delb reads the same values back, and
// returns the new file with its parsed package.
func writeMetadata(t *testing.T, data []byte, meta CatalogMetadata) ([]byte, *epubDocument) {
	t.Helper()
	res, err := SetMetadata(data, meta, MetadataMutationOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := InspectMetadata(res.Data, nil)
	if err != nil {
		t.Fatal(err)
	}
	if diffs := DiffMetadata(meta, got); len(diffs) != 0 {
		t.Fatalf("diffs after write = %+v", diffs)
	}
	doc, err := readEpub(res.Data, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, el := range doc.metadataElem.ChildElements() {
		ids["#"+el.SelectAttrValue("id", "")] = true
	}
	for _, m := range findAllByLocalName(doc.metadataElem, "meta") {
		if ref := m.SelectAttrValue("refines", ""); ref != "" && !ids[ref] {
			t.Fatalf("dangling refinement of %s", ref)
		}
	}
	return res.Data, doc
}

func assertRefinements(t *testing.T, doc *epubDocument, id, text string, want map[string]string) {
	t.Helper()
	found := false
	for _, el := range doc.metadataElem.ChildElements() {
		if el.SelectAttrValue("id", "") == id {
			found = true
			if el.Text() != text {
				t.Errorf("#%s text = %q, want %q", id, el.Text(), text)
			}
		}
	}
	if !found {
		t.Errorf("#%s is missing", id)
	}
	got := map[string]string{}
	for _, m := range findAllByLocalName(doc.metadataElem, "meta") {
		if m.SelectAttrValue("refines", "") == "#"+id {
			got[m.SelectAttrValue("property", "")] = m.Text()
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("#%s refinements = %v, want %v", id, got, want)
	}
}

func TestSetMetadataKeepsAlternateTitles(t *testing.T) {
	const mainTitle = `<dc:title id="main">The Synthetic Tide</dc:title>
    <meta refines="#main" property="title-type">main</meta>
    <meta refines="#main" property="file-as">Synthetic Tide, The</meta>`
	const alternates = `<dc:title id="sub">An Invented Story</dc:title>
    <meta refines="#sub" property="title-type">subtitle</meta>
    <meta refines="#sub" property="display-seq">2</meta>
    <dc:title id="short">Tide</dc:title>
    <meta refines="#short" property="title-type">short</meta>`
	const extra = `<dc:title id="extra">Stray</dc:title><meta refines="#extra" property="file-as">Stray</meta>`

	for name, entries := range map[string]string{
		"main first":      mainTitle + alternates + extra,
		"alternate first": extra + alternates + mainTitle,
	} {
		t.Run(name, func(t *testing.T) {
			data := epubWithMetadata(t, "3.0", entries)
			for _, title := range []string{"The Synthetic Tide", "The Synthetic Tides"} {
				var doc *epubDocument
				data, doc = writeMetadata(t, data, CatalogMetadata{Title: title})
				assertRefinements(t, doc, "main", title, map[string]string{"title-type": "main", "file-as": "Synthetic Tide, The"})
				assertRefinements(t, doc, "sub", "An Invented Story", map[string]string{"title-type": "subtitle", "display-seq": "2"})
				assertRefinements(t, doc, "short", "Tide", map[string]string{"title-type": "short"})
				if got := len(findAllByLocalName(doc.metadataElem, "title")); got != 3 {
					t.Fatalf("title count = %d, want 3", got)
				}
			}
		})
	}

	t.Run("alternates only", func(t *testing.T) {
		_, doc := writeMetadata(t, epubWithMetadata(t, "3.0", alternates), CatalogMetadata{Title: "New"})
		assertRefinements(t, doc, "sub", "An Invented Story", map[string]string{"title-type": "subtitle", "display-seq": "2"})
	})
}

func TestSetMetadataKeepsCreatorRefinements(t *testing.T) {
	data := epubWithMetadata(t, "3.0", `<dc:title>Book</dc:title>
    <dc:creator id="ann">ann author</dc:creator>
    <meta refines="#ann" property="role" scheme="marc:relators">aut</meta>
    <meta refines="#ann" property="file-as">Author, Ann</meta>
    <meta refines="#ann" property="display-seq">1</meta>
    <dc:creator id="gone">Gone Writer</dc:creator>
    <meta refines="#gone" property="role" id="gone-role">aut</meta>
    <meta refines="#gone-role" property="file-as">x</meta>
    <dc:creator id="ben">Ben Writer</dc:creator>
    <meta refines="#ben" property="file-as">Writer, Ben</meta>
    <meta refines="#ben" property="display-seq">3</meta>
    <dc:creator id="tess">Tess Translator</dc:creator>
    <meta refines="#tess" property="role" scheme="marc:relators">trl</meta>
    <dc:creator id="ed">Ed Editor</dc:creator>
    <meta refines="#ed" property="role" scheme="marc:relators">edt</meta>`)

	check := func(doc *epubDocument, annSeq, benSeq string) {
		t.Helper()
		assertRefinements(t, doc, "ann", "Ann Author", map[string]string{"role": "aut", "file-as": "Author, Ann", "display-seq": annSeq})
		assertRefinements(t, doc, "ben", "Ben Writer", map[string]string{"file-as": "Writer, Ben", "display-seq": benSeq})
		assertRefinements(t, doc, "tess", "Tess Translator", map[string]string{"role": "trl"})
		assertRefinements(t, doc, "ed", "Ed Editor", map[string]string{"role": "edt"})
		// The editor is an author in the catalog. The translator is not.
		if got := textsByLocalName(doc.metadataElem, "contributor"); !reflect.DeepEqual(got, []string{"Tess Translator"}) {
			t.Fatalf("contributors = %q", got)
		}
	}
	data, doc := writeMetadata(t, data, CatalogMetadata{Title: "Book", Authors: []string{"Ann Author", "New Name", "Ben Writer", "Ed Editor"}})
	check(doc, "1", "3")
	// A new order also replaces the display order that it contradicts.
	_, doc = writeMetadata(t, data, CatalogMetadata{Title: "Book", Authors: []string{"First New", "Ed Editor", "Ben Writer", "Ann Author"}})
	check(doc, "4", "3")
}

func TestSetMetadataKeepsEPUB2CreatorAttributes(t *testing.T) {
	data := epubWithMetadata(t, "2.0", `<dc:title>Book</dc:title>
    <dc:creator opf:role="ill">Ann Author</dc:creator>
    <dc:creator opf:role="aut" opf:file-as="Author, Ann">Ann Author</dc:creator>`)
	_, doc := writeMetadata(t, data, CatalogMetadata{Title: "Book", Authors: []string{"Ann Author"}})
	creators := findAllByLocalName(doc.metadataElem, "creator")
	if len(creators) != 1 || attrByLocalName(creators[0], "file-as") != "Author, Ann" {
		t.Fatalf("author entry was not kept: %d creators", len(creators))
	}
	contributors := findAllByLocalName(doc.metadataElem, "contributor")
	if len(contributors) != 1 || attrByLocalName(contributors[0], "role") != "ill" {
		t.Fatalf("illustrator entry was not kept: %d contributors", len(contributors))
	}
}

func TestSetMetadataUpdatesSingleValuesInPlace(t *testing.T) {
	data := epubWithMetadata(t, "3.0", `<dc:title>Book</dc:title>
    <dc:description id="description">Old</dc:description><meta refines="#description" property="alternate-script">x</meta>
    <dc:description id="extra">Extra</dc:description><meta refines="#extra" property="alternate-script">x</meta>
    <dc:publisher id="publisher">Old</dc:publisher><meta refines="#publisher" property="file-as">x</meta>
    <dc:date id="date">1999</dc:date><meta refines="#date" property="example:note">x</meta>
    <dc:language id="language">fr</dc:language><meta refines="#language" property="example:note">x</meta>
    <dc:subject id="subject">example tag</dc:subject><meta refines="#subject" property="term">x</meta>`)
	data, doc := writeMetadata(t, data, CatalogMetadata{
		Title: "Book", Description: "New", Publisher: "Press", Published: "2001", Language: "en", Subjects: []string{"Another", "Example Tag"},
	})
	assertRefinements(t, doc, "description", "New", map[string]string{"alternate-script": "x"})
	assertRefinements(t, doc, "publisher", "Press", map[string]string{"file-as": "x"})
	assertRefinements(t, doc, "date", "2001", map[string]string{"example:note": "x"})
	assertRefinements(t, doc, "language", "en", map[string]string{"example:note": "x"})
	assertRefinements(t, doc, "subject", "Example Tag", map[string]string{"term": "x"})

	_, doc = writeMetadata(t, data, CatalogMetadata{Title: "Book"})
	for _, tag := range []string{"description", "publisher", "date", "subject"} {
		if n := len(findAllByLocalName(doc.metadataElem, tag)); n != 0 {
			t.Errorf("%d %s elements remain after clearing", n, tag)
		}
	}
	assertRefinements(t, doc, "language", "en", map[string]string{"example:note": "x"})
}

func TestSetMetadataKeepsOtherCollections(t *testing.T) {
	data := epubWithMetadata(t, "3.0", `<dc:title>Book</dc:title>
    <meta property="belongs-to-collection" id="set">Boxed Set</meta>
    <meta refines="#set" property="collection-type">set</meta>
    <meta refines="#set" property="group-position">4</meta>
    <meta property="belongs-to-collection" id="old">Old Cycle</meta>
    <meta refines="#old" property="collection-type">series</meta>
    <meta refines="#old" property="group-position">1</meta>
    <meta property="belongs-to-collection" id="numbered">Numbered</meta>
    <meta refines="#numbered" property="group-position">9</meta>
    <meta property="belongs-to-collection" id="untyped">Untyped</meta>`)
	var doc *epubDocument
	collections := func() []string {
		var out []string
		for _, m := range findAllByLocalName(doc.metadataElem, "meta") {
			if m.SelectAttrValue("property", "") == "belongs-to-collection" {
				out = append(out, m.Text())
			}
		}
		return out
	}
	for _, position := range []float64{2, 2, 3} {
		data, doc = writeMetadata(t, data, CatalogMetadata{Title: "Book", SeriesName: "New Cycle", SeriesIndex: &position})
		assertRefinements(t, doc, "set", "Boxed Set", map[string]string{"collection-type": "set", "group-position": "4"})
		if got := collections(); !reflect.DeepEqual(got, []string{"Boxed Set", "Untyped", "New Cycle"}) {
			t.Fatalf("collections = %q", got)
		}
	}
	// Without a typed series, the untyped collection would be read as one.
	_, doc = writeMetadata(t, data, CatalogMetadata{Title: "Book"})
	assertRefinements(t, doc, "set", "Boxed Set", map[string]string{"collection-type": "set", "group-position": "4"})
	if got := collections(); !reflect.DeepEqual(got, []string{"Boxed Set"}) {
		t.Fatalf("collections after clearing = %q", got)
	}
}

func TestSetMetadataDropsAnEventThatIsNotThePublication(t *testing.T) {
	for event, want := range map[string]string{"modification": "", "publication": "publication"} {
		data := epubWithMetadata(t, "2.0", `<dc:title>Book</dc:title><dc:date opf:event="`+event+`">2020</dc:date>`)
		_, doc := writeMetadata(t, data, CatalogMetadata{Title: "Book", Published: "1999"})
		if got := attrByLocalName(findAllByLocalName(doc.metadataElem, "date")[0], "event"); got != want {
			t.Errorf("event %q became %q, want %q", event, got, want)
		}
	}
}
