package mobi_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lancewilhelm/delb/internal/mobi"
	"golang.org/x/text/encoding/charmap"
)

type syntheticEXTHRecord struct {
	Type uint32
	Data []byte
}

type syntheticMobiOpts struct {
	PDBName       string
	PDBType       string
	PDBCreator    string
	Version       uint32
	Encoding      uint32
	UID           uint32
	Encryption    uint16
	LocaleLang    uint8
	LocaleRegion  uint8
	Title         []byte
	ResourceStart uint32
	EXTH          []syntheticEXTHRecord
	ExtraRecords  [][]byte
}

func makeUint32Bytes(v uint32) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, v)
	return b
}

func buildHeaderRecord(opts syntheticMobiOpts) []byte {
	headerLen := uint32(232)
	if opts.Version >= 8 {
		headerLen = 248
	}
	rec := make([]byte, 16+headerLen)

	// PalmDOC header
	binary.BigEndian.PutUint16(rec[0:2], 1) // uncompressed
	binary.BigEndian.PutUint16(rec[8:10], 1)
	binary.BigEndian.PutUint16(rec[10:12], 4096)
	binary.BigEndian.PutUint16(rec[12:14], opts.Encryption)

	// MOBI header
	copy(rec[16:20], "MOBI")
	binary.BigEndian.PutUint32(rec[20:24], headerLen)
	binary.BigEndian.PutUint32(rec[24:28], 2) // Mobipocket book
	enc := opts.Encoding
	if enc == 0 {
		enc = 65001
	}
	binary.BigEndian.PutUint32(rec[28:32], enc)
	binary.BigEndian.PutUint32(rec[32:36], opts.UID)
	ver := opts.Version
	if ver == 0 {
		ver = 6
	}
	binary.BigEndian.PutUint32(rec[36:40], ver)
	rec[94] = opts.LocaleRegion
	rec[95] = opts.LocaleLang
	binary.BigEndian.PutUint32(rec[108:112], opts.ResourceStart)

	var exthBytes []byte
	if len(opts.EXTH) > 0 {
		binary.BigEndian.PutUint32(rec[128:132], 0x40)
		var body bytes.Buffer
		for _, r := range opts.EXTH {
			_ = binary.Write(&body, binary.BigEndian, r.Type)
			_ = binary.Write(&body, binary.BigEndian, uint32(8+len(r.Data)))
			body.Write(r.Data)
		}
		totalLen := uint32(12 + body.Len())
		exthBytes = make([]byte, totalLen)
		copy(exthBytes[0:4], "EXTH")
		binary.BigEndian.PutUint32(exthBytes[4:8], totalLen)
		binary.BigEndian.PutUint32(exthBytes[8:12], uint32(len(opts.EXTH)))
		copy(exthBytes[12:], body.Bytes())
	}

	full := append(rec, exthBytes...)
	if len(opts.Title) > 0 {
		titleOff := uint32(len(full))
		binary.BigEndian.PutUint32(full[84:88], titleOff)
		binary.BigEndian.PutUint32(full[88:92], uint32(len(opts.Title)))
		full = append(full, opts.Title...)
	}
	return full
}

func buildPDB(name, pdbType, creator string, records [][]byte) []byte {
	hdr := make([]byte, 78)
	copy(hdr[0:32], name)
	if pdbType == "" {
		pdbType = "BOOK"
	}
	if creator == "" {
		creator = "MOBI"
	}
	copy(hdr[60:64], pdbType)
	copy(hdr[64:68], creator)
	binary.BigEndian.PutUint16(hdr[76:78], uint16(len(records)))

	table := make([]byte, len(records)*8)
	dataStart := uint32(78 + len(table) + 2)
	offset := dataStart
	for i, r := range records {
		binary.BigEndian.PutUint32(table[i*8:i*8+4], offset)
		offset += uint32(len(r))
	}

	var out bytes.Buffer
	out.Write(hdr)
	out.Write(table)
	out.Write([]byte{0, 0})
	for _, r := range records {
		out.Write(r)
	}
	return out.Bytes()
}

func buildSyntheticMobi(opts syntheticMobiOpts) []byte {
	rec0 := buildHeaderRecord(opts)
	records := make([][]byte, 0, 1+len(opts.ExtraRecords))
	records = append(records, rec0)
	records = append(records, opts.ExtraRecords...)
	return buildPDB(opts.PDBName, opts.PDBType, opts.PDBCreator, records)
}

