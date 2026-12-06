package mobi_test

import (
	"bytes"
	"encoding/binary"
	"html"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/mobi"
	"github.com/lancewilhelm/delb/internal/testfixture"
)

func TestMetadataSyncRoundTrip(t *testing.T) {
	const paragraph = "The same chapter text after every metadata update."
	cover := mustDecodeTestPNG(t)
	unknown := []syntheticEXTHRecord{
		{Type: 113, Data: []byte("B00SYNTH00")},
		{Type: 201, Data: makeUint32Bytes(0)},
		{Type: 202, Data: makeUint32Bytes(0)},
		{Type: 501, Data: []byte("EBOK")},
		{Type: 799, Data: []byte{1, 0, 0xff, 0}},
		{Type: 799, Data: []byte{2, 0, 0xfe}},
	}
	legacy := buildTestHeaderRecord(testHeaderConfig{
		version: 6, numTextRecords: 1, resourceStart: 2, title: []byte("Legacy full name"),
		exth: append(slices.Clone(unknown), syntheticEXTHRecord{Type: 503, Data: []byte("MOBI old title")}),
	})
	body := []byte("<html><body><p>" + paragraph + "</p></body></html>")
	standalone := testfixture.BuildAZW3("Standalone old title", "Old author", paragraph, cover)
	kf8, err := mobi.Open(standalone)
	if err != nil {
		t.Fatal(err)
	}
	comboCases := make([][]byte, 2)
	for n := range comboCases {
		exth := append(slices.Clone(unknown), syntheticEXTHRecord{Type: 121, Data: makeUint32Bytes(uint32(3 + n))})
		primary := buildTestHeaderRecord(testHeaderConfig{
			version: 6, numTextRecords: 1, resourceStart: 2, title: []byte("Combo legacy title"), exth: exth,
		})
		combo := [][]byte{primary, body, cover, []byte("BOUNDARY")}
		for i := range kf8.RecordCount() {
			record, err := kf8.LoadRecord(uint32(i))
			if err != nil {
				t.Fatal(err)
			}
			combo = append(combo, record)
		}
		comboCases[n] = buildPDB("Old Palm name", "", "", combo)
	}

	seriesIndex := 2.0
	large := epub.CatalogMetadata{
		Title: strings.Repeat("界", 15) + " &copy; Field Notes", Authors: []string{"First & Writer", "Second Writer"},
		Description: "<p>A &lt;literal&gt; and a long description</p><p>" + strings.Repeat("details ", 64) + "</p>",
		Publisher:   "Synthetic & Co.", Published: "2000-01-01", Language: "fr-CA",
		Subjects: []string{"Field work", "Research", "research"}, ISBN: "978-0-441-17271-9",
		SeriesName: "Series remains in the catalog", SeriesIndex: &seriesIndex,
	}
	small := epub.CatalogMetadata{Title: "Short title", Authors: []string{"Writer"}}
	cases := []struct {
		name        string
		input       []byte
		oldTitle    string
		second      uint32
		unknownEXTH []syntheticEXTHRecord
	}{
		{"MOBI6", buildPDB("Old Palm name", "", "", [][]byte{legacy, body, cover, []byte("FLIS"), []byte("FCIS")}), "MOBI old title", 0, unknown},
		{"AZW3", standalone, "Standalone old title", 0, []syntheticEXTHRecord{unknown[1]}},
		{"combo header index", comboCases[1], "Standalone old title", 4, append(slices.Clone(unknown), syntheticEXTHRecord{Type: 121, Data: makeUint32Bytes(4)})},
		{"combo marker index", comboCases[0], "Standalone old title", 4, append(slices.Clone(unknown), syntheticEXTHRecord{Type: 121, Data: makeUint32Bytes(3)})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			original := bytes.Clone(tc.input)
			before, err := mobi.Open(original)
			if err != nil {
				t.Fatal(err)
			}
			diffs, err := mobi.DiffMetadata(original, large)
			if err != nil || len(diffs) != 8 || diffs[0].Field != "title" || diffs[0].Embedded != tc.oldTitle {
				t.Fatalf("unexpected original metadata comparison: %+v, %v", diffs, err)
			}

			input := tc.input
			for i, catalog := range []epub.CatalogMetadata{large, small} {
				out, err := mobi.SetMetadata(input, catalog)
				if err != nil {
					t.Fatal(err)
				}
				if (i == 0 && len(out) <= len(input)) || (i == 1 && len(out) >= len(input)) {
					t.Fatalf("unexpected rewrite size from %d to %d", len(input), len(out))
				}
				if diffs, err := mobi.DiffMetadata(out, catalog); err != nil || len(diffs) != 0 {
					t.Fatalf("diff after write: %+v, error %v", diffs, err)
				}
				meta, err := mobi.ReadMetadata(out)
				if err != nil || meta.Title != catalog.Title || !slices.Equal(meta.Authors, catalog.Authors) ||
					meta.Publisher != catalog.Publisher || meta.Language != catalog.Language ||
					meta.Published != catalog.Published || meta.ISBN != catalog.ISBN {
					t.Fatalf("read metadata: %+v, error %v", meta, err)
				}

				after, err := mobi.Open(out)
				if err != nil {
					t.Fatal(err)
				}
				if !utf8.ValidString(after.PDB.Name) || !strings.HasPrefix(catalog.Title, after.PDB.Name) ||
					len(after.PDB.Name) == 0 || len(after.PDB.Name) > 31 || after.StartRecord != tc.second ||
					after.RecordCount() != before.RecordCount() {
					t.Fatalf("wrong PalmDB name or record layout: %+v, KF8 at %d", after.PDB, after.StartRecord)
				}
				checkHeader := func(header mobi.Headers) {
					t.Helper()
					wantAuthors := make([]string, len(catalog.Authors))
					for i, author := range catalog.Authors {
						wantAuthors[i] = html.EscapeString(author)
					}
					if string(header.Mobi.Title) != catalog.Title || header.EXTH == nil ||
						header.EXTH.Title != html.EscapeString(catalog.Title) ||
						!slices.Equal(header.EXTH.Creators, wantAuthors) || header.Mobi.Language != catalog.Language {
						t.Fatalf("title, author or locale missing in header: %+v", header)
					}
				}
				checkHeader(after.Record0)
				checkHeader(after.Headers)
				first, _ := after.LoadRecord(0)
				for _, field := range tc.unknownEXTH {
					encoded := binary.BigEndian.AppendUint32(nil, field.Type)
					encoded = binary.BigEndian.AppendUint32(encoded, uint32(len(field.Data)+8))
					encoded = append(encoded, field.Data...)
					if !bytes.Contains(first, encoded) {
						t.Errorf("missing preserved EXTH field %d (%x)", field.Type, field.Data)
					}
				}
				for j := uint32(1); j < uint32(before.RecordCount()); j++ {
					if j != tc.second {
						old, _ := before.LoadRecord(j)
						got, _ := after.LoadRecord(j)
						if !bytes.Equal(old, got) {
							t.Fatalf("non-metadata PalmDB record %d changed", j)
						}
					}
				}

				converted, err := mobi.ConvertToEPUB(out, mobi.ConvertOptions{})
				if err != nil {
					t.Fatal(err)
				}
				files := inspectEPUBArchive(t, converted.EPUB, catalog.Title, catalog.Authors[0], cover)
				if !strings.Contains(extractSpineBodyText(t, files), paragraph) {
					t.Fatal("converted EPUB lost its chapter text")
				}
				repeated, err := mobi.SetMetadata(out, catalog)
				if err != nil || !bytes.Equal(out, repeated) {
					t.Fatalf("repeat sync changed file bytes: %v", err)
				}
				input = out
			}
			if !bytes.Equal(tc.input, original) {
				t.Fatal("rewrite modified the input bytes")
			}
		})
	}
}

