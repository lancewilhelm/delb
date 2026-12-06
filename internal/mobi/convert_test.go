package mobi_test

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/beevik/etree"
	"github.com/lancewilhelm/delb/internal/epub"
	"github.com/lancewilhelm/delb/internal/mobi"
	"golang.org/x/net/html"
)

const testCoverPNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aWLsAAAAASUVORK5CYII="

func mustDecodeTestPNG(t *testing.T) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(testCoverPNGBase64)
	if err != nil {
		t.Fatalf("decode test png: %v", err)
	}
	return b
}

func compressPalmDOCSimple(src []byte) []byte {
	// Valid PalmDOC encoding using literal bytes, space+char pairs, and backreference.
	var out bytes.Buffer
	for i := 0; i < len(src); {
		// Check for a match of length >= 3 within distance <= 2047.
		bestLen := 0
		bestDist := 0
		maxDist := min(i, 2047)
		for dist := 1; dist <= maxDist; dist++ {
			maxMatch := min(10, len(src)-i)
			l := 0
			for l < maxMatch && src[i-dist+l] == src[i+l] {
				l++
			}
			if l >= 3 && l > bestLen {
				bestLen = l
				bestDist = dist
			}
		}
		if bestLen >= 3 {
			pair := uint16(0x8000) | uint16(bestDist<<3) | uint16(bestLen-3)
			out.WriteByte(byte(pair >> 8))
			out.WriteByte(byte(pair & 0xff))
			i += bestLen
			continue
		}
		if src[i] == ' ' && i+1 < len(src) && src[i+1] >= 0x40 && src[i+1] <= 0x7f {
			out.WriteByte(src[i+1] ^ 0x80)
			i += 2
			continue
		}
		if src[i] == 0 || (src[i] >= 0x09 && src[i] <= 0x7f) {
			out.WriteByte(src[i])
			i++
			continue
		}
		// High byte or 1..8 literal run of length 1.
		out.WriteByte(1)
		out.WriteByte(src[i])
		i++
	}
	return out.Bytes()
}

func buildTestHeaderRecord(cfg testHeaderConfig) []byte {
	headerLen := uint32(232)
	if cfg.version >= 8 {
		headerLen = 248
	}
	rec := make([]byte, 16+headerLen)

	comp := cfg.compression
	if comp == 0 {
		comp = 1
	}
	binary.BigEndian.PutUint16(rec[0:2], comp)
	binary.BigEndian.PutUint16(rec[8:10], cfg.numTextRecords)
	binary.BigEndian.PutUint16(rec[10:12], 4096)
	binary.BigEndian.PutUint16(rec[12:14], cfg.encryption)

	copy(rec[16:20], "MOBI")
	binary.BigEndian.PutUint32(rec[20:24], headerLen)
	binary.BigEndian.PutUint32(rec[24:28], 2)
	enc := cfg.encoding
	if enc == 0 {
		enc = 65001
	}
	binary.BigEndian.PutUint32(rec[28:32], enc)
	binary.BigEndian.PutUint32(rec[32:36], cfg.uid)
	ver := cfg.version
	if ver == 0 {
		ver = 6
	}
	binary.BigEndian.PutUint32(rec[36:40], ver)
	rec[94] = cfg.localeRegion
	rec[95] = cfg.localeLang

	resStart := cfg.resourceStart
	if resStart == 0 {
		resStart = 0xffffffff
	}
	binary.BigEndian.PutUint32(rec[108:112], resStart)

	huff := cfg.huffCDIC
	if huff == 0 {
		huff = 0xffffffff
	}
	binary.BigEndian.PutUint32(rec[112:116], huff)
	binary.BigEndian.PutUint32(rec[116:120], cfg.numHuffCDIC)
	binary.BigEndian.PutUint32(rec[240:244], cfg.trailingFlags)

	indx := cfg.indx
	if indx == 0 {
		indx = 0xffffffff
	}
	binary.BigEndian.PutUint32(rec[244:248], indx)

	if ver >= 8 {
		fdst := cfg.fdst
		if fdst == 0 {
			fdst = 0xffffffff
		}
		binary.BigEndian.PutUint32(rec[192:196], fdst)
		binary.BigEndian.PutUint32(rec[196:200], cfg.numFDST)

		frag := cfg.frag
		if frag == 0 {
			frag = 0xffffffff
		}
		binary.BigEndian.PutUint32(rec[248:252], frag)

		skel := cfg.skel
		if skel == 0 {
			skel = 0xffffffff
		}
		binary.BigEndian.PutUint32(rec[252:256], skel)

		guide := cfg.guide
		if guide == 0 {
			guide = 0xffffffff
		}
		binary.BigEndian.PutUint32(rec[260:264], guide)
	}

	var exthBytes []byte
	if len(cfg.exth) > 0 {
		binary.BigEndian.PutUint32(rec[128:132], 0x40)
		var body bytes.Buffer
		for _, r := range cfg.exth {
			_ = binary.Write(&body, binary.BigEndian, r.Type)
			_ = binary.Write(&body, binary.BigEndian, uint32(8+len(r.Data)))
			body.Write(r.Data)
		}
		totalLen := uint32(12 + body.Len())
		exthBytes = make([]byte, totalLen)
		copy(exthBytes[0:4], "EXTH")
		binary.BigEndian.PutUint32(exthBytes[4:8], totalLen)
		binary.BigEndian.PutUint32(exthBytes[8:12], uint32(len(cfg.exth)))
		copy(exthBytes[12:], body.Bytes())
	}

	full := append(rec, exthBytes...)
	if len(cfg.title) > 0 {
		titleOff := uint32(len(full))
		binary.BigEndian.PutUint32(full[84:88], titleOff)
		binary.BigEndian.PutUint32(full[88:92], uint32(len(cfg.title)))
		full = append(full, cfg.title...)
	}
	return full
}

type testHeaderConfig struct {
	version        uint32
	compression    uint16
	numTextRecords uint16
	encryption     uint16
	encoding       uint32
	uid            uint32
	localeLang     uint8
	localeRegion   uint8
	resourceStart  uint32
	huffCDIC       uint32
	numHuffCDIC    uint32
	trailingFlags  uint32
	indx           uint32
	fdst           uint32
	numFDST        uint32
	frag           uint32
	skel           uint32
	guide          uint32
	title          []byte
	exth           []syntheticEXTHRecord
}

func encodeVarLen(v uint32) []byte {
	var tmp [4]byte
	n := 0
	for {
		tmp[n] = byte(v & 0x7f)
		n++
		v >>= 7
		if v == 0 || n == 4 {
			break
		}
	}
	out := make([]byte, n)
	for i := range n {
		out[i] = tmp[n-1-i]
	}
	out[n-1] |= 0x80
	return out
}