func assertMobiErrorCode(t *testing.T, err error, want mobi.ErrorCode) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with code %s, got nil", want)
	}
	var mErr *mobi.Error
	if !errors.As(err, &mErr) {
		t.Fatalf("expected *mobi.Error, got %T (%v)", err, err)
	}
	if mErr.Code != want {
		t.Fatalf("error code = %s, want %s (err=%v)", mErr.Code, want, err)
	}
}

func TestOpenSyntheticMobi6UTF8(t *testing.T) {
	fakePNG := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00, 0x00, 0x00, 0x0d}
	data := buildSyntheticMobi(syntheticMobiOpts{
		PDBName:       "Mobi6_Test",
		Version:       6,
		Encoding:      65001,
		UID:           424242,
		LocaleLang:    9,
		LocaleRegion:  1 << 2, // en-US
		Title:         []byte("Fallback Header Title"),
		ResourceStart: 2,
		EXTH: []syntheticEXTHRecord{
			{Type: 503, Data: []byte("Dune &amp; Messiah")},
			{Type: 100, Data: []byte("Frank Herbert")},
			{Type: 100, Data: []byte("Brian Herbert")},
			{Type: 101, Data: []byte("Chilton &amp; Co.")},
			{Type: 103, Data: []byte("Desert planet &quot;Arrakis&quot;")},
			{Type: 104, Data: []byte("9780441172719")},
			{Type: 105, Data: []byte("Science Fiction")},
			{Type: 105, Data: []byte("science fiction")},
			{Type: 105, Data: []byte("Space Opera")},
			{Type: 106, Data: []byte("1965-08-01")},
			{Type: 113, Data: []byte("B000000001")},
			{Type: 201, Data: makeUint32Bytes(0)},
		},
		ExtraRecords: [][]byte{
			[]byte("<html><body>text</body></html>"),
			fakePNG,
		},
	})

	c, err := mobi.Open(data)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	if c.IsKF8 {
		t.Fatalf("expected MOBI6, got KF8")
	}
	if c.IsEncrypted() {
		t.Fatalf("expected unencrypted")
	}
	if err := c.RequireUnencrypted(); err != nil {
		t.Fatalf("RequireUnencrypted failed: %v", err)
	}

	meta := c.Metadata()
	if meta.Title != "Dune & Messiah" {
		t.Fatalf("Title = %q", meta.Title)
	}
	if meta.Author != "Frank Herbert" {
		t.Fatalf("Author = %q", meta.Author)
	}
	if !slices.Equal(meta.Authors, []string{"Frank Herbert", "Brian Herbert"}) {
		t.Fatalf("Authors = %v", meta.Authors)
	}
	if meta.Publisher != "Chilton & Co." {
		t.Fatalf("Publisher = %q", meta.Publisher)
	}
	if meta.Description != `Desert planet "Arrakis"` {
		t.Fatalf("Description = %q", meta.Description)
	}
	if meta.ISBN != "9780441172719" {
		t.Fatalf("ISBN = %q", meta.ISBN)
	}
	if meta.ASIN != "B000000001" {
		t.Fatalf("ASIN = %q", meta.ASIN)
	}
	if meta.Published != "1965-08-01" {
		t.Fatalf("Published = %q", meta.Published)
	}
	if meta.Language != "en-US" {
		t.Fatalf("Language = %q, want en-US", meta.Language)
	}
	if meta.Subject != "Science Fiction" || !slices.Equal(meta.Subjects, []string{"Science Fiction", "Space Opera"}) {
		t.Fatalf("Subjects = %v (Subject=%q)", meta.Subjects, meta.Subject)
	}

	cover, err := c.Cover()
	if err != nil {
		t.Fatalf("Cover failed: %v", err)
	}
	if cover == nil || cover.MediaType != "image/png" || !bytes.Equal(cover.Data, fakePNG) {
		t.Fatalf("unexpected cover: %+v", cover)
	}
}