func TestMetadataSyncWithoutEXTHAndWithWindows1252(t *testing.T) {
	input := buildSyntheticMobi(syntheticMobiOpts{
		PDBName: "Original", Version: 6, Encoding: 1252, ExtraRecords: [][]byte{[]byte("<p>Body</p>")},
	})
	meta, err := mobi.InspectMetadata(input)
	if err != nil || meta.Title != "Original" {
		t.Fatalf("PDB name fallback: %+v, %v", meta, err)
	}
	catalog := epub.CatalogMetadata{Title: "Édité — une œuvre", Authors: []string{"Angèle"}, Language: "fr-CH"}
	out, err := mobi.SetMetadata(input, catalog)
	if err != nil {
		t.Fatal(err)
	}
	if diffs, err := mobi.DiffMetadata(out, catalog); err != nil || len(diffs) != 0 {
		t.Fatalf("diff after Windows-1252 write: %+v, %v", diffs, err)
	}
	got, err := mobi.Open(out)
	if err != nil || got.Headers.Mobi.Encoding != 1252 || !bytes.Contains(got.Headers.Mobi.Title, []byte{0x97}) ||
		got.Headers.Mobi.Language != "fr-CH" || got.Headers.Mobi.EXTHFlag&0x40 == 0 {
		t.Fatalf("wrong encoding, locale or EXTH flag: %+v, %v", got, err)
	}

	catalog.Authors = []string{"作者"}
	original := bytes.Clone(out)
	result, err := mobi.SetMetadata(out, catalog)
	assertMobiErrorCode(t, err, mobi.ErrUnsupportedFormat)
	if result != nil || !bytes.Equal(out, original) {
		t.Fatal("failed encoding should preserve the input")
	}
}