func buildINDXRecords(tagDefs [][4]byte, entries []struct {
	name string
	ctrl []byte
	vals []uint32
}, cncxStrings []string) ([][]byte, []uint32) {
	// Build CNCX record if strings provided.
	var cncxRec []byte
	cncxOffsets := make([]uint32, len(cncxStrings))
	for i, s := range cncxStrings {
		cncxOffsets[i] = uint32(len(cncxRec))
		cncxRec = append(cncxRec, encodeVarLen(uint32(len(s)))...)
		cncxRec = append(cncxRec, []byte(s)...)
	}

	// Build sub-INDX record (data record).
	subHeaderLen := uint32(56)
	var dataBuf bytes.Buffer
	dataBuf.Write(make([]byte, subHeaderLen))
	entryOffsets := make([]uint16, len(entries))
	for i, e := range entries {
		entryOffsets[i] = uint16(dataBuf.Len())
		dataBuf.WriteByte(byte(len(e.name)))
		dataBuf.WriteString(e.name)
		dataBuf.Write(e.ctrl)
		for _, v := range e.vals {
			dataBuf.Write(encodeVarLen(v))
		}
	}
	idxtOff := uint32(dataBuf.Len())
	dataBuf.WriteString("IDXT")
	for _, off := range entryOffsets {
		_ = binary.Write(&dataBuf, binary.BigEndian, off)
	}
	subBytes := dataBuf.Bytes()
	copy(subBytes[0:4], "INDX")
	binary.BigEndian.PutUint32(subBytes[4:8], subHeaderLen)
	binary.BigEndian.PutUint32(subBytes[20:24], idxtOff)
	binary.BigEndian.PutUint32(subBytes[24:28], uint32(len(entries)))
	binary.BigEndian.PutUint32(subBytes[28:32], 65001)

	// Build master INDX + TAGX record.
	masterHeaderLen := uint32(56)
	tagxLen := uint32(12 + len(tagDefs)*4)
	master := make([]byte, masterHeaderLen+tagxLen)
	copy(master[0:4], "INDX")
	binary.BigEndian.PutUint32(master[4:8], masterHeaderLen)
	binary.BigEndian.PutUint32(master[24:28], 1) // 1 sub-record
	binary.BigEndian.PutUint32(master[28:32], 65001)
	if len(cncxStrings) > 0 {
		binary.BigEndian.PutUint32(master[52:56], 1) // 1 CNCX record
	}
	copy(master[masterHeaderLen:masterHeaderLen+4], "TAGX")
	binary.BigEndian.PutUint32(master[masterHeaderLen+4:masterHeaderLen+8], tagxLen)
	numCtrl := uint32(1)
	for _, td := range tagDefs {
		if (td[3] & 1) != 0 {
			numCtrl++
		}
	}
	binary.BigEndian.PutUint32(master[masterHeaderLen+8:masterHeaderLen+12], numCtrl)
	for i, td := range tagDefs {
		copy(master[masterHeaderLen+12+uint32(i*4):], td[:])
	}

	recs := [][]byte{master, subBytes}
	if len(cncxStrings) > 0 {
		recs = append(recs, cncxRec)
	}
	return recs, cncxOffsets
}

func TestConvertSyntheticMOBI6PalmDOC(t *testing.T) {
	pngBytes := mustDecodeTestPNG(t)

	// Build a MOBI6 document with <guide>, TOC with indentation, filepos anchors,
	// pagebreak, legacy markup (<tt>, <font>, align, <p height width>, border, invalid value, img without alt, <a name>).
	sec0 := `<html><head><meta charset="windows-1252"/><guide><reference type="toc" title="Contents" filepos="PLACEHOLDER_TOC"/></guide><script>alert(1)</script><link rel="coverpage" href="cover.jpg"/></head><body><h1 align="center">Opening</h1><p height="10" width="20" value="bad">Hello <tt>mono</tt> and <font color="red" face="serif" size="+1">styled</font> <img recindex="1"/>.</p><ol><li value="2">Item</li></ol><ul><li value="9">Bad</li></ul><table border="2"><tr><td valign="top" bgcolor="#eee">Cell</td></tr></table><a name="named-spot">Spot</a></body></html>`
	sec1Prefix := `<mbp:pagebreak/><html><body><h2>Table of Contents</h2><p><a filepos="PLACEHOLDER_CH1">Chapter 1</a></p><blockquote><a filepos="PLACEHOLDER_SEC1">Section 1.1</a></blockquote></body></html>`
	sec2 := `<mbp:pagebreak/><html><body><h1>Chapter 1</h1><p>First chapter body.</p><h2>Section 1.1</h2><p>Nested section body.</p></body></html>`

	// Compute exact byte offsets using fixed 10-digit filepos strings.
	full := sec0 + sec1Prefix + sec2
	tocPos := strings.Index(full, `<mbp:pagebreak/><html><body><h2>Table`)
	ch1Pos := strings.Index(full, `<h1>Chapter 1</h1>`)
	s11Pos := strings.Index(full, `<h2>Section 1.1</h2>`)
	// Replace placeholders with equal-length 10-digit numbers first, then recompute exact offsets.
	sec0 = strings.ReplaceAll(sec0, "PLACEHOLDER_TOC", "0000000000")
	sec1Prefix = strings.ReplaceAll(sec1Prefix, "PLACEHOLDER_CH1", "0000000000")
	sec1Prefix = strings.ReplaceAll(sec1Prefix, "PLACEHOLDER_SEC1", "0000000000")
	full = sec0 + sec1Prefix + sec2
	tocPos = strings.Index(full, `<h2>Table of Contents</h2>`)
	ch1Pos = strings.Index(full, `<h1>Chapter 1</h1>`)
	s11Pos = strings.Index(full, `<h2>Section 1.1</h2>`)
	full = strings.Replace(full, `filepos="0000000000"`, fmt.Sprintf(`filepos="%010d"`, tocPos), 1)
	full = strings.Replace(full, `filepos="0000000000"`, fmt.Sprintf(`filepos="%010d"`, ch1Pos), 1)
	full = strings.Replace(full, `filepos="0000000000"`, fmt.Sprintf(`filepos="%010d"`, s11Pos), 1)

	compressed := compressPalmDOCSimple([]byte(full))
	// Append multibyte trailing byte (0x00 -> strip 1 byte) to verify stripTrailingEntries.
	compressedWithTrailing := append(compressed, 0x00)

	rec0 := buildTestHeaderRecord(testHeaderConfig{
		version:        6,
		compression:    2,
		numTextRecords: 1,
		encoding:       65001,
		uid:            1001,
		localeLang:     9,
		resourceStart:  2,
		trailingFlags:  1, // multibyte flag
		title:          []byte("Source Title"),
		exth: []syntheticEXTHRecord{
			{Type: 100, Data: []byte("Source Author")},
		},
	})

	input := buildPDB("SyntheticM6", "BOOK", "MOBI", [][]byte{rec0, compressedWithTrailing, pngBytes})
	modTime := time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC)

	res, err := mobi.ConvertToEPUB(input, mobi.ConvertOptions{
		Metadata: mobi.ConvertMetadata{
			Title:    "Override Title",
			Authors:  []string{"Override Author"},
			Language: "en",
			Cover:    pngBytes,
		},
		Modified: modTime,
	})
	if err != nil {
		t.Fatalf("ConvertToEPUB failed: %v", err)
	}
	if res.IsKF8 || res.Version != 6 || res.Compression != 2 {
		t.Fatalf("unexpected result metadata: %+v", res)
	}
	if res.Sections != 3 {
		t.Fatalf("Sections = %d, want 3", res.Sections)
	}
	if res.TOCEntries != 2 {
		t.Fatalf("TOCEntries = %d, want 2", res.TOCEntries)
	}
	if res.AssetCount != 1 {
		t.Fatalf("AssetCount = %d, want 1", res.AssetCount)
	}

	// Structural checks and round-trip through epub.ReadUpload.
	files := inspectEPUBArchive(t, res.EPUB, "Override Title", "Override Author", pngBytes)

	sec0Out := string(files["OEBPS/section-0000.xhtml"])
	for _, forbidden := range []string{"<guide", "<script", "coverpage", "recindex=", "filepos=", "<tt>", "<font", `align=`, `valign=`, `bgcolor=`, `border=`, `value="bad"`, `value="9"`, `name="named-spot"`} {
		if strings.Contains(sec0Out, forbidden) {
			t.Errorf("section-0000.xhtml still contains forbidden markup %q:\n%s", forbidden, sec0Out)
		}
	}
	for _, required := range []string{`charset="utf-8"`, `font-family: monospace`, `font-size: medium`, `margin-top: 10px`, `text-indent: 20px`, `border: 2px solid`, `alt=""`, `id="named-spot"`, `value="2"`, `src="asset-0000.png"`} {
		if !strings.Contains(sec0Out, required) {
			t.Errorf("section-0000.xhtml missing expected normalized markup %q:\n%s", required, sec0Out)
		}
	}

	// Verify nested TOC hierarchy in nav.xhtml (Section 1.1 nested under Chapter 1).
	navOut := string(files["OEBPS/nav.xhtml"])
	if !strings.Contains(navOut, "Chapter 1</a><ol><li><a") {
		t.Errorf("expected nested subitems in nav.xhtml, got:\n%s", navOut)
	}

	// Round-trip through internal/epub.ReadUpload.
	uploaded, err := epub.ReadUpload(res.EPUB, "fallback", true)
	if err != nil {
		t.Fatalf("epub.ReadUpload failed: %v", err)
	}
	if uploaded.Metadata.Title != "Override Title" || uploaded.Metadata.Author != "Override Author" {
		t.Fatalf("round-trip metadata mismatch: %+v", uploaded.Metadata)
	}
	if uploaded.Cover == nil || !bytes.Equal(uploaded.Cover.Data, pngBytes) {
		t.Fatalf("round-trip cover mismatch")
	}
}

