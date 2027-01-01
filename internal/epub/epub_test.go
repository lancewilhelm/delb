package epub

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/testfixture"
)

func makeMinimalEPUB(t *testing.T, version string, includeCover bool, includeSignature bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	// Uncompressed mimetype first
	mh := &zip.FileHeader{Name: "mimetype", Method: zip.Store}
	mw, _ := zw.CreateHeader(mh)
	_, _ = mw.Write([]byte("application/epub+zip"))

	cw, _ := zw.Create("META-INF/container.xml")
	_, _ = cw.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`))

	if includeSignature {
		sw, _ := zw.Create("META-INF/signatures.xml")
		_, _ = sw.Write([]byte(`<signatures/>`))
	}

	coverMeta := ""
	coverItem := ""
	if includeCover {
		if version == "3.0" {
			coverItem = `<item id="cover-img" href="images/cover.png" media-type="image/png" properties="cover-image"/>`
		} else {
			coverMeta = `<meta name="cover" content="cover-img"/>`
			coverItem = `<item id="cover-img" href="images/cover.png" media-type="image/png"/>`
		}
		iw, _ := zw.Create("OEBPS/images/cover.png")
		_, _ = iw.Write(testfixture.SolidPNG(t, 16, 24, color.RGBA{R: 12, G: 34, B: 56, A: 255}))
	}

	opf, _ := zw.Create("OEBPS/content.opf")
	_, _ = opf.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="` + version + `" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="uid">urn:isbn:9780143127741</dc:identifier>
    <dc:title>Test EPUB ` + version + `</dc:title>
    <dc:creator>Ada Lovelace</dc:creator>
    <dc:publisher>Analytical Press</dc:publisher>
    <dc:date>2024-05-01</dc:date>
    <dc:language>en</dc:language>
    <dc:subject>Computing</dc:subject>
    <dc:subject>History of Science</dc:subject>
    <dc:subject>computing</dc:subject>
    ` + coverMeta + `
  </metadata>
  <manifest>
    ` + coverItem + `
    <item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="ch1"/>
  </spine>
</package>`))

	ch, _ := zw.Create("OEBPS/ch1.xhtml")
	_, _ = ch.Write([]byte(`<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Ch1</title></head><body><p>Hello</p></body></html>`))

	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestNormalizeArchivePathAndLimits(t *testing.T) {
	if got, err := NormalizeArchivePath("OEBPS/./images/../cover.png"); err != nil || got != "OEBPS/cover.png" {
		t.Fatalf("NormalizeArchivePath = %q, %v", got, err)
	}
	for _, bad := range []string{"", "../secret", "/etc/passwd", `OEBPS\cover.png`, "C:/foo"} {
		if _, err := NormalizeArchivePath(bad); err == nil {
			t.Fatalf("expected unsafe path error for %q", bad)
		}
	}

	data := makeMinimalEPUB(t, "3.0", true, false)
	_, err := ReadArchive(data, &ArchiveLimits{MaxEntries: 2})
	var epubErr *Error
	if !errors.As(err, &epubErr) || epubErr.Code != ErrArchiveLimitExceeded {
		t.Fatalf("expected ARCHIVE_LIMIT_EXCEEDED, got %v", err)
	}
}

// The size check takes a length so that the test needs no 512 MiB buffer.
func TestCheckUploadSize(t *testing.T) {
	const limit = 512 << 20
	for _, size := range []int{0, 101 << 20, limit} {
		if err := checkUploadSize(size); err != nil {
			t.Errorf("checkUploadSize(%d) = %v", size, err)
		}
	}
	if err := checkUploadSize(limit + 1); err == nil || !strings.Contains(err.Error(), "512 MiB") {
		t.Fatalf("checkUploadSize over the limit = %v", err)
	}
}