func TestOpenSyntheticCP1252AndThumbnailFallback(t *testing.T) {
	cp1252Title, err := charmap.Windows1252.NewEncoder().Bytes([]byte("Les Misérables — Café"))
	if err != nil {
		t.Fatalf("encode cp1252: %v", err)
	}
	cp1252Author, err := charmap.Windows1252.NewEncoder().Bytes([]byte("Victor Hugo"))
	if err != nil {
		t.Fatalf("encode cp1252: %v", err)
	}
	fakeJPEG := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F'}

	data := buildSyntheticMobi(syntheticMobiOpts{
		Version:       6,
		Encoding:      1252,
		LocaleLang:    12,     // fr
		LocaleRegion:  1 << 2, // fr-FR
		Title:         cp1252Title,
		ResourceStart: 2,
		EXTH: []syntheticEXTHRecord{
			{Type: 100, Data: cp1252Author},
			{Type: 202, Data: makeUint32Bytes(0)},
		},
		ExtraRecords: [][]byte{
			[]byte("body"),
			fakeJPEG,
		},
	})

	u, err := mobi.ReadUpload(data, "fallback", true)
	if err != nil {
		t.Fatalf("ReadUpload failed: %v", err)
	}
	if u.Metadata.Title != "Les Misérables — Café" {
		t.Fatalf("Title = %q", u.Metadata.Title)
	}
	if u.Metadata.Author != "Victor Hugo" {
		t.Fatalf("Author = %q", u.Metadata.Author)
	}
	if u.Metadata.Language != "fr-FR" {
		t.Fatalf("Language = %q", u.Metadata.Language)
	}
	if u.Cover == nil || u.Cover.MediaType != "image/jpeg" {
		t.Fatalf("unexpected cover: %+v", u.Cover)
	}
}

func TestOpenComboKF8ResourceStartAndFallback(t *testing.T) {
	fakeWebP := []byte{'R', 'I', 'F', 'F', 0x20, 0x00, 0x00, 0x00, 'W', 'E', 'B', 'P', 'V', 'P', '8', ' '}

	// Record 0: MOBI6 with boundary=3 and resourceStart=2 (shared resource at record 2).
	// Record 3: KF8 header with its own EXTH (no coverOffset, so Cover() falls back to record 0 EXTH).
	rec0 := buildHeaderRecord(syntheticMobiOpts{
		Version:       6,
		Encoding:      65001,
		ResourceStart: 2,
		Title:         []byte("Legacy Title"),
		EXTH: []syntheticEXTHRecord{
			{Type: 121, Data: makeUint32Bytes(3)}, // BOUNDARY = record 3
			{Type: 201, Data: makeUint32Bytes(0)}, // coverOffset = 0 -> record 2
		},
	})
	kf8Rec := buildHeaderRecord(syntheticMobiOpts{
		Version:       8,
		Encoding:      65001,
		ResourceStart: 99, // intentionally different from record 0
		EXTH: []syntheticEXTHRecord{
			{Type: 503, Data: []byte("KF8 Combo Title")},
			{Type: 100, Data: []byte("KF8 Author")},
			{Type: 524, Data: []byte("en")},
		},
	})

	combo := buildPDB("ComboBook", "BOOK", "MOBI", [][]byte{
		rec0,
		[]byte("mobi6 text"),
		fakeWebP,
		kf8Rec,
		[]byte("kf8 text"),
	})

	c, err := mobi.Open(combo)
	if err != nil {
		t.Fatalf("Open combo failed: %v", err)
	}
	if !c.IsKF8 || c.StartRecord != 3 {
		t.Fatalf("expected KF8 at start 3, got isKF8=%v start=%d", c.IsKF8, c.StartRecord)
	}
	if c.ResourceStart != 2 {
		t.Fatalf("ResourceStart = %d, want 2 (from record 0)", c.ResourceStart)
	}
	meta := c.Metadata()
	if meta.Title != "KF8 Combo Title" || meta.Author != "KF8 Author" || meta.Language != "en" {
		t.Fatalf("unexpected combo metadata: %+v", meta)
	}
	cover, err := c.Cover()
	if err != nil {
		t.Fatalf("Cover failed: %v", err)
	}
	if cover == nil || cover.MediaType != "image/webp" || !bytes.Equal(cover.Data, fakeWebP) {
		t.Fatalf("unexpected combo cover: %+v", cover)
	}

	// Now corrupt boundary record so Open falls back to record 0 MOBI6 cleanly.
	fallbackCombo := buildPDB("ComboFallback", "BOOK", "MOBI", [][]byte{
		rec0,
		[]byte("mobi6 text"),
		fakeWebP,
		[]byte("not a kf8 header"),
	})
	fc, err := mobi.Open(fallbackCombo)
	if err != nil {
		t.Fatalf("Open combo fallback failed: %v", err)
	}
	if fc.IsKF8 || fc.StartRecord != 0 {
		t.Fatalf("expected fallback to MOBI6 record 0, got isKF8=%v start=%d", fc.IsKF8, fc.StartRecord)
	}
	if fc.Metadata().Title != "Legacy Title" {
		t.Fatalf("fallback title = %q, want Legacy Title", fc.Metadata().Title)
	}
}