func TestConvertSyntheticHuffCDIC(t *testing.T) {
	// Build a minimal valid HUFF + CDIC pair where:
	// 8-bit code 0x00 -> dict[0] ("<html><body>") [already decompressed]
	// 8-bit code 0x01 -> dict[1] (encoded byte 0x02 + 0x03 -> recursive!) [compressed]
	// 8-bit code 0x02 -> dict[2] ("<p>Hello ") [already decompressed]
	// 8-bit code 0x03 -> dict[3] ("HUFF</p></body></html>") [already decompressed]
	// With table1[b] having found=1, codeLen=8, value=code+b so (value - b) = code.
	// Wait: `code = value - (bits >>> (32 - 8))` = `value - b`.
	// So if we want byte `b` to map to `dict[b]`, set `value = 2*b`!
	huff := make([]byte, 16+256*4+32*8)
	copy(huff[0:4], "HUFF")
	offset1 := uint32(16)
	offset2 := uint32(16 + 256*4)
	binary.BigEndian.PutUint32(huff[8:12], offset1)
	binary.BigEndian.PutUint32(huff[12:16], offset2)
	for b := range 256 {
		val := uint32(b * 2)
		entry := (val << 8) | 0x80 | 8 // found=true, codeLen=8
		binary.BigEndian.PutUint32(huff[int(offset1)+b*4:], entry)
	}

	dictEntries := []struct {
		data         []byte
		decompressed bool
	}{
		{data: []byte("<html><body>"), decompressed: true},
		{data: []byte{0x02, 0x03}, decompressed: false}, // recursive!
		{data: []byte("<p>Hello "), decompressed: true},
		{data: []byte("HUFF</p></body></html>"), decompressed: true},
	}

	var cdicBody bytes.Buffer
	// Offset table: 4 uint16s = 8 bytes
	offsets := make([]uint16, len(dictEntries))
	dataOff := uint16(len(dictEntries) * 2)
	for i, d := range dictEntries {
		offsets[i] = dataOff
		dataOff += uint16(2 + len(d.data))
	}
	for _, off := range offsets {
		_ = binary.Write(&cdicBody, binary.BigEndian, off)
	}
	for _, d := range dictEntries {
		x := uint16(len(d.data))
		if d.decompressed {
			x |= 0x8000
		}
		_ = binary.Write(&cdicBody, binary.BigEndian, x)
		cdicBody.Write(d.data)
	}
	cdic := make([]byte, 16+cdicBody.Len())
	copy(cdic[0:4], "CDIC")
	binary.BigEndian.PutUint32(cdic[4:8], 16)
	binary.BigEndian.PutUint32(cdic[8:12], uint32(len(dictEntries)))
	binary.BigEndian.PutUint32(cdic[12:16], 4)
	copy(cdic[16:], cdicBody.Bytes())

	// Compressed text record: codes [0x00, 0x01] -> "<html><body><p>Hello HUFF</p></body></html>"
	textRec := []byte{0x00, 0x01}

	rec0 := buildTestHeaderRecord(testHeaderConfig{
		version:        6,
		compression:    17480,
		numTextRecords: 1,
		encoding:       65001,
		huffCDIC:       2,
		numHuffCDIC:    2,
		title:          []byte("Huff Book"),
	})

	input := buildPDB("HuffTest", "BOOK", "MOBI", [][]byte{rec0, textRec, huff, cdic})
	res, err := mobi.ConvertToEPUB(input, mobi.ConvertOptions{
		Modified: time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("ConvertToEPUB HUFF/CDIC failed: %v", err)
	}
	if res.Compression != 17480 {
		t.Fatalf("Compression = %d, want 17480", res.Compression)
	}
	files, err := epub.ReadArchive(res.EPUB, nil)
	if err != nil {
		t.Fatalf("ReadArchive failed: %v", err)
	}
	sec := string(files["OEBPS/section-0000.xhtml"])
	if !strings.Contains(sec, "Hello HUFF") {
		t.Fatalf("expected decompressed HUFF text, got:\n%s", sec)
	}
}

func TestConvertSyntheticKF8OffsetZeroFallbackAndFont(t *testing.T) {
	pngBytes := mustDecodeTestPNG(t)

	// Build a minimal XOR+zlib obfuscated FONT record containing an OTF signature ("OTTO...").
	rawFont := append([]byte("OTTO"), bytes.Repeat([]byte{0x42}, 64)...)
	var zbuf bytes.Buffer
	zw := zlib.NewWriter(&zbuf)
	_, _ = zw.Write(rawFont)
	_ = zw.Close()
	obf := append([]byte(nil), zbuf.Bytes()...)
	xorKey := []byte("0123456789abcdef") // 16-byte key
	for i := range obf {
		obf[i] ^= xorKey[i%len(xorKey)]
	}
	fontRec := make([]byte, 24+len(xorKey)+len(obf))
	copy(fontRec[0:4], "FONT")
	binary.BigEndian.PutUint32(fontRec[4:8], uint32(len(rawFont)))
	binary.BigEndian.PutUint32(fontRec[8:12], 3) // flags: zlib (1) | XOR (2)
	binary.BigEndian.PutUint32(fontRec[12:16], uint32(24+len(xorKey)))
	binary.BigEndian.PutUint32(fontRec[16:20], uint32(len(xorKey)))
	binary.BigEndian.PutUint32(fontRec[20:24], 24)
	copy(fontRec[24:24+len(xorKey)], xorKey)
	copy(fontRec[24+len(xorKey):], obf)

	// Skeleton + Fragment where the fragment starts WITHOUT an id/name/aid attribute,
	// so NCX link kindle:pos:fid:0000:off:0000000000 MUST use the offset-0 insertion-target fallback!
	// Also references a FDST CSS flow that references the obfuscated font, plus an SVG wrapper with <image>.
	skelHTML := `<html xmlns="http://www.w3.org/1999/xhtml"><head><link rel="stylesheet" type="text/css" href="kindle:flow:0001?mime=text/css"/></head><body aid="B0"></body></html>`
	insertOff := strings.Index(skelHTML, `</body>`)
	// Fragment has NO id/name/aid at offset 0 — only plain <p> and an SVG wrapper <img src="kindle:embed:0003?mime=image/svg+xml"/>
	fragHTML := `<p>KF8 body text</p><img src="kindle:embed:0003?mime=image/svg+xml"/>`
	cssFlow := `@font-face { font-family: TestFont; src: url("kindle:embed:0001?mime=application/vnd.ms-opentype"); }`
	svgWrapper := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 1 1"><image width="1" height="1" xlink:href="kindle:embed:0002?mime=image/png"/></svg>`

	var textStream bytes.Buffer
	textStream.WriteString(skelHTML)
	textStream.WriteString(fragHTML)
	flow0End := uint32(textStream.Len())
	flow1Start := flow0End
	textStream.WriteString(cssFlow)
	flow1End := uint32(textStream.Len())

	// FDST record: 2 flows ([0, flow0End], [flow1Start, flow1End])
	fdstRec := make([]byte, 12+2*8)
	copy(fdstRec[0:4], "FDST")
	binary.BigEndian.PutUint32(fdstRec[8:12], 2)
	binary.BigEndian.PutUint32(fdstRec[12:16], 0)
	binary.BigEndian.PutUint32(fdstRec[16:20], flow0End)
	binary.BigEndian.PutUint32(fdstRec[20:24], flow1Start)
	binary.BigEndian.PutUint32(fdstRec[24:28], flow1End)

	// SKEL INDX: tag 1 (numFrag), tag 6 (offset, length)
	skelRecs, _ := buildINDXRecords(
		[][4]byte{
			{1, 1, 0x01, 0},
			{6, 2, 0x02, 0},
		},
		[]struct {
			name string
			ctrl []byte
			vals []uint32
		}{
			{
				name: "SKEL0000000000",
				ctrl: []byte{0x03},
				vals: []uint32{1, 0, uint32(len(skelHTML))},
			},
		},
		nil,
	)

	// FRAG INDX: tag 2 (selector cncx), tag 4 (fid), tag 6 (offset, length)
	fragRecs, _ := buildINDXRecords(
		[][4]byte{
			{2, 1, 0x01, 0},
			{4, 1, 0x02, 0},
			{6, 2, 0x04, 0},
		},
		[]struct {
			name string
			ctrl []byte
			vals []uint32
		}{
			{
				name: fmt.Sprintf("%010d", insertOff),
				ctrl: []byte{0x07},
				vals: []uint32{0, 0, 0, uint32(len(fragHTML))},
			},
		},
		[]string{`//*[@aid='B0']`},
	)

	// NCX INDX: tag 3 (label cncx), tag 4 (headingLevel), tag 6 (pos: fid, off)
	ncxRecs, _ := buildINDXRecords(
		[][4]byte{
			{3, 1, 0x01, 0},
			{4, 1, 0x02, 0},
			{6, 2, 0x04, 0},
		},
		[]struct {
			name string
			ctrl []byte
			vals []uint32
		}{
			{
				name: "0000",
				ctrl: []byte{0x07},
				vals: []uint32{0, 0, 0, 0}, // label=cncx[0], headingLevel=0, pos=[fid=0, off=0]
			},
		},
		[]string{"Start Chapter"},
	)

	// Assemble record indices:
	// 0: header
	// 1: text
	// 2: FDST
	// 3..4: SKEL (2 recs)
	// 5..7: FRAG (3 recs)
	// 8..10: NCX (3 recs)
	// 11: resource 0 (FONT, embed:0001)
	// 12: resource 1 (PNG, embed:0002)
	// 13: resource 2 (SVG, embed:0003)
	rec0 := buildTestHeaderRecord(testHeaderConfig{
		version:        8,
		compression:    1,
		numTextRecords: 1,
		encoding:       65001,
		uid:            2002,
		localeLang:     9,
		resourceStart:  11,
		fdst:           2,
		numFDST:        2,
		skel:           3,
		frag:           5,
		indx:           8,
		title:          []byte("KF8 Synthetic"),
		exth: []syntheticEXTHRecord{
			{Type: 100, Data: []byte("KF8 Author")},
		},
	})

	records := [][]byte{rec0, textStream.Bytes(), fdstRec}
	records = append(records, skelRecs...)
	records = append(records, fragRecs...)
	records = append(records, ncxRecs...)
	records = append(records, fontRec, pngBytes, []byte(svgWrapper))

	input := buildPDB("KF8Synth", "BOOK", "MOBI", records)
	res, err := mobi.ConvertToEPUB(input, mobi.ConvertOptions{
		Modified: time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("ConvertToEPUB KF8 failed: %v", err)
	}
	if !res.IsKF8 || res.Version != 8 {
		t.Fatalf("expected KF8 v8, got %+v", res)
	}
	if res.Sections != 1 || res.TOCEntries != 1 {
		t.Fatalf("Sections=%d TOCEntries=%d, want 1/1", res.Sections, res.TOCEntries)
	}

	files := inspectEPUBArchive(t, res.EPUB, "KF8 Synthetic", "KF8 Author", nil)
	sec := string(files["OEBPS/section-0000.xhtml"])
	if !strings.Contains(sec, "KF8 body text") {
		t.Errorf("missing KF8 body text:\n%s", sec)
	}
	if !strings.Contains(sec, `<svg xmlns="http://www.w3.org/2000/svg"`) || !strings.Contains(sec, `xlink:href="asset-`) {
		t.Errorf("expected inlined SVG wrapper with resolved xlink:href:\n%s", sec)
	}
	if !strings.Contains(string(files["OEBPS/package.opf"]), `properties="svg"`) {
		t.Errorf("expected properties=\"svg\" in OPF manifest:\n%s", string(files["OEBPS/package.opf"]))
	}
	// Check that obfuscated font was decoded to raw OTF bytes.
	foundOTF := false
	for name, data := range files {
		if strings.HasSuffix(name, ".otf") {
			foundOTF = true
			if !bytes.Equal(data, rawFont) {
				t.Fatalf("decoded OTF font bytes mismatch")
			}
		}
	}
	if !foundOTF {
		t.Fatalf("expected .otf font asset in archive")
	}
}

func TestConvertRejectsDRM(t *testing.T) {
	for _, enc := range []uint16{1, 2} {
		rec0 := buildTestHeaderRecord(testHeaderConfig{
			version:        6,
			compression:    1,
			numTextRecords: 1,
			encryption:     enc,
			title:          []byte("Protected Book"),
		})
		input := buildPDB("DRMTest", "BOOK", "MOBI", [][]byte{rec0, []byte("<html><body>secret</body></html>")})
		_, err := mobi.ConvertToEPUB(input, mobi.ConvertOptions{})
		assertMobiErrorCode(t, err, mobi.ErrProtectedMobi)
	}
}

func TestConvertEdgeCasesAndBounds(t *testing.T) {
	t.Run("corrupt PalmDOC backreference returns ErrInvalidMobi", func(t *testing.T) {
		rec0 := buildTestHeaderRecord(testHeaderConfig{
			version:        6,
			compression:    2,
			numTextRecords: 1,
			title:          []byte("Bad LZ77"),
		})
		// Backreference with distance 10 on empty output.
		badText := []byte{0x80, 0x50}
		input := buildPDB("BadLZ77", "BOOK", "MOBI", [][]byte{rec0, badText})
		_, err := mobi.ConvertToEPUB(input, mobi.ConvertOptions{})
		assertMobiErrorCode(t, err, mobi.ErrInvalidMobi)
	})

	t.Run("cyclic HUFF/CDIC dictionary returns ErrInvalidMobi", func(t *testing.T) {
		huff := make([]byte, 16+256*4+32*8)
		copy(huff[0:4], "HUFF")
		binary.BigEndian.PutUint32(huff[8:12], 16)
		binary.BigEndian.PutUint32(huff[12:16], 16+256*4)
		for b := range 256 {
			val := uint32(b * 2)
			binary.BigEndian.PutUint32(huff[16+b*4:], (val<<8)|0x80|8)
		}
		// dict[0] is compressed and points back to code 0x00 -> infinite recursion.
		var cdicBody bytes.Buffer
		_ = binary.Write(&cdicBody, binary.BigEndian, uint16(2))
		_ = binary.Write(&cdicBody, binary.BigEndian, uint16(1)) // len=1, decompressed=false
		cdicBody.WriteByte(0x00)
		cdic := make([]byte, 16+cdicBody.Len())
		copy(cdic[0:4], "CDIC")
		binary.BigEndian.PutUint32(cdic[4:8], 16)
		binary.BigEndian.PutUint32(cdic[8:12], 1)
		binary.BigEndian.PutUint32(cdic[12:16], 4)
		copy(cdic[16:], cdicBody.Bytes())

		rec0 := buildTestHeaderRecord(testHeaderConfig{
			version:        6,
			compression:    17480,
			numTextRecords: 1,
			huffCDIC:       2,
			numHuffCDIC:    2,
		})
		input := buildPDB("CyclicHuff", "BOOK", "MOBI", [][]byte{rec0, {0x00}, huff, cdic})
		_, err := mobi.ConvertToEPUB(input, mobi.ConvertOptions{})
		assertMobiErrorCode(t, err, mobi.ErrInvalidMobi)
	})

	t.Run("truncated trailing entries never panic", func(t *testing.T) {
		rec0 := buildTestHeaderRecord(testHeaderConfig{
			version:        6,
			compression:    1,
			numTextRecords: 1,
			trailingFlags:  0x07, // multibyte + 2 trailing entries
			title:          []byte("Short Trailing"),
		})
		// Record shorter than declared trailing entry size.
		input := buildPDB("ShortTrail", "BOOK", "MOBI", [][]byte{rec0, {0xff, 0xff}})
		res, err := mobi.ConvertToEPUB(input, mobi.ConvertOptions{
			Modified: time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC),
		})
		if err != nil {
			t.Fatalf("unexpected error on truncated trailing entries: %v", err)
		}
		if res.Sections != 1 {
			t.Fatalf("Sections = %d, want 1", res.Sections)
		}
	})

	t.Run("duplicate IDs and colliding a[name] are deduplicated", func(t *testing.T) {
		body := `<html><body><p id="dup">First</p><p id="dup">Second</p><a name="dup">Named</a><a name="fresh">Fresh</a></body></html>`
		rec0 := buildTestHeaderRecord(testHeaderConfig{
			version:        6,
			compression:    1,
			numTextRecords: 1,
			title:          []byte("Dup IDs"),
		})
		input := buildPDB("DupIDs", "BOOK", "MOBI", [][]byte{rec0, []byte(body)})
		res, err := mobi.ConvertToEPUB(input, mobi.ConvertOptions{
			Modified: time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC),
		})
		if err != nil {
			t.Fatalf("ConvertToEPUB failed: %v", err)
		}
		files := inspectEPUBArchive(t, res.EPUB, "Dup IDs", "", nil)
		sec := string(files["OEBPS/section-0000.xhtml"])
		if strings.Count(sec, `id="dup"`) != 1 {
			t.Errorf("expected exactly one id=\"dup\", got:\n%s", sec)
		}
		if !strings.Contains(sec, `id="fresh"`) {
			t.Errorf("expected id=\"fresh\" from a[name], got:\n%s", sec)
		}
	})

	t.Run("MOBI6 mediarecindex strips VIDE header and attaches poster", func(t *testing.T) {
		pngBytes := mustDecodeTestPNG(t)
		mp4Payload := append([]byte{0, 0, 0, 0x18}, []byte("ftypmp4200000000")...)
		videRec := append([]byte("VIDE\x00\x00\x00\x0c\x00\x00\x00\x00"), mp4Payload...)

		body := `<html><body><video mediarecindex="1" recindex="2"></video></body></html>`
		rec0 := buildTestHeaderRecord(testHeaderConfig{
			version:        6,
			compression:    1,
			numTextRecords: 1,
			resourceStart:  2,
			title:          []byte("Media M6"),
		})
		input := buildPDB("MediaM6", "BOOK", "MOBI", [][]byte{rec0, []byte(body), videRec, pngBytes})
		res, err := mobi.ConvertToEPUB(input, mobi.ConvertOptions{
			Modified: time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC),
		})
		if err != nil {
			t.Fatalf("ConvertToEPUB failed: %v", err)
		}
		files := inspectEPUBArchive(t, res.EPUB, "Media M6", "", nil)
		if !bytes.Equal(files["OEBPS/asset-0000.mp4"], mp4Payload) {
			t.Fatalf("VIDE 12-byte header was not stripped cleanly")
		}
		sec := string(files["OEBPS/section-0000.xhtml"])
		if !strings.Contains(sec, `src="asset-0000.mp4"`) || !strings.Contains(sec, `poster="asset-0001.png"`) {
			t.Errorf("expected src and poster attributes on video, got:\n%s", sec)
		}
	})
}

