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
		if ref == "#t1" || ref == "#c1" {
			t.Fatalf("stale refines meta was not pruned: %s", ref)
		}
	}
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