func TestDRMFlagsAndErrors(t *testing.T) {
	drm := buildSyntheticMobi(syntheticMobiOpts{
		Version:    6,
		Encoding:   65001,
		Encryption: 2,
		Title:      []byte("Protected Book"),
	})
	c, err := mobi.Open(drm)
	if err != nil {
		t.Fatalf("Open should allow encrypted books for metadata reading, got: %v", err)
	}
	if !c.IsEncrypted() || c.Encryption != 2 {
		t.Fatalf("expected encrypted=2, got isEncrypted=%v encryption=%d", c.IsEncrypted(), c.Encryption)
	}
	assertMobiErrorCode(t, c.RequireUnencrypted(), mobi.ErrProtectedMobi)
	if c.Metadata().Title != "Protected Book" {
		t.Fatalf("Title = %q", c.Metadata().Title)
	}

	// Legacy PalmDOC TEXtREAd DRM v1 (encryption=1, no MOBI header)
	drmV1Rec0 := make([]byte, 16)
	binary.BigEndian.PutUint16(drmV1Rec0[0:2], 2)
	binary.BigEndian.PutUint16(drmV1Rec0[12:14], 1)
	drmV1 := buildPDB("Protected V1", "TEXt", "REAd", [][]byte{drmV1Rec0})
	c1, err := mobi.Open(drmV1)
	if err != nil {
		t.Fatalf("Open DRM v1 failed: %v", err)
	}
	if !c1.IsEncrypted() || c1.Encryption != 1 {
		t.Fatalf("expected DRM v1 encryption=1, got %v/%d", c1.IsEncrypted(), c1.Encryption)
	}
	assertMobiErrorCode(t, c1.RequireUnencrypted(), mobi.ErrProtectedMobi)
	if c1.Metadata().Title != "Protected V1" {
		t.Fatalf("DRM v1 title = %q", c1.Metadata().Title)
	}
}

func TestCorruptAndUnsupportedInputs(t *testing.T) {
	t.Run("too short", func(t *testing.T) {
		assertMobiErrorCode(t, mobi.Validate([]byte("short")), mobi.ErrInvalidMobi)
	})

	t.Run("TEXtREAd unsupported", func(t *testing.T) {
		rec0 := make([]byte, 16)
		binary.BigEndian.PutUint16(rec0[0:2], 2)
		binary.BigEndian.PutUint16(rec0[12:14], 0)
		pdb := buildPDB("PalmDoc", "TEXt", "REAd", [][]byte{rec0})
		assertMobiErrorCode(t, mobi.Validate(pdb), mobi.ErrUnsupportedFormat)
	})

	t.Run("truncated EXTH header", func(t *testing.T) {
		rec0 := buildHeaderRecord(syntheticMobiOpts{Version: 6, Encoding: 65001})
		binary.BigEndian.PutUint32(rec0[128:132], 0x40) // EXTH flag set, but no EXTH follows
		pdb := buildPDB("BadEXTH", "BOOK", "MOBI", [][]byte{rec0})
		assertMobiErrorCode(t, mobi.Validate(pdb), mobi.ErrInvalidMobi)
	})

	t.Run("wrong magic", func(t *testing.T) {
		pdb := buildPDB("Other", "DATA", "XXXX", [][]byte{[]byte("hello")})
		assertMobiErrorCode(t, mobi.Validate(pdb), mobi.ErrInvalidMobi)
	})

	t.Run("zero records", func(t *testing.T) {
		hdr := make([]byte, 78)
		copy(hdr[60:68], "BOOKMOBI")
		assertMobiErrorCode(t, mobi.Validate(hdr), mobi.ErrInvalidMobi)
	})

	t.Run("non-monotonic record offsets", func(t *testing.T) {
		pdb := buildPDB("BadOffsets", "BOOK", "MOBI", [][]byte{
			buildHeaderRecord(syntheticMobiOpts{Version: 6}),
			[]byte("rec1"),
		})
		// Swap offsets of record 0 and record 1
		off0 := binary.BigEndian.Uint32(pdb[78:82])
		off1 := binary.BigEndian.Uint32(pdb[86:90])
		binary.BigEndian.PutUint32(pdb[78:82], off1)
		binary.BigEndian.PutUint32(pdb[86:90], off0)
		assertMobiErrorCode(t, mobi.Validate(pdb), mobi.ErrInvalidMobi)
	})

	t.Run("out-of-bounds record offset", func(t *testing.T) {
		pdb := buildPDB("OOB", "BOOK", "MOBI", [][]byte{
			buildHeaderRecord(syntheticMobiOpts{Version: 6}),
		})
		binary.BigEndian.PutUint32(pdb[78:82], uint32(len(pdb)+10))
		assertMobiErrorCode(t, mobi.Validate(pdb), mobi.ErrInvalidMobi)
	})

	t.Run("missing MOBI header magic", func(t *testing.T) {
		pdb := buildPDB("NoMobi", "BOOK", "MOBI", [][]byte{make([]byte, 256)})
		assertMobiErrorCode(t, mobi.Validate(pdb), mobi.ErrInvalidMobi)
	})

	t.Run("non-image cover resource returns nil cover", func(t *testing.T) {
		data := buildSyntheticMobi(syntheticMobiOpts{
			Version:       6,
			Encoding:      65001,
			ResourceStart: 2,
			EXTH: []syntheticEXTHRecord{
				{Type: 201, Data: makeUint32Bytes(0)},
			},
			ExtraRecords: [][]byte{
				[]byte("body"),
				[]byte("FLISnotanimage"),
			},
		})
		c, err := mobi.Open(data)
		if err != nil {
			t.Fatalf("Open failed: %v", err)
		}
		cover, err := c.Cover()
		if err != nil {
			t.Fatalf("Cover returned error: %v", err)
		}
		if cover != nil {
			t.Fatalf("expected nil cover for non-image resource, got %+v", cover)
		}
	})
}