func TestConvertRealWorldFixtures(t *testing.T) {
	fixturesDir := filepath.Join("..", "..", "review", "book-conversion", ".cache", "fixtures")
	if _, err := os.Stat(fixturesDir); errors.Is(err, os.ErrNotExist) {
		t.Skip("real-world conversion fixtures not cached locally")
	}

	coverBytes := mustDecodeTestPNG(t)
	opts := mobi.ConvertOptions{
		Metadata: mobi.ConvertMetadata{
			Title:    "Delb conversion feasibility",
			Authors:  []string{"Delb metadata author"},
			Language: "en",
			Cover:    coverBytes,
		},
		Modified: time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC),
	}

	// Extract 768 reference paragraphs from alice-reference.epub.
	aliceRefPath := filepath.Join(fixturesDir, "alice-reference.epub")
	aliceRefBytes, err := os.ReadFile(aliceRefPath)
	if err != nil {
		t.Fatalf("read alice-reference.epub: %v", err)
	}
	refParagraphs := extractAliceReferenceParagraphs(t, aliceRefBytes)
	if len(refParagraphs) != 768 {
		t.Fatalf("alice-reference.epub paragraphs = %d, want 768", len(refParagraphs))
	}

	// Locate EPUBCheck 5.4.0 and Java if available.
	epubCheckJar := filepath.Join("..", "..", "review", "book-conversion", ".cache", "epubcheck-5.4.0", "epubcheck.jar")
	javaBin := findJavaBinary()
	runEPUBCheck := false
	if _, err := os.Stat(epubCheckJar); err == nil && javaBin != "" {
		runEPUBCheck = true
	}

	positiveFixtures := []struct {
		name            string
		wantVersion     uint32
		wantCompression uint16
	}{
		{"alice.mobi", 6, 2},
		{"alice.azw3", 8, 2},
		{"sample-cp1252.mobi", 6, 2},
		{"sample-unicode-huffdic.mobi", 8, 17480},
		{"sample-unicode-uncompressed.mobi", 8, 1},
		{"sample-ncx.mobi", 8, 2},
		{"sample-obfuscated-fonts.mobi", 8, 2},
		{"sample-multimedia.mobi", 8, 2},
	}

	tmpDir := t.TempDir()

	for _, fx := range positiveFixtures {
		t.Run(fx.name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(fixturesDir, fx.name))
			if err != nil {
				t.Fatalf("read %s: %v", fx.name, err)
			}

			res, err := mobi.ConvertToEPUB(raw, opts)
			if err != nil {
				t.Fatalf("ConvertToEPUB(%s) failed: %v", fx.name, err)
			}
			if res.Version != fx.wantVersion {
				t.Errorf("Version = %d, want %d", res.Version, fx.wantVersion)
			}
			if res.Compression != fx.wantCompression {
				t.Errorf("Compression = %d, want %d", res.Compression, fx.wantCompression)
			}

			files := inspectEPUBArchive(t, res.EPUB, opts.Metadata.Title, opts.Metadata.Authors[0], coverBytes)

			// Round-trip through internal/epub.ReadUpload.
			up, err := epub.ReadUpload(res.EPUB, "fallback", true)
			if err != nil {
				t.Fatalf("epub.ReadUpload(%s) failed: %v", fx.name, err)
			}
			if up.Metadata.Title != opts.Metadata.Title || up.Metadata.Author != opts.Metadata.Authors[0] {
				t.Errorf("ReadUpload metadata = %+v", up.Metadata)
			}
			if up.Cover == nil || !bytes.Equal(up.Cover.Data, coverBytes) {
				t.Errorf("ReadUpload cover mismatch")
			}

			if strings.HasPrefix(fx.name, "alice.") {
				fullText := extractSpineBodyText(t, files)
				cursor := 0
				missing := 0
				var examples []string
				for _, para := range refParagraphs {
					idx := strings.Index(fullText[cursor:], para)
					if idx < 0 {
						missing++
						if len(examples) < 3 {
							examples = append(examples, para)
						}
						continue
					}
					cursor += idx + len(para)
				}
				if missing > 0 {
					t.Errorf("%s: %d/%d Alice reference paragraphs unmatched (examples: %q)", fx.name, missing, len(refParagraphs), examples)
				} else {
					t.Logf("%s: matched %d/%d Alice reference paragraphs in order", fx.name, len(refParagraphs), len(refParagraphs))
				}
			}

			if runEPUBCheck {
				epubPath := filepath.Join(tmpDir, fx.name+".epub")
				jsonPath := epubPath + ".epubcheck.json"
				if err := os.WriteFile(epubPath, res.EPUB, 0o644); err != nil {
					t.Fatalf("write temp epub: %v", err)
				}
				cmd := exec.Command(javaBin, "-jar", epubCheckJar, epubPath, "-j", jsonPath)
				out, runErr := cmd.CombinedOutput()
				var ecReport struct {
					Messages []struct {
						ID        string `json:"ID"`
						Severity  string `json:"severity"`
						Message   string `json:"message"`
						Locations []struct {
							Path   string `json:"path"`
							Line   int    `json:"line"`
							Column int    `json:"column"`
						} `json:"locations"`
					} `json:"messages"`
				}
				jsonBytes, readErr := os.ReadFile(jsonPath)
				if readErr != nil {
					t.Fatalf("EPUBCheck did not write JSON report (err=%v): %s", runErr, string(out))
				}
				if err := json.Unmarshal(jsonBytes, &ecReport); err != nil {
					t.Fatalf("parse EPUBCheck JSON: %v", err)
				}
				errCount := 0
				warnCount := 0
				for _, msg := range ecReport.Messages {
					if msg.Severity == "ERROR" || msg.Severity == "FATAL" {
						errCount++
						t.Errorf("EPUBCheck %s %s: %s (%+v)", msg.Severity, msg.ID, msg.Message, msg.Locations)
					} else if msg.Severity == "WARNING" {
						warnCount++
						t.Errorf("EPUBCheck WARNING %s: %s (%+v)", msg.ID, msg.Message, msg.Locations)
					}
				}
				if runErr != nil {
					t.Errorf("EPUBCheck exited non-zero (%v): %s", runErr, string(out))
				}
				t.Logf("%s: sections=%d toc=%d assets=%d epubcheck_errors=%d epubcheck_warnings=%d",
					fx.name, res.Sections, res.TOCEntries, res.AssetCount, errCount, warnCount)
			} else {
				t.Logf("%s: sections=%d toc=%d assets=%d (EPUBCheck not cached)",
					fx.name, res.Sections, res.TOCEntries, res.AssetCount)
			}
		})
	}

	for _, drmName := range []string{"sample-drm-v1.mobi", "sample-drm_pidLTKULBB^5V-v2.mobi"} {
		t.Run(drmName, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(fixturesDir, drmName))
			if err != nil {
				t.Fatalf("read %s: %v", drmName, err)
			}
			_, err = mobi.ConvertToEPUB(raw, opts)
			assertMobiErrorCode(t, err, mobi.ErrProtectedMobi)
		})
	}
}