// The preflight check trusts the sizes that the ZIP directory declares, so the
// test only forges those.
func TestUploadArchiveLimits(t *testing.T) {
	const mib = 1 << 20
	for _, tc := range []struct {
		name    string
		sizes   []uint32
		wantErr bool
	}{
		{"entry above the former 32 MiB limit", []uint32{33 * mib}, false},
		{"total at the limit", []uint32{256 * mib, 256 * mib, 256 * mib, 256 * mib}, false},
		{"entry too large", []uint32{256*mib + 1}, true},
		{"total too large", []uint32{256 * mib, 256 * mib, 256 * mib, 256 * mib, 1}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			zw := zip.NewWriter(&buf)
			for i, size := range tc.sizes {
				if _, err := zw.CreateRaw(&zip.FileHeader{
					Name:               fmt.Sprintf("image-%d.png", i),
					UncompressedSize64: uint64(size),
				}); err != nil {
					t.Fatal(err)
				}
			}
			if err := zw.Close(); err != nil {
				t.Fatal(err)
			}
			_, err := openArchive(buf.Bytes(), &UploadArchiveLimits)
			var epubErr *Error
			if tc.wantErr && (!errors.As(err, &epubErr) || epubErr.Code != ErrArchiveLimitExceeded) {
				t.Fatalf("error = %v, want %s", err, ErrArchiveLimitExceeded)
			}
			if !tc.wantErr && err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestParseMetadataAndCoverRoundTrip(t *testing.T) {
	for _, ver := range []string{"2.0", "3.0"} {
		t.Run("epub-"+ver, func(t *testing.T) {
			raw := makeMinimalEPUB(t, ver, true, false)
			contents, err := ReadUpload(raw, "Fallback", true)
			if err != nil {
				t.Fatalf("ReadUpload: %v", err)
			}
			meta := contents.Metadata
			if meta.Title != "Test EPUB "+ver || meta.Author != "Ada Lovelace" {
				t.Fatalf("unexpected meta: %+v", meta)
			}
			if meta.Publisher != "Analytical Press" || meta.Language != "en" {
				t.Fatalf("unexpected pub/lang: %+v", meta)
			}
			if len(meta.Subjects) != 2 || meta.Subjects[0] != "Computing" || meta.Subjects[1] != "History of Science" {
				t.Fatalf("unexpected subjects: %+v", meta.Subjects)
			}

			wantCover := testfixture.SolidPNG(t, 16, 24, color.RGBA{R: 12, G: 34, B: 56, A: 255})
			if contents.Cover == nil || contents.Cover.MediaType != "image/png" || !bytes.Equal(contents.Cover.Data, wantCover) {
				t.Fatal("cover did not match the PNG in the EPUB")
			}
			metadataOnly, err := ReadUpload(raw, "Fallback", false)
			if err != nil || metadataOnly.Cover != nil || metadataOnly.Metadata.Title != meta.Title {
				t.Fatalf("metadata-only upload: %+v, %v", metadataOnly, err)
			}

			// Rewrite cover with a new PNG and verify InspectCover sees the new cover.
			newPNG := testfixture.SolidPNG(t, 20, 30, color.RGBA{R: 200, G: 100, B: 50, A: 255})
			res, err := SetCover(raw, newPNG, "image/png", CoverMutationOptions{Limits: &UploadArchiveLimits})
			if err != nil {
				t.Fatalf("SetCover: %v", err)
			}
			inspected, err := InspectCover(res.Data, &UploadArchiveLimits)
			if err != nil {
				t.Fatalf("InspectCover: %v", err)
			}
			if inspected == nil || !bytes.Equal(inspected.ImageData, newPNG) {
				t.Fatalf("rewritten cover did not round-trip")
			}
		})
	}
}

func TestReadUploadWithMissingCoverFile(t *testing.T) {
	files, err := ReadArchive(makeMinimalEPUB(t, "3.0", true, false), &UploadArchiveLimits)
	if err != nil {
		t.Fatal(err)
	}
	delete(files, "OEBPS/images/cover.png")
	raw, err := WriteArchive(files)
	if err != nil {
		t.Fatal(err)
	}
	contents, err := ReadUpload(raw, "Fallback", true)
	if err != nil || contents.Metadata.Title != "Test EPUB 3.0" || contents.Cover != nil {
		t.Fatalf("metadata with missing cover file: %+v, %v", contents, err)
	}
}

// An upload decompresses only the package document and the cover.
func TestReadUploadWithCorruptEntry(t *testing.T) {
	for name, wantErr := range map[string]bool{
		"OEBPS/ch1.xhtml":        false,
		"OEBPS/images/cover.png": false,
		"OEBPS/content.opf":      true,
	} {
		t.Run(name, func(t *testing.T) {
			raw := makeMinimalEPUB(t, "3.0", true, false)
			zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range zr.File {
				if f.Name == name {
					offset, err := f.DataOffset()
					if err != nil {
						t.Fatal(err)
					}
					raw[offset+int64(f.CompressedSize64)/2] ^= 0xff
				}
			}
			if _, err := ReadArchive(raw, &UploadArchiveLimits); err == nil {
				t.Fatal("ReadArchive accepted the corrupt entry")
			}
			contents, err := ReadUpload(raw, "Fallback", true)
			if (err != nil) != wantErr {
				t.Fatalf("ReadUpload error = %v, want an error: %t", err, wantErr)
			}
			if !wantErr && (contents.Metadata.Title != "Test EPUB 3.0" || (contents.Cover == nil) != (name == "OEBPS/images/cover.png")) {
				t.Fatalf("contents = %+v", contents)
			}
		})
	}
}

func TestReadUploadSkipsUnreadableCover(t *testing.T) {
	files, err := ReadArchive(makeMinimalEPUB(t, "3.0", true, false), &UploadArchiveLimits)
	if err != nil {
		t.Fatal(err)
	}
	const primary, spare = "OEBPS/images/cover.png", "OEBPS/images/front.png"
	files[spare] = testfixture.SolidPNG(t, 8, 12, color.RGBA{R: 90, G: 80, B: 70, A: 255})
	files["OEBPS/content.opf"] = bytes.Replace(files["OEBPS/content.opf"], []byte("<item id=\"ch1\""),
		[]byte(`<item id="spare" href="images/front.png" media-type="image/png"/><item id="ch1"`), 1)
	raw, err := WriteArchive(files)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == primary {
			offset, err := f.DataOffset()
			if err != nil {
				t.Fatal(err)
			}
			raw[offset+int64(f.CompressedSize64)/2] ^= 0xff
		}
	}
	contents, err := ReadUpload(raw, "Fallback", true)
	if err != nil || contents.Metadata.Title != "Test EPUB 3.0" {
		t.Fatalf("metadata with an unreadable cover: %+v, %v", contents.Metadata, err)
	}
	if contents.Cover == nil || !bytes.Equal(contents.Cover.Data, files[spare]) {
		t.Fatal("the readable image was not used as the cover")
	}
}

func TestSetCoverRejectsSignedEPUB(t *testing.T) {
	raw := makeMinimalEPUB(t, "3.0", true, true)
	newPNG := testfixture.SolidPNG(t, 12, 12, color.RGBA{R: 1, G: 2, B: 3, A: 255})
	_, err := SetCover(raw, newPNG, "image/png", CoverMutationOptions{})
	var epubErr *Error
	if !errors.As(err, &epubErr) || epubErr.Code != ErrSignedEpub {
		t.Fatalf("expected SIGNED_EPUB error, got %v", err)
	}
}

func TestParseDemoOrdinaryEPUBIfPresent(t *testing.T) {
	demoPath := filepath.Join("..", "..", "review", "demo", "ordinary.epub")
	data, err := os.ReadFile(demoPath)
	if os.IsNotExist(err) {
		t.Skip("review/demo/ordinary.epub not generated")
	}
	if err != nil {
		t.Fatalf("read demo epub: %v", err)
	}
	contents, err := ReadUpload(data, "Fallback", false)
	if err != nil {
		t.Fatalf("ReadUpload(ordinary.epub): %v", err)
	}
	meta := contents.Metadata
	if meta.Title == "" {
		t.Fatalf("expected non-empty title from ordinary.epub")
	}
}