func TestMetadataSyncRejectsProtectedAndMalformedFiles(t *testing.T) {
	legacyProtected := testfixture.BuildMOBI6("Protected", "Writer", "Body", 2, nil)
	kf8Protected := testfixture.BuildAZW3("Protected", "Writer", "Body", nil)
	kf8Start := binary.BigEndian.Uint32(kf8Protected[78:82])
	binary.BigEndian.PutUint16(kf8Protected[kf8Start+12:kf8Start+14], 2)
	header := buildTestHeaderRecord(testHeaderConfig{version: 6, numTextRecords: 1, title: []byte("Original")})
	badTitle := bytes.Clone(header)
	binary.BigEndian.PutUint32(badTitle[84:88], 0xfffffff0)
	badEXTH := bytes.Clone(header)
	binary.BigEndian.PutUint32(badEXTH[128:132], 0x40)
	badEXTH = append(badEXTH[:248], []byte("EXTH\x00\x00\x10\x00\x00\x00\x00\x00")...)
	badCombo := buildTestHeaderRecord(testHeaderConfig{
		version: 6, numTextRecords: 1, exth: []syntheticEXTHRecord{{Type: 121, Data: makeUint32Bytes(2)}},
	})
	protectedSecond := buildTestHeaderRecord(testHeaderConfig{version: 8, encryption: 2, numTextRecords: 1})
	comboPrimary := buildTestHeaderRecord(testHeaderConfig{
		version: 6, numTextRecords: 1, exth: []syntheticEXTHRecord{{Type: 121, Data: makeUint32Bytes(3)}},
	})
	for _, tc := range []struct {
		name  string
		input []byte
		code  mobi.ErrorCode
	}{
		{"MOBI DRM", legacyProtected, mobi.ErrProtectedMobi},
		{"AZW3 DRM", kf8Protected, mobi.ErrProtectedMobi},
		{"KF8 header DRM in combo", buildPDB("Combo", "", "", [][]byte{comboPrimary, []byte("Body"), []byte("BOUNDARY"), protectedSecond, []byte("Body")}), mobi.ErrProtectedMobi},
		{"not a book", []byte("malformed"), mobi.ErrInvalidMobi},
		{"bad title offset", buildPDB("Bad", "", "", [][]byte{badTitle, []byte("Body")}), mobi.ErrInvalidMobi},
		{"missing text", buildPDB("Bad", "", "", [][]byte{header}), mobi.ErrInvalidMobi},
		{"oversized EXTH block", buildPDB("Bad", "", "", [][]byte{badEXTH, []byte("Body")}), mobi.ErrInvalidMobi},
		{"bad KF8 boundary", buildPDB("Bad", "", "", [][]byte{badCombo, []byte("Body"), []byte("BAD")}), mobi.ErrInvalidMobi},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := bytes.Clone(tc.input)
			out, err := mobi.SetMetadata(tc.input, epub.CatalogMetadata{Title: "Updated"})
			assertMobiErrorCode(t, err, tc.code)
			if tc.code == mobi.ErrProtectedMobi && !strings.Contains(err.Error(), mobi.MetadataDRMError) {
				t.Fatalf("missing metadata-specific DRM error: %v", err)
			}
			if out != nil || !bytes.Equal(tc.input, original) {
				t.Fatal("failed rewrite should preserve the input")
			}
			_, err = mobi.InspectMetadata(tc.input)
			assertMobiErrorCode(t, err, tc.code)
		})
	}
}