func findJavaBinary() string {
	if env := os.Getenv("EPUBCHECK_JAVA"); env != "" {
		if _, err := os.Stat(env); err == nil {
			return env
		}
	}
	cachedJRE := filepath.Join("..", "..", "review", "book-conversion", ".cache", "jre", "Contents", "Home", "bin", "java")
	if _, err := os.Stat(cachedJRE); err == nil {
		return cachedJRE
	}
	if p, err := exec.LookPath("java"); err == nil {
		return p
	}
	return ""
}

var (
	unresolvedURIRe = regexp.MustCompile(`(?i)blob:nodedata:|kindle:(?:flow|embed|pos):|filepos:`)
	cssURLRe        = regexp.MustCompile(`url\(\s*['"]?([^'"\s)]+)['"]?\s*\)`)
	schemeRe        = regexp.MustCompile(`(?i)^(?:[a-z][a-z\d+.-]*:|//)`)
	wsNormRe        = regexp.MustCompile(`\s+`)
)

func inspectEPUBArchive(t *testing.T, epubBytes []byte, wantTitle, wantAuthor string, wantCover []byte) map[string][]byte {
	t.Helper()

	// Check uncompressed first `mimetype` entry at exact ZIP header offsets.
	if len(epubBytes) < 38 ||
		string(epubBytes[30:38]) != "mimetype" ||
		binary.LittleEndian.Uint16(epubBytes[8:10]) != 0 ||
		binary.LittleEndian.Uint16(epubBytes[28:30]) != 0 {
		t.Fatalf("invalid first uncompressed mimetype entry in EPUB ZIP")
	}

	files, err := epub.ReadArchive(epubBytes, nil)
	if err != nil {
		t.Fatalf("epub.ReadArchive failed: %v", err)
	}
	if string(files["mimetype"]) != "application/epub+zip" {
		t.Fatalf("mimetype = %q", string(files["mimetype"]))
	}

	// Validate container.xml and package.opf strict XML.
	assertValidXML(t, "META-INF/container.xml", files["META-INF/container.xml"])
	assertValidXML(t, "OEBPS/package.opf", files["OEBPS/package.opf"])

	opfDoc := etree.NewDocument()
	if err := opfDoc.ReadFromBytes(files["OEBPS/package.opf"]); err != nil {
		t.Fatalf("parse package.opf: %v", err)
	}
	if el := opfDoc.FindElement("//title"); el == nil || el.Text() != wantTitle {
		t.Errorf("OPF title = %v, want %q", el, wantTitle)
	}
	if wantAuthor != "" {
		if el := opfDoc.FindElement("//creator"); el == nil || el.Text() != wantAuthor {
			t.Errorf("OPF creator = %v, want %q", el, wantAuthor)
		}
	}
	if len(wantCover) > 0 {
		coverData, ok := files["OEBPS/cover.png"]
		if !ok {
			t.Errorf("expected OEBPS/cover.png in archive")
		} else if sha256.Sum256(coverData) != sha256.Sum256(wantCover) {
			t.Errorf("embedded cover bytes mismatch")
		}
	}

	// Parse all .xhtml and .svg files with strict XML, check unresolved URIs and duplicate IDs.
	docIDs := make(map[string]map[string]bool)
	docTrees := make(map[string]*etree.Document)
	for name, data := range files {
		if !strings.HasSuffix(name, ".xhtml") && !strings.HasSuffix(name, ".svg") && !strings.HasSuffix(name, ".css") {
			continue
		}
		text := string(data)
		if m := unresolvedURIRe.FindString(text); m != "" {
			t.Errorf("unresolved source URI %q in %s", m, name)
		}
		if strings.HasSuffix(name, ".css") {
			continue
		}
		assertValidXML(t, name, data)

		d := etree.NewDocument()
		if err := d.ReadFromBytes(data); err != nil {
			t.Errorf("etree parse %s failed: %v", name, err)
			continue
		}
		docTrees[name] = d
		ids := make(map[string]bool)
		walkEtree(d.Root(), func(el *etree.Element) {
			if id := el.SelectAttrValue("id", ""); id != "" {
				if ids[id] {
					t.Errorf("duplicate ID %q in %s", id, name)
				}
				ids[id] = true
			}
		})
		docIDs[name] = ids
	}

	checkRef := func(fromFile, href string) {
		if href == "" || schemeRe.MatchString(href) {
			return
		}
		pathPart, frag, hasFrag := strings.Cut(href, "#")
		target := fromFile
		if pathPart != "" {
			unesc, err := url.PathUnescape(pathPart)
			if err != nil {
				t.Errorf("invalid percent-encoding in %s -> %s: %v", fromFile, href, err)
				return
			}
			target = path.Clean(path.Join(path.Dir(fromFile), unesc))
		}
		if _, ok := files[target]; !ok {
			t.Errorf("missing resource %s -> %s (resolved %s)", fromFile, href, target)
			return
		}
		if hasFrag && frag != "" {
			if ids, ok := docIDs[target]; ok {
				unescFrag, _ := url.PathUnescape(frag)
				if !ids[unescFrag] {
					t.Errorf("missing anchor %s -> %s (id %q not in %s)", fromFile, href, unescFrag, target)
				}
			}
		}
	}

	for name, d := range docTrees {
		walkEtree(d.Root(), func(el *etree.Element) {
			for _, attr := range el.Attr {
				qname := attr.Key
				if attr.Space != "" {
					qname = attr.Space + ":" + attr.Key
				}
				if qname == "href" || qname == "src" || qname == "poster" || qname == "xlink:href" {
					checkRef(name, attr.Value)
				}
			}
		})
	}
	for name, data := range files {
		if !strings.HasSuffix(name, ".xhtml") && !strings.HasSuffix(name, ".svg") && !strings.HasSuffix(name, ".css") {
			continue
		}
		for _, m := range cssURLRe.FindAllStringSubmatch(string(data), -1) {
			checkRef(name, m[1])
		}
	}
	for _, item := range opfDoc.FindElements("//manifest/item") {
		checkRef("OEBPS/package.opf", item.SelectAttrValue("href", ""))
	}

	// Verify non-empty TOC labels in nav.xhtml.
	if navDoc, ok := docTrees["OEBPS/nav.xhtml"]; ok {
		navLinks := navDoc.FindElements("//nav//a")
		if len(navLinks) == 0 {
			t.Errorf("nav.xhtml contains zero TOC links")
		}
		for _, a := range navLinks {
			if strings.TrimSpace(a.Text()) == "" {
				t.Errorf("empty TOC label in nav.xhtml")
			}
		}
	} else {
		t.Errorf("missing OEBPS/nav.xhtml")
	}

	return files
}