func TestRealWorldFixtures(t *testing.T) {
	fixturesDir := filepath.Join("..", "..", "review", "book-conversion", ".cache", "fixtures")
	if info, err := os.Stat(fixturesDir); err != nil || !info.IsDir() {
		t.Skipf("cached fixtures directory not present at %s", fixturesDir)
	}

	cases := []struct {
		file       string
		encrypted  bool
		wantCover  bool
		wantTitle  string
		wantAuthor string
	}{
		{"alice.mobi", false, true, "Alice's Adventures in Wonderland", "Lewis Carroll"},
		{"alice.azw3", false, true, "Alice's Adventures in Wonderland", "Lewis Carroll"},
		{"sample-cp1252.mobi", false, true, "Libmobi test sample", "Bartek Fabiszewski"},
		{"sample-unicode-huffdic.mobi", false, true, "Libmobi", "Bartek Fabiszewski"},
		{"sample-unicode-uncompressed.mobi", false, true, "Libmobi test sample", "Bartek Fabiszewski"},
		{"sample-ncx.mobi", false, false, "libmobi ncx test", ""},
		{"sample-obfuscated-fonts.mobi", false, false, "font", "Unknown"},
		{"sample-multimedia.mobi", false, true, "Libmobi test sample", "Bartek Fabiszewski"},
		{"sample-drm-v1.mobi", true, false, "Libmobi test sample", ""},
		{"sample-drm_pidLTKULBB^5V-v2.mobi", true, true, "Libmobi test sample", "Bartek Fabiszewski"},
	}

	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(fixturesDir, tc.file))
			if err != nil {
				t.Fatalf("read fixture: %v", err)
			}
			c, err := mobi.Open(raw)
			if err != nil {
				t.Fatalf("Open(%s): %v", tc.file, err)
			}
			if c.IsEncrypted() != tc.encrypted {
				t.Fatalf("IsEncrypted() = %v, want %v (encryption=%d)", c.IsEncrypted(), tc.encrypted, c.Encryption)
			}
			if tc.encrypted {
				assertMobiErrorCode(t, c.RequireUnencrypted(), mobi.ErrProtectedMobi)
			} else if err := c.RequireUnencrypted(); err != nil {
				t.Fatalf("RequireUnencrypted(%s): %v", tc.file, err)
			}

			meta := c.Metadata()
			if meta.Title != tc.wantTitle {
				t.Fatalf("%s: Title = %q, want %q", tc.file, meta.Title, tc.wantTitle)
			}
			if meta.Author != tc.wantAuthor {
				t.Fatalf("%s: Author = %q, want %q", tc.file, meta.Author, tc.wantAuthor)
			}
			cover, err := c.Cover()
			if err != nil {
				t.Fatalf("Cover(%s): %v", tc.file, err)
			}
			if (cover != nil) != tc.wantCover {
				t.Fatalf("%s: cover present = %v, want %v", tc.file, cover != nil, tc.wantCover)
			}
			if cover != nil {
				cfg, fmtName, derr := image.DecodeConfig(bytes.NewReader(cover.Data))
				if derr != nil || cfg.Width <= 0 || cfg.Height <= 0 {
					t.Fatalf("%s: invalid cover image (mediaType=%s fmt=%s err=%v)", tc.file, cover.MediaType, fmtName, derr)
				}
			}
		})
	}
}