func assertValidXML(t *testing.T, name string, data []byte) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	for {
		_, err := dec.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Errorf("invalid XML in %s: %v", name, err)
			return
		}
	}
}

func walkEtree(el *etree.Element, fn func(*etree.Element)) {
	if el == nil {
		return
	}
	fn(el)
	for _, child := range el.ChildElements() {
		walkEtree(child, fn)
	}
}

func extractAliceReferenceParagraphs(t *testing.T, epubBytes []byte) []string {
	t.Helper()
	files, err := epub.ReadArchive(epubBytes, nil)
	if err != nil {
		t.Fatalf("read alice-reference.epub: %v", err)
	}
	spineDocs := loadSpineHTMLDocs(t, files)
	var out []string
	for _, doc := range spineDocs {
		var walk func(n *html.Node, inChapter bool)
		walk = func(n *html.Node, inChapter bool) {
			curChapter := inChapter
			if n.Type == html.ElementNode {
				for _, a := range n.Attr {
					if a.Key == "class" {
						for _, cls := range strings.Fields(a.Val) {
							if cls == "chapter" {
								curChapter = true
							}
						}
					}
				}
				if curChapter && n.Data == "p" {
					text := normalizeTestText(extractHTMLText(n, false))
					if len(text) > 20 {
						out = append(out, text)
					}
					return
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, curChapter)
			}
		}
		walk(doc, false)
	}
	return out
}

func extractSpineBodyText(t *testing.T, files map[string][]byte) string {
	t.Helper()
	spineDocs := loadSpineHTMLDocs(t, files)
	parts := make([]string, 0, len(spineDocs))
	for _, doc := range spineDocs {
		var body *html.Node
		var findBody func(*html.Node)
		findBody = func(n *html.Node) {
			if body != nil {
				return
			}
			if n.Type == html.ElementNode && n.Data == "body" {
				body = n
				return
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				findBody(c)
			}
		}
		findBody(doc)
		if body != nil {
			parts = append(parts, normalizeTestText(extractHTMLText(body, true)))
		}
	}
	return strings.Join(parts, " ")
}

func loadSpineHTMLDocs(t *testing.T, files map[string][]byte) []*html.Node {
	t.Helper()
	container := etree.NewDocument()
	if err := container.ReadFromBytes(files["META-INF/container.xml"]); err != nil {
		t.Fatalf("parse container.xml: %v", err)
	}
	rf := container.FindElement("//rootfile")
	if rf == nil {
		t.Fatalf("missing rootfile in container.xml")
	}
	opfPath := rf.SelectAttrValue("full-path", "")
	opf := etree.NewDocument()
	if err := opf.ReadFromBytes(files[opfPath]); err != nil {
		t.Fatalf("parse %s: %v", opfPath, err)
	}
	items := make(map[string]string)
	for _, it := range opf.FindElements("//manifest/item") {
		items[it.SelectAttrValue("id", "")] = it.SelectAttrValue("href", "")
	}
	var docs []*html.Node
	for _, ref := range opf.FindElements("//spine/itemref") {
		href := items[ref.SelectAttrValue("idref", "")]
		target := path.Clean(path.Join(path.Dir(opfPath), href))
		doc, err := html.Parse(bytes.NewReader(files[target]))
		if err != nil {
			t.Fatalf("parse %s: %v", target, err)
		}
		docs = append(docs, doc)
	}
	return docs
}

func extractHTMLText(n *html.Node, skipStyleScript bool) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if cur.Type == html.ElementNode && skipStyleScript && (cur.Data == "style" || cur.Data == "script") {
			return
		}
		if cur.Type == html.TextNode {
			b.WriteString(cur.Data)
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func normalizeTestText(s string) string {
	return strings.TrimSpace(wsNormRe.ReplaceAllString(s, " "))
}
